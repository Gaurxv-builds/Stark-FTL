"""Independent SQLite schema/queries smoke check, not a Go compiler test."""
import pathlib,re,sqlite3,tempfile
source=pathlib.Path(__file__).resolve().parents[1]/'internal/cloud/store.go'
sql=source.read_text()
ddl=re.findall(r'"((?:PRAGMA|CREATE TABLE|CREATE INDEX)[^"\n]+)"',sql)
assert len(ddl)>=10,ddl
with tempfile.TemporaryDirectory() as temp:
 db=sqlite3.connect(pathlib.Path(temp)/'schema.db')
 for q in ddl: db.execute(q)
 db.execute("INSERT INTO channels VALUES(101,'Archive',0)")
 db.execute("INSERT INTO channels VALUES(202,'Storage',1)")
 upsert=re.search(r'"(INSERT INTO files\(channel,msg,media_id,kind,name,size,mime,posted\)[^"\n]+)"',sql)[1]
 db.execute(upsert,(101,7,1,'document','archive.mp4',4294967296,'video/mp4',123))
 db.execute(upsert,(202,7,2,'document','new.pdf',300,'application/pdf',124))
 db.execute(upsert,(101,7,1,'document','archive.mp4',4294967296,'video/mp4',123))
 assert db.execute('SELECT count(*),sum(size) FROM files').fetchone()==(2,4294967596)
 print('PASS: channel/message identity, idempotent upsert, 64-bit sizes')
 assert db.execute("SELECT name FROM files WHERE instr(lower(name),lower(?))>0 AND (?='' OR mime LIKE ?||'%') AND (?=0 OR channel=?) ORDER BY posted DESC,id DESC LIMIT 20 OFFSET ?",('archive','video/','video/',101,101,0)).fetchone()==('archive.mp4',)
 print('PASS: parameterized filename and media/channel search')
 db.execute('INSERT INTO users VALUES(22,1)')
 db.execute("INSERT INTO tokens VALUES('loginhash',22,'login',0,9999999999)")
 assert db.execute("DELETE FROM tokens WHERE hash=? AND kind='login' AND expires>? RETURNING uid",('loginhash',0)).fetchone()==(22,)
 assert db.execute("DELETE FROM tokens WHERE hash=? AND kind='login' AND expires>? RETURNING uid",('loginhash',0)).fetchone() is None
 print('PASS: one-time token atomic consumption SQL')
 db.execute('INSERT INTO scans VALUES(101,51,100)')
 db.commit();db.close();db=sqlite3.connect(pathlib.Path(temp)/'schema.db')
 assert db.execute('SELECT next_id,end_id FROM scans WHERE channel=101').fetchone()==(51,100)
 assert db.execute('SELECT upload FROM users WHERE id=22').fetchone()==(1,)
 print('PASS: persistent user and resume cursor on database reopen')
 db.execute("PRAGMA foreign_keys=ON")
 token='ab'*32
 file_id=db.execute("SELECT id FROM files WHERE channel=202 AND msg=7").fetchone()[0]
 db.execute("INSERT INTO public_links(file_id,token) VALUES(?,?)",(file_id,token))
 assert db.execute("SELECT file_id FROM public_links WHERE token=?",(token,)).fetchone()==(file_id,)
 db.execute("DELETE FROM files WHERE id=?",(file_id,))
 assert db.execute("SELECT file_id FROM public_links WHERE token=?",(token,)).fetchone() is None
 print('PASS: permanent link capability bound to file; cascades on media removal')
