// An EventSource that keeps reconnecting. The browser retries on its own
// after a dropped connection, but stops for good after an error response
// (for example while the app restarts); this reopens it with growing pauses.
const pauses = [1000, 2000, 5000, 10000, 30000];
// The laptop sends something at least every 25 seconds. A laptop that went
// to sleep mid-connection often leaves the stream open and silent, so a
// quiet stream counts as lost after this long.
export const STALE_AFTER = 45000;
// A browser opens only six connections to one site and every open tab keeps one,
// so a few forgotten tabs would freeze them all. The tab in use says so, and
// hidden ones let go until they are looked at again, unless `busy` needs theirs.
const tabs = () => globalThis.BroadcastChannel && globalThis.document ? new BroadcastChannel('noids-tab') : undefined;

export function liveEvents(url, names = [], { create = target => new EventSource(target), schedule = setTimeout, cancel = clearTimeout, page = globalThis.document, network = globalThis.window, stale = STALE_AFTER, others = tabs(), busy = () => false } = {}) {
  const target = new EventTarget();
  let source, attempt = 0, timer, quiet, resting = false;
  const hidden = () => page?.visibilityState === 'hidden', inUse = () => { if (page && !hidden()) others?.postMessage('in use'); };
  const watch = () => {
    if (quiet) cancel(quiet);
    quiet = stale ? schedule(() => {
      quiet = undefined;
      source.close();
      forward({ type: 'error' });
      if (!timer) timer = schedule(open, pauses[Math.min(attempt++, pauses.length - 1)]);
    }, stale) : undefined;
  };
  const forward = event => {
    if (event.type !== 'error' && source) watch();
    const copy = event.type === 'open' || event.type === 'error' ? new Event(event.type) : new MessageEvent(event.type, { data: event.data, lastEventId: event.lastEventId });
    target.dispatchEvent(copy);
    target['on' + event.type]?.(copy);
  };
  const open = () => {
    timer = undefined; resting = false;
    source = create(url);
    // A connection that never opens is lost too.
    watch();
    for (const name of ['open', 'message', 'error', ...names]) source.addEventListener(name, forward);
    source.addEventListener('open', () => { attempt = 0; });
    source.addEventListener('error', () => {
      if (source.readyState !== 2 || timer) return;
      timer = schedule(open, pauses[Math.min(attempt++, pauses.length - 1)]);
    });
  };
  // Coming back to the tab reconnects at once instead of waiting.
  page?.addEventListener?.('visibilitychange', () => {
    inUse();
    if (page.visibilityState !== 'visible' || source?.readyState !== 2) return;
    if (timer) cancel(timer);
    attempt = 0; open();
  });
  // A device that loses its network has lost the laptop too, even if the
  // browser keeps the old stream open.
  network?.addEventListener?.('offline', () => {
    if (source?.readyState === 2) return;
    source?.close();
    forward({ type: 'error' });
    if (!timer) timer = schedule(open, pauses[Math.min(attempt++, pauses.length - 1)]);
  });
  // So does the device getting its network back.
  network?.addEventListener?.('online', () => {
    if (source?.readyState === 1 || resting) return;
    if (timer) cancel(timer);
    timer = undefined; source?.close(); attempt = 0; open();
  });
  others?.addEventListener('message', () => {
    if (!hidden() || resting || busy()) return;
    if (timer) cancel(timer);
    if (quiet) cancel(quiet);
    timer = quiet = undefined; resting = true; source.close();
  });
  inUse();
  open();
  Object.defineProperty(target, 'readyState', { get: () => source.readyState });
  target.close = () => { others?.close?.(); if (timer) cancel(timer); if (quiet) cancel(quiet); timer = quiet = undefined; source.close(); };
  // Starts over with a fresh connection (and so a full state frame).
  target.reconnect = () => { if (timer) cancel(timer); timer = undefined; source.close(); attempt = 0; open(); };
  return target;
}
