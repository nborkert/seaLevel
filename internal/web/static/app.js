// Progressive enhancement: works without this file (the form GETs). With it, sliders
// appear and the scene, form and results update as you move them; URL kept in sync.
(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const area = $('live-area'), live = $('live'), status = $('fetch-status');
  const num = (v) => (Number.isFinite(Number(v)) ? Number(v).toLocaleString('en-US', { maximumFractionDigits: 2 }) : v);
  // Show the value next to a slider and give screen readers a unit.
  const showValue = (range, v, out = $(range.dataset.sync + '-out')) => {
    if (!out) return;
    out.textContent = (out.dataset.prefix || '') + num(v) + (out.dataset.suffix || '');
    range.setAttribute('aria-valuetext', out.textContent + (out.dataset.per || ''));
    range.dispatchEvent(new CustomEvent('fill', { bubbles: true }));
  };
  // --fill draws the filled part of a slider's track.
  const fill = (r) => r.style.setProperty('--fill', ((r.value - r.min) / ((r.max - r.min) || 1)) * 100 + '%');
  const enhance = () => document.querySelectorAll('input[data-sync]').forEach((r) => { r.hidden = false; fill(r); });

  const setQuery = (q) => {
    history.replaceState(null, '', location.pathname + (q ? '?' + q : ''));
    document.querySelectorAll('a[data-keep-query]').forEach((a) => {
      const u = new URL(a.getAttribute('href'), location.href);
      u.search = q;
      a.setAttribute('href', u.pathname + u.search);
    });
    document.querySelectorAll('a[data-strip]').forEach((a) => { // "Remove baby details": this URL minus those keys
      const p = new URLSearchParams(q), keys = a.dataset.strip.split(' '), had = keys.some((k) => p.has(k));
      keys.forEach((k) => p.delete(k)); const s = String(p); a.setAttribute('href', location.pathname + (s ? '?' + s : ''));
      a.parentElement.hidden = !had;
    });
  };

  const showScene = () => {
    const inner = document.querySelector('#results .results-inner');
    if (inner && window.seaLevel && inner.dataset.scene) window.seaLevel.show(JSON.parse(inner.dataset.scene));
  };
  // Swap in the new form + results, keeping focus, caret, open sections and
  // scroll. While a slider is being dragged, only the results are replaced.
  const swap = (html) => {
    const doc = new DOMParser().parseFromString(html, 'text/html'), act = document.activeElement;
    const y = window.scrollY, open = [...area.querySelectorAll('details[id]')].map((d) => [d.id, d.open]);
    const form = area.querySelector('form');
    if (!(act && act.type === 'range' && form.contains(act))) {
      const id = act && form.contains(act) ? act.id : '';
      const sel = id && act.type === 'text' ? [act.selectionStart, act.selectionEnd, act.value] : null;
      form.replaceWith(doc.querySelector('form'));
      open.forEach(([d, o]) => { if ($(d) && o) $(d).open = true; });
      enhance();
      const el = id && $(id);
      if (el) el.focus({ preventScroll: true });
      if (el && sel) { el.value = sel[2]; el.setSelectionRange(sel[0], sel[1]); } // keep what's being typed
    }
    $('results').replaceChildren(...doc.getElementById('results').childNodes);
    open.forEach(([d, o]) => { if ($(d) && o) $(d).open = true; });
    window.scrollTo(0, y);
    const inner = document.querySelector('#results .results-inner');
    if (inner) { setQuery(inner.dataset.query || ''); if (live) live.textContent = inner.dataset.headline || ''; }
    showScene();
  };

  let timer = 0, busy = false, again = false, leg = 0;
  const fail = "Couldn't update. Press \u201cUpdate my results\u201d to try again.";
  // One request at a time, always followed by one with the latest values.
  const refresh = async () => {
    if (busy) { again = true; return; }
    busy = true; const mine = leg; // leg changes when another calculator opens
    const form = area.querySelector('form'), params = new URLSearchParams();
    for (const [k, v] of new FormData(form)) if (typeof v === 'string' && v.trim() !== '') params.append(k, v);
    try {
      const res = await fetch(form.getAttribute('action') + '?' + params, { headers: { 'X-Fragment': 'all' } });
      const html = res.ok ? await res.text() : '';
      if (mine === leg && status) status.textContent = res.ok ? '' : res.status === 414 ? 'That scenario is too long to save in a link. Try shorter debt nicknames.' : fail;
      if (html && mine === leg) swap(html);
    } catch (e) { if (status && mine === leg) status.textContent = fail; }
    busy = false;
    if (again) { again = false; refresh(); }
  };

  const go = () => { timer = 0; refresh(); };

  const offerCopy = () => { const copy = document.querySelector('[data-copy]'); if (copy && navigator.clipboard) copy.hidden = false; };
  offerCopy();
  document.addEventListener('click', (e) => {
    if (!e.target.closest('[data-copy]')) return;
    const say = (t) => { document.querySelector('.copy-status').textContent = t; };
    navigator.clipboard.writeText(location.href).then(() => say('Link copied'), () => say('Copy failed; copy the address bar instead'));
  });

  if (area) {
    enhance();
    showScene();
    area.addEventListener('fill', (e) => fill(e.target));
    area.addEventListener('input', (e) => {
      const t = e.target;
      if (t.id === 'scrub') return; // the boat only reads; it changes nothing
      if (t.dataset.sync) { // slider moved: copy into its text box
        if ($(t.dataset.sync)) $(t.dataset.sync).value = t.value;
        showValue(t, t.value);
      } else if (t.id && $(t.id + '-range')) { // typed: move the slider
        const r = $(t.id + '-range');
        r.value = t.value.replace(/[$,%\s]/g, '');
        showValue(r, t.value.replace(/[$,%\s]/g, ''));
      }
      if (t.dataset.sync) { // sliders reshape the scene live, about 25 times a second
        if (!timer) timer = setTimeout(go, 40);
      } else {
        clearTimeout(timer);
        timer = setTimeout(go, 300);
      }
    });
    const drop = () => { clearTimeout(timer); timer = 0; again = false; leg++; }; // updates still on their way are for the old page
    document.addEventListener('castoff', drop);
    document.addEventListener('voyage', () => { // nav.js brought in another calculator
      drop();
      enhance(); offerCopy();
      const inner = document.querySelector('#results .results-inner');
      if (inner) setQuery(inner.dataset.query || '');
      showScene();
    });
    document.addEventListener('keydown', (e) => {
      const d = $('drawer');
      if (e.key === 'Escape' && d && d.open && !document.querySelector(':popover-open')) { d.open = false; d.querySelector('summary').focus(); }
    });
  }
})();
