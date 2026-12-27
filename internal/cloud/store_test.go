package cloud

import (
 "path/filepath"
 "testing"
 "time"
)

func testStore(t *testing.T)(*Store,string){
 t.Helper()
 path:=filepath.Join(t.TempDir(),"cloud.db")
 s,e:=Open(path,11,101,202,[]int64{22});if e!=nil{t.Fatal(e)}
 return s,path
}
func TestPermissionsAndRevocation(t *testing.T){
 s,path:=testStore(t)
 if !s.Allowed(11,true)||!s.Allowed(22,true)||s.Allowed(33,false){t.Fatal("initial roles invalid")}
 if s.SetUser(22,33,true)==nil{t.Fatal("nonowner added user")}
 if e:=s.SetUser(11,33,false);e!=nil{t.Fatal(e)}
 if !s.Allowed(33,false)||s.Allowed(33,true){t.Fatal("upload separation failed")}
 login,e:=s.Token(22,"login",0,time.Minute);if e!=nil{t.Fatal(e)}
 token,e:=s.ConsumeLogin(login);if e!=nil{t.Fatal(e)}
 if _,e=s.ConsumeLogin(login);e==nil{t.Fatal("login token reused")}
 if _,_,e=s.Verify(token,"session");e!=nil{t.Fatal(e)}
 if e=s.RemoveUser(11,22);e!=nil{t.Fatal(e)}
 if _,_,e=s.Verify(token,"session");e==nil{t.Fatal("revoked session accepted")}
 s.Close()
 s,e=Open(path,11,101,202,[]int64{22});if e!=nil{t.Fatal(e)};defer s.Close()
 if s.Allowed(22,false){t.Fatal("revoked seed resurrected")}
}
func TestChannelsAndIndex(t *testing.T){
 s,_:=testStore(t);defer s.Close()
 if e:=s.SetStorage(11,101);e==nil{t.Fatal("archive must remain read only")}
 if e:=s.SetStorage(22,202);e==nil{t.Fatal("nonowner changed storage")}
 a,e:=s.Put(File{Channel:101,Message:7,MediaID:99,Name:"example.mp4",Kind:"document",MIME:"video/mp4",Size:4294967296,Date:1});if e!=nil{t.Fatal(e)}
 b,e:=s.Put(File{Channel:202,Message:7,MediaID:98,Name:"two.pdf",Kind:"document",MIME:"application/pdf",Size:10,Date:2});if e!=nil{t.Fatal(e)}
 if a.ID==b.ID{t.Fatal("cross-channel ID collision")}
 a2,e:=s.Put(a);if e!=nil||a2.ID!=a.ID{t.Fatal("re-index duplicated file")}
 files,e:=s.List("example","video/",101,0);if e!=nil||len(files)!=1||files[0].Size!=4294967296{t.Fatal("search or large size failed")}
 if e=s.SetScan(101,51,100);e!=nil{t.Fatal(e)}
 first,last,e:=s.Scan(101);if e!=nil||first!=51||last!=100{t.Fatal("scan cursor lost")}
}
func TestShareBoundToFileAndRevocation(t *testing.T){
 s,_:=testStore(t);defer s.Close()
 tkn,e:=s.Token(22,"share",17,time.Minute);if e!=nil{t.Fatal(e)}
 uid,f,e:=s.Verify(tkn,"share");if e!=nil||uid!=22||f!=17{t.Fatal("share incorrect")}
 if _,_,e=s.Verify(tkn,"session");e==nil{t.Fatal("cross-token privilege")}
 if e=s.RemoveUser(11,22);e!=nil{t.Fatal(e)}
 if _,_,e=s.Verify(tkn,"share");e==nil{t.Fatal("revoked user share accepted")}
}
func TestChangedMessageDoesNotRetargetAFormerShare(t *testing.T){
 s,_:=testStore(t);defer s.Close()
 old,e:=s.Put(File{Channel:101,Message:7,MediaID:99,Name:"old",Kind:"document"});if e!=nil{t.Fatal(e)}
 token,e:=s.Token(22,"share",old.ID,time.Minute);if e!=nil{t.Fatal(e)}
 newFile,e:=s.Put(File{Channel:101,Message:7,MediaID:100,Name:"new",Kind:"document"});if e!=nil{t.Fatal(e)}
 if old.ID==newFile.ID{t.Fatal("changed message reused private file ID")}
 if _,_,e=s.Verify(token,"share");e==nil{t.Fatal("old token still accepted")}
 if _,e=s.File(old.ID);e==nil{t.Fatal("old private file ID retargeted")}
}
