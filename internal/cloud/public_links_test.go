package cloud

import ("testing";"strings")

func TestPermanentPublicLink(t *testing.T) {
	s, path := testStore(t)
	f, err := s.Put(File{Channel:202,Message:42,MediaID:777,Kind:"document",Name:"file.mp4"})
	if err != nil { t.Fatal(err) }
	if _,err=s.PublicLink(33,f.ID);err==nil{t.Fatal("anonymous user issued link")}
	if _,err=s.PublicLink(11,f.ID+1);err==nil{t.Fatal("missing file issued link")}
	old:=strings.Repeat("a",64)
 if _,err=s.db.Exec("INSERT INTO public_links(file_id,token) VALUES(?,?)",f.ID,old);err!=nil{t.Fatal(err)}
 token,err:=s.PublicLink(22,f.ID)
	if err!=nil||!IsShortToken(token){t.Fatalf("issue failed: %v",err)}
	again,err:=s.PublicLink(11,f.ID);if err!=nil||again!=token{t.Fatal("link unstable")}
	if id,err:=s.ResolvePublicLink(token);err!=nil||id!=f.ID{t.Fatal("wrong link target")}
	if id,err:=s.ResolvePublicLink(old);err!=nil||id!=f.ID{t.Fatal("legacy link changed")}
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
 if _,err=s.ResolvePublicLink(old);err==nil{t.Fatal("legacy link still accepted after revoke")}
	replacement,err:=s.PublicLink(11,f.ID);if err!=nil||replacement==token{t.Fatal("reissue failed")}
	f.MediaID=778
	newFile,err:=s.Put(f);if err!=nil||newFile.ID==f.ID{t.Fatal("media replacement invalid")}
	if _,err=s.ResolvePublicLink(replacement);err==nil{t.Fatal("old link retargeted")}
}


func TestShortAllocationCollision(t *testing.T){
 s,_:=testStore(t);defer s.Close()
 f,e:=s.Put(File{Channel:202,Message:43,MediaID:800,Kind:"document",Name:"file.mp4"});if e!=nil{t.Fatal(e)}
 if _,e=s.db.Exec("INSERT INTO short_public_links(token,file_id) VALUES('Ab12Z9',NULL)");e!=nil{t.Fatal(e)}
 tx,e:=s.db.Begin();if e!=nil{t.Fatal(e)};defer tx.Rollback()
 calls:=0
 token,e:=allocateShort(tx,f.ID,func()(string,error){calls++;if calls==1{return "Ab12Z9",nil};return "Z9Ab12",nil})
 if e!=nil||token!="Z9Ab12"||calls!=2{t.Fatalf("collision retry failed: %v",e)}
 if e=tx.Commit();e!=nil{t.Fatal(e)}
 if _,e=s.ResolvePublicLink("Ab12Z9");e==nil{t.Fatal("retired alias reused")}
 if got,e:=s.ResolvePublicLink("Z9Ab12");e!=nil||got!=f.ID{t.Fatal("new alias missing")}
 if _,e=s.ResolvePublicLink("z9Ab12");e==nil{t.Fatal("case-folded alias")}
}
