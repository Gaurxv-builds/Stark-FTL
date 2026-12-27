package cloud

import (
 "EverythingSuckz/fsb/internal/utils"
 "context"
 "errors"
 "sync"
 "time"
 "github.com/celestix/gotgproto/storage"
 "github.com/gotd/td/tg"
)

func Record(channel int64,m *tg.Message)(File,error){
 if m==nil||m.Media==nil{return File{},errors.New("no file")}
 f,e:=utils.FileFromMedia(m.Media);if e!=nil{return File{},e}
 kind:="document";if _,ok:=m.Media.(*tg.MessageMediaPhoto);ok{kind="photo"}
 return File{Channel:channel,Message:m.ID,MediaID:f.ID,Name:f.FileName,Size:f.FileSize,MIME:f.MimeType,Kind:kind,Date:int64(m.Date)},nil
}

// Only one sync task runs at a time to avoid Telegram floods and memory spikes.
var scanLock sync.Mutex
func RunScan(ctx context.Context,s *Store,api *tg.Client,peers *storage.PeerStorage,channel int64,start,end int)(int,error){
 if start<1||end<start||end>2147483647||end-start>1000000{return 0,errors.New("invalid scan range (maximum one million IDs per job)")}
 if _,e:=s.Channel(channel);e!=nil{return 0,e}
 if !scanLock.TryLock(){return 0,errors.New("another sync is in progress")}
 defer scanLock.Unlock()
 if e:=s.SetScan(channel,start,end);e!=nil{return 0,e}
 n:=0
 for at:=start;at<=end;{
  stop:=min(at+49,end)
  ids:=make([]int,0,stop-at+1);for i:=at;i<=stop;i++{ids=append(ids,i)}
  msgs,e:=utils.GetChannelMessages(ctx,api,peers,channel,ids);if e!=nil{return n,e}
  for _,m:=range msgs{f,e:=Record(channel,m);if e!=nil{continue};if _,e=s.Put(f);e!=nil{return n,e};n++}
  if e=s.SetScan(channel,stop+1,end);e!=nil{return n,e}
  at=stop+1
  if at<=end{select{case <-ctx.Done():return n,ctx.Err();case <-time.After(1200*time.Millisecond):}}
 }
 return n,nil
}
