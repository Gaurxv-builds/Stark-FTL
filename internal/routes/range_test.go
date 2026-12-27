package routes

import (
 "testing"
)

func TestSingleRangeLargeFile(t *testing.T){
 const size int64=4*1024*1024*1024
 for _,tt:=range []struct{header string;start,end int64;status int}{
  {"",0,size-1,200},{"bytes=0-0",0,0,206},{"bytes=4294967290-",4294967290,size-1,206},
  {"bytes=-5",size-5,size-1,206},{"bytes=-5000000000",0,size-1,206},
  {"bytes=4294967296-",0,0,416},{"bytes=10-9",0,0,416},{"bytes=0-1,3-4",0,0,416},
  {"bytes=-0",0,0,416},{"bytes=+1-2",0,0,416},{"bytes=0-9999999999",0,size-1,206},
 }{
  start,end,status,ok:=singleRange(tt.header,size)
  if status!=tt.status||ok!=(tt.status!=416)||ok&&(start!=tt.start||end!=tt.end){t.Errorf("%q: got %d-%d %d %v",tt.header,start,end,status,ok)}
 }
}
func TestVideoMIME(t *testing.T){
 if got:=streamMIME("application/octet-stream","My File.MP4");got!="video/mp4"{t.Fatal(got)}
 if got:=streamMIME("","file.html");got!="application/octet-stream"{t.Fatal(got)}
}
