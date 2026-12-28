// Audio compatibility: keep the existing native video pipeline; decode audio only.
export function scheduleBuffer(timestamp, duration, clock, mediaTime, rate, previousEnd) {
  const delta = (timestamp - mediaTime) / rate;
  const start = Math.max(clock + 0.012, clock + delta, previousEnd || 0);
  const offset = Math.max(0, (start - clock) * rate + mediaTime - timestamp);
  if (offset >= duration) return null;
  return {start, offset, end: start + (duration - offset) / rate};
}

export function install({video, raw, button, tracks, volume, status, controls}) {
  let context, gain, input, library, chosen, base = 0, candidates = [];
  let enabled = false, loading = false, generation = 0, oldMuted = false;
  let chain = Promise.resolve(), nodes = new Set();
  const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
  const say = text => { status.textContent = text; };
  function silence() {
    generation++;
    for (const node of nodes) { try { node.stop(); } catch (_) {} }
    nodes.clear();
  }
  function disable(message = 'Native audio restored.') {
    const wasEnabled = enabled;
    silence(); enabled = false; loading = false;
    if (input) { input.dispose(); input = null; }
    if (wasEnabled) video.muted = oldMuted;
    if (context) { context.close().catch(()=>{}); context = null; }
    tracks.replaceChildren(); controls.hidden = true;
    button.disabled = false; button.textContent = '🔊 Fix silent audio / choose audio track';
    say(message);
  }
  const active = seq => enabled && generation === seq && !video.paused && !video.seeking && !video.ended && video.readyState >= 2;
  async function decode(seq, track, ctx, output) {
    if (!active(seq)) return;
    const rate = video.playbackRate;
    const sink = new library.AudioBufferSink(track);
    const startAt = Math.max(base, video.currentTime + base - 0.12);
    let previousEnd = 0, played = false;
    try {
      for await (const item of sink.buffers(startAt)) {
        if (!active(seq)) break;
        const timestamp = item.timestamp - base;
        // Schedule at most about 0.7 seconds of audio ahead; never decode the entire file.
        while (active(seq) && timestamp - video.currentTime > 0.65 * rate) await sleep(45);
        if (!active(seq)) break;
        const duration = item.buffer.duration;
        const timing = scheduleBuffer(timestamp, duration, ctx.currentTime, video.currentTime, rate, previousEnd);
        if (!timing) continue;
        const node = ctx.createBufferSource();
        node.buffer = item.buffer; node.playbackRate.value = rate;
        node.connect(output); nodes.add(node);
        node.onended = () => { nodes.delete(node); node.disconnect(); };
        node.start(timing.start, timing.offset); previousEnd = timing.end;
        if (!played) { played = true; say('Compatibility audio active · ' + tracks.selectedOptions[0]?.textContent); }
      }
    } catch (err) {
      if (enabled && generation === seq) disable('Compatibility audio could not decode this track. Try another player or download.');
    }
  }
  function restart() {
    silence();
    if (!enabled || !chosen || video.paused || video.seeking || video.ended || video.readyState < 2 || !context) return;
    const seq = generation, track = chosen, ctx = context, output = gain;
    // Serialize iterators so rapid seeks/switches cannot create an unbounded number of decoders.
    chain = chain.catch(()=>{}).then(async()=>{
      if (!active(seq)) return;
      if (ctx.state !== 'running') { try { await ctx.resume(); } catch (_) {} }
      if (active(seq)) await decode(seq, track, ctx, output);
    });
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
        maxCacheSize: 8*1024*1024, parallelism:1,
        getRetryDelay: attempts => attempts < 3 ? 1+attempts : null,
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
      say('Compatibility audio ready. Press Play to hear the selected language.');
      if (wasPlaying) video.play().catch(()=>{});
      restart();
    } catch(err) {
      if (generation===seq) disable('Could not initialize compatibility audio. Try a different track or external player.');
    }
  }
  button.addEventListener('click',()=>enabled?disable():enable());
  tracks.addEventListener('change',()=>{
    const candidate=candidates.find(x=>x.ok && String(x.track.id)===tracks.value);
    if (candidate) { chosen=candidate.track; restart(); }
  });
  volume.addEventListener('input',()=>{if(gain && enabled) gain.gain.value=Number(volume.value);});
  ['pause','seeking','waiting','ended'].forEach(e=>video.addEventListener(e,()=>{if(enabled)silence();}));
  ['playing','seeked','ratechange'].forEach(e=>video.addEventListener(e,()=>{if(enabled)restart();}));
  video.addEventListener('volumechange',()=>{if(enabled&&!video.muted)video.muted=true;});
  window.addEventListener('pagehide',()=>disable(),{once:true});
}
