package routes

import (
	"EverythingSuckz/fsb/internal/bot"
 "EverythingSuckz/fsb/config"
 "mime"
 "path/filepath"
 "strings"
	"EverythingSuckz/fsb/internal/stats"
	"EverythingSuckz/fsb/internal/stream"
	"EverythingSuckz/fsb/internal/types"
	"EverythingSuckz/fsb/internal/utils"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/gotd/td/tg"
	"go.uber.org/zap"

	"github.com/gin-gonic/gin"
)

var log *zap.Logger

func (e *allRoutes) LoadHome(r *Route) {
	log = e.log.Named("Stream")
	defer log.Info("Loaded stream route")
	r.Engine.GET("/stream/:messageID", getStreamRoute)
	r.Engine.HEAD("/stream/:messageID", getStreamRoute)
}

func getStreamRoute(ctx *gin.Context) {
 messageID,err:=strconv.Atoi(ctx.Param("messageID"))
 if err!=nil||messageID<=0{stats.AddRequest(true);ctx.Status(http.StatusBadRequest);return}
 authHash:=ctx.Query("hash");if authHash==""{stats.AddRequest(true);ctx.Status(http.StatusBadRequest);return}
 // Legacy URLs always point at the original archive channel, never new storage.
 serveFile(ctx,config.ValueOf.LogChannelID,messageID,authHash,0,"")
}

func serveFile(ctx *gin.Context,channel int64,messageID int,authHash string,expectedMedia int64,expectedKind string) {
 select{case downloadSlots<-struct{}{}:defer func(){<-downloadSlots}();default:ctx.Header("Retry-After","5");ctx.Status(503);return}
 w:=ctx.Writer
 r:=ctx.Request
 reqCtx:=r.Context()
 streamFailed:=false
 defer func(){failed:=streamFailed||w.Status()>=http.StatusBadRequest;stats.AddRequest(failed&&reqCtx.Err()==nil)}()
	worker := bot.GetNextWorker()
	defer worker.Release()

 file,err:=utils.TimeFuncWithResult(log,"FileFromMessage",func()(*types.File,error){
  if expectedMedia!=0 {
   msg,e:=utils.GetChannelMessage(reqCtx,worker.Client,channel,messageID);if e!=nil{return nil,e}
   media,e:=utils.FileFromMedia(msg.Media);if e!=nil{return nil,e}
   kind:="document";if _,ok:=msg.Media.(*tg.MessageMediaPhoto);ok{kind="photo"}
   if media.ID!=expectedMedia||kind!=expectedKind{return nil,fmt.Errorf("indexed file changed")}
   return media,nil
  }
  return utils.FileFromChannelMessage(reqCtx,worker.Client,channel,messageID)
 })
 if err!=nil{status:=http.StatusNotFound;if authHash!=""{status=http.StatusBadRequest};http.Error(w,"File unavailable",status);return}
 if authHash!=""&&!utils.CheckHash(authHash,utils.PackFile(file.FileName,file.FileSize,file.MimeType,file.ID)){http.Error(w,"invalid hash",http.StatusBadRequest);return}
 ctx.Header("Cache-Control","private, no-store")
 ctx.Header("X-Content-Type-Options","nosniff")
 ctx.Header("Referrer-Policy","no-referrer")
	reqCtx = bot.WithFileDC(reqCtx, file.DC)

 // Telegram photos are small; document streams never buffer the entire file.
 if _,photo:=file.Location.(*tg.InputPhotoFileLocation);photo {
  res,err:=worker.Client.API().UploadGetFile(reqCtx,&tg.UploadGetFileRequest{
   Location:file.Location,Offset:0,Limit:1024*1024,
  })
  if err!=nil{http.Error(w,"Photo unavailable",http.StatusBadGateway);return}
  result,ok:=res.(*tg.UploadFile);if !ok{http.Error(w,"Photo unavailable",http.StatusBadGateway);return}
  data:=result.GetBytes()
  start,end,status,ok:=streamHeaders(ctx,int64(len(data)),"image/jpeg",file.FileName)
  if !ok{return}
  ctx.Status(status)
  if r.Method!="HEAD"&&len(data)>0{n,_:=w.Write(data[start:end+1]);stats.AddBytes(n)}
  return
 }

 mimeType:=streamMIME(file.MimeType,file.FileName)
 start,end,status,ok:=streamHeaders(ctx,file.FileSize,mimeType,file.FileName)
 if !ok{return}
 contentLength:=end-start+1
 if r.Method=="HEAD"||contentLength==0{ctx.Status(status);return}

 pipe,err:=stream.NewStreamPipe(reqCtx,worker.Client,file.Location,start,end,log)
 if err!=nil{
  streamFailed=true
  w.Header().Del("Content-Length");w.Header().Del("Content-Range");w.Header().Del("Content-Disposition")
  http.Error(w,"Stream unavailable",http.StatusBadGateway);return
 }
 defer pipe.Close()
 ctx.Status(status)
 if _,err=io.CopyN(stats.Writer{Writer:w},pipe,contentLength);err!=nil{
  if !utils.IsClientDisconnectError(err){
   log.Error("Error while copying stream",zap.Error(err));streamFailed=true
   if !w.Written(){
    w.Header().Del("Content-Length");w.Header().Del("Content-Range");w.Header().Del("Content-Disposition")
    http.Error(w,"Stream temporarily unavailable",http.StatusBadGateway)
   }
  }
 }
}

// A single byte range is sufficient for browsers, seek and resume. Reject multi-range
// requests rather than attempting unbounded multipart buffering.
func singleRange(value string,size int64)(start,end int64,status int,ok bool){
 if size<0{return 0,0,416,false}
 if value==""{return 0,size-1,200,true}
 if size==0||!strings.HasPrefix(value,"bytes="){return 0,0,416,false}
 a,b,found:=strings.Cut(strings.TrimPrefix(value,"bytes="),"-")
 if !found||strings.Contains(value,","){return 0,0,416,false}
 number:=func(s string)(int64,bool){
  if s==""{return 0,false}
  for _,r:=range s{if r<'0'||r>'9'{return 0,false}}
  n,e:=strconv.ParseInt(s,10,64);return n,e==nil
 }
 if a=="" {
  n,valid:=number(b);if !valid||n==0{return 0,0,416,false}
  return max(0,size-n),size-1,206,true
 }
 start,ok=number(a);if !ok||start>=size{return 0,0,416,false}
 end=size-1
 if b!=""{n,valid:=number(b);if !valid||n<start{return 0,0,416,false};end=min(n,end)}
 return start,end,206,true
}

func streamHeaders(ctx *gin.Context,size int64,mimeType,name string)(start,end int64,status int,ok bool){
 ctx.Header("Accept-Ranges","bytes")
 value:=ctx.GetHeader("Range")
 // No validator is emitted, so If-Range cannot be safely matched.
 if ctx.GetHeader("If-Range")!=""{value=""}
 start,end,status,ok=singleRange(value,size)
 if !ok{ctx.Header("Content-Range",fmt.Sprintf("bytes */%d",max(size,0)));ctx.Status(416);return}
 if status==206{ctx.Header("Content-Range",fmt.Sprintf("bytes %d-%d/%d",start,end,size))}
 ctx.Header("Content-Type",mimeType)
 ctx.Header("Content-Length",strconv.FormatInt(end-start+1,10))
 disposition:="inline"
 if ctx.GetBool("forceDownload")||ctx.Query("d")=="true"||!(strings.HasPrefix(mimeType,"video/")||strings.HasPrefix(mimeType,"audio/")||mimeType=="application/pdf"||mimeType=="image/jpeg"||mimeType=="image/png"||mimeType=="image/gif"||mimeType=="image/webp"){disposition="attachment"}
 ctx.Header("Content-Disposition",fileDisposition(disposition,name))
 return
}

func streamMIME(declared,name string)string{
 if declared!=""&&declared!="application/octet-stream"{return declared}
 switch strings.ToLower(filepath.Ext(name)){
 case ".mp4",".m4v":return "video/mp4"
 case ".webm":return "video/webm"
 case ".mkv":return "video/x-matroska"
 case ".mov":return "video/quicktime"
 case ".ogv":return "video/ogg"
 case ".mp3":return "audio/mpeg"
 }
 return "application/octet-stream"
}

func fileDisposition(disposition,name string) string {
 name=strings.Map(func(r rune)rune{if r<32||r==127{return '_'};return r}, name)
 for _,r:=range name{if r>127{return mime.FormatMediaType(disposition,map[string]string{"filename":name})}}
 return disposition+"; filename="+strconv.Quote(name)
}
