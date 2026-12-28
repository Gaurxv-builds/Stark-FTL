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
