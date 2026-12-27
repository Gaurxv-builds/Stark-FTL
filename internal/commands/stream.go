package commands

import (
 "fmt"
 "sync"
 "EverythingSuckz/fsb/internal/cloud"
 "EverythingSuckz/fsb/internal/utils"
 "github.com/celestix/gotgproto/dispatcher"
 "github.com/celestix/gotgproto/dispatcher/handlers"
 "github.com/celestix/gotgproto/ext"
 "github.com/celestix/gotgproto/storage"
 "github.com/gotd/td/tg"
)

func (m *command) LoadStream(dispatcher dispatcher.Dispatcher) {
	log := m.log.Named("start")
	defer log.Sugar().Info("Loaded")
	dispatcher.AddHandler(
		handlers.NewMessage(nil, sendLink),
	)
}

var uploadMutex sync.Mutex

func sendLink(ctx *ext.Context, u *ext.Update) error {
 if cloud.DB==nil||u.EffectiveMessage==nil||u.EffectiveChat()==nil{return dispatcher.EndGroups}
 // Use the actual peer type, not an inferred bare numeric ID.
 if u.EffectiveMessage.Message==nil{return dispatcher.EndGroups}
 if p,ok:=u.EffectiveMessage.PeerID.(*tg.PeerChannel);ok {
  if _,e:=cloud.DB.Channel(p.ChannelID);e==nil {
   if f,e:=cloud.Record(p.ChannelID,u.EffectiveMessage.Message);e==nil{_,_=cloud.DB.Put(f)}
  }
  return dispatcher.EndGroups
 }
 if u.EffectiveMessage.Out{return dispatcher.EndGroups}
 p,ok:=u.EffectiveMessage.PeerID.(*tg.PeerUser);if !ok{return dispatcher.EndGroups}
 chatId:=p.UserID
 if ctx.PeerStorage.GetPeerById(chatId).Type!=int(storage.TypeUser){return dispatcher.EndGroups}
 if handlePendingUser(ctx,u,chatId){return dispatcher.EndGroups}
 if !cloud.DB.Allowed(chatId,true){reply(ctx,u,"Upload permission required. Use /request to request access.");return dispatcher.EndGroups}
 file,e:=utils.FileFromMedia(u.EffectiveMessage.Media)
 if e!=nil{return dispatcher.EndGroups}
 kind:="document";if _,ok:=u.EffectiveMessage.Media.(*tg.MessageMediaPhoto);ok{kind="photo"}
 if err:=utils.SendPacer.Wait(ctx.Context,chatId);err!=nil{return dispatcher.EndGroups}
 defer utils.SendPacer.Done(chatId)
 uploadMutex.Lock();defer uploadMutex.Unlock()
 if !cloud.DB.Allowed(chatId,true){return dispatcher.EndGroups}
 // Duplicate lookup uses actual Telegram media identity; verify original still exists.
 if old,e:=cloud.DB.Find(kind,file.ID);e==nil {
  msgs,e:=utils.GetChannelMessages(ctx.Context,ctx.Raw,ctx.PeerStorage,old.Channel,[]int{old.Message})
  if e==nil && len(msgs)==1 { if actual,e:=cloud.Record(old.Channel,msgs[0]);e==nil&&actual.MediaID==file.ID&&actual.Kind==kind{replyFile(ctx,u,old);return dispatcher.EndGroups} }
  if e!=nil{reply(ctx,u,"Could not validate existing file. Please retry later.");return dispatcher.EndGroups}
 }
 dest,e:=cloud.DB.Storage();if e!=nil{reply(ctx,u,"Storage channel unavailable.");return dispatcher.EndGroups}
 update,e:=utils.ForwardMessages(ctx,chatId,dest,u.EffectiveMessage.ID)
 if e!=nil{reply(ctx,u,errorText(e));return dispatcher.EndGroups}
 for _,up:=range update.Updates{
  if post,ok:=up.(*tg.UpdateNewChannelMessage);ok{if msg,ok:=post.Message.(*tg.Message);ok{
   f,e:=cloud.Record(dest,msg);if e!=nil{continue}
   f,e=cloud.DB.Put(f);if e!=nil{reply(ctx,u,"File saved but index failed; owner can resync storage.");return dispatcher.EndGroups}
   replyFile(ctx,u,f);return dispatcher.EndGroups
  }}
 }
 reply(ctx,u,"File forward completed, but its message was not indexed. Ask the owner to resync.")
 return dispatcher.EndGroups
}

func errorText(err error) string {
	if hint, ok := utils.DescribeFloodWait(err); ok {
		return hint
	}
	return fmt.Sprintf("Error - %s", err.Error())
}
