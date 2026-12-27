package routes

import (
 "EverythingSuckz/fsb/config"
 "EverythingSuckz/fsb/internal/cloud"
 _ "embed"
 "html/template"
 "net/http"
 "os"
 "strconv"
 "strings"
 "github.com/gin-gonic/gin"
)

//go:embed dashboard.html
var dashboard string
//go:embed login.html
var loginHTML string
var dashboardTemplate=template.Must(template.New("dashboard").Funcs(template.FuncMap{"filePath":cloud.FilePath}).Parse(dashboard))
var downloadSlots=make(chan struct{},3)

func(e *allRoutes) LoadCloud(r *Route){
 if cloud.DB==nil{return}
 g:=r.Engine.Group("/cloud")
 g.Use(func(c *gin.Context){
  c.Header("Cache-Control","no-store")
  c.Header("Referrer-Policy","no-referrer")
  c.Header("X-Content-Type-Options","nosniff")
  c.Header("X-Frame-Options","DENY")
  c.Header("Content-Security-Policy","default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
  c.Next()
 })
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
 g.GET("/share/:token",shareFile)
 g.HEAD("/share/:token",shareFile)
 g.GET("/share/:token/:filename",shareFile)
 g.HEAD("/share/:token/:filename",shareFile)
}
func sameOrigin(c *gin.Context)bool{return c.GetHeader("Origin")==strings.TrimRight(config.ValueOf.Host,"/")}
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
 streamIndexed(c,id)
}
func shareFile(c *gin.Context){
 _,file,e:=cloud.DB.Verify(c.Param("token"),"share");if e!=nil{c.Status(403);return}
 streamIndexed(c,file)
}
func streamIndexed(c *gin.Context,id int64){
 f,e:=cloud.DB.File(id);if e!=nil{c.Status(404);return}
 serveFile(c,f.Channel,f.Message,"",f.MediaID,f.Kind)
}
