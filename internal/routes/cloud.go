package routes

import (
 "EverythingSuckz/fsb/config"
 "EverythingSuckz/fsb/internal/cloud"
 _ "embed"
 "fmt"
 "html/template"
 "net/http"
 "os"
 "strconv"
 "strings"
 "sync"
 "time"
 "github.com/gin-gonic/gin"
)

//go:embed dashboard.html
var dashboard string
//go:embed login.html
var loginHTML string
var dashboardTemplate=template.Must(template.New("dashboard").Funcs(template.FuncMap{"filePath":cloud.FilePath}).Parse(dashboard))
//go:embed player.html
var playerHTML string
//go:embed player-tracks.js
var playerTracksJS string
//go:embed audio-compat.mjs
var audioCompatJS string
var playerTemplate=template.Must(template.New("player").Parse(playerHTML))
var downloadSlots=make(chan struct{},3)

func(e *allRoutes) LoadCloud(r *Route){
 if cloud.DB==nil{return}
 g:=r.Engine.Group("/cloud")
 headers:=func(c *gin.Context){
  c.Header("Cache-Control","no-store")
  c.Header("Referrer-Policy","no-referrer")
  c.Header("X-Content-Type-Options","nosniff")
  c.Header("X-Frame-Options","DENY")
  c.Header("Content-Security-Policy","default-src 'none'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; worker-src 'self' blob:; img-src 'self' data:; font-src 'self' data:; media-src 'self' blob:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
  c.Next()
 }
 g.Use(headers)
 short:=r.Engine.Group("",headers)
 guard:=&shortGuessGuard{}
 for _,method:=range []string{"GET","HEAD"} {
  for _,suffix:=range []string{"/:token","/:token/:filename"} {
   short.Handle(method,"/s"+suffix,publicFile(guard,"watch"))
   short.Handle(method,"/d"+suffix,publicFile(guard,"download"))
  }
 }
 // Video.js assets are shipped inside the Docker image; no third-party scripts
 // or share-token-bearing requests leave the user's domain.
 g.StaticFile("/assets/video.min.js","/opt/stark-player/video.min.js")
 g.StaticFile("/assets/video-js.min.css","/opt/stark-player/video-js.min.css")
 g.StaticFile("/assets/LICENSE","/opt/stark-player/LICENSE")
 // Registered codec workers and the demuxer are self-hosted; explicit MIME
 // is required for ES module imports on minimal Alpine images.
 g.GET("/assets/audio-compat.mjs",func(c *gin.Context){c.Data(200,"text/javascript; charset=utf-8",[]byte(audioCompatJS))})
 g.GET("/assets/audio/:name",func(c *gin.Context){
  name:=c.Param("name")
  switch name {
   case "mediabunny.min.mjs","mediabunny.worker.js","mediabunny-ac3.min.mjs","mediabunny-ac3.worker.js","mediabunny-dts.min.mjs","mediabunny-dts.worker.js":
    c.Header("Content-Type","text/javascript; charset=utf-8");c.File("/opt/stark-audio/"+name)
   default: c.Status(404)
  }
 })
 g.GET("/assets/player-tracks.js",func(c *gin.Context){c.Data(200,"application/javascript; charset=utf-8",[]byte(playerTracksJS))})
 g.GET("/login",func(c *gin.Context){c.Data(200,"text/html; charset=utf-8",[]byte(loginHTML))})
 g.POST("/login",func(c *gin.Context){
  if !sameOrigin(c){c.Status(403);return}
  c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,4096)
  token:=c.PostForm("token");session,err:=cloud.DB.ConsumeLogin(token)
  if err!=nil{c.String(403,"Login expired or not authorized. Get a new link with /web.");return}
  http.SetCookie(c.Writer,&http.Cookie{Name:"stark_session",Value:session,Path:"/cloud",HttpOnly:true,Secure:true,SameSite:http.SameSiteStrictMode,MaxAge:86400})
  c.Status(204)
 })
 g.GET("",dashboardPage)
 g.GET("/",dashboardPage)
 g.POST("/logout",func(c *gin.Context){
  if !sameOrigin(c){c.Status(403);return}
  token,_:=c.Cookie("stark_session");cloud.DB.Logout(token)
  http.SetCookie(c.Writer,&http.Cookie{Name:"stark_session",Path:"/cloud",MaxAge:-1,HttpOnly:true,Secure:true,SameSite:http.SameSiteStrictMode})
  c.Redirect(303,"/cloud/login")
 })
 g.GET("/file/:id",privateFile)
 g.HEAD("/file/:id",privateFile)
 g.GET("/file/:id/:filename",privateFile)
 g.HEAD("/file/:id/:filename",privateFile)
 g.GET("/link/:token",publicFile(guard,"raw"))
 g.HEAD("/link/:token",publicFile(guard,"raw"))
 g.GET("/link/:token/:filename",publicFile(guard,"raw"))
 g.HEAD("/link/:token/:filename",publicFile(guard,"raw"))
 g.GET("/share/:token",shareFile)
 g.HEAD("/share/:token",shareFile)
 g.GET("/share/:token/:filename",shareFile)
 g.HEAD("/share/:token/:filename",shareFile)
}
func sameOrigin(c *gin.Context)bool{
 origin:=c.GetHeader("Origin")
 if origin==""{return false}
 for _,allowed:=range append([]string{config.ValueOf.Host},strings.Split(os.Getenv("CLOUD_ALLOWED_ORIGINS"),",")...){
  if origin==strings.TrimRight(strings.TrimSpace(allowed),"/"){return true}
 }
 return false
}
func session(c *gin.Context)(int64,bool){t,e:=c.Cookie("stark_session");if e!=nil{return 0,false};u,_,e:=cloud.DB.Verify(t,"session");return u,e==nil}
func dashboardPage(c *gin.Context){
 uid,ok:=session(c);if !ok{c.Redirect(303,"/cloud/login");return}
 page,_:=strconv.Atoi(c.Query("page"));if page<0{page=0}
 channel,_:=strconv.ParseInt(c.Query("channel"),10,64);kind:=c.Query("kind");q:=c.Query("q")
 files,e:=cloud.DB.List(q,kind,channel,page);if e!=nil{c.String(400,"Search unavailable");return}
 chans,e:=cloud.DB.Channels();if e!=nil{c.Status(500);return}
 n,b,e:=cloud.DB.Totals();if e!=nil{c.Status(500);return}
 c.Header("Content-Type","text/html; charset=utf-8")
 data:=struct{UID int64;Owner bool;Files []cloud.File;Channels []cloud.Channel;Count int64;Bytes int64;Q,Kind,Source string;Channel int64;Page,Next,Prev int;HasNext bool}{uid,cloud.DB.Owner(uid),files,chans,n,b,q,kind,os.Getenv("CLOUD_SOURCE_URL"),channel,page,page+1,max(0,page-1),len(files)==20}
 if e=dashboardTemplate.Execute(c.Writer,data);e!=nil{return}
}
func privateFile(c *gin.Context){
 if _,ok:=session(c);!ok{c.String(401,"Sign in using /web in Telegram.");return}
 id,e:=strconv.ParseInt(c.Param("id"),10,64);if e!=nil{c.Status(400);return}
 streamIndexed(c,id,"","private")
}
func shareFile(c *gin.Context){
 _,file,e:=cloud.DB.Verify(c.Param("token"),"share");if e!=nil{c.Status(403);return}
 streamIndexed(c,file,c.Param("token"),"temporary")
}
// A global invalid-code budget is intentional behind a reverse proxy:
 // it cannot be bypassed by spoofing forwarded IP headers or alternating routes.
 // Normal successful range requests do not consume the budget.
type shortGuessGuard struct{ mu sync.Mutex; since time.Time; failures int }
func(g *shortGuessGuard) resolve(token string, now time.Time)(int64,int){
 if !cloud.IsShortToken(token){
  id,e:=cloud.DB.ResolvePublicLink(token);if e!=nil{return 0,404};return id,200
 }
 g.mu.Lock();defer g.mu.Unlock()
 if g.since.IsZero()||now.Sub(g.since)>=time.Minute{g.since=now;g.failures=0}
 if g.failures>=60{return 0,429}
 id,e:=cloud.DB.ResolvePublicLink(token)
 if e!=nil{g.failures++;return 0,404}
 return id,200
}
func publicFile(guard *shortGuessGuard,mode string)gin.HandlerFunc{
 return func(c *gin.Context){
  token:=c.Param("token")
  if mode!="raw"&&!cloud.IsShortToken(token){c.Status(404);return}
  id,status:=guard.resolve(token,time.Now())
  if status!=200{if status==429{c.Header("Retry-After","60")};c.Status(status);return}
  if mode=="watch"{c.Set("forceWatch",true)}
  if mode=="download"{c.Set("forceDownload",true)}
  streamIndexed(c,id,token,"public")
 }
}
func streamIndexed(c *gin.Context,id int64,token,access string){
 f,e:=cloud.DB.File(id);if e!=nil{c.Status(404);return}
 if c.Request.Method=="GET"&&(c.GetBool("forceWatch")||c.Query("watch")=="true")&&!c.GetBool("forceDownload")&&c.Query("d")!="true"&&strings.HasPrefix(streamMIME(f.MIME,f.Name),"video/"){
  raw:=cloud.FilePath(f);if access=="temporary"{raw=cloud.SharePath(token,f)}else if access=="public"{raw=cloud.PublicPath(token,f)}
  download:=raw+"?d=true";if access=="public"&&cloud.IsShortToken(token){download=cloud.DownloadPath(token,f)}
  c.Header("Content-Type","text/html; charset=utf-8")
  data:=struct{Name,Size,Raw,Access,Download string}{f.Name,fmt.Sprintf("%.2f MiB",float64(f.Size)/(1024*1024)),raw,access,download}
  if e=playerTemplate.Execute(c.Writer,data);e!=nil{_ = e}
  return
 }
 serveFile(c,f.Channel,f.Message,"",f.MediaID,f.Kind)
}
