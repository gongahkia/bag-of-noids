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
  const events = liveEvents('/api/events', ['capture'], { create: () => { const s = new FakeSource(); sources.push(s); return s; }, schedule: (fn, ms) => { waits.push(ms); run = fn; return waits.length; }, cancel: () => {}, page: null });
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
  const events = liveEvents('/x', [], { create: () => { const s = new FakeSource(); sources.push(s); return s; }, schedule: () => ++scheduled, cancel: () => {}, page: null });
  sources[0].readyState = 0; sources[0].dispatchEvent(new Event('error'));
  assert.equal(scheduled, 0);
  events.close();
  assert.equal(events.readyState, 2);
});
