package routes

import (
 "EverythingSuckz/fsb/config"
 "EverythingSuckz/fsb/internal/cloud"
 "net/http/httptest"
 "net/http"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "github.com/gin-gonic/gin"
 "go.uber.org/zap"
)
func TestCloudPrivateRoutes(t *testing.T){
 s,e:=cloud.Open(filepath.Join(t.TempDir(),"cloud.db"),11,101,202,[]int64{22});if e!=nil{t.Fatal(e)}
 cloud.DB=s;defer func(){s.Close();cloud.DB=nil}()
 config.ValueOf.Host="https://example.invalid"
 gin.SetMode(gin.TestMode);r:=gin.New();Load(zap.NewNop(),r)
 for _,method:=range []string{"GET","HEAD"} {
  for _,path:=range []string{"/cloud/file/1","/cloud/file/1/Example%20File.pdf","/cloud/file/1/movie.mp4?watch=true"} {
   req:=httptest.NewRequest(method,path,nil);w:=httptest.NewRecorder();r.ServeHTTP(w,req);if w.Code!=401{t.Fatalf("%s %s got %d",method,path,w.Code)}
  }
  for _,path:=range []string{"/cloud/share/invalid","/cloud/share/invalid/Example%20File.pdf","/cloud/share/invalid/movie.mp4?watch=true"} {
   req:=httptest.NewRequest(method,path,nil);w:=httptest.NewRecorder();r.ServeHTTP(w,req);if w.Code!=403{t.Fatalf("%s %s got %d",method,path,w.Code)}
  }
 }
 f,e:=s.Put(cloud.File{Channel:202,Message:7,MediaID:88,Kind:"document",Name:"Some Movie.mp4",Size:4<<30,MIME:"video/mp4"});if e!=nil{t.Fatal(e)}
 req:=httptest.NewRequest("GET","/cloud/file/1",nil);w:=httptest.NewRecorder()
 req=httptest.NewRequest("GET","/cloud/",nil);w=httptest.NewRecorder();r.ServeHTTP(w,req);if w.Code!=303{t.Fatalf("got %d",w.Code)}
 token,e:=s.Token(22,"login",0,time.Minute);if e!=nil{t.Fatal(e)}
 call:=func(origin string)*httptest.ResponseRecorder{req:=httptest.NewRequest("POST","/cloud/login",strings.NewReader("token="+token));req.Header.Set("Content-Type","application/x-www-form-urlencoded");req.Header.Set("Origin",origin);w:=httptest.NewRecorder();r.ServeHTTP(w,req);return w}
 if got:=call("https://other.invalid").Code;got!=403{t.Fatalf("CSRF got %d",got)}
 w=call("https://example.invalid");if w.Code!=204{t.Fatalf("login got %d",w.Code)}
 cookies:=w.Result().Cookies();if len(cookies)!=1||!cookies[0].Secure||!cookies[0].HttpOnly{t.Fatal("unsafe cookie")}
 if got:=call("https://example.invalid").Code;got!=403{t.Fatal("replayed login")}
 req=httptest.NewRequest("GET","/cloud/",nil);req.AddCookie(cookies[0]);w=httptest.NewRecorder();r.ServeHTTP(w,req);if w.Code!=200||!strings.Contains(w.Body.String(),"My file library"){t.Fatalf("dashboard got %d",w.Code)}
 // The watch page must not fetch Telegram media until the browser requests raw bytes.
 private:=cloud.FilePath(f)+"?watch=true"
 req=httptest.NewRequest("GET",private,nil);req.AddCookie(cookies[0]);w=httptest.NewRecorder();r.ServeHTTP(w,req)
 if w.Code!=200||!strings.Contains(w.Body.String(),"video.min.js")||!strings.Contains(w.Body.String(),"Some%20Movie.mp4"){t.Fatalf("private watch got %d: %s",w.Code,w.Body.String())}
 shared,e:=s.Token(22,"share",f.ID,time.Hour);if e!=nil{t.Fatal(e)}
 req=httptest.NewRequest("GET",cloud.SharePath(shared,f)+"?watch=true",nil);w=httptest.NewRecorder();r.ServeHTTP(w,req)
 if w.Code!=200||!strings.Contains(w.Body.String(),"Temporary share"){t.Fatalf("share watch got %d",w.Code)}
 // The optional compatibility module is served from the same origin.
 req=httptest.NewRequest("GET","/cloud/assets/audio-compat.mjs",nil);w=httptest.NewRecorder();r.ServeHTTP(w,req)
 if w.Code!=200||!strings.Contains(w.Header().Get("Content-Type"),"javascript")||!strings.Contains(w.Body.String(),"AudioBufferSink")||!strings.Contains(w.Header().Get("Content-Security-Policy"),"wasm-unsafe-eval"){t.Fatalf("compatibility asset got %d",w.Code)}
 // No cookie or session required for an opaque public link; numeric IDs
 // remain private so the entire archive cannot be enumerated.
 publicToken,e:=s.PublicLink(22,f.ID);if e!=nil{t.Fatal(e)}
 public:=cloud.PublicPath(publicToken,f)
 req=httptest.NewRequest("GET",public+"?watch=true",nil);w=httptest.NewRecorder();r.ServeHTTP(w,req)
 if w.Code!=200||!strings.Contains(w.Body.String(),"No sign-in")||!strings.Contains(w.Body.String(),"audio-track")||!strings.Contains(w.Body.String(),"subtitle-track")||!strings.Contains(w.Body.String(),cloud.DownloadPath(publicToken,f)){t.Fatalf("public player got %d",w.Code)}
 req=httptest.NewRequest("GET",cloud.StreamPath(publicToken,f),nil);w=httptest.NewRecorder();r.ServeHTTP(w,req)
 if w.Code!=200||!strings.Contains(w.Body.String(),cloud.DownloadPath(publicToken,f))||!strings.Contains(w.Body.String(),public){t.Fatalf("short player got %d",w.Code)}
 // Invalid and revoked direct links fail before accessing Telegram, even for HEAD.
 for _,method:=range []string{"GET","HEAD"} {
  req=httptest.NewRequest(method,"/cloud/link/invalid/file.mp4?d=true",nil);w=httptest.NewRecorder();r.ServeHTTP(w,req)
  if w.Code!=404{t.Fatalf("invalid link %s got %d",method,w.Code)}
  for _,path:=range []string{"/s/000000/file.mp4","/d/000000/file.mp4"}{req=httptest.NewRequest(method,path,nil);w=httptest.NewRecorder();r.ServeHTTP(w,req);if w.Code!=404{t.Fatalf("invalid short link got %d",w.Code)}}
 }
 if e=s.RevokePublicLink(11,f.ID);e!=nil{t.Fatal(e)}
 req=httptest.NewRequest("GET",public+"?watch=true",nil);w=httptest.NewRecorder();r.ServeHTTP(w,req)
 if w.Code!=404{t.Fatalf("revoked link got %d",w.Code)}
 t.Setenv("CLOUD_ALLOWED_ORIGINS","https://legacy.invalid")
 legacy,e:=s.Token(22,"login",0,time.Minute);if e!=nil{t.Fatal(e)}
 req=httptest.NewRequest("POST","/cloud/login",strings.NewReader("token="+legacy));req.Header.Set("Content-Type","application/x-www-form-urlencoded");req.Header.Set("Origin","https://legacy.invalid");w=httptest.NewRecorder();r.ServeHTTP(w,req)
 if w.Code!=http.StatusNoContent{t.Fatalf("legacy login got %d",w.Code)}
}


func TestShortGuessGuard(t *testing.T){
 s,e:=cloud.Open(filepath.Join(t.TempDir(),"cloud.db"),11,101,202,nil);if e!=nil{t.Fatal(e)}
 cloud.DB=s;defer func(){s.Close();cloud.DB=nil}()
 f,e:=s.Put(cloud.File{Channel:202,Message:7,MediaID:88,Kind:"document",Name:"video.mp4"});if e!=nil{t.Fatal(e)}
 token,e:=s.PublicLink(11,f.ID);if e!=nil{t.Fatal(e)}
 guard:=&shortGuessGuard{};now:=time.Now()
 for i:=0;i<100;i++{if _,status:=guard.resolve(token,now);status!=200{t.Fatal("valid range request consumed budget")}}
 // An invalid six-character code, distinct from the generated token.
 bad:="000000";if token==bad{bad="111111"}
 for i:=0;i<60;i++{if _,status:=guard.resolve(bad,now);status!=404{t.Fatal("invalid guess accepted")}}
 if _,status:=guard.resolve(token,now);status!=429{t.Fatal("guess budget not enforced")}
 if _,status:=guard.resolve(token,now.Add(time.Minute));status!=200{t.Fatal("budget did not reset")}
}


func TestMoviWatchPage(t *testing.T){
 s,e:=cloud.Open(filepath.Join(t.TempDir(),"cloud.db"),11,101,202,nil);if e!=nil{t.Fatal(e)}
 cloud.DB=s;defer func(){s.Close();cloud.DB=nil}()
 gin.SetMode(gin.TestMode);r:=gin.New();Load(zap.NewNop(),r)
 f,e:=s.Put(cloud.File{Channel:202,Message:7,MediaID:88,Kind:"document",Name:"Dual Audio.mkv",MIME:"video/x-matroska"});if e!=nil{t.Fatal(e)}
 token,e:=s.PublicLink(11,f.ID);if e!=nil{t.Fatal(e)}
 get:=func(path string)*httptest.ResponseRecorder{w:=httptest.NewRecorder();r.ServeHTTP(w,httptest.NewRequest("GET",path,nil));return w}
 for _,path:=range []string{cloud.StreamPath(token,f),cloud.PublicPath(token,f)+"?watch=true"}{
  w:=get(path);body:=w.Body.String()
  if w.Code!=200||!strings.Contains(body,"<movi-player")||!strings.Contains(body,"/cloud/assets/movi/0.4.1/element.slim.js")||!strings.Contains(body,cloud.DownloadPath(token,f))||strings.Contains(body,"<video id=")||strings.Contains(body,"audio-compat.mjs"){t.Fatalf("Movi default failed: %d",w.Code)}
  if w.Header().Get("Cross-Origin-Embedder-Policy")!="require-corp"||w.Header().Get("Cross-Origin-Opener-Policy")!="same-origin"||w.Header().Get("Cache-Control")!="no-store"{t.Fatal("watch policy mismatch")}
 }
 w:=get(cloud.StreamPath(token,f)+"?engine=native")
 if w.Code!=200||!strings.Contains(w.Body.String(),"<video id=")||strings.Contains(w.Body.String(),"<movi-player"){t.Fatal("native fallback failed")}
 if w:=get("/cloud/player-test");w.Code!=200||!strings.Contains(w.Body.String(),"diagnostic.mkv"){t.Fatal("diagnostic player failed")}
 if w:=get("/cloud/assets/movi/0.4.1/not-allowed");w.Code!=404{t.Fatal("unknown asset was accepted")}
}
func TestMoviGzipNegotiation(t *testing.T){
 for _,v:=range []string{"gzip","br, gzip","gzip;q=0.5"}{if !acceptsGzip(v){t.Fatalf("rejected %s",v)}}
 for _,v:=range []string{"","br","gzip;q=0","gzip;q=0.0","gzip;q=bad"}{if acceptsGzip(v){t.Fatalf("accepted %s",v)}}
}
