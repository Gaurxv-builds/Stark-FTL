package commands

import (
 "EverythingSuckz/fsb/config"
 "EverythingSuckz/fsb/internal/cloud"
 "EverythingSuckz/fsb/internal/utils"
 "context"
 "fmt"
 "strconv"
 "strings"
 "sync"
 "time"
 "github.com/celestix/gotgproto/dispatcher"
 "github.com/celestix/gotgproto/dispatcher/handlers"
 "github.com/celestix/gotgproto/ext"
 "github.com/celestix/gotgproto/storage"
 "github.com/gotd/td/tg"
)

func reply(ctx *ext.Context,u *ext.Update,text string){_,_=ctx.Reply(u,ext.ReplyTextString(text),&ext.ReplyOpts{NoWebpage:true})}
func (m *command) LoadCloud(d dispatcher.Dispatcher){
 for _,name:=range []string{"web","files","search","recent","link","share","unlink","adduser","removeuser","permissions","users","request","requests","reject","channels","addchannel","storage","sync","settings"}{
  h:=handlers.NewCommand(name,cloudCommand);h.Outgoing=false;d.AddHandler(h)
 }
}

var pending struct{sync.Mutex;uid int64;until time.Time}
var syncGate=make(chan struct{},1)
func parseID(v string)int64{id,_:=strconv.ParseInt(v,10,64);return id}
func cloudCommand(ctx *ext.Context,u *ext.Update)error{
 if cloud.DB==nil||u.EffectiveChat()==nil||u.EffectiveMessage==nil{return dispatcher.EndGroups}
 if u.EffectiveMessage.Message==nil||u.EffectiveMessage.Out{return dispatcher.EndGroups}
 peer,ok:=u.EffectiveMessage.PeerID.(*tg.PeerUser);if !ok{return dispatcher.EndGroups}
 id:=peer.UserID
 if ctx.PeerStorage.GetPeerById(id).Type!=int(storage.TypeUser){return dispatcher.EndGroups}
 words:=strings.Fields(u.EffectiveMessage.Text)
 if len(words)==0{return dispatcher.EndGroups}
 cmd:=strings.Split(strings.TrimLeft(words[0],"/!"),"@")[0];args:=words[1:];s:=cloud.DB
 if cmd=="request"{if s.Request(id)==nil{reply(ctx,u,"Access request saved for owner review.")}else{reply(ctx,u,"You already have access or request unavailable.")};return dispatcher.EndGroups}
 if !s.Allowed(id,false){reply(ctx,u,"Access denied. Use /request.");return dispatcher.EndGroups}
 owner:=s.Owner(id)
 switch cmd{
 case "web":
  token,e:=s.Token(id,"login",0,5*time.Minute);if e!=nil{reply(ctx,u,"Unable to create login.");break}
  reply(ctx,u,strings.TrimRight(config.ValueOf.Host,"/")+"/cloud/login#"+token+"\nOne-time link expires after five minutes. Never share it.")
 case "files","search","recent":
  q:="";page:=0
  if cmd=="search"{q=strings.Join(args," ")}else if len(args)>0{page=int(parseID(args[0]));if page<0{page=0}}
  list,e:=s.List(q,"",0,page);if e!=nil{reply(ctx,u,"Search unavailable.");break}
  var b strings.Builder;fmt.Fprintf(&b,"Files • page %d\n",page+1)
  for _,f:=range list{n:=[]rune(f.Name);if len(n)>80{n=n[:80]};fmt.Fprintf(&b,"#%d %s (%d bytes)\n",f.ID,string(n),f.Size)}
  if len(list)==0{b.WriteString("No matching files.\n")};fmt.Fprintf(&b,"/files %d for next page\n/link ID for a direct link; /share ID for a 24-hour link; /web for dashboard.",page+1);reply(ctx,u,b.String())
 case "link":
  if len(args)!=1{reply(ctx,u,"Usage: /link FILE_ID (anyone with the link can access; no sign-in)");break}
  f,e:=s.File(parseID(args[0]));if e!=nil{reply(ctx,u,"File not found.");break}
  replyFile(ctx,u,f)
 case "share":
  if len(args)!=1{reply(ctx,u,"Usage: /share FILE_ID (anyone with the link can access for 24 hours)");break}
  f,e:=s.File(parseID(args[0]));if e!=nil{reply(ctx,u,"File not found.");break}
  token,e:=s.Token(id,"share",f.ID,24*time.Hour);if e!=nil{reply(ctx,u,"Unable to create link.");break}
  replyFileCard(ctx,u,f,strings.TrimRight(config.ValueOf.Host,"/")+cloud.SharePath(token,f),true)
 default:
  if !owner{reply(ctx,u,"Only the owner can manage users and channels.");return dispatcher.EndGroups}
  switch cmd{
  case "unlink":
   if len(args)!=1||parseID(args[0])<=0{reply(ctx,u,"Usage: /unlink FILE_ID");break}
   if e:=s.RevokePublicLink(id,parseID(args[0]));e!=nil{reply(ctx,u,"Unable to revoke link.")}else{reply(ctx,u,"Permanent link revoked. /link can issue a new one. Existing transfers may finish.")}
  case "adduser","permissions":
   if len(args)==0&&cmd=="adduser"{pending.Lock();pending.uid=id;pending.until=time.Now().Add(2*time.Minute);pending.Unlock();reply(ctx,u,"Send the numeric Telegram user ID. Upload is enabled by default; use /permissions ID off to disable.");break}
   if len(args)<1||len(args)>2{reply(ctx,u,"Usage: /"+cmd+" ID [on|off]");break}
   upload:=len(args)==1||args[1]=="on";if len(args)==2&&args[1]!="on"&&args[1]!="off"{reply(ctx,u,"Use on or off.");break}
   if e:=s.SetUser(id,parseID(args[0]),upload);e!=nil{reply(ctx,u,"Unable to set user.")}else{reply(ctx,u,"User permissions updated.")}
  case "removeuser","reject":
   if len(args)!=1{reply(ctx,u,"Usage: /"+cmd+" ID");break}
   var e error;if cmd=="reject"{e=s.Reject(id,parseID(args[0]))}else{e=s.RemoveUser(id,parseID(args[0]))}
   if e!=nil{reply(ctx,u,"Unable to update user.")}else{reply(ctx,u,"Updated.")}
  case "users","requests":
   var b strings.Builder
   if cmd=="users"{users,e:=s.Users();if e!=nil{reply(ctx,u,"Unavailable.");break};for _,user:=range users{fmt.Fprintf(&b,"%d — upload %t\n",user.ID,user.Upload)}}else{ids,e:=s.Requests();if e!=nil{reply(ctx,u,"Unavailable.");break};for _,uid:=range ids{fmt.Fprintf(&b,"%d — /adduser %d\n",uid,uid)}}
   if b.Len()==0{b.WriteString("No entries.")};reply(ctx,u,b.String())
  case "channels","settings":
   channels,e:=s.Channels();if e!=nil{reply(ctx,u,"Unavailable.");break};dest,_:=s.Storage();var b strings.Builder
   for _,c:=range channels{fmt.Fprintf(&b,"%d — %s (write %t)\n",-1000000000000-c.ID,c.Name,c.Writable)};fmt.Fprintf(&b,"Default storage: %d\n/addchannel ID read|write — /storage ID\n/sync ID FIRST LAST or /sync ID to resume",-1000000000000-dest);reply(ctx,u,b.String())
  case "addchannel":
   if len(args)!=2||(args[1]!="read"&&args[1]!="write"){reply(ctx,u,"Usage: /addchannel -100... read|write");break}
   chanID:=cloud.Bare(parseID(args[0]));if chanID<=0{reply(ctx,u,"Invalid channel.");break}
   if _,e:=utils.GetChannelPeer(ctx.Context,ctx.Raw,ctx.PeerStorage,chanID);e!=nil{reply(ctx,u,"Bot cannot access that channel.");break}
   if e:=s.AddChannel(id,chanID,"Channel "+args[0],args[1]=="write");e!=nil{reply(ctx,u,"Could not add channel.")}else{reply(ctx,u,"Channel added. Verify posting permission before selecting as storage.")}
  case "storage":
   if len(args)!=1||s.SetStorage(id,cloud.Bare(parseID(args[0])))!=nil{reply(ctx,u,"Select a registered writable channel: /storage ID")}else{reply(ctx,u,"Default storage changed. Existing links remain unchanged.")}
  case "sync":
   if len(args)!=1&&len(args)!=3{reply(ctx,u,"Usage: /sync CHANNEL FIRST LAST, or /sync CHANNEL to resume.");break}
   ch:=cloud.Bare(parseID(args[0]));if _,e:=s.Channel(ch);e!=nil{reply(ctx,u,"Not a registered channel.");break}
   var first,last int
   if len(args)==1{var e error;first,last,e=s.Scan(ch);if e!=nil||first>last{reply(ctx,u,"No unfinished scan; specify first and last message IDs.");break}}else{first,last=int(parseID(args[1])),int(parseID(args[2]))}
   if first<1||last<first||last>2147483647||last-first>1000000{reply(ctx,u,"Invalid scan range.");break}
   select{case syncGate<-struct{}{}:default:reply(ctx,u,"A scan is already running.");return dispatcher.EndGroups}
   api,peers:=ctx.Raw,ctx.PeerStorage
   // Run outside update context; progress persisted after each completed batch.
   go func(){defer func(){<-syncGate}();c,cancel:=context.WithTimeout(context.Background(),6*time.Hour);defer cancel();n,e:=cloud.RunScan(c,s,api,peers,ch,first,last);utils.Logger.Sugar().Infof("Cloud scan channel %d: %d files, finished=%t",ch,n,e==nil)}()
   reply(ctx,u,"Indexing started. Use /files or /web to see indexed results. If interrupted, /sync CHANNEL resumes.")
  }
 }
 return dispatcher.EndGroups
}

func handlePendingUser(ctx *ext.Context,u *ext.Update,id int64)bool{
 pending.Lock();defer pending.Unlock()
 if pending.uid!=id||time.Now().After(pending.until){return false}
 if u.EffectiveMessage.Media!=nil{return false}
 text:=strings.TrimSpace(u.EffectiveMessage.Text);if strings.HasPrefix(text,"/"){return false}
 target:=parseID(text);if target<=0{reply(ctx,u,"Enter a numeric Telegram user ID.");return true}
 pending.uid=0
 if e:=cloud.DB.SetUser(id,target,true);e!=nil{reply(ctx,u,"Could not authorize user.")}else{reply(ctx,u,"User authorized with uploads enabled.")}
 return true
}
