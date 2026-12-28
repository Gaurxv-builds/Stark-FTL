// Stark Cloud: persistent metadata and authorization, no media bytes stored.
package cloud

import (
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "time"
 _ "github.com/glebarez/go-sqlite"
)

type Store struct { db *sql.DB; owner int64 }
type Channel struct { ID int64; Name string; Writable bool }
type File struct { ID, Channel, MediaID, Size int64; Message int; Name, MIME, Kind string; Date int64 }
type User struct { ID int64; Upload bool }
var DB *Store
var ErrDenied = errors.New("access denied")

// Bare converts Telegram's -100-prefixed channel IDs to MTProto IDs.
func Bare(id int64) int64 {
 if id <= -1000000000000 { return -id-1000000000000 }
 if id > 0 { return id }
 return 0
}

func Open(path string, owner, legacy, storage int64, seed []int64) (*Store,error) {
 if owner<=0 || legacy<=0 || storage<=0 || storage==legacy { return nil,errors.New("CLOUD requires owner and separate archive/storage channels") }
 if err:=os.MkdirAll(filepath.Dir(path),0700); err!=nil {return nil,err}
 db,err:=sql.Open("sqlite",path); if err!=nil{return nil,err}
 db.SetMaxOpenConns(1)
 s:=&Store{db:db,owner:owner}
 fail:=func(e error)(*Store,error){db.Close();return nil,e}
 for _,q:=range []string{
 "PRAGMA busy_timeout=5000",
 "PRAGMA journal_mode=WAL",
 "PRAGMA foreign_keys=ON",
 "CREATE TABLE IF NOT EXISTS users(id INTEGER PRIMARY KEY, upload INTEGER NOT NULL CHECK(upload IN(0,1)))",
 "CREATE TABLE IF NOT EXISTS channels(id INTEGER PRIMARY KEY, name TEXT NOT NULL, writable INTEGER NOT NULL CHECK(writable IN(0,1)))",
 "CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY,value TEXT NOT NULL)",
 "CREATE TABLE IF NOT EXISTS files(id INTEGER PRIMARY KEY AUTOINCREMENT,channel INTEGER NOT NULL REFERENCES channels(id),msg INTEGER NOT NULL,media_id INTEGER NOT NULL,kind TEXT NOT NULL,name TEXT NOT NULL,size INTEGER NOT NULL,mime TEXT NOT NULL,posted INTEGER NOT NULL, UNIQUE(channel,msg))",
 "CREATE TABLE IF NOT EXISTS public_links(file_id INTEGER PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE, token TEXT NOT NULL UNIQUE)",
 "CREATE TABLE IF NOT EXISTS short_public_links(token TEXT PRIMARY KEY, file_id INTEGER UNIQUE REFERENCES files(id) ON DELETE SET NULL)",
 "CREATE INDEX IF NOT EXISTS file_media ON files(kind,media_id)",
 "CREATE INDEX IF NOT EXISTS files_date ON files(posted DESC,id DESC)",
 "CREATE TABLE IF NOT EXISTS tokens(hash TEXT PRIMARY KEY,uid INTEGER NOT NULL,kind TEXT NOT NULL,file_id INTEGER,expires INTEGER NOT NULL)",
 "CREATE TABLE IF NOT EXISTS scans(channel INTEGER PRIMARY KEY REFERENCES channels(id),next_id INTEGER NOT NULL,end_id INTEGER NOT NULL)",
 "CREATE TABLE IF NOT EXISTS requests(uid INTEGER PRIMARY KEY,created INTEGER NOT NULL)",
 } { if _,err=db.Exec(q);err!=nil{return fail(err)} }
 if _,err=db.Exec("INSERT OR IGNORE INTO settings VALUES('legacy',?)",strconv.FormatInt(legacy,10));err!=nil{return fail(err)}
 var pinned int64
 if err=db.QueryRow("SELECT value FROM settings WHERE key='legacy'").Scan(&pinned);err!=nil{return fail(err)}
 if pinned!=legacy{return fail(errors.New("LOG_CHANNEL is immutable for existing legacy links"))}
 if _,err=db.Exec("INSERT OR IGNORE INTO channels VALUES(?,?,0)",legacy,"Archive");err!=nil{return fail(err)}
 if _,err=db.Exec("INSERT OR IGNORE INTO channels VALUES(?,?,1)",storage,"Storage");err!=nil{return fail(err)}
 // Always ensure archive is read-only; never accidentally use it as upload target.
 if _,err=db.Exec("UPDATE channels SET writable=0 WHERE id=?",legacy);err!=nil{return fail(err)}
 if _,err=db.Exec("INSERT OR IGNORE INTO settings VALUES('storage',?)",strconv.FormatInt(storage,10));err!=nil{return fail(err)}
 // Initial users are bootstrapped exactly once. A revoked user must never reappear on restart.
 tx,err:=db.Begin();if err!=nil{return fail(err)}
 var done string
 e:=tx.QueryRow("SELECT value FROM settings WHERE key='seeded'").Scan(&done)
 if errors.Is(e,sql.ErrNoRows){
  for _,id:=range seed{if id>0&&id!=owner{if _,err=tx.Exec("INSERT OR IGNORE INTO users VALUES(?,1)",id);err!=nil{tx.Rollback();return fail(err)}}}
  if _,err=tx.Exec("INSERT INTO settings VALUES('seeded','yes')");err!=nil{tx.Rollback();return fail(err)}
 }else if e!=nil{tx.Rollback();return fail(e)}
 if err=tx.Commit();err!=nil{return fail(err)}
 if _,err=s.Storage();err!=nil{return fail(err)}
 return s,nil
}
func(s *Store) Close()error{return s.db.Close()}
func(s *Store) Owner(id int64)bool{return id>0&&id==s.owner}
func(s *Store) Allowed(id int64,upload bool)bool{
 if s.Owner(id){return true};if id<=0{return false}
 var up bool; return s.db.QueryRow("SELECT upload FROM users WHERE id=?",id).Scan(&up)==nil&&(!upload||up)
}
func(s *Store) SetUser(by,id int64,upload bool)error{
 if !s.Owner(by)||id<=0||s.Owner(id){return ErrDenied}
 _,err:=s.db.Exec("INSERT INTO users VALUES(?,?) ON CONFLICT(id) DO UPDATE SET upload=excluded.upload",id,upload)
 if err==nil{_,err=s.db.Exec("DELETE FROM requests WHERE uid=?",id)}
 return err
}
func(s *Store) RemoveUser(by,id int64)error{
 if !s.Owner(by)||id<=0||s.Owner(id){return ErrDenied}
 tx,e:=s.db.Begin();if e!=nil{return e};defer tx.Rollback()
 if _,e=tx.Exec("DELETE FROM users WHERE id=?",id);e!=nil{return e}
 if _,e=tx.Exec("DELETE FROM tokens WHERE uid=?",id);e!=nil{return e}
 return tx.Commit()
}
func(s *Store) Users()([]User,error){
 rows,e:=s.db.Query("SELECT id,upload FROM users ORDER BY id");if e!=nil{return nil,e};defer rows.Close()
 out:=[]User{{s.owner,true}};for rows.Next(){var u User;if e=rows.Scan(&u.ID,&u.Upload);e!=nil{return nil,e};out=append(out,u)};return out,rows.Err()
}
func(s *Store) Request(id int64)error{
 if id<=0||s.Allowed(id,false){return ErrDenied}
 _,e:=s.db.Exec("INSERT OR IGNORE INTO requests VALUES(?,?)",id,time.Now().Unix());return e
}
func(s *Store) Requests()([]int64,error){
 rows,e:=s.db.Query("SELECT uid FROM requests ORDER BY created LIMIT 100");if e!=nil{return nil,e};defer rows.Close()
 var ids []int64;for rows.Next(){var id int64;if e=rows.Scan(&id);e!=nil{return nil,e};ids=append(ids,id)};return ids,rows.Err()
}
func(s *Store) Reject(by,id int64)error{if !s.Owner(by){return ErrDenied};_,e:=s.db.Exec("DELETE FROM requests WHERE uid=?",id);return e}
func(s *Store) Channels()([]Channel,error){
 rows,e:=s.db.Query("SELECT id,name,writable FROM channels ORDER BY id");if e!=nil{return nil,e};defer rows.Close()
 var out []Channel;for rows.Next(){var c Channel;if e=rows.Scan(&c.ID,&c.Name,&c.Writable);e!=nil{return nil,e};out=append(out,c)};return out,rows.Err()
}
func(s *Store) Channel(id int64)(Channel,error){var c Channel;e:=s.db.QueryRow("SELECT id,name,writable FROM channels WHERE id=?",id).Scan(&c.ID,&c.Name,&c.Writable);return c,e}
func(s *Store) AddChannel(by,id int64,name string,writable bool)error{
 if !s.Owner(by)||id<=0{return ErrDenied}
 _,e:=s.db.Exec("INSERT INTO channels VALUES(?,?,?)",id,name,writable);return e
}
func(s *Store) Storage()(int64,error){
 var id int64;e:=s.db.QueryRow("SELECT c.id FROM channels c JOIN settings x ON x.value=CAST(c.id AS TEXT) WHERE x.key='storage' AND c.writable=1").Scan(&id);return id,e
}
func(s *Store) SetStorage(by,id int64)error{
 if !s.Owner(by){return ErrDenied};c,e:=s.Channel(id);if e!=nil||!c.Writable{return ErrDenied}
 _,e=s.db.Exec("UPDATE settings SET value=? WHERE key='storage'",strconv.FormatInt(id,10));return e
}
const fileCols="id,channel,msg,media_id,kind,name,size,mime,posted"
type scanner interface{Scan(...any)error}
func readFile(r scanner)(File,error){var f File;e:=r.Scan(&f.ID,&f.Channel,&f.Message,&f.MediaID,&f.Kind,&f.Name,&f.Size,&f.MIME,&f.Date);return f,e}
func(s *Store) Put(f File)(File,error){
 if f.Channel<=0||f.Message<=0||f.MediaID==0||f.Size<0{return File{},errors.New("invalid media")}
 if f.Name==""{f.Name=fmt.Sprintf("file_%d",f.MediaID)}
 tx,e:=s.db.Begin();if e!=nil{return File{},e};defer tx.Rollback()
 var oldID,oldMedia int64;var oldKind string
 e=tx.QueryRow("SELECT id,media_id,kind FROM files WHERE channel=? AND msg=?",f.Channel,f.Message).Scan(&oldID,&oldMedia,&oldKind)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){return File{},e}
 if e==nil&&(oldMedia!=f.MediaID||oldKind!=f.Kind){
  if _,e=tx.Exec("DELETE FROM tokens WHERE file_id=? AND kind='share'",oldID);e!=nil{return File{},e}
  if _,e=tx.Exec("DELETE FROM files WHERE id=?",oldID);e!=nil{return File{},e}
 }
 _,e=tx.Exec("INSERT INTO files(channel,msg,media_id,kind,name,size,mime,posted) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(channel,msg) DO UPDATE SET media_id=excluded.media_id,kind=excluded.kind,name=excluded.name,size=excluded.size,mime=excluded.mime,posted=excluded.posted",f.Channel,f.Message,f.MediaID,f.Kind,f.Name,f.Size,f.MIME,f.Date)
 if e!=nil{return File{},e};out,e:=readFile(tx.QueryRow("SELECT "+fileCols+" FROM files WHERE channel=? AND msg=?",f.Channel,f.Message));if e!=nil{return File{},e}
 if e=tx.Commit();e!=nil{return File{},e};return out,nil
}
func(s *Store) File(id int64)(File,error){return readFile(s.db.QueryRow("SELECT "+fileCols+" FROM files WHERE id=?",id))}
func(s *Store) Find(kind string,id int64)(File,error){return readFile(s.db.QueryRow("SELECT "+fileCols+" FROM files WHERE kind=? AND media_id=? ORDER BY id LIMIT 1",kind,id))}
func(s *Store) List(q,kind string,channel int64,page int)([]File,error){
 if page<0||page>100000{return nil,errors.New("invalid page")}
 q=strings.TrimSpace(q);if len(q)>200{return nil,errors.New("search too long")}
 rows,e:=s.db.Query("SELECT "+fileCols+" FROM files WHERE instr(lower(name),lower(?))>0 AND (?='' OR mime LIKE ?||'%') AND (?=0 OR channel=?) ORDER BY posted DESC,id DESC LIMIT 20 OFFSET ?",q,kind,kind,channel,channel,page*20)
 if e!=nil{return nil,e};defer rows.Close();var out []File
 for rows.Next(){f,e:=readFile(rows);if e!=nil{return nil,e};out=append(out,f)};return out,rows.Err()
}
func(s *Store) Totals()(int64,int64,error){var n,b int64;e:=s.db.QueryRow("SELECT count(*),coalesce(sum(size),0) FROM files").Scan(&n,&b);return n,b,e}
func(s *Store) SetScan(channel int64,start,end int)error{_,e:=s.db.Exec("INSERT INTO scans VALUES(?,?,?) ON CONFLICT(channel) DO UPDATE SET next_id=excluded.next_id,end_id=excluded.end_id",channel,start,end);return e}
func(s *Store) Scan(channel int64)(int,int,error){var a,b int;e:=s.db.QueryRow("SELECT next_id,end_id FROM scans WHERE channel=?",channel).Scan(&a,&b);return a,b,e}
func tokenHash(t string)string{h:=sha256.Sum256([]byte(t));return hex.EncodeToString(h[:])}
func(s *Store) Token(uid int64,kind string,fileID int64,ttl time.Duration)(string,error){
 if !s.Allowed(uid,false){return "",ErrDenied};b:=make([]byte,32);if _,e:=rand.Read(b);e!=nil{return "",e}
 t:=hex.EncodeToString(b);_,e:=s.db.Exec("INSERT INTO tokens VALUES(?,?,?,?,?)",tokenHash(t),uid,kind,fileID,time.Now().Add(ttl).Unix());return t,e
}
func(s *Store) Verify(t,kind string)(int64,int64,error){
 if len(t)!=64{return 0,0,ErrDenied};var u,f int64
 e:=s.db.QueryRow("SELECT uid,coalesce(file_id,0) FROM tokens WHERE hash=? AND kind=? AND expires>?",tokenHash(t),kind,time.Now().Unix()).Scan(&u,&f)
 if e!=nil||!s.Allowed(u,false){return 0,0,ErrDenied};return u,f,nil
}
// ConsumeLogin atomically deletes a one-time login credential before creating a session.
func(s *Store) ConsumeLogin(t string)(string,error){
 if len(t)!=64{return "",ErrDenied}
 var uid int64
 e:=s.db.QueryRow("DELETE FROM tokens WHERE hash=? AND kind='login' AND expires>? RETURNING uid",tokenHash(t),time.Now().Unix()).Scan(&uid)
 if e!=nil||!s.Allowed(uid,false){return "",ErrDenied}
 return s.Token(uid,"session",0,24*time.Hour)
}
func(s *Store) Logout(t string){_,_=s.db.Exec("DELETE FROM tokens WHERE hash=? AND kind='session'",tokenHash(t))}
func(s *Store) Prune(){_,_=s.db.Exec("DELETE FROM tokens WHERE expires<=?",time.Now().Unix())}
