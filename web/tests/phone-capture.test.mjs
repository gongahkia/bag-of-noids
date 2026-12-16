import assert from 'node:assert/strict';
import test from 'node:test';
import { needsResize } from '../public/photo-resize.mjs';

const file = (type, size) => ({ type, size, name: 'x' });

test('only photos that are too large or in another format are redrawn', () => {
  assert.equal(needsResize(file('image/jpeg', 3 * 1024 * 1024)), false);
  assert.equal(needsResize(file('image/png', 1024)), false);
  assert.equal(needsResize(file('image/jpeg', 5 * 1024 * 1024)), true);
  assert.equal(needsResize(file('image/heic', 1024)), true);
  assert.equal(needsResize(file('image/gif', 9 * 1024 * 1024)), false);
  assert.equal(needsResize(file('application/pdf', 9 * 1024 * 1024)), false);
  assert.equal(needsResize(undefined), false);
});
