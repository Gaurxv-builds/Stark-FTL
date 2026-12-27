/* Native/Video.js track lists are the source of truth. Never invent languages. */
(function (root) {
  'use strict';
  const asArray = (list) => {
    if (!list) return [];
    return Array.from({length: list.length}, (_, i) => list[i]).filter(Boolean);
  };
  const subtitleKinds = new Set(['subtitles', 'captions', 'forced']);
  const knownLanguages = {eng:'English', hin:'Hindi', tam:'Tamil', tel:'Telugu', mal:'Malayalam', kan:'Kannada', ben:'Bengali', mar:'Marathi', pan:'Punjabi', urd:'Urdu', jpn:'Japanese', kor:'Korean', spa:'Spanish', fra:'French', fre:'French', deu:'German', ger:'German', zho:'Chinese', chi:'Chinese', rus:'Russian'};
  function trackLabel(track, i, type) {
    const language = String(track.language || track.srclang || '').trim();
    let name = knownLanguages[language.toLowerCase()] || language;
    if (language && !knownLanguages[language.toLowerCase()] && language !== 'und') {
      try { name = new Intl.DisplayNames(['en'], {type:'language'}).of(language) || language; } catch (_) {}
    }
    if (language === 'und') name = '';
    const label = String(track.label || '').trim();
    return (label && name && label.toLowerCase() !== name.toLowerCase()) ? label + ' · ' + name : (label || name || type + ' ' + (i + 1));
  }
  function attach(player, video, audio, subs, note) {
    const seen = new Set();
    let audioTracks=[], subtitleTracks=[], updating=false, scheduled=false, ready=false;
    function lists(kind) {
      const property=kind+'Tracks';
      let vjs;
      try { vjs=player && typeof player[property]==='function' ? player[property]() : null; }catch(_){}
      // Retrieve the actual tech element if Video.js replaced the initial one.
      let nativeEl=video;
      try { if(player && player.el) nativeEl=player.el().querySelector('video') || video; }catch(_){}
      return [vjs, nativeEl[property]].filter(Boolean);
    }
    function watch(list) {
      if (seen.has(list)) return;
      seen.add(list);
      for (const name of ['addtrack','removetrack','change']) {
        if(typeof list.addEventListener==='function') list.addEventListener(name,schedule);
        else if(typeof list.on==='function') list.on(name,schedule);
      }
    }
    function pick(kind) {
      const candidates=lists(kind); candidates.forEach(watch);
      const usable=list=>asArray(list).filter(t=>kind==='audio'||subtitleKinds.has(t.kind));
      const choices=candidates.map(usable);
      // Prefer Video.js's list for its emulated tracks, falling back to native
      // tracks when Video.js exposes an empty list.
      return choices.find(c=>c.length) || [];
    }
    function setOptions(select, entries, value, disabled) {
      const doc=select.ownerDocument;
      select.replaceChildren(...entries.map(([v,label])=>{
        const option=doc.createElement('option');option.value=String(v);option.textContent=label;return option;
      }));
      select.value=String(value);
      select.disabled=disabled;
    }
    function refresh() {
      if(updating) return;
      updating=true;
      try {
        audioTracks=pick('audio');subtitleTracks=pick('text');
        const current=audioTracks.findIndex(t=>t.enabled);
        setOptions(audio,audioTracks.length?audioTracks.map((t,i)=>[i,trackLabel(t,i,'Audio')]):[['default',ready?'Default / not exposed':'Checking audio…']],current<0?(audioTracks.length?'0':'default'):current,audioTracks.length<2);
        const active=subtitleTracks.findIndex(t=>t.mode==='showing');
        setOptions(subs,[['off','Off'],...subtitleTracks.map((t,i)=>[i,trackLabel(t,i,'Subtitles')])],active<0?'off':active,subtitleTracks.length===0);
        note.textContent=ready?
          (audioTracks.length>1?'Select an audio language. ':'No alternate audio tracks exposed by this browser. ')+
          (subtitleTracks.length?'Choose a subtitle track or Off.':'No selectable subtitles exposed by this browser.') :
          'Track information appears after the media loads.';
      } finally { updating=false; }
    }
    function schedule() {
      if(scheduled) return;
      scheduled=true;queueMicrotask(()=>{scheduled=false;refresh();});
    }
    audio.addEventListener('change',()=>{
      const choice=Number(audio.value);
      if(audio.value==='default'||!Number.isInteger(choice)||!audioTracks[choice])return;
      // Enable the requested track, then disable every other one.
      try{
        audioTracks[choice].enabled=true;
        audioTracks.forEach((track,i)=>{if(i!==choice)track.enabled=false;});
        if(!audioTracks[choice].enabled)throw Error('track not enabled');
        refresh();
      }catch(_){refresh();note.textContent='This browser could not switch audio tracks. Try an external player.';}
    });
    subs.addEventListener('change',()=>{
      const choice=subs.value==='off'?-1:Number(subs.value);
      if(!Number.isInteger(choice)||(choice!==-1&&!subtitleTracks[choice]))return;
      try{
        subtitleTracks.forEach((track,i)=>{track.mode=i===choice?'showing':'disabled';});
        if(choice!==-1&&subtitleTracks[choice].mode!=='showing')throw Error('track not enabled');
        refresh();
      }catch(_){refresh();note.textContent='This browser could not switch subtitles. Try an external player.';}
    });
    function loaded(){ready=true;schedule();}
    ['loadedmetadata','loadeddata','canplay'].forEach(name=>{
      video.addEventListener(name,loaded);
      if(player&&player.on)player.on(name,loaded);
    });
    if(player&&player.on)player.on('loadstart',()=>{ready=false;schedule();});
    if(video.readyState>=1)ready=true;
    refresh();
    return {refresh};
  }
  root.StarkTracks={attach,trackLabel};
})(typeof window==='undefined'?globalThis:window);
