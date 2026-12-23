// The soundtrack. Everything you hear is generated here; no audio is loaded.
// It knows only which calculator is open (data-world), never a number on the
// page, so the music can't comment on anyone's finances.
window.seaSound = (() => {
  'use strict';
  // Pitches are MIDI note numbers. A chord lasts `every` seconds; the tune is
  // short phrases on `scale`, `gap` seconds apart. `level` evens out the scenes.
  // A scene with a `song` plays that instead.
  // Brahms, Lullaby (1868, public domain), in F: [pitch, beats], from the two
  // notes before the first bar line. `rock` is one low, middle, high figure for each bar.
  const F = [53, 60, 57], B = [46, 58, 53], C = [48, 58, 55];
  const lullaby = {
    notes: [[69, 0.5], [69, 0.5], [72, 1.5], [69, 0.5], [69, 1], [72, 2], [69, 0.5], [72, 0.5], [77, 1], [76, 1.5], [74, 0.5], [74, 1], [72, 1],
      [67, 0.5], [69, 0.5], [70, 1.5], [67, 0.5], [67, 0.5], [69, 0.5], [70, 2], [67, 0.5], [70, 0.5], [76, 0.5], [74, 0.5], [72, 1], [76, 1], [77, 2],
      [65, 0.5], [65, 0.5], [77, 2], [74, 0.5], [70, 0.5], [72, 2], [69, 0.5], [65, 0.5], [70, 1], [72, 1], [74, 1], [72, 2],
      [65, 0.5], [65, 0.5], [77, 2], [74, 0.5], [70, 0.5], [72, 2], [69, 0.5], [65, 0.5], [70, 1], [69, 1], [67, 1], [65, 2]],
    rock: [F, F, F, C, C, C, C, F, B, F, C, F, B, F, C, F, F, F, F, F] }; // the last four bars are a rest for the tune
  const worlds = {
    snapshot: { // dawn: falling water, a few high notes
      chords: [[50, 57, 62, 66], [47, 54, 62, 69], [43, 55, 62, 66], [45, 57, 61, 64]], every: 15,
      scale: [74, 76, 78, 81, 83, 86], beat: 0.95, gap: [7, 13], tune: 0.1, bell: 3.8,
      pad: 0.05, bright: 1000, sea: 0.3, surf: 520, swell: 0.09, wind: 0, rain: 0, falls: 0.34, level: 0.5 },
    debts: { // sunrise: warm, slow pads to the front, a calm sea
      chords: [[43, 55, 59, 62], [48, 55, 60, 64], [52, 55, 59, 66], [50, 57, 60, 64]], every: 19,
      scale: [67, 69, 71, 74, 76, 79], beat: 1.3, gap: [7, 12], tune: 0.09, bell: 4.5,
      pad: 0.1, bright: 900, sea: 0.3, surf: 480, swell: 0.06, wind: 0, rain: 0, level: 0.38 },
    match: { // midday: open and bright, small waves
      chords: [[48, 55, 64, 71], [50, 57, 62, 66], [52, 59, 67, 71], [43, 59, 62, 69]], every: 13,
      scale: [72, 74, 76, 79, 81, 83, 84, 86], beat: 0.62, gap: [4, 8], tune: 0.12, bell: 3.2,
      pad: 0.06, bright: 1500, sea: 0.5, surf: 850, swell: 0.11, wind: 0, rain: 0, level: 0.45 },
    emergency: { // storm: low and slow, soft rain and wind, few notes
      chords: [[50, 57, 60, 65], [46, 58, 62, 65], [43, 58, 62, 67], [45, 57, 60, 64]], every: 17,
      scale: [62, 65, 67, 69, 72, 74], beat: 1.15, gap: [8, 15], tune: 0.1, bell: 4.2,
      pad: 0.08, bright: 620, sea: 0.62, surf: 420, swell: 0.07, wind: 0.5, rain: 0.1, level: 0.38 },
    invest: { // afternoon: two equal lines that keep crossing
      chords: [[45, 57, 64], [50, 57, 66], [43, 59, 62], [52, 55, 62]], every: 14, weave: true, run: [6, 5],
      scale: [69, 71, 72, 74, 76, 78, 79, 81], beat: 0.92, gap: [2.5, 5], tune: 0.085, bell: 2.2,
      pad: 0.065, bright: 1200, sea: 0.4, surf: 700, swell: 0.13, wind: 0, rain: 0, level: 0.48 },
    waiting: { // golden hour: broad swells, long chords
      chords: [[41, 53, 60, 69], [46, 58, 62, 65], [50, 57, 60, 65], [48, 55, 64, 70]], every: 21,
      scale: [65, 67, 69, 72, 74, 77], beat: 1.5, gap: [9, 16], tune: 0.1, bell: 5,
      pad: 0.07, bright: 1050, sea: 0.72, surf: 600, swell: 0.045, wind: 0, rain: 0, level: 0.4 },
    loans: { // dusk: mellow and low, a breath of wind
      chords: [[40, 55, 59, 66], [48, 55, 59, 64], [45, 57, 60, 67], [47, 57, 62, 64]], every: 18,
      scale: [59, 62, 64, 66, 67, 71, 74], beat: 1.2, gap: [8, 14], tune: 0.12, bell: 4.6,
      pad: 0.08, bright: 720, sea: 0.4, surf: 440, swell: 0.08, wind: 0.12, rain: 0, level: 0.42 },
    baby: { // night: a lullaby, like a music box, over the softest sea
      chords: [[53, 60]], every: 30, song: lullaby, beat: 0.95, tune: 0.11, bell: 3,
      pad: 0.04, bright: 480, sea: 0.2, surf: 320, swell: 0.1, wind: 0, rain: 0, level: 0.48 },
  };
  const VOICES = 24, AHEAD = 1.5; // most oscillators at once; seconds booked in advance
  const hz = (n) => 440 * Math.pow(2, (n - 69) / 12);

  // ---------- the engine ----------
  const kept = new WeakMap(); // each context's noise and hall, made once
  // Also runs on an OfflineAudioContext, where start() books the whole length.
  const createEngine = (ctx, world, random = Math.random) => {
    const rate = ctx.sampleRate, offline = 'length' in ctx;
    const node = (type, set, to) => { const n = ctx['create' + type]();
      for (const k in set) { if (n[k] instanceof AudioParam) n[k].value = set[k]; else n[k] = set[k]; }
      if (to) n.connect(to); return n; };
    const master = node('Gain', { gain: 0 }, ctx.destination);
    const level = node('Gain', { gain: world.level }, master);
    const squeeze = node('DynamicsCompressor', { threshold: -16, knee: 12, ratio: 6, attack: 0.01, release: 0.3 }, level);
    const mix = node('Gain', {}, squeeze);

    // Pink-ish noise whose end is blended into its start, so the loop has no seam.
    const hiss = () => {
      const n = Math.floor(rate * 9), f = Math.floor(rate * 0.5), x = new Float32Array(n + f), b = ctx.createBuffer(1, n, rate), out = b.getChannelData(0);
      let p = 0, q = 0, r = 0;
      for (let i = 0; i < x.length; i++) { const w = Math.random() * 2 - 1; p = 0.997 * p + 0.0299 * w; q = 0.963 * q + 0.0926 * w; r = 0.57 * r + 0.3 * w; x[i] = (p * 3 + q * 2 + r + w * 0.18) * 0.22; }
      for (let i = 0; i < n; i++) out[i] = i < f ? x[i] * Math.sqrt(i / f) + x[n + i] * Math.sqrt(1 - i / f) : x[i];
      const mean = out.reduce((a, v) => a + v, 0) / n; // off-center noise would waste headroom
      for (let i = 0; i < n; i++) out[i] -= mean;
      return b;
    };
    const room = () => { // a soft hall: noise that dies away and darkens
      const n = Math.floor(rate * 2.4), b = ctx.createBuffer(2, n, rate);
      for (let c = 0; c < 2; c++) { const d = b.getChannelData(c); let s = 0;
        for (let i = 0; i < n; i++) { const k = i / n; s += (Math.random() * 2 - 1 - s) * (0.5 - 0.38 * k); d[i] = s * Math.pow(1 - k, 3); } }
      return b;
    };
    if (!kept.has(ctx)) kept.set(ctx, { noise: hiss(), hall: room() });
    const { noise, hall: walls } = kept.get(ctx);
    const hall = node('Convolver', { buffer: walls }, node('Gain', { gain: 0.5 }, mix));
    const tone = node('BiquadFilter', { type: 'lowpass', frequency: world.bright, Q: 0.3 }, mix);
    const tune = node('Gain', { gain: 1 }, mix);
    tone.connect(hall); tune.connect(hall);

    const steady = []; // sources that run for as long as the engine does
    // Slow drift. Once per block is plenty, and much cheaper on a filter.
    const sway = (param, speed, depth) => { if ('automationRate' in param) param.automationRate = 'k-rate';
      const o = node('Oscillator', { frequency: speed }); o.connect(node('Gain', { gain: depth }, param)); steady.push([o, 0]); };
    const layer = (filter, gain, pan, speed, from) => {
      const amp = node('Gain', { gain }, node('StereoPanner', { pan }, mix)), f = node('BiquadFilter', filter, amp);
      steady.push([node('BufferSource', { buffer: noise, loop: true, playbackRate: speed }, f), from]);
      return { amp, f };
    };
    // Two seas at different speeds, so the waves never quite repeat.
    [[-0.45, 1, 0, 1], [0.45, 0.83, 4, 1.37]].forEach(([pan, speed, from, k]) => {
      const s = layer({ type: 'lowpass', frequency: world.surf, Q: 0.2 }, world.sea * 0.6, pan, speed, from);
      sway(s.amp.gain, world.swell * k, world.sea * 0.36); sway(s.f.frequency, world.swell * k, world.surf * 0.35);
    });
    if (world.wind) { const w = layer({ type: 'bandpass', frequency: 420, Q: 1.6 }, world.wind * 0.6, 0.2, 0.71, 2); sway(w.f.frequency, 0.053, 170); sway(w.amp.gain, 0.083, world.wind * 0.35); }
    if (world.rain) layer({ type: 'highpass', frequency: 2600, Q: 0.2 }, world.rain, -0.1, 1.13, 6);
    if (world.falls) { const w = layer({ type: 'bandpass', frequency: 1250, Q: 0.4 }, world.falls, 0.15, 1.21, 3); sway(w.f.frequency, 0.19, 260); sway(w.amp.gain, 0.31, world.falls * 0.18); }
    // Two lines sit a little to either side; otherwise there is one, in the middle.
    const sides = world.weave ? [-0.35, 0.35].map((pan) => node('StereoPanner', { pan }, tune)) : [tune];

    // ---------- voices ----------
    const voices = new Set();
    const busy = (t) => { let n = 0; voices.forEach((v) => { if (v.from <= t && v.to > t) n++; }); return n; };
    const sing = (type, pitch, detune, from, to, out) => {
      const o = node('Oscillator', { type, frequency: hz(pitch), detune }, out), v = { o, from, to };
      voices.add(v); o.start(from); o.stop(to);
      o.onended = () => { o.disconnect(); voices.delete(v); if (--out.uses === 0) out.disconnect(); };
      out.uses = (out.uses || 0) + 1;
    };
    const chord = (t, c) => c.forEach((p, i) => {
      if (busy(t) + 2 > VOICES) return;
      const g = node('Gain', { gain: 0 }, tone), end = t + world.every;
      g.gain.setValueAtTime(0, t); g.gain.linearRampToValueAtTime(world.pad * (i ? 1 : 1.25), t + 4.5);
      g.gain.setValueAtTime(world.pad * (i ? 1 : 1.25), end); g.gain.linearRampToValueAtTime(0, end + 5);
      sing('triangle', p, -5, t, end + 5.1, g); sing('sawtooth', p, 6, t, end + 5.1, g);
    });
    const pluck = (t, p, loud, side) => {
      if (busy(t) + 2 > VOICES) return;
      const g = node('Gain', { gain: 0 }, sides[side]), end = t + world.bell, soft = node('Gain', { gain: 0.16 }, g);
      g.gain.setValueAtTime(0, t); g.gain.linearRampToValueAtTime(world.tune * loud, t + 0.03); g.gain.exponentialRampToValueAtTime(0.0001, end);
      sing('sine', p, 0, t, end + 0.05, g); sing('triangle', p + 12, 3, t, end + 0.05, soft);
    };

    const rock = (t, p) => { // the accompaniment: one plain, softer tone
      if (busy(t) + 1 > VOICES) return;
      const g = node('Gain', { gain: 0 }, tune), end = t + world.bell;
      g.gain.setValueAtTime(0, t); g.gain.linearRampToValueAtTime(world.tune * 0.4, t + 0.06); g.gain.exponentialRampToValueAtTime(0.0001, end);
      sing('sine', p, 0, t, end + 0.05, g);
    };
    // The song as one list in time order; the tune starts a beat before the first bar.
    const events = [];
    if (world.song) {
      let at = 0; world.song.notes.forEach(([p, beats]) => { events.push({ at, p, tune: true }); at += beats; });
      world.song.rock.forEach((bar, i) => bar.forEach((p, k) => events.push({ at: 1 + i * 3 + k, p })));
      events.sort((a, b) => a.at - b.at);
      const whole = world.song.rock.length * 3; // the next verse begins on the last beat of this one
      events.forEach((e, i) => { e.wait = (i + 1 < events.length ? events[i + 1].at : whole) - e.at; });
    }

    let began = false, timer = 0, bar = 0, nextChord = 0, nextNote = 0, left = 0, step = 0, lead = 0;
    const [least, spread] = world.run || [2, 3]; // notes in a phrase: least, plus 0 to spread - 1
    const book = (until) => {
      const now = ctx.currentTime;
      if (nextChord < now) nextChord = now + 0.05; // after a stall, carry on; never catch up in a burst
      if (nextNote < now) nextNote = now + 0.3;
      while (nextChord < until) { chord(nextChord, world.chords[bar++ % world.chords.length]); nextChord += world.every; }
      while (world.song && nextNote < until) {
        const e = events[step++ % events.length];
        if (e.tune) pluck(nextNote, e.p, 0.85 + random() * 0.15, 0); else rock(nextNote, e.p);
        nextNote += e.wait * world.beat;
      }
      while (nextNote < until) {
        const S = world.scale;
        if (!left) { left = least + Math.floor(random() * spread); if (world.weave) lead = 1 - lead; step = Math.floor(random() * S.length); }
        const loud = 0.6 + random() * 0.4;
        pluck(nextNote, S[step], loud, lead);
        // The other line answers in mirror image, just as loud; they take turns to lead.
        if (world.weave) pluck(nextNote + world.beat / 2, S[S.length - 1 - step], loud, 1 - lead);
        const hop = 1 + Math.floor(random() * 2), d = random() < 0.5 ? -hop : hop;
        step = S[step + d] === undefined ? step - d : step + d;
        nextNote += --left ? world.beat * (random() < 0.3 ? 2 : 1) : world.gap[0] + random() * (world.gap[1] - world.gap[0]);
      }
    };
    // setTargetAtTime carries on from the present value, so a fade can turn
    // around halfway without a click.
    const fade = (to, s) => master.gain.setTargetAtTime(to, ctx.currentTime, Math.max(s, 0.01) / 4);
    return {
      start: (s = 2) => {
        if (!began) { began = true; steady.forEach(([n, from]) => (n.buffer ? n.start(0, from) : n.start())); nextNote = ctx.currentTime + 2.5; }
        if (offline) book(ctx.length / rate); else { clearInterval(timer); book(ctx.currentTime + AHEAD); timer = setInterval(() => book(ctx.currentTime + AHEAD), 250); }
        fade(1, s);
      },
      stop: (s = 0.4) => { clearInterval(timer); timer = 0; fade(0, s); },
      close: () => { clearInterval(timer); timer = 0; if (began) steady.forEach(([n]) => n.stop()); voices.forEach((v) => v.o.stop()); master.disconnect(); },
      stats: () => ({ voices: voices.size, sounding: busy(ctx.currentTime), steady: steady.length }),
    };
  };

  // ---------- the button ----------
  const btn = document.getElementById('sound');
  const pick = () => { const id = document.documentElement.dataset.world || ''; return Object.hasOwn(worlds, id) ? worlds[id] : null; };
  let world = pick();
  // Only on or off is remembered, in session storage.
  const recall = () => { try { const v = sessionStorage.getItem('sound'); return v === '1' || v === '0' ? v : ''; } catch (e) { return ''; } };
  const remember = (v) => { try { sessionStorage.setItem('sound', v); } catch (e) { /* storage blocked: just don't remember */ } };
  let ctx = null, engine = null, want = false, up = false, gone = false, resting = 0, rise = 0.7, made = 0;
  const running = () => !!ctx && ctx.state === 'running';
  const playing = () => want && up && running();
  const label = () => { const t = playing() ? 'Mute sound' : 'Play sound'; if (btn.textContent !== t) btn.textContent = t; };
  const quiet = (p) => { if (p && p.catch) p.catch(() => {}); }; // blocked or interrupted: the label already says so
  // iPhones can leave page sound silent unless it asks to play as media, as a
  // video would. Handed back when the sound stops, so other apps aren't affected.
  const session = (type) => { try { if (navigator.audioSession && navigator.audioSession.type !== type) navigator.audioSession.type = type; } catch (e) { /* not supported */ } };
  const open = () => {
    if (ctx) return;
    ctx = new AudioContext({ latencyHint: 'playback' }); made++;
    engine = createEngine(ctx, world);
    ctx.addEventListener('statechange', settle);
  };
  const giveUp = () => { want = up = false; clearTimeout(resting); if (ctx) { try { engine && engine.stop(0); quiet(ctx.close()); } catch (e) { /* already closed */ } } ctx = engine = null; session('auto'); btn.hidden = true; };
  // Bring what is playing in line with what is wanted. Safe to call at any
  // time: a suspend or resume that lands late ends up here again.
  const settle = () => {
    try {
      if (want && !document.hidden && !gone) {
        session('playback'); open(); clearTimeout(resting); resting = 0;
        if (!running()) { up = false; quiet(ctx.resume()); } else if (!up) { up = true; engine.start(rise); rise = 0.7; }
      } else if (running() && !resting) {
        if (up) engine.stop(0.4);
        up = false; resting = setTimeout(() => { resting = 0; if (ctx) quiet(ctx.suspend()); session('auto'); }, 520);
      } else if (!running()) session('auto');
      label();
    } catch (e) { console.error('sound:', e.message); giveUp(); }
  };

  if (btn && world && window.AudioContext) {
    btn.hidden = false;
    // Some browsers start waiting audio on the press itself. Go by what was
    // playing when the press began, so that press can't start and then mute.
    let held = null, lapse = 0;
    const press = (e) => { if (e.repeat && e.key === 'Enter') e.preventDefault(); // holding Enter is one press
      if (e.type === 'keydown' && (e.repeat || (e.key !== 'Enter' && e.key !== ' '))) return; clearTimeout(lapse); held = playing(); };
    const release = () => { clearTimeout(lapse); lapse = setTimeout(() => { held = null; }, 400); };
    btn.addEventListener('pointerdown', press); btn.addEventListener('keydown', press);
    ['pointerup', 'pointercancel', 'keyup'].forEach((n) => document.addEventListener(n, release));
    btn.addEventListener('click', () => {
      const was = held === null ? playing() : held; held = null;
      want = !was; if (want && !recall()) rise = 2;
      remember(want ? '1' : '0'); settle();
    });
    // Sound was on but the browser is holding it back: any gesture will do.
    const nudge = (e) => { if (want && !running() && !btn.contains(e.target)) settle(); };
    ['pointerup', 'touchend', 'click', 'keydown'].forEach((n) => document.addEventListener(n, nudge, { capture: true, passive: true }));
    document.addEventListener('visibilitychange', settle);
    window.addEventListener('pagehide', () => { gone = true; clearTimeout(resting); resting = 0; if (running()) { if (up) engine.stop(0.02); up = false; quiet(ctx.suspend()); } label(); });
    window.addEventListener('pageshow', (e) => { gone = false; if (e.persisted) { const v = recall(); if (v) want = v === '1'; } settle(); }); // it may have changed on another page
    // Another calculator, same page: fade from one scene's sound to the next.
    document.addEventListener('voyage', () => {
      const next = pick(); if (!next || next === world) return;
      world = next; if (!engine) return;
      try { const old = engine; old.stop(0.8); setTimeout(old.close, 1500); engine = createEngine(ctx, world); } catch (e) { console.error('sound:', e.message); giveUp(); return; }
      up = false; settle();
    });
    want = recall() === '1'; settle();
  }
  return { worlds, createEngine, stats: () => ({ contexts: made, state: ctx ? ctx.state : 'none', want, playing: playing(), ...(engine ? engine.stats() : {}) }) };
})();
