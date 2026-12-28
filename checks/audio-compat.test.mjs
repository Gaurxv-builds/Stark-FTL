import {test} from 'node:test';
import assert from 'node:assert/strict';
import {scheduleBuffer} from '../internal/routes/audio-compat.mjs';
test('future audio starts at the video clock and preserves full samples',()=>{
 const x=scheduleBuffer(3,0.5,10,2,1,0);
 assert.equal(x.start,11);assert.equal(x.offset,0);assert.equal(x.end,11.5);
});
test('late audio is trimmed and fully stale audio dropped',()=>{
 const x=scheduleBuffer(1,1,10,1.5,1,0);
 assert.ok(x.offset>0.5 && x.offset<0.52);
 assert.equal(scheduleBuffer(1,0.1,10,2,1,0),null);
});
test('playback rate and overlapping scheduled buffers are respected',()=>{
 const x=scheduleBuffer(3,1,10,2,2,10.6);
 assert.equal(x.start,10.6); assert.ok(Math.abs(x.offset-0.2)<0.001);
 assert.ok(Math.abs(x.end-11)<0.001);
});

import {createBufferedPlayback, audioBufferReady} from '../internal/routes/audio-compat.mjs';
const flush = () => new Promise(resolve => setTimeout(resolve, 0));

class FakeVideo extends EventTarget {
  paused=true; seeking=false; ended=false; readyState=4; currentTime=0; playbackRate=1;
  plays=0;
  pause(){ if(!this.paused){this.paused=true;this.dispatchEvent(new Event('pause'));} }
  async play(){if(this.paused){this.paused=false;this.plays++;this.dispatchEvent(new Event('play'));if(!this.paused)this.dispatchEvent(new Event('playing'));}}
}
function harness(){
  const video=new FakeVideo(), scheduled=[], notifications=[];
  const context={state:'running',currentTime:0,resume:async()=>{},createBufferSource(){
    const n={playbackRate:{value:1},connect(){},disconnect(){},stop(){},start(t,offset){scheduled.push({t,offset,rate:n.playbackRate.value})}};
    return n;
  }};
  let pending=[], reads=0, closed=false;
  const feed={
    async *read(){reads++;while(!closed){const item=await new Promise(resolve=>pending.push(resolve));if(item===null)return;yield item;}},
    async add(timestamp,duration=1){for(let n=0;!pending.length&&n<100;n++)await flush();assert.ok(pending.length,'decoder requesting next frame');pending.shift()({timestamp,buffer:{duration}});await flush();},
    close(){closed=true;pending.forEach(resolve=>resolve(null));pending=[];},
    reads:()=>reads
  };
  const controller=createBufferedPlayback({video,context,output:{},read:()=>feed.read(),notify:s=>notifications.push(s)});
  return {video,context,scheduled,notifications,feed,controller,cleanup:()=>{controller.dispose();feed.close()}};
}
test('initial buffering waits for four seconds, then starts and schedules samples',async()=>{
 const h=harness();try{
  h.controller.start(true);await flush();
  for(let i=0;i<3;i++)await h.feed.add(i);
  assert.equal(h.video.paused,true);assert.equal(h.scheduled.length,0);
  await h.feed.add(3);
  assert.equal(h.video.paused,false);assert.equal(h.video.plays,1);
  assert.ok(h.scheduled.length>0);assert.equal(h.scheduled[0].offset,0);
 }finally{h.cleanup()}
});
test('underflow pauses the video, retains decoder, and resumes after refill',async()=>{
 const h=harness();try{
  h.controller.start(true);await flush();
  for(let i=0;i<4;i++)await h.feed.add(i);
  h.video.currentTime=3.8;h.context.currentTime=3.8;h.controller.tick();
  assert.equal(h.video.paused,true);assert.equal(h.controller.snapshot().held,true);
  for(let i=4;i<=6;i++)await h.feed.add(i);
  assert.equal(h.video.paused,true);
  await h.feed.add(7);
  assert.equal(h.video.paused,false);assert.equal(h.video.plays,2);assert.equal(h.feed.reads(),1);
 }finally{h.cleanup()}
});
test('native video waiting does not restart audio decoder; user pause stops scheduled audio',async()=>{
 const h=harness();try{
  h.controller.start(true);await flush();
  for(let i=0;i<4;i++)await h.feed.add(i);
  h.video.dispatchEvent(new Event('waiting'));const count=h.scheduled.length;
  await h.feed.add(4);assert.equal(h.scheduled.length,count);assert.equal(h.feed.reads(),1);
  h.video.dispatchEvent(new Event('playing'));assert.ok(h.scheduled.length>count);
  h.video.pause();assert.equal(h.controller.snapshot().wanted,false);
 }finally{h.cleanup()}
});
test('end of a short audio stream can start with less than four seconds',()=>{
 assert.equal(audioBufferReady(1,true,1),true);
 assert.equal(audioBufferReady(1,false,1),false);
 assert.equal(audioBufferReady(0,true,0),false);
});
