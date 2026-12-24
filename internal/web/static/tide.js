// An easter egg: five clicks on "Sea Level" bring in the tide, with a small boat
// on top. The next click or Esc sends it out again. It is only a picture between
// the scene and the words: it changes no number, takes no input and saves nothing.
//
// "Sea Level" links to the snapshot, so the tide follows the snapshot's result:
// the bigger the share of the paycheck left free, the higher the water.
(() => {
  'use strict';
  const host = document.getElementById('scene'), brand = document.querySelector('.brand'), motion = document.getElementById('motion');
  if (!host || !brand || !window.seaWorld) return;
  const CLICKS = 5, GAP = 2000, GRACE = 1000; // ms between clicks; ms in which extra clicks don't undo the fifth
  const RISE = 6, DRAIN = 2.2; // seconds
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const smooth = (t) => t * t * (3 - 2 * t);
  const still = () => !!motion && motion.getAttribute('aria-pressed') === 'true'; // paused, or reduced motion

  const canvas = document.createElement('canvas'), g = canvas.getContext('2d');
  if (!g) return;
  canvas.id = 'tide';
  let up = false, raf = 0, prev = 0, clock = 0, p = 0, height = 0, inner = null, goal = 0.5, drawn = '';

  // 0 (nothing left, or short) to 1 (half the paycheck or more is free).
  const share = () => {
    const el = document.querySelector('#results .results-inner');
    if (el === inner) return goal;
    inner = el; goal = 0.5; // a scene with no paycheck in it: a middling tide
    try {
      const steps = JSON.parse(el.dataset.scene).steps;
      if (steps && steps.length && steps[0].left > 0) goal = clamp(steps[steps.length - 1].left / steps[0].left / 0.5, 0, 1);
    } catch (e) { /* no scene */ }
    return goal;
  };

  const wave = (x, t, k) => Math.sin(x * 0.011 + t * 0.9 + k * 2.1) * 5 + Math.sin(x * 0.023 - t * 1.3 + k) * 2.5 + Math.sin(x * 0.005 + t * 0.4 + k * 4) * 4;
  const css = (c, a) => `rgba(${c.map((v) => Math.round(v * 255)).join(',')},${a})`;
  const SAIL = new Path2D('M21 3 L21 33 L5 33 C13 25 18 14 21 3Z'), JIB = new Path2D('M24 9 C31 17 36 25 37 33 L24 33Z'), HULL = new Path2D('M3 36 L41 36 C39 42 35 45 30 45 L13 45 C8 45 5 42 3 36Z');

  const paint = (w, h, y, fade) => {
    const d = Math.min(devicePixelRatio || 1, 1.5), W = Math.round(w * d), H = Math.round(h * d);
    if (canvas.width !== W || canvas.height !== H) { canvas.width = W; canvas.height = H; }
    g.setTransform(d, 0, 0, d, 0, 0); g.clearRect(0, 0, w, h); g.globalAlpha = fade;
    const { shal, deep } = window.seaWorld.worlds[host.dataset.world] || window.seaWorld.worlds.snapshot;
    const body = (k, lift, top, bottom) => {
      g.beginPath(); g.moveTo(0, h);
      for (let x = 0; x <= w + 8; x += 8) g.lineTo(x, y - lift + wave(x, clock, k));
      g.lineTo(w + 8, h); g.closePath();
      const f = g.createLinearGradient(0, y - 12, 0, h); f.addColorStop(0, css(shal, top)); f.addColorStop(1, css(deep, bottom));
      g.fillStyle = f; g.fill();
    };
    body(1, 9, 0.35, 0.2);
    // The boat drifts on the right, clear of the headline, and leans with the water.
    const x = w * (0.76 + 0.13 * Math.sin(clock * 0.16)), lean = Math.atan((wave(x + 14, clock, 0) - wave(x - 14, clock, 0)) / 28);
    g.save(); g.translate(x, y + wave(x, clock, 0) + 4); g.rotate(lean); g.scale(1.25, 1.25); g.translate(-22, -42);
    [[SAIL, '#fffaf0'], [JIB, '#ffe0a0'], [HULL, '#b4382a']].forEach(([path, c]) => { g.fillStyle = c; g.fill(path); });
    g.restore();
    body(0, 0, 0.72, 0.9);
    g.beginPath(); // foam
    for (let q = 0; q <= w + 8; q += 8) g.lineTo(q, y + wave(q, clock, 0));
    g.lineWidth = 2; g.strokeStyle = 'rgba(255,255,255,.6)'; g.stroke();
    for (let i = 0; i < 26; i++) { // bubbles
      const deepest = h - y, r = 1 + (i % 4) * 0.8, rise = (clock * (0.03 + (i % 5) * 0.008) + i * 0.137) % 1;
      g.beginPath(); g.arc(((i * 0.381966) % 1) * w + Math.sin(clock + i) * 6, h - rise * (deepest - 14), r, 0, 7);
      g.strokeStyle = `rgba(255,255,255,${(0.4 * Math.sin(Math.PI * rise)).toFixed(3)})`; g.lineWidth = 1; g.stroke();
    }
    g.globalAlpha = 1;
  };

  const frame = (ms) => {
    raf = 0;
    const dt = clamp((ms - prev) / 1000, 0, 0.05), calm = still(); prev = ms;
    const to = 0.35 + 0.65 * share();
    if (calm) { p = up ? 1 : 0; height = to; } else {
      clock += dt; p = clamp(p + (up ? dt / RISE : -dt / DRAIN), 0, 1);
      height += (to - height) * (1 - Math.exp(-dt * 3)); // the result changed: ease to its level
    }
    if (!up && p === 0) { canvas.remove(); drawn = ''; return; }
    // From the scene's own waterline up to, at most, the gap under the words "Sea Level".
    const w = host.clientWidth, h = host.clientHeight, sea = window.seaLevel ? window.seaLevel.stats().water : h * 0.7;
    const y = sea - (sea - 58) * height * smooth(p), now = [w, h, y, host.dataset.world, devicePixelRatio].join();
    if (!calm || now !== drawn) { paint(w, h, y, clamp(p * 8, 0, 1)); drawn = now; }
    raf = requestAnimationFrame(frame);
  };
  const flood = () => {
    up = true; inner = null;
    if (!canvas.isConnected) { height = 0.35 + 0.65 * share(); host.append(canvas); }
    if (!raf) { prev = performance.now(); raf = requestAnimationFrame(frame); }
  };

  let clicks = 0, at = -1e9, began = -1e9;
  document.addEventListener('click', (e) => {
    const t = performance.now(), plain = !(e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey);
    const name = plain && e.target instanceof Element && !!e.target.closest('.brand');
    if (up) {
      if (name && t - began < GRACE) { e.preventDefault(); return; }
      up = false; clicks = 0; return; // and the click still does its own job
    }
    if (!name) { clicks = 0; return; }
    clicks = t - at < GAP ? clicks + 1 : 1; at = t;
    if (clicks > 1) e.preventDefault(); // the first click is already on its way to the snapshot
    if (clicks === CLICKS) { clicks = 0; began = t; flood(); }
  }, true);
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') up = false; });
  document.addEventListener('castoff', () => { up = false; }); // Back, to another calculator
})();
