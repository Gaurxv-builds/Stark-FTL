package routes

import (
 "EverythingSuckz/fsb/config"
 "EverythingSuckz/fsb/internal/cloud"
 "net/http/httptest"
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
  for _,path:=range []string{"/cloud/file/1","/cloud/file/1/Example%20File.pdf"} {
   req:=httptest.NewRequest(method,path,nil);w:=httptest.NewRecorder();r.ServeHTTP(w,req);if w.Code!=401{t.Fatalf("%s %s got %d",method,path,w.Code)}
  }
  for _,path:=range []string{"/cloud/share/invalid","/cloud/share/invalid/Example%20File.pdf"} {
   req:=httptest.NewRequest(method,path,nil);w:=httptest.NewRecorder();r.ServeHTTP(w,req);if w.Code!=403{t.Fatalf("%s %s got %d",method,path,w.Code)}
  }
 }
 req:=httptest.NewRequest("GET","/cloud/file/1",nil);w:=httptest.NewRecorder()
 req=httptest.NewRequest("GET","/cloud/",nil);w=httptest.NewRecorder();r.ServeHTTP(w,req);if w.Code!=303{t.Fatalf("got %d",w.Code)}
 token,e:=s.Token(22,"login",0,time.Minute);if e!=nil{t.Fatal(e)}
 call:=func(origin string)*httptest.ResponseRecorder{req:=httptest.NewRequest("POST","/cloud/login",strings.NewReader("token="+token));req.Header.Set("Content-Type","application/x-www-form-urlencoded");req.Header.Set("Origin",origin);w:=httptest.NewRecorder();r.ServeHTTP(w,req);return w}
 if got:=call("https://other.invalid").Code;got!=403{t.Fatalf("CSRF got %d",got)}
 w=call("https://example.invalid");if w.Code!=204{t.Fatalf("login got %d",w.Code)}
 cookies:=w.Result().Cookies();if len(cookies)!=1||!cookies[0].Secure||!cookies[0].HttpOnly{t.Fatal("unsafe cookie")}
 if got:=call("https://example.invalid").Code;got!=403{t.Fatal("replayed login")}
 req=httptest.NewRequest("GET","/cloud/",nil);req.AddCookie(cookies[0]);w=httptest.NewRecorder();r.ServeHTTP(w,req);if w.Code!=200||!strings.Contains(w.Body.String(),"My file library"){t.Fatalf("dashboard got %d",w.Code)}
}
