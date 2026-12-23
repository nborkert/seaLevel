// Moves between calculators without reloading, so the sound carries on (phones
// silence every newly loaded page until it is tapped). It fetches the ordinary
// page, swaps in what differs and sends "voyage", which the scene, the sound and
// the form listen for. If anything is unexpected, the browser loads the page.
(() => {
  'use strict';
  const main = document.getElementById('main'), area = document.getElementById('live-area');
  if (!area) return;
  const PARTS = ['#live-area > .hero', '#live-area > form', '#results', '.floor'];
  const tabs = [...document.querySelectorAll('.modnav a')];
  const calculator = (u) => u.origin === location.origin && tabs.some((a) => new URL(a.href).pathname === u.pathname);
  const query = () => { const el = document.querySelector('#results .results-inner'); return el && el.dataset.query ? '?' + el.dataset.query : ''; };
  let trip = 0, here = location.pathname;

  const swap = (doc, url, back) => {
    if (!back) history.pushState(null, '', url);
    here = location.pathname;
    document.title = doc.title;
    const id = doc.documentElement.dataset.world;
    document.documentElement.dataset.world = document.getElementById('scene').dataset.world = id;
    const [from, to] = [doc, document].map((d) => d.querySelector('meta[name="description"]'));
    if (from && to) to.content = from.content;
    PARTS.forEach((s) => document.querySelector(s).replaceWith(doc.querySelector(s)));
    tabs.forEach((a) => { if (new URL(a.href).pathname === here) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current'); });
    document.getElementById('fetch-status').textContent = '';
    document.getElementById('live').textContent = doc.title;
    if (!back) window.scrollTo(0, 0); // going back, the browser restores the scroll itself
    main.focus({ preventScroll: true });
    document.dispatchEvent(new Event('voyage'));
  };
  const go = async (url, back) => {
    const mine = ++trip, load = () => { if (back) location.reload(); else location.assign(url); };
    try {
      const res = await fetch(url), doc = new DOMParser().parseFromString(await res.text(), 'text/html');
      if (mine !== trip) return; // a later click won
      if (!res.ok || res.redirected || !doc.documentElement.dataset.world || !PARTS.every((s) => doc.querySelector(s))) { load(); return; }
      try { swap(doc, url, back); } catch (e) { console.error('nav:', e.message); location.reload(); return; }
      // The new light comes up. (A view transition would ignore clicks until it ended, even on "Mute sound".)
      if (area.animate && !matchMedia('(prefers-reduced-motion: reduce)').matches) area.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 600, easing: 'ease-out' });
    } catch (e) { if (mine === trip) load(); }
  };

  document.addEventListener('click', (e) => {
    const a = e.target.closest('a[href]');
    if (!a || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || a.target || a.hasAttribute('download')) return;
    const u = new URL(a.href);
    if (u.hash || !calculator(u)) return;
    e.preventDefault(); go(u.href, false);
  });
  window.addEventListener('popstate', () => {
    if (location.pathname === here && location.search === query()) { trip++; return; } // only the #hash changed, or a trip was called off
    document.dispatchEvent(new Event('castoff')); // the address is already the other page's: no more updates for this one
    go(location.href, true);
  });
})();
