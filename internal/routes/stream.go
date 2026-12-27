package routes

import (
	"EverythingSuckz/fsb/internal/bot"
 "EverythingSuckz/fsb/config"
 "mime"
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
	range_parser "github.com/quantumsheep/range-parser"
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

	// for photo messages
	if _,photo:=file.Location.(*tg.InputPhotoFileLocation);photo {
		res, err := worker.Client.API().UploadGetFile(reqCtx, &tg.UploadGetFileRequest{
			Location: file.Location,
			Offset:   0,
			Limit:    1024 * 1024,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		result, ok := res.(*tg.UploadFile)
		if !ok {
			http.Error(w, "unexpected response", http.StatusInternalServerError)
			return
		}
		fileBytes := result.GetBytes()
		disposition:="inline";if ctx.Query("d")=="true"{disposition="attachment"}
 ctx.Header("Content-Disposition",fileDisposition(disposition,file.FileName))
 ctx.Header("Content-Length",strconv.Itoa(len(fileBytes)))
 ctx.Header("Content-Type","image/jpeg")
		if r.Method != "HEAD" {
			ctx.Data(http.StatusOK, "image/jpeg", fileBytes)
			stats.AddBytes(w.Size())
		}
		return
	}

if file.FileSize==0{ctx.Header("Content-Length","0");ctx.Header("Content-Disposition",fileDisposition("attachment",file.FileName));ctx.Status(200);return}
 ctx.Header("Accept-Ranges", "bytes")
	var start, end int64
	rangeHeader := r.Header.Get("Range")

	if rangeHeader == "" {
		start = 0
		end = file.FileSize - 1
		w.WriteHeader(http.StatusOK)
	} else {
		ranges, err := range_parser.Parse(file.FileSize, r.Header.Get("Range"))
		if err != nil || len(ranges)!=1 {
			http.Error(w, "invalid range", http.StatusBadRequest)
			return
		}
		start = ranges[0].Start
		end = ranges[0].End
		ctx.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, file.FileSize))
		log.Info("Content-Range", zap.Int64("start", start), zap.Int64("end", end), zap.Int64("fileSize", file.FileSize))
		w.WriteHeader(http.StatusPartialContent)
	}

	contentLength := end - start + 1
	mimeType := file.MimeType

	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	ctx.Header("Content-Type", mimeType)
	ctx.Header("Content-Length", strconv.FormatInt(contentLength, 10))

	disposition := "inline"

	if ctx.Query("d") == "true" || !(strings.HasPrefix(mimeType,"video/")||strings.HasPrefix(mimeType,"audio/")||mimeType=="application/pdf"||mimeType=="image/jpeg"||mimeType=="image/png"||mimeType=="image/gif"||mimeType=="image/webp") {
		disposition = "attachment"
	}

	ctx.Header("Content-Disposition", fileDisposition(disposition,file.FileName))

	if r.Method != "HEAD" {
		pipe, err := stream.NewStreamPipe(reqCtx, worker.Client, file.Location, start, end, log)
		if err != nil {
			log.Error("Failed to create stream pipe", zap.Error(err))
			streamFailed = true
			return
		}
		defer pipe.Close()
		if _, err := io.CopyN(stats.Writer{Writer: w}, pipe, contentLength); err != nil {
			if !utils.IsClientDisconnectError(err) {
				log.Error("Error while copying stream", zap.Error(err))
				streamFailed = true
			}
		}
	}
}

func fileDisposition(disposition,name string) string {
 name=strings.Map(func(r rune)rune{if r<32||r==127{return '_'};return r}, name)
 for _,r:=range name{if r>127{return mime.FormatMediaType(disposition,map[string]string{"filename":name})}}
 return disposition+"; filename="+strconv.Quote(name)
}
