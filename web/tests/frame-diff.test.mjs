import assert from 'node:assert/strict';
import test from 'node:test';
import { decompose, diff } from '../frame-diff.mjs';
import { applyPatch } from '../public/frame-patch.mjs';

const step = (before, after, version) => {
  const base = decompose(before); base.version = version - 1;
  return diff(base, decompose(after), version);
};
const roundTrip = (before, after) => {
  const patch = step(before, after, 2);
  const result = applyPatch({ ...before, frame_version: 1 }, patch);
  const { frame_version, ...rest } = result;
  assert.equal(frame_version, 2);
  assert.deepEqual(rest, JSON.parse(JSON.stringify(after)));
  return patch;
};
const chat = (n, extra = {}) => ({ context: 'c1', connection: 'connected', tasks: [{ id: 't1' }],
  state: { title: 'Plans', messages: Array.from({ length: n }, (_, i) => ({ role: i % 2 ? 'Hot Cross Buns' : 'You', text: 'message ' + i })), ...extra } });

test('a new message sends only that message', () => {
  const patch = roundTrip(chat(40), chat(41));
  assert.deepEqual(Object.keys(patch.set), []);
  assert.deepEqual(patch.splice['state.messages'][0], 40);
  assert.equal(patch.splice['state.messages'][1].length, 1);
});

test('a growing reply sends only the changed last message', () => {
  const before = chat(40), after = chat(40);
  after.state.messages[39].text += ' and more';
  const patch = roundTrip(before, after);
  assert.equal(patch.splice['state.messages'][0], 39);
  assert.ok(JSON.stringify(patch).length < JSON.stringify(after).length / 10);
});

test('keys that appear, change, vanish, and change type round-trip', () => {
  roundTrip(chat(3, { panel: { id: 'p' } }), { ...chat(3), issue: 'Offline', tasks: undefined, state: { ...chat(3).state, messages: 'not a list', title: 'Other' } });
  roundTrip({ context: 'a', state: null }, chat(2));
  roundTrip(chat(2), { context: 'a', state: null });
  roundTrip(chat(5), chat(2));
  roundTrip({}, {});
});

test('a patch for a different frame is refused, and the old object is untouched', () => {
  const before = chat(2), patch = step(before, chat(3), 7);
  assert.equal(applyPatch({ ...before, frame_version: 5 }, patch), undefined);
  const current = { ...before, frame_version: 6 }, copy = JSON.parse(JSON.stringify(current));
  applyPatch(current, patch);
  assert.deepEqual(current, copy);
});
