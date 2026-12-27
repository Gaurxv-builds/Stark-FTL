const {test}=require('node:test');
const assert=require('node:assert/strict');
require('../internal/routes/player-tracks.js');

class Select extends EventTarget {
  constructor(){super();this.ownerDocument={createElement:()=>({})};}
  replaceChildren(...items){this.options=items;}
  choose(value){this.value=String(value);this.dispatchEvent(new Event('change'));}
}
class TrackList extends EventTarget {
  constructor(...tracks){super();tracks.forEach((t,i)=>this[i]=t);this.length=tracks.length;}
  append(track){this[this.length++]=track;this.dispatchEvent(new Event('addtrack'));}
}
function setup(audio,text,player){
  const video=new EventTarget();video.readyState=1;video.audioTracks=audio;video.textTracks=text;
  const a=new Select(),s=new Select(),note={};
  StarkTracks.attach(player,video,a,s,note);
  return {a,s,note};
}
test('switch audio language, choose captions and turn subtitles off',()=>{
  const en={language:'eng',enabled:true},hi={language:'hin',enabled:false};
  const sub={kind:'subtitles',language:'eng',mode:'disabled'},cap={kind:'captions',language:'hin',mode:'disabled'},chapter={kind:'chapters',label:'Chapters',mode:'hidden'};
  const {a,s}=setup(new TrackList(en,hi),new TrackList(sub,cap,chapter));
  assert.deepEqual(a.options.map(x=>x.textContent),['English','Hindi']);
  assert.deepEqual(s.options.map(x=>x.textContent),['Off','English','Hindi']);
  a.choose(1);assert.equal(en.enabled,false);assert.equal(hi.enabled,true);
  s.choose(1);assert.equal(cap.mode,'showing');assert.equal(sub.mode,'disabled');
  s.choose(0);assert.equal(sub.mode,'showing');assert.equal(cap.mode,'disabled');
  s.choose('off');assert.equal(sub.mode,'disabled');assert.equal(cap.mode,'disabled');assert.equal(chapter.mode,'hidden');
});
test('falls back to native audio and updates after lazy track discovery',async()=>{
  const audio=new TrackList({language:'eng',enabled:true}),text=new TrackList();
  const {a,s,note}=setup(audio,text,{audioTracks:()=>new TrackList(),textTracks:()=>new TrackList()});
  assert.equal(a.disabled,true);assert.equal(s.disabled,true);
  assert.match(note.textContent,/No selectable subtitles/);
  audio.append({language:'hin',enabled:false});text.append({kind:'subtitles',language:'spa',mode:'disabled'});
  await new Promise(queueMicrotask);
  assert.equal(a.disabled,false);assert.equal(s.disabled,false);
  assert.deepEqual(s.options.map(x=>x.textContent),['Off','Spanish']);
});
test('uses available Video.js tracks and respects their default selection',()=>{
 const audio=new TrackList({language:'eng',enabled:true},{language:'hin',enabled:false});
 const text=new TrackList({kind:'subtitles',language:'hin',mode:'showing'});
 const {a,s}=setup(new TrackList(),new TrackList(),{audioTracks:()=>audio,textTracks:()=>text});
 assert.equal(a.value,'0');assert.equal(s.value,'0');
 s.choose('off');assert.equal(text[0].mode,'disabled');
});
