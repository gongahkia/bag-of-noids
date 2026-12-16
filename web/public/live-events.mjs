// An EventSource that keeps reconnecting. The browser retries on its own
// after a dropped connection, but stops for good after an error response
// (for example while the app restarts); this reopens it with growing pauses.
const pauses = [1000, 2000, 5000, 10000, 30000];

export function liveEvents(url, names = [], { create = target => new EventSource(target), schedule = setTimeout, cancel = clearTimeout, page = globalThis.document } = {}) {
  const target = new EventTarget();
  let source, attempt = 0, timer;
  const forward = event => {
    const copy = event.type === 'open' || event.type === 'error' ? new Event(event.type) : new MessageEvent(event.type, { data: event.data, lastEventId: event.lastEventId });
    target.dispatchEvent(copy);
    target['on' + event.type]?.(copy);
  };
  const open = () => {
    timer = undefined;
    source = create(url);
    for (const name of ['open', 'message', 'error', ...names]) source.addEventListener(name, forward);
    source.addEventListener('open', () => { attempt = 0; });
    source.addEventListener('error', () => {
      if (source.readyState !== 2 || timer) return;
      timer = schedule(open, pauses[Math.min(attempt++, pauses.length - 1)]);
    });
  };
  // Coming back to the tab reconnects at once instead of waiting.
  page?.addEventListener?.('visibilitychange', () => {
    if (page.visibilityState !== 'visible' || source?.readyState !== 2) return;
    if (timer) cancel(timer);
    attempt = 0; open();
  });
  open();
  Object.defineProperty(target, 'readyState', { get: () => source.readyState });
  target.close = () => { if (timer) cancel(timer); timer = undefined; source.close(); };
  // Starts over with a fresh connection (and so a full state frame).
  target.reconnect = () => { if (timer) cancel(timer); timer = undefined; source.close(); attempt = 0; open(); };
  return target;
}
