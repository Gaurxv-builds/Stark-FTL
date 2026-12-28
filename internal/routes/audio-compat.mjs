// Audio compatibility: keep the existing native video pipeline; decode audio only.
export function scheduleBuffer(timestamp, duration, clock, mediaTime, rate, previousEnd) {
  const delta = (timestamp - mediaTime) / rate;
  const start = Math.max(clock + 0.012, clock + delta, previousEnd || 0);
  const offset = Math.max(0, (start - clock) * rate + mediaTime - timestamp);
  if (offset >= duration) return null;
  return {start, offset, end: start + (duration - offset) / rate};
}

// Native video remains the master clock. Audio must be ready BEFORE playback,
// rather than repeatedly decoding and dropping packets after the clock advances.
export const BUFFER_POLICY = {start: 4, low: 0.4, high: 10, schedule: 1.25};

export function audioBufferReady(ahead, ended, samples) {
  return ahead >= BUFFER_POLICY.start || (ended && samples > 0);
}

export function createBufferedPlayback({video, context, output, read, notify, sleep = ms => new Promise(resolve => setTimeout(resolve, ms))}) {
  let queue = [], seq = 0, chain = Promise.resolve(), end = false, disposed = false;
  let wanted = false, waiting = false, held = false, internalPause = false;
  let anchor = null, previousEnd = 0, nodes = new Set(), timer;
  const listeners = [];
  const on = (name, fn) => { video.addEventListener(name, fn); listeners.push([name, fn]); };
  const alive = n => !disposed && seq === n;
  const ahead = () => Math.max(0, (queue.at(-1)?.end ?? video.currentTime) - video.currentTime);
  function clearNodes() {
    for (const node of nodes) { try { node.stop(); } catch (_) {} }
    nodes.clear(); for (const item of queue) item.scheduled = false;
    anchor = null; previousEnd = 0;
  }
  function hold() {
    if (video.paused) return;
    clearNodes(); internalPause = true; video.pause();
  }
  function tick() {
    if (disposed) return;
    const time = video.currentTime;
    while (queue.length && queue[0].end < time - 0.15) queue.shift();
    if (!wanted || video.seeking || video.ended) return;
    const lead = ahead();
    // Do not consume audio until the video actually plays. Pause and refill if
    // audio is about to run out; the decode producer continues during a hold.
    if (held) {
      if (!audioBufferReady(lead,end,queue.length)) {
        notify('Buffering compatible audio · ' + lead.toFixed(1) + ' / ' + BUFFER_POLICY.start + ' s');
        return;
      }
      held = false; waiting = true;
      notify('Audio buffered · starting playback');
      video.play().catch(()=>{ wanted=false; notify('Audio ready. Press Play to continue.'); });
      return;
    }
    if (!end && lead < BUFFER_POLICY.low) {
      held = true; hold(); notify('Refilling compatible audio…'); return;
    }
    if (video.paused || waiting || video.readyState < 2 || context.state !== 'running') return;
    const clock = context.currentTime, rate = video.playbackRate;
    // One stable clock anchor keeps adjacent AC-3 frames contiguous instead of
    // trimming each frame due to currentTime rounding / JS scheduling jitter.
    if (anchor && (anchor.rate !== rate || Math.abs(anchor.media+(clock-anchor.clock)*rate-time) > 0.30)) clearNodes();
    if (!anchor) anchor={media:time,clock:clock+0.035,rate};
    for (const item of queue) {
      if (item.scheduled || item.end <= time) continue;
      if (item.timestamp - time > BUFFER_POLICY.schedule*rate) break;
      const expected=anchor.clock+(item.timestamp-anchor.media)/rate;
      const start=Math.max(clock+0.008,expected,previousEnd);
      const offset=Math.max(0,(start-expected)*rate);
      if (offset >= item.buffer.duration) {item.scheduled=true;continue;}
      const node=context.createBufferSource();
      node.buffer=item.buffer; node.playbackRate.value=rate; node.connect(output);
      nodes.add(node);
      node.onended=()=>{nodes.delete(node);node.disconnect();};
      node.start(start,offset); previousEnd=start+(item.buffer.duration-offset)/rate;
      item.scheduled=true;
    }
    if (nodes.size) notify('Compatibility audio active · ' + lead.toFixed(1) + ' s buffered');
  }
  function startDecode() {
    const generation=++seq, from=Math.max(0,video.currentTime-0.20);
    clearNodes(); queue=[]; end=false; held=wanted; waiting=false;
    if (wanted) hold();
    notify('Buffering compatible audio…');
    chain=chain.catch(()=>{}).then(async()=>{
      if(!alive(generation))return;
      try {
        for await(const item of read(from)) {
          if(!alive(generation))break;
          const timestamp=item.timestamp, finish=timestamp+item.buffer.duration;
          if(finish < video.currentTime-0.20)continue;
          // Bound decoded memory and decoder work while paused or ahead.
          while(alive(generation)&&ahead()>=BUFFER_POLICY.high)await sleep(60);
          if(!alive(generation))break;
          queue.push({timestamp,end:finish,buffer:item.buffer,scheduled:false});
          tick();
        }
        if(alive(generation)){end=true; if(!queue.length)notify('No compatible audio samples at this position.');tick();}
      } catch (error) {
        if(alive(generation)){
          end=true;wanted=false;hold();
          notify('Audio could not be buffered. Retry compatibility mode or choose another track.');
        }
      }
    });
  }
  on('play',()=>{wanted=true;context.resume().catch(()=>{}); if(!audioBufferReady(ahead(),end,queue.length)&&!anchor){held=true;hold();}tick();});
  on('playing',()=>{waiting=false;tick();});
  on('pause',()=>{clearNodes();if(internalPause){internalPause=false;return;}wanted=false;held=false;});
  on('waiting',()=>{waiting=true;clearNodes();});
  on('seeking',()=>{++seq;clearNodes();queue=[];end=false;held=wanted;});
  on('seeked',()=>{startDecode();});
  on('ratechange',()=>{clearNodes();tick();});
  on('ended',()=>{wanted=false;held=false;clearNodes();});
  timer=setInterval(tick,60);
  return {
    start(play=false){wanted=play;startDecode();},
    switchTrack(){startDecode();},
    dispose(){disposed=true;++seq;clearInterval(timer);clearNodes();queue=[];for(const [name,fn] of listeners)video.removeEventListener(name,fn);},
    tick,
    snapshot(){return{ahead:ahead(),held,wanted,waiting,ended:end,queued:queue.length}}
  };
}

export function install({video, raw, button, tracks, volume, status, controls}) {
  let context, gain, input, library, chosen, base = 0, candidates = [], playback;
  let enabled = false, loading = false, generation = 0, oldMuted = false;
  const say = text => { status.textContent = text; };
  function disable(message = 'Native audio restored.') {
    const wasEnabled = enabled;
    generation++; enabled = false; loading = false;
    playback?.dispose(); playback=null;
    if (input) { input.dispose(); input = null; }
    if (wasEnabled) video.muted = oldMuted;
    if (context) { context.close().catch(()=>{}); context = null; }
    tracks.replaceChildren(); controls.hidden = true;
    button.disabled = false; button.textContent = '🔊 Fix silent audio / choose audio track';
    say(message);
  }
  async function enable() {
    if (loading || enabled) return;
    loading = true; button.disabled = true; say('Inspecting audio tracks…');
    const wasPlaying = !video.paused;
    video.pause();
    const seq = ++generation;
    try {
      const AudioContextClass = window.AudioContext || window.webkitAudioContext;
      if (!AudioContextClass) throw Error('AudioContext unavailable');
      context = new AudioContextClass();
      // Resume in the user gesture, before awaiting any file reads.
      const unlocked = context.resume();
      library = await import('/cloud/assets/audio/mediabunny.min.mjs');
      globalThis[Symbol.for('@mediabunny/ac3:workerUrl')] = new URL('/cloud/assets/audio/mediabunny-ac3.worker.js', location.origin).href;
      globalThis[Symbol.for('@mediabunny/dts:workerUrl')] = new URL('/cloud/assets/audio/mediabunny-dts.worker.js', location.origin).href;
      const [ac3,dts] = await Promise.all([
        import('/cloud/assets/audio/mediabunny-ac3.min.mjs'),
        import('/cloud/assets/audio/mediabunny-dts.min.mjs')
      ]);
      if (!install.registered) { ac3.registerAc3Decoder(); dts.registerDtsDecoder(); install.registered = true; }
      if (generation !== seq) return;
      await unlocked;
      const url = new URL(raw, location.origin);
      if (url.origin !== location.origin) throw Error('Unexpected origin');
      input = new library.Input({formats:[library.MATROSKA, library.MP4, library.WEBM, library.MPEG_TS], source:new library.UrlSource(url, {
        maxCacheSize: 32*1024*1024, parallelism:1,
        getRetryDelay: attempts => attempts < 5 ? Math.min(3,0.5+attempts) : null,
        requestInit:{credentials:'same-origin',referrerPolicy:'no-referrer'},
        fetchFn: (resource, init) => {
          const dest = new URL(typeof resource === 'string' || resource instanceof URL ? resource : resource.url, location.origin);
          if (dest.href !== url.href) throw Error('Unexpected media request');
          return fetch(resource, {...init,redirect:'error'});
        }
      })});
      const all = await input.getAudioTracks();
      candidates = [];
      for (const track of all) {
        const [codec,language,name,ok] = await Promise.all([track.getCodec(),track.getLanguageCode(),track.getName(),track.canDecode()]);
        let label = name || language || 'Audio '+track.number;
        if (!name && language && language !== 'und') {
          try { label = new Intl.DisplayNames(['en'],{type:'language'}).of(language); } catch (_) {}
        }
        if (label === 'und') label = 'Audio '+track.number;
        candidates.push({track,ok,label:label+' · '+(codec||'unknown')+(ok?'':' (unsupported)')});
      }
      const first = candidates.find(x=>x.ok);
      if (!first) throw Error('No decodable audio tracks');
      if (generation !== seq) return;
      base = await input.getFirstTimestamp();
      const primary = await input.getPrimaryAudioTrack();
      chosen = (candidates.find(x=>x.ok && x.track.id===primary?.id)||first).track;
      if (generation !== seq) return;
      tracks.replaceChildren(...candidates.map(x => {
        const option = document.createElement('option'); option.value=String(x.track.id);
        option.textContent=x.label; option.disabled=!x.ok; return option;
      }));
      tracks.value=String(chosen.id);
      gain=context.createGain(); gain.gain.value=Number(volume.value); gain.connect(context.destination);
      oldMuted=video.muted; video.muted=true; enabled=true; loading=false;
      controls.hidden=false; button.disabled=false; button.textContent='Return to native audio';
      playback=createBufferedPlayback({video,context,output:gain,notify:message=>say(message+' · '+tracks.selectedOptions[0]?.textContent),read:async function*(from){
        const sink=new library.AudioBufferSink(chosen);
        for await(const item of sink.buffers(Math.max(base,from+base)))yield {timestamp:item.timestamp-base,buffer:item.buffer};
      }});
      playback.start(wasPlaying);
    } catch(err) {
      if (generation===seq) disable('Could not initialize compatibility audio. Try a different track or external player.');
    }
  }
  button.addEventListener('click',()=>enabled?disable():enable());
  tracks.addEventListener('change',()=>{
    const candidate=candidates.find(x=>x.ok && String(x.track.id)===tracks.value);
    if (candidate) { chosen=candidate.track; playback?.switchTrack(); }
  });
  volume.addEventListener('input',()=>{if(gain && enabled) gain.gain.value=Number(volume.value);});
  video.addEventListener('volumechange',()=>{if(enabled&&!video.muted)video.muted=true;});
  window.addEventListener('pagehide',()=>disable(),{once:true});
}
