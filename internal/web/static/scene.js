// The scene director. It takes the engine's series (data-scene), eases the
// landscape from the old numbers to the new ones, sails the boat and pins the
// labels. It never computes a financial value: it only scales and draws.
window.seaLevel = (() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const host = $('scene'), plot = $('plot'), labels = $('labels'), boat = $('boat'), readout = $('readout'), scrub = $('scrub'), motionBtn = $('motion');
  if (!host || !window.seaWorld) return null;
  const { worlds, vert, frag, dotVert, dotFrag } = window.seaWorld;
  let world = worlds[host.dataset.world] || worlds.debts;
  const HUES = ['#ffffff', '#5fb0ff', '#ff8f55', '#2fd6b0', '#f4b740', '#ff7fb0', '#5ad06a', '#b8a8ff', '#ff8b86'];
  const rgb = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16) / 255);
  const KIND = { falls: 0, range: 1, mirage: 2, currents: 3, swell: 4, light: 5 };
  const COLS = 1024, ROWS = 12, GHOST = 9;
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const ease = (t) => 1 - Math.pow(1 - clamp(t, 0, 1), 3);
  const mix = (a, b, t) => a + (b - a) * t;
  const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const usd = (v, cents) => (v < 0 && Math.round(Math.abs(v) * (cents ? 100 : 1)) ? '\u2212$' : '$') +
    Math.abs(v).toLocaleString('en-US', cents ? { minimumFractionDigits: 2, maximumFractionDigits: 2 } : { maximumFractionDigits: 0 });
  const short = (v) => { const a = Math.abs(v), s = v < 0 ? '\u2212$' : '$';
    return s + (a >= 1e6 ? +(a / 1e6).toFixed(2) + 'M' : a >= 1e3 ? +(a / 1e3).toFixed(1) + 'k' : String(+a.toFixed(0))); };

  // ---------- state ----------
  let scene = null, kind = 0;
  const now = new Float32Array(COLS * ROWS), from = new Float32Array(COLS * ROWS), to = new Float32Array(COLS * ROWS), px = new Float32Array(COLS * ROWS);
  const range = { lo: 0, hi: 1, fromLo: 0, fromHi: 1, toLo: 0, toHi: 1 };
  const geo = { w: 1, h: 1, x0: 0, x1: 1, water: 1, scale: 1, high: 1, floor: 1 };
  let morphAt = -1e9, revealAt = -1, dirty = true, rows = 0;
  let boatX = 0, boatTo = 0, idx = 0, steered = false, sailFrom = 0;
  const calm = matchMedia('(prefers-reduced-motion: reduce)');
  const still = (v) => { try { if (v) sessionStorage.setItem('still', v); return sessionStorage.getItem('still'); } catch (e) { return null; } }; // storage may be blocked
  let paused = calm.matches || still() === '1';

  const last = () => scene.at[scene.at.length - 1] || 1;
  // t: 0–1 across the plot for sample i. Terraces are read at their middle.
  const tOf = (i) => (scene.axis === 'step' ? (i + 0.5) / scene.steps.length : scene.at[i] / last());
  const xOf = (t) => geo.x0 + t * (geo.x1 - geo.x0);
  const val = (row, t) => { const u = clamp(t, 0, 1) * (COLS - 1), k = Math.floor(u), r = row * COLS; return mix(px[r + k], px[r + Math.min(k + 1, COLS - 1)], u - k); };

  // ---------- numbers to landscape ----------
  const spread = (row, v, base) => { // resample a series across the columns
    const at = scene.at, n = at.length - 1, end = last();
    for (let c = 0, i = 0; c < COLS; c++) {
      const m = (c / (COLS - 1)) * end;
      while (i < n - 1 && at[i + 1] <= m) i++;
      const a = at[i], b = at[Math.min(i + 1, n)];
      const y = b > a ? mix(v[i], v[Math.min(i + 1, n)], clamp((m - a) / (b - a), 0, 1)) : v[i];
      to[row * COLS + c] = y + (base >= 0 ? to[base * COLS + c] : 0);
    }
  };
  const shape = () => {
    to.fill(0); rows = 0;
    let lo = 0, hi = 0;
    if (scene.axis === 'step') {
      const n = scene.steps.length;
      for (let c = 0; c < COLS; c++) {
        const s = Math.min(Math.floor((c / (COLS - 1)) * n), n - 1), left = scene.steps[s].left;
        to[c] = scene.steps[s].sea ? Math.min(0, left) : left;
      }
      rows = 1;
      scene.steps.forEach((s) => { lo = Math.min(lo, s.left); hi = Math.max(hi, s.left); });
    } else {
      let top = -1;
      scene.series.forEach((s) => {
        if (s.role === 'land' || s.role === 'line') { s.row = rows; spread(rows, s.v, s.stack ? top : -1); if (s.stack) top = rows; rows++; }
        if (s.role === 'ghost') { s.row = GHOST; spread(GHOST, s.v, s.stack ? top : -1); }
        if (s.role === 'level') hi = Math.max(hi, s.v[0]);
      });
      for (let i = 0; i < COLS * (GHOST + 1); i++) { lo = Math.min(lo, to[i]); hi = Math.max(hi, to[i]); }
    }
    if (hi - lo < 1) hi = lo + 1;
    // Hold the scale while the numbers move a little, so a change looks like a
    // change in the land and not in the ruler.
    const same = range.toHi > 1 && hi <= range.toHi && hi > range.toHi * 0.55 && lo >= range.toLo && lo > range.toLo * 1.8 - 1 && revealAt > 0;
    range.fromLo = range.lo; range.fromHi = range.hi;
    if (!same) { range.toLo = lo; range.toHi = hi; }
  };

  const measure = () => {
    const a = host.getBoundingClientRect(), b = plot.getBoundingClientRect(), phone = a.width < 700;
    geo.w = a.width; geo.h = a.height;
    const edge = phone ? 14 : 20, axis = phone ? 44 : 58;
    geo.x0 = b.left - a.left + (scene && scene.axis === 'step' ? 0 : edge + (phone ? 0 : kind === 1 ? 104 : 6)); geo.x1 = b.right - a.left - (scene && scene.axis === 'step' ? 0 : axis);
    geo.floor = b.bottom - a.top - 92; geo.top = b.top - a.top + (kind === 0 ? 52 : 34);
  };
  const project = (t) => { // dollars to pixels, including the opening rise
    const k = ease((t - morphAt) / 650), r = revealAt < 0 ? 0 : paused ? 1 : clamp((t - revealAt) / 2600, 0, 1);
    for (let i = 0; i < now.length; i++) now[i] = from[i] + (to[i] - from[i]) * k;
    range.lo = mix(range.fromLo, range.toLo, k); range.hi = mix(range.fromHi, range.toHi, k);
    geo.scale = (geo.floor - geo.top) / (range.hi - range.lo);
    geo.water = geo.floor + range.lo * geo.scale; geo.high = range.hi * geo.scale;
    geo.split = range.toLo < -0.5; geo.front = kind === 3 ? Math.min(xOf(r * 1.04), geo.x1 + 0.5) : 1e5;
    for (let c = 0; c < COLS; c++) {
      const g = kind === 3 ? 1 : ease(r * 1.9 - (c / COLS) * 0.9);
      for (let q = 0; q < ROWS; q++) px[q * COLS + c] = now[q * COLS + c] * geo.scale * g;
    }
    return k < 1 || r < 1;
  };

  // ---------- GPU ----------
  const glc = $('gl'), ink = $('ink'), g2 = ink.getContext('2d');
  const gl = glc.getContext('webgl2', { alpha: false, antialias: false, powerPreference: 'high-performance' });
  let prog, U = {}, dots, quad, dotBuf, dataTex, quality = 1, ok = false;
  const build = (v, f) => {
    const p = gl.createProgram();
    [[gl.VERTEX_SHADER, v], [gl.FRAGMENT_SHADER, f]].forEach(([t, src]) => {
      const s = gl.createShader(t); gl.shaderSource(s, src); gl.compileShader(s);
      if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(s) || 'shader');
      gl.attachShader(p, s);
    });
    gl.linkProgram(p);
    if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(p) || 'link');
    return p;
  };
  const initGL = () => {
    prog = build(vert, frag); dots = build(dotVert, dotFrag); U = {};
    for (let i = 0, n = gl.getProgramParameter(prog, gl.ACTIVE_UNIFORMS); i < n; i++) { const nm = gl.getActiveUniform(prog, i).name; U[nm.replace('[0]', '')] = gl.getUniformLocation(prog, nm); }
    quad = gl.createBuffer(); gl.bindBuffer(gl.ARRAY_BUFFER, quad); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
    dotBuf = gl.createBuffer();
    const noise = new Uint8Array(256 * 256 * 4); let s = 1234567;
    for (let i = 0; i < noise.length; i++) { s = (Math.imul(s, 1664525) + 1013904223) >>> 0; noise[i] = s >>> 24; }
    const tex = (unit, filter, wrap) => { const t = gl.createTexture(); gl.activeTexture(gl.TEXTURE0 + unit); gl.bindTexture(gl.TEXTURE_2D, t);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, filter); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, filter);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, wrap); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, wrap); return t; };
    tex(0, gl.LINEAR, gl.REPEAT); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, 256, 256, 0, gl.RGBA, gl.UNSIGNED_BYTE, noise);
    dataTex = tex(1, gl.NEAREST, gl.CLAMP_TO_EDGE); gl.texImage2D(gl.TEXTURE_2D, 0, gl.R32F, COLS, ROWS, 0, gl.RED, gl.FLOAT, px);
    ok = true;
  };
  const lost = () => { ok = false; document.documentElement.classList.add('no-gl'); };
  if (gl) {
    try { initGL(); } catch (e) { console.error('scene:', e.message); lost(); }
    glc.addEventListener('webglcontextlost', (e) => { e.preventDefault(); lost(); });
    glc.addEventListener('webglcontextrestored', () => { document.documentElement.classList.remove('no-gl'); initGL(); dirty = true; });
  } else lost();

  const mark = (k) => (scene.marks || []).find((m) => m.kind === k);
  const sunAt = () => {
    const m = mark('sun') || mark('moon');
    if (m) { const t = m.x / last(), top = Math.max(0, val(GHOST, t), kind === 1 || kind === 3 ? Math.max(val(Math.max(rows - 1, 0), t), val(0, t)) : 0);
      // stay clear of the headline, which sits just above the plot
      return [xOf(t), Math.min(world.moon ? Math.max(top + 78, geo.high * 0.8) : top + 58, geo.water - geo.top - 34)]; }
    return [mix(geo.x0, geo.x1, world.sunX), Math.max(60, (geo.floor - geo.top) * world.sunY)];
  };
  const draw = (t) => {
    const s = quality * Math.min(devicePixelRatio || 1, 1.5), w = Math.round(geo.w * s), h = Math.round(geo.h * s);
    if (glc.width !== w || glc.height !== h) { glc.width = w; glc.height = h; }
    gl.viewport(0, 0, w, h); gl.disable(gl.BLEND); gl.useProgram(prog);
    gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, dataTex);
    if (dirty) gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, COLS, ROWS, gl.RED, gl.FLOAT, px);
    const f = (n, v) => U[n] && gl.uniform1f(U[n], v), v3 = (n, v) => U[n] && gl.uniform3fv(U[n], v);
    gl.uniform1i(U.uNoise, 0); gl.uniform1i(U.uData, 1); gl.uniform1i(U.uKind, kind); gl.uniform1i(U.uN, rows);
    gl.uniform2f(U.uRes, geo.w, geo.h); f('uPx', 1 / s); f('uWater', geo.h - geo.water); f('uT', t); f('uSplit', geo.split ? 1 : 0);
    gl.uniform4f(U.uPlot, geo.x0, geo.x1, geo.floor - geo.top, geo.front);
    gl.uniform2f(U.uSun, ...sunAt());
    const tw = mark('tower'); gl.uniform2f(U.uTower, tw ? xOf(tw.x / last()) : -999, tw ? val(0, tw.x / last()) : 0);
    v3('cZen', world.zen); v3('cMid', world.mid); v3('cHor', world.hor); v3('cSun', world.sun); v3('cDeep', world.deep); v3('cShal', world.shal);
    v3('cRock', world.rock); v3('cGreen', world.green); v3('cSnow', world.snow);
    f('uStars', world.stars); f('uCloud', world.cloud); f('uRain', world.rain); f('uMoon', world.moon); f('uPower', world.power);
    const tint = new Float32Array(27).fill(1);
    (scene.series || []).forEach((q) => { if (q.row !== undefined) tint.set(rgb(HUES[q.color]), (q.row === GHOST ? 8 : q.row) * 3); });
    gl.uniform3fv(U.uTint, tint);
    gl.bindBuffer(gl.ARRAY_BUFFER, quad); const a = gl.getAttribLocation(prog, 'a'); gl.enableVertexAttribArray(a); gl.vertexAttribPointer(a, 2, gl.FLOAT, false, 0, 0);
    gl.drawArrays(gl.TRIANGLES, 0, 3); gl.disableVertexAttribArray(a);
    sparks(t, s);
  };

  // ---------- drops, spray and sparks ----------
  const live = [], buf = new Float32Array(420 * 8); let tick = 0;
  const born = () => {
    if (kind === 0) return { t: Math.random() * 0.02, y: 2 + Math.random() * 7, v: 0.055 + Math.random() * 0.03, seg: 0, life: 1, vy: 0 };
    if (kind === 3) return { row: Math.random() * rows | 0, t: Math.random(), y: (Math.random() - 0.5) * 16, v: 0.03 + Math.random() * 0.05, life: 1, ph: Math.random() * 6 };
    if (kind === 4) return { t: 0.35 + Math.random() * 0.65, y: 0, v: 0.02 + Math.random() * 0.05, vy: 18 + Math.random() * 46, life: 1, row: rows - 1 };
    if (kind === 2) return { t: 0.2 + Math.random() * 0.8, y: Math.random(), v: 0.004, life: 1, ph: Math.random() * 6 };
    return { t: Math.random(), y: 0, life: 1, v: 0, ph: Math.random() * 6 };
  };
  const sparks = (t, s) => {
    const dt = clamp(t - tick, 0, 0.05); tick = t;
    const want = kind === 0 ? 260 : kind === 3 ? 170 : kind === 4 ? 150 : kind === 2 ? 60 : 0;
    if (!want || (revealAt > 0 && !rows)) return;
    if (live.length < want && Math.random() < 0.7) live.push(born());
    let n = 0;
    const put = (x, y, size, c, a) => { if (n < 420) buf.set([x, y, size, s, c[0], c[1], c[2], a], n++ * 8); };
    for (let i = live.length - 1; i >= 0; i--) {
      const p = live[i];
      if (kind === 0) {
        // Each drop is money. At a ledge it is spent with exactly that bill's
        // share of what was left, so the share that reaches the sea is real.
        const N = scene.steps.length, seg = Math.min(Math.floor(p.t * N), N - 1);
        if (seg > p.seg) {
          const st = scene.steps[seg], before = scene.steps[p.seg];
          if (!p.spent && st && before && before.left > 0 && Math.random() < st.amount / before.left) { p.spent = st.color; }
          p.seg = seg; p.fall = true;
        }
        const ground_ = val(0, p.t) + p.y;
        if (p.h === undefined) p.h = ground_;
        if (p.h > ground_ + 1) { p.vy += 620 * dt; p.h = Math.max(ground_, p.h - p.vy * dt); p.t += p.v * dt * 0.35; } else { p.h = ground_; p.vy = 0; p.t += p.v * dt; }
        if (p.spent) p.life -= dt * 0.9; else if (seg === N - 1) p.life -= dt * 0.6;
        put(xOf(p.t), p.h, p.spent ? 9 : 7, p.spent ? rgb(HUES[p.spent]) : [1, 0.86, 0.5], clamp(p.life, 0, 1) * (p.spent ? 0.95 : 0.8));
        if (p.life <= 0 || p.t > 1) live.splice(i, 1);
      } else if (kind === 3) {
        p.t += p.v * dt; const x = xOf(p.t);
        const y = val(p.row, p.t) + p.y + Math.sin(t * 2 + p.ph) * 3, q = scene.series.find((z) => z.row === p.row);
        if (x < geo.front && q) put(x, y, 5 + 3 * Math.sin(p.ph), rgb(HUES[q.color]), 0.75 * Math.sin(Math.PI * clamp(p.t, 0, 1)));
        if (p.t > 1) live.splice(i, 1);
      } else if (kind === 4) {
        const top = val(p.row, p.t); if (p.h === undefined) { p.h = top; if (top < 40 || Math.random() > top / (geo.high || 1)) { live.splice(i, 1); continue; } }
        p.t += p.v * dt; p.vy -= 60 * dt; p.h += p.vy * dt; p.life -= dt * 0.75;
        put(xOf(p.t), p.h, 5, [1, 0.97, 0.9], clamp(p.life, 0, 1) * 0.55);
        if (p.life <= 0) live.splice(i, 1);
      } else {
        const base = val(rows - 1, p.t), gap = val(GHOST, p.t) - base; p.y += dt * 0.13;
        if (gap > 8) put(xOf(p.t) + Math.sin(t + p.ph) * 6, base + p.y * gap, 6, rgb(HUES[2]), 0.7 * Math.sin(Math.PI * clamp(p.y, 0, 1)));
        if (p.y > 1) live.splice(i, 1);
      }
    }
    if (!n) return;
    gl.useProgram(dots); gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE);
    gl.uniform3f(gl.getUniformLocation(dots, 'uView'), geo.w, geo.h, geo.h - geo.water);
    gl.bindBuffer(gl.ARRAY_BUFFER, dotBuf); gl.bufferData(gl.ARRAY_BUFFER, buf.subarray(0, n * 8), gl.DYNAMIC_DRAW);
    const A = gl.getAttribLocation(dots, 'a'), B = gl.getAttribLocation(dots, 'b');
    gl.enableVertexAttribArray(A); gl.enableVertexAttribArray(B);
    gl.vertexAttribPointer(A, 4, gl.FLOAT, false, 32, 0); gl.vertexAttribPointer(B, 4, gl.FLOAT, false, 32, 16);
    gl.drawArrays(gl.POINTS, 0, n); gl.disableVertexAttribArray(A); gl.disableVertexAttribArray(B);
  };

  // ---------- fine lines, at full resolution ----------
  const lines = () => {
    const d = devicePixelRatio || 1, w = Math.round(geo.w * d), h = Math.round(geo.h * d);
    if (ink.width !== w || ink.height !== h) { ink.width = w; ink.height = h; }
    g2.setTransform(d, 0, 0, d, 0, 0); g2.clearRect(0, 0, geo.w, geo.h); g2.lineJoin = 'round';
    const trace = (row, color, width, dash, min) => {
      g2.beginPath(); let on = false;
      for (let c = 0; c < COLS; c += 2) {
        const y = px[row * COLS + c], x = xOf(c / (COLS - 1));
        if (x > geo.front || (min && y < 0.8)) { if (on && min) g2.lineTo(x, geo.water); on = false; if (min) break; continue; }
        if (on) g2.lineTo(x, geo.water - y); else g2.moveTo(x, geo.water - y); on = true;
      }
      g2.setLineDash(dash || []); g2.lineWidth = width; g2.strokeStyle = color; g2.stroke(); g2.setLineDash([]);
    };
    const flat = !ok; // without WebGL the same shapes are drawn as plain silhouettes
    (scene.series || []).forEach((s) => {
      if (s.role === 'level') { const y = geo.water - s.v[0] * geo.scale; g2.beginPath(); g2.moveTo(geo.x0, y); g2.lineTo(geo.x1, y); g2.lineWidth = s.color === 1 ? 2 : 1; g2.strokeStyle = s.color === 1 ? 'rgba(255,238,190,.95)' : 'rgba(255,255,255,.4)'; g2.stroke(); }
      if (s.row === undefined) return;
      if (s.role === 'ghost') trace(s.row, 'rgba(255,255,255,.8)', 1.5, [6, 5], true);
      else if (kind !== 4 || flat) trace(s.row, HUES[s.color], kind === 3 ? 2.5 : 2, null, kind !== 3);
    });
    if (scene.axis === 'step' && flat) trace(0, '#fff', 2);
    if (scene.axis !== 'step') { // the reading line, from the boat up to the top shape
      const x = xOf(boatX); let hi = 0, lo = 0; const pts = [];
      (scene.series || []).forEach((s) => { if (s.row !== undefined) { const y = val(s.row, boatX); hi = Math.max(hi, y); lo = Math.min(lo, y); pts.push([y, HUES[s.color], s.role]); } });
      g2.beginPath(); g2.moveTo(x, geo.water - lo); g2.lineTo(x, geo.water - hi); g2.lineWidth = 1; g2.strokeStyle = 'rgba(255,255,255,.75)'; g2.stroke();
      if (x <= geo.front) pts.forEach(([y, c]) => { if (Math.abs(y) < 1.5) return; g2.beginPath(); g2.arc(x, geo.water - y, 5, 0, 7); g2.fillStyle = c; g2.fill(); g2.lineWidth = 2; g2.strokeStyle = '#fff'; g2.stroke(); });
    }
  };

  // ---------- labels ----------
  let tags = [];
  const dateOf = (m) => { const k = scene.month - 1 + m; return MON[k % 12] + ' ' + (scene.year + Math.floor(k / 12)); };
  const tag = (cls, text, sub, where) => { // user text only ever goes in as text
    const el = document.createElement('div'); el.className = 'tag ' + cls;
    const a = document.createElement('span'); a.textContent = text; el.append(a);
    if (sub) { const b = document.createElement('small'); b.textContent = sub; el.append(b); }
    labels.append(el); tags.push({ el, where, w: 0, h: 0 });
  };
  const nice = (v) => { const p = Math.pow(10, Math.floor(Math.log10(v))), n = v / p; return (n >= 5 ? 5 : n >= 2.5 ? 2.5 : n >= 2 ? 2 : 1) * p; };
  const label = () => {
    labels.replaceChildren(); tags = [];
    const phone = geo.w < 700;
    (scene.marks || []).forEach((m) => {
      const t = m.x / last();
      tag('mark ' + m.kind, m.label, m.sub, () => {
        const y = m.kind === 'sun' ? sunAt()[1] + 40 : m.kind === 'moon' ? sunAt()[1] + 40 : m.kind === 'tower' ? val(0, t) + 78 : m.kind === 'shore' ? Math.max(val(GHOST, t), 0) + (phone ? 50 : 14) : m.y * geo.scale + (m.y < 0 ? 4 : 26);
        return m.kind === 'dot' ? [xOf(t) + (m.y < 0 ? 14 : -8), y, m.y < 0 ? 0 : 1] : [xOf(t), y, 0.5];
      });
    });
    if (scene.axis === 'step') scene.steps.forEach((s, i) => {
      const t = tOf(i), wide = (geo.x1 - geo.x0) / scene.steps.length;
      if (wide < 84 && i && !s.sea) return;
      tag('step' + (s.sea ? ' sea' : ''), i && !s.sea ? '\u2212' + usd(s.amount) : usd(s.left), s.sea ? (s.left < 0 ? 'short each month' : 'free each month') : s.label, () => [xOf(t) + (i && !s.sea ? 8 : 0), s.sea ? (s.left < 0 ? -40 : Math.max(84, s.left * geo.scale * 0.55)) : val(0, t) + 24, 0.5]);
      tags[tags.length - 1].el.style.maxWidth = Math.max(80, wide - 12) + 'px';
    });
    (scene.series || []).forEach((s) => {
      if (s.row === undefined) return;
      tag('name ' + s.role, s.name, '', () => {
        if (s.role === 'line') { const t = phone ? 0.5 : kind === 3 && !world.moon ? 0.84 : 0.6, y = val(s.row, t), other = scene.series.find((o) => o.role === 'line' && o !== s), up = !other || y >= val(other.row, t); return [xOf(t), y + (up ? 24 : -24), 0.5, xOf(t) > geo.front]; }
        const below = s.stack ? s.row === GHOST ? rows - 1 : s.row - 1 : kind === 1 || kind === 4 ? s.row - 1 : -1;
        let best = [0, 0, 0]; // where this band is thickest
        for (let k = 0; k <= 24; k++) { const t = kind === 1 ? 0.01 + k * 0.022 : 0.42 + k * 0.022; const b = below >= 0 ? val(below, t) : 0, h = val(s.row, t) - Math.max(b, 0); if (h > best[0] + 0.5) best = [h, t, b]; }
        if (s.role === 'ghost' && kind === 1) { const t = clamp((mark('sun') ? mark('sun').x / last() : 0.5) * 0.62, 0.2, 0.6), y = val(GHOST, t); return [xOf(t), y + 16, 0, y < 12]; }
        const t = clamp(best[1], 0.02, 0.9);
        if (kind === 1 && !phone) { const b = below >= 0 ? val(below, 0) : 0, th = val(s.row, 0) - Math.max(b, 0); return [xOf(0) - 116, b + th * 0.5, 0, th < 15]; }
        return [xOf(t) + (kind === 1 ? 10 : 0), best[2] + best[0] * 0.5, kind === 1 ? 0 : 0.5, best[0] < 22];
      });
    });
    if (scene.axis !== 'step') {
      const step = nice((range.toHi - range.toLo) / 2.6);
      for (let v = Math.ceil(range.toLo / step) * step; v <= range.toHi; v += step) tag('ytick', short(v), '', () => [geo.x1 + 10, v * geo.scale, 0]);
      if (kind === 1 && !phone) tag('xtick', 'Today', '', () => [xOf(0), 1e9, 0.5]);
      const end = last(), room = Math.max(2, Math.floor((geo.x1 - geo.x0) / 76)), years = end / 12, by = [1, 2, 5, 10, 20].find((b) => years / b <= room) || 20;
      for (let m = 0; m <= end; m++) {
        const isAge = scene.axis === 'age', y = isAge ? scene.age + m / 12 : scene.year + (scene.month - 1 + m) / 12;
        if (Number.isInteger(+y.toFixed(6)) && Math.round(y) % by === 0) tag('xtick', String(Math.round(y)), '', () => [xOf(m / end), 1e9, 0.5]);
      }
      (scene.series || []).filter((s) => s.role === 'level').forEach((s) => tag('level' + (s.color === 1 ? ' target' : ''), s.name + ' ' + usd(s.v[0]), '', () => [geo.x0 + 4, s.v[0] * geo.scale + 13, 0]));
    }
    if (scene.axis === 'step' ? !scene.steps.length : !scene.series.length) { labels.replaceChildren(); tags = []; } // open sea, nothing to measure
    tags.forEach((t) => { t.w = t.el.offsetWidth; t.h = t.el.offsetHeight; });
    host.dataset.ready = '1';
  };
  const place = () => {
    const taken = [], ox = plot.offsetLeft, oy = plot.offsetTop;
    tags.forEach((g) => {
      let [x, y, anchor, hide] = g.where();
      const tick = y > 1e8, cx = clamp(x - g.w * anchor, 6, geo.w - g.w - 6);
      let top = tick ? geo.water + 9 : Math.max(geo.water - y - g.h / 2, oy + 2), fits = false;
      for (let k = 0; k < 6 && !hide && !fits; k++) {
        fits = !taken.some((r) => cx < r[2] + 6 && cx + g.w + 6 > r[0] && top < r[3] && top + g.h > r[1]);
        if (!fits) { if (tick || /ytick|name land/.test(g.el.className)) break; top -= g.h * 0.6; if (geo.w < 700 && top < oy) break; } // never climb into the headline
      }
      g.el.style.visibility = fits ? 'visible' : 'hidden';
      if (fits) { taken.push([cx, top, cx + g.w, top + g.h]); g.el.style.transform = `translate(${(cx - ox).toFixed(1)}px,${(top - oy).toFixed(1)}px)`; }
    });
  };

  const read = () => {
    const i = idx, out = [];
    let title;
    if (scene.axis === 'step') {
      const s = scene.steps[i]; title = s.label;
      if (i && !s.sea) out.push([usd(s.amount, true), 'goes here', HUES[s.color]]);
      out.push([usd(s.left, true), s.sea ? (s.left < 0 ? 'under water: your bills are bigger than your pay' : 'reaches the sea each month') : i ? 'left' : 'a month to start', '#fff']);
    } else {
      const m = scene.at[i];
      title = scene.axis === 'age' ? 'Age ' + (scene.age + Math.floor(m / 12)) : m ? dateOf(m) : 'Today';
      const show = scene.series.filter((s) => s.role === 'read').concat(scene.series.filter((s) => s.role !== 'read' && s.role !== 'level' && !(kind === 1 && s.stack)));
      show.forEach((s) => out.push([usd(s.v[i]), s.name, HUES[s.color]]));
    }
    readout.replaceChildren();
    const h = document.createElement('p'); h.className = 'when'; h.textContent = title + (scene.unit || ''); readout.append(h);
    const ul = document.createElement('div'); ul.className = 'vals';
    out.forEach(([v, n, c]) => { const r = document.createElement('p'), b = document.createElement('b'), k = document.createElement('i'), e = document.createElement('span'); k.style.background = c; b.textContent = v; e.textContent = n; r.append(k, b, e); ul.append(r); });
    readout.append(ul);
    scrub.setAttribute('aria-valuetext', title + ': ' + out.map(([v, n]) => v + ' ' + n).join(', '));
    readW = readout.offsetWidth;
  };
  let readW = 0;
  const steer = (i, byHand) => {
    i = clamp(i, 0, scene.at.length - 1);
    if (byHand !== undefined) steered = byHand;
    boatTo = tOf(i); if (i !== idx || !readout.childNodes.length) { idx = i; scrub.value = i; read(); } dirty = true;
  };
  const focusIdx = () => { let b = 0; scene.at.forEach((m, i) => { if (Math.abs(m - scene.focus) < Math.abs(scene.at[b] - scene.focus)) b = i; }); return b; };

  // ---------- the loop ----------
  let raf = 0, seen = true, clock = 0, prevT = 0, slow = 0, count = 0, wait = 0;
  const frame = (ms) => {
    raf = 0;
    if (!scene || !seen || document.hidden) return;
    const dt = Math.min((ms - prevT) / 1000, 0.05), gap = ms - prevT; prevT = ms;
    if (!paused) clock += dt;
    const moving = project(ms); if (moving) dirty = true;
    // The boat: a long first voyage, then it follows your hand.
    const before = boatX;
    if (paused) boatX = boatTo;
    else if (!steered && ms - revealAt < 3600) { const k = clamp((ms - revealAt - 300) / 3300, 0, 1); boatX = mix(sailFrom, boatTo, k * k * (3 - 2 * k)); dirty = true; } else boatX += (boatTo - boatX) * (1 - Math.exp(-dt * 7));
    if (Math.abs(boatTo - boatX) < 0.0004) boatX = boatTo;
    if (before !== boatX) dirty = true;
    if (ok && (!paused || dirty)) draw(clock);
    if (dirty) { lines(); place(); }
    const bx = xOf(boatX) - plot.offsetLeft, tilt = clamp((boatX - before) * 900, -9, 9) + (paused ? 0 : Math.sin(clock * 1.7) * 2.6);
    boat.style.transform = `translate(${bx.toFixed(1)}px,${(geo.water - plot.offsetTop + (paused ? 0 : Math.sin(clock * 1.3) * 1.6)).toFixed(1)}px) rotate(${tilt.toFixed(2)}deg)`;
    scrub.style.transform = `translateY(${geo.water - plot.offsetTop - 34}px)`;
    readout.style.transform = `translateX(${clamp(bx - readW / 2, 0, Math.max(0, plot.offsetWidth - readW)).toFixed(1)}px)`;
    dirty = false;
    // Trade sharpness for smoothness on slower GPUs, once things have settled.
    if (!paused && ms > wait && gap < 400) { slow += gap; if (++count === 40) { const avg = slow / 40; if (avg > 24 && quality > 0.5) { quality = Math.max(0.5, quality * 0.84); wait = ms + 400; } slow = count = 0; } }
    if (!paused || moving || boatX !== boatTo) kick();
  };
  const kick = () => { if (!raf) raf = requestAnimationFrame(frame); };
  const relayout = () => { if (!scene) return; measure(); project(performance.now()); label(); dirty = true; kick(); };

  // ---------- wiring ----------
  const show = (s) => {
    const first = !scene; scene = s; kind = KIND[s.kind] || 0;
    s.series = s.series || []; s.steps = s.steps || [];
    const empty = scene.axis === 'step' ? !s.steps.length : !s.series.length;
    from.set(now); shape(); measure();
    const t = performance.now(); morphAt = first ? -1e9 : t;
    if (first) { from.set(to); range.fromLo = range.toLo; range.fromHi = range.toHi; revealAt = t + 60; wait = t + 1500; }
    scrub.max = s.at.length - 1; scrub.hidden = boat.hidden = readout.hidden = empty;
    $('scrub-label').textContent = scene.axis === 'step' ? 'Sail past each bill' : 'Sail through time';
    if (empty) { labels.replaceChildren(); tags = []; dirty = true; kick(); return; }
    const keep = steered ? Math.min(idx, s.at.length - 1) : focusIdx();
    readout.replaceChildren(); steer(keep); if (first) { boatX = sailFrom = tOf(0); }
    project(t); label(); dirty = true; kick();
  };
  const under = (e) => { const x = (e.clientX - host.getBoundingClientRect().left - geo.x0) / (geo.x1 - geo.x0); let b = 0; scene.at.forEach((_, i) => { if (Math.abs(tOf(i) - x) < Math.abs(tOf(b) - x)) b = i; }); return b; };
  plot.addEventListener('pointermove', (e) => { if (scene && !scrub.hidden && (e.pointerType === 'mouse' || e.buttons)) { steer(under(e), true); kick(); } });
  plot.addEventListener('pointerdown', (e) => { if (scene && !scrub.hidden) { steer(under(e), true); kick(); } });
  plot.addEventListener('pointerleave', (e) => { if (scene && e.pointerType === 'mouse' && document.activeElement !== scrub) { steer(focusIdx(), false); kick(); } });
  scrub.addEventListener('input', () => { steer(Number(scrub.value), true); kick(); });
  scrub.addEventListener('blur', () => { if (scene) { steer(focusIdx(), false); kick(); } });
  const setPaused = (p) => { paused = p; if (motionBtn) { motionBtn.setAttribute('aria-pressed', String(p)); motionBtn.textContent = p ? 'Play motion' : 'Pause motion'; } prevT = performance.now(); dirty = true; kick(); };
  if (motionBtn) { motionBtn.hidden = false; motionBtn.addEventListener('click', () => { still(paused ? '0' : '1'); setPaused(!paused); }); }
  setPaused(paused);
  calm.addEventListener('change', () => setPaused(calm.matches));
  new ResizeObserver(relayout).observe(plot);
  new ResizeObserver(relayout).observe(host);
  new IntersectionObserver((es) => { seen = es[0].isIntersecting; prevT = performance.now(); if (seen) kick(); }).observe(host);
  document.addEventListener('visibilitychange', () => { prevT = performance.now(); kick(); });
  if (document.fonts) document.fonts.ready.then(relayout);
  // Another calculator, same page: start over as if it had just loaded.
  document.addEventListener('voyage', () => {
    world = worlds[host.dataset.world] || worlds.debts; scene = null; live.length = 0;
    [now, from, to, px].forEach((a) => a.fill(0)); Object.assign(range, { lo: 0, hi: 1, fromLo: 0, fromHi: 1, toLo: 0, toHi: 1 });
    morphAt = -1e9; revealAt = -1; idx = 0; steered = false; boatX = boatTo = sailFrom = 0; slow = count = 0; dirty = true;
  });
  return { show, stats: () => ({ quality, ok, water: geo.water, scale: geo.scale, x0: geo.x0, x1: geo.x1, px, rows }) };
})();
