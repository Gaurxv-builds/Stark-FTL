package cloud

import (
 "crypto/rand"
 "database/sql"
 "encoding/hex"
 "errors"
 "math/big"
)

const shortAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// IsShortToken validates a case-sensitive, six-character capability.
func IsShortToken(token string) bool {
 if len(token)!=6 {return false}
 for _,c:=range token {
  if !(c>='A'&&c<='Z'||c>='a'&&c<='z'||c>='0'&&c<='9') {return false}
 }
 return true
}

func randomShortToken() (string,error) {
 var token [6]byte
 for i:=range token {
  n,e:=rand.Int(rand.Reader,big.NewInt(int64(len(shortAlphabet))))
  if e!=nil{return "",e}
  token[i]=shortAlphabet[n.Int64()]
 }
 return string(token[:]),nil
}

// PublicLink issues a stable short alias for an authorized file. Existing
// long capabilities are retained. Revoked short codes are never recycled.
func(s *Store) PublicLink(uid,fileID int64)(string,error){
 if !s.Allowed(uid,false){return "",ErrDenied}
 tx,e:=s.db.Begin();if e!=nil{return "",e};defer tx.Rollback()
 var id int64
 e=tx.QueryRow("SELECT id FROM files WHERE id=? AND (?=? OR EXISTS(SELECT 1 FROM users WHERE id=?))",fileID,uid,s.owner,uid).Scan(&id)
 if e!=nil{return "",e}
 var token string
 e=tx.QueryRow("SELECT token FROM short_public_links WHERE file_id=?",id).Scan(&token)
 if e==nil{return token,tx.Commit()}
 if !errors.Is(e,sql.ErrNoRows){return "",e}
 token,e=allocateShort(tx,id,randomShortToken)
 if e!=nil{return "",e}
 return token,tx.Commit()
}

// Insert-or-ignore plus a bounded retry handles collisions, even with retired codes.
func allocateShort(tx *sql.Tx,id int64,next func()(string,error))(string,error){
 for i:=0;i<32;i++{
  token,e:=next();if e!=nil{return "",e}
  if !IsShortToken(token){return "",ErrDenied}
  result,e:=tx.Exec("INSERT OR IGNORE INTO short_public_links(token,file_id) VALUES(?,?)",token,id)
  if e!=nil{return "",e}
  n,e:=result.RowsAffected();if e!=nil{return "",e}
  if n==1{return token,nil}
 }
 return "",errors.New("could not allocate a unique short link")
}

func(s *Store) ResolvePublicLink(token string)(int64,error){
 var id int64
 var q string
 switch {
 case IsShortToken(token):
  q="SELECT file_id FROM short_public_links WHERE token=? AND file_id IS NOT NULL"
 case len(token)==64:
  if _,e:=hex.DecodeString(token);e!=nil{return 0,ErrDenied}
  q="SELECT file_id FROM public_links WHERE token=?"
 default:return 0,ErrDenied
 }
 if e:=s.db.QueryRow(q,token).Scan(&id);e!=nil{return 0,ErrDenied}
 return id,nil
}

// Revoke both link forms atomically; reserve short tokens forever to prevent
// old links from ever resolving to a different file.
func(s *Store) RevokePublicLink(uid,fileID int64)error{
 if !s.Owner(uid){return ErrDenied}
 tx,e:=s.db.Begin();if e!=nil{return e};defer tx.Rollback()
 if _,e=tx.Exec("DELETE FROM public_links WHERE file_id=?",fileID);e!=nil{return e}
 if _,e=tx.Exec("UPDATE short_public_links SET file_id=NULL WHERE file_id=?",fileID);e!=nil{return e}
 return tx.Commit()
}
