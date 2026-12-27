package cloud

import "testing"

func TestPermanentPublicLink(t *testing.T) {
	s, path := testStore(t)
	f, err := s.Put(File{Channel:202,Message:42,MediaID:777,Kind:"document",Name:"file.mp4"})
	if err != nil { t.Fatal(err) }
	if _,err=s.PublicLink(33,f.ID);err==nil{t.Fatal("anonymous user issued link")}
	if _,err=s.PublicLink(11,f.ID+1);err==nil{t.Fatal("missing file issued link")}
	token,err:=s.PublicLink(22,f.ID)
	if err!=nil||len(token)!=64{t.Fatalf("issue failed: %v",err)}
	again,err:=s.PublicLink(11,f.ID);if err!=nil||again!=token{t.Fatal("link unstable")}
	if id,err:=s.ResolvePublicLink(token);err!=nil||id!=f.ID{t.Fatal("wrong link target")}
	if _,err:=s.ResolvePublicLink("1");err==nil{t.Fatal("accepted sequential ID")}
	if _,_,err:=s.Verify(token,"session");err==nil{t.Fatal("capability works as session")}
	if err:=s.RevokePublicLink(22,f.ID);err==nil{t.Fatal("nonowner revoked link")}
	s.Close()
	s,err=Open(path,11,101,202,[]int64{22});if err!=nil{t.Fatal(err)};defer s.Close()
	if id,err:=s.ResolvePublicLink(token);err!=nil||id!=f.ID{t.Fatal("link lost on restart")}
	if err=s.RemoveUser(11,22);err!=nil{t.Fatal(err)}
	if _,err=s.PublicLink(22,f.ID);err==nil{t.Fatal("removed user generated link")}
	if err=s.RevokePublicLink(11,f.ID);err!=nil{t.Fatal(err)}
	if _,err=s.ResolvePublicLink(token);err==nil{t.Fatal("revoked link still accepted")}
	replacement,err:=s.PublicLink(11,f.ID);if err!=nil||replacement==token{t.Fatal("reissue failed")}
	f.MediaID=778
	newFile,err:=s.Put(f);if err!=nil||newFile.ID==f.ID{t.Fatal("media replacement invalid")}
	if _,err=s.ResolvePublicLink(replacement);err==nil{t.Fatal("old link retargeted")}
}
