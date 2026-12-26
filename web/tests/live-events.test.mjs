import assert from 'node:assert/strict';
import test from 'node:test';
import { liveEvents } from '../public/live-events.mjs';

class FakeSource extends EventTarget {
  constructor() { super(); this.readyState = 0; }
  close() { this.readyState = 2; }
}

test('a stream closed by an error response reopens with growing pauses and keeps listeners', () => {
  const sources = [], waits = [];
  let run;
  const events = liveEvents('/api/events', ['capture'], { create: () => { const s = new FakeSource(); sources.push(s); return s; }, schedule: (fn, ms) => { waits.push(ms); run = fn; return waits.length; }, cancel: () => {}, page: null, network: null, stale: 0 });
  const seen = [];
  events.onmessage = ({ data }) => seen.push('message:' + data);
  events.addEventListener('capture', ({ data }) => seen.push('capture:' + data));
  const fail = source => { source.readyState = 2; source.dispatchEvent(new Event('error')); };
  fail(sources[0]); run();
  fail(sources[1]); run();
  assert.deepEqual(waits, [1000, 2000]);
  sources[2].readyState = 1; sources[2].dispatchEvent(new Event('open'));
  sources[2].dispatchEvent(new MessageEvent('message', { data: 'a' }));
  sources[2].dispatchEvent(new MessageEvent('capture', { data: 'b' }));
  fail(sources[2]);
  assert.deepEqual(waits, [1000, 2000, 1000], 'a successful open resets the pause');
  assert.deepEqual(seen, ['message:a', 'capture:b']);
});

test('a temporary drop is left to the browser, and close stops reconnecting', () => {
  const sources = [];
  let scheduled = 0;
  const events = liveEvents('/x', [], { create: () => { const s = new FakeSource(); sources.push(s); return s; }, schedule: () => ++scheduled, cancel: () => {}, page: null, network: null, stale: 0 });
  sources[0].readyState = 0; sources[0].dispatchEvent(new Event('error'));
  assert.equal(scheduled, 0);
  events.close();
  assert.equal(events.readyState, 2);
});

test('a stream that goes quiet counts as lost and reconnects', () => {
  const sources = [], timers = new Map();
  let next = 0;
  const schedule = (fn, ms) => { timers.set(++next, { fn, ms }); return next; };
  const cancel = id => timers.delete(id);
  const due = ms => [...timers].filter(([, t]) => t.ms === ms);
  const fire = ms => { const [[id, t]] = due(ms); timers.delete(id); t.fn(); };
  const events = liveEvents('/x', [], { create: () => { const s = new FakeSource(); sources.push(s); return s; }, schedule, cancel, page: null, network: null, stale: 45000 });
  const seen = [];
  events.onerror = () => seen.push('error');
  sources[0].readyState = 1; sources[0].dispatchEvent(new Event('open'));
  sources[0].dispatchEvent(new MessageEvent('message', { data: 'a' }));
  assert.equal(due(45000).length, 1, 'each event restarts one watch');
  fire(45000);
  assert.deepEqual(seen, ['error']);
  assert.equal(sources[0].readyState, 2, 'the silent stream is closed');
  fire(1000);
  assert.equal(sources.length, 2, 'and a new one opened');
  // A connection that never opens is lost the same way.
  fire(45000);
  assert.deepEqual(seen, ['error', 'error']);
  events.close();
  assert.equal(timers.size, 0, 'close cancels the watch and any reconnect');
});

test('losing the network drops the stream, and getting it back reconnects at once', () => {
  const sources = [], network = new EventTarget();
  const events = liveEvents('/x', [], { create: () => { const s = new FakeSource(); sources.push(s); return s; }, schedule: () => 1, cancel: () => {}, page: null, network, stale: 0 });
  sources[0].readyState = 2; sources[0].dispatchEvent(new Event('error'));
  network.dispatchEvent(new Event('online'));
  assert.equal(sources.length, 2);
  sources[1].readyState = 1;
  network.dispatchEvent(new Event('online'));
  assert.equal(sources.length, 2, 'an open stream is left alone');
  let errors = 0;
  events.onerror = () => errors++;
  network.dispatchEvent(new Event('offline'));
  assert.equal(sources[1].readyState, 2, 'losing the network closes the stream');
  assert.equal(errors, 1);
  events.close();
});

test('a hidden tab lets go while another is in use, and is live again when looked at', () => {
  const said = [], tab = (visibilityState, busy) => {
    const sources = [], page = Object.assign(new EventTarget(), { visibilityState }), others = Object.assign(new EventTarget(), { postMessage: value => said.push(value), close() {} });
    const events = liveEvents('/x', [], { create: () => { const s = new FakeSource(); s.readyState = 1; sources.push(s); return s; }, schedule: () => 1, cancel() {}, page, network: null, stale: 0, others, busy });
    let errors = 0; events.onerror = () => errors++;
    return { sources, page, hear: () => others.dispatchEvent(new Event('message')), look(state) { page.visibilityState = state; page.dispatchEvent(new Event('visibilitychange')); }, errors: () => errors };
  };
  const first = tab('visible'); assert.deepEqual(said, ['in use']);
  first.hear(); assert.equal(first.sources[0].readyState, 1, 'a tab on screen keeps its connection');
  first.look('hidden'); assert.equal(first.sources[0].readyState, 1, 'so does the only one');
  first.hear(); assert.equal(first.sources[0].readyState, 2); assert.equal(first.errors(), 0, 'letting go is not a lost connection');
  first.look('visible'); assert.equal(first.sources.length, 2); assert.equal(said.length, 2);
  const sending = tab('hidden', () => true); sending.hear();
  assert.equal(sending.sources[0].readyState, 1, 'one with messages still to send keeps it');
});
