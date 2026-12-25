// Measure an unconstrained inner box so the scrollable surface can ease between sizes.
export function animateSurfaceHeight(root) {
  const view = root.ownerDocument.defaultView;
  if (!view?.ResizeObserver) return;
  const content = root.ownerDocument.createElement('div');
  content.className = 'surface-content';
  content.append(...root.childNodes); root.append(content);
  let open = false, frame = 0;
  function measure() {
    frame = 0;
    if (!open || !root.isConnected) return;
    const style = view.getComputedStyle(root);
    const edges = ['paddingTop', 'paddingBottom', 'borderTopWidth', 'borderBottomWidth']
      .reduce((size, name) => size + (parseFloat(style[name]) || 0), 0);
    const natural = Math.ceil(content.getBoundingClientRect().height + edges);
    const limit = parseFloat(style.maxHeight);
    const height = Math.min(natural, Number.isFinite(limit) ? limit : natural) + 'px';
    if (root.style.height !== height) root.style.height = height;
  }
  function schedule() { if (open && !frame) frame = view.requestAnimationFrame(measure); }
  const observer = new view.ResizeObserver(schedule);
  root.addEventListener('beforetoggle', event => {
    if (event.target !== root) return;
    root.inert = event.newState !== 'open';
    open = false; observer.disconnect();
    view.cancelAnimationFrame(frame); frame = 0;
    if (event.newState === 'open') root.style.removeProperty('height');
  });
  root.addEventListener('toggle', event => {
    if (event.target !== root || event.newState !== 'open') return;
    open = true;
    measure(); observer.observe(content);
  });
  view.addEventListener('resize', schedule);
}

// Only animate incoming content; actions, focus release and state changes stay immediate.
export function viewTransition(content) {
  const reduced = content.ownerDocument.defaultView?.matchMedia?.('(prefers-reduced-motion: reduce)');
  let animation;
  function cancel() { animation?.cancel(); animation = undefined; }
  // A page further in arrives from the right, the one before it from the left.
  function reveal(way) {
    cancel();
    if (reduced?.matches || !content.animate) return;
    animation = content.animate([way ? { opacity: 0, translate: (way === 'back' ? -18 : 18) + 'px 0' } : { opacity: .65, translate: '0 3px' }, { opacity: 1, translate: '0 0' }],
      { duration: way ? 220 : 160, easing: 'cubic-bezier(.2,0,0,1)' });
  }
  reduced?.addEventListener('change', cancel);
  return { reveal, cancel };
}

// On a phone a page fills the screen. Pulling its header down takes it away.
export function pullToClose(sheet, handle, close) {
  const view = sheet.ownerDocument.defaultView, full = view?.matchMedia?.('(max-width: 700px), (max-height: 480px)');
  let from, pulled = 0;
  const settle = () => { from = undefined; pulled = 0; sheet.style.removeProperty('transition'); sheet.style.removeProperty('translate'); };
  handle.addEventListener('touchstart', event => { from = full?.matches && event.touches.length === 1 ? { x: event.touches[0].clientX, y: event.touches[0].clientY } : undefined; pulled = 0; }, { passive: true });
  handle.addEventListener('touchmove', event => {
    if (!from) return;
    const x = event.touches[0].clientX - from.x, y = event.touches[0].clientY - from.y;
    if (!pulled && Math.abs(x) > Math.abs(y)) { from = undefined; return; } // a sideways swipe is not ours
    pulled = Math.max(0, y); sheet.style.transition = 'none'; sheet.style.translate = '0 ' + pulled + 'px';
  }, { passive: true });
  handle.addEventListener('touchend', () => { const done = from && pulled > 110; settle(); if (done) close(); });
  handle.addEventListener('touchcancel', settle);
}
