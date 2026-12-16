import assert from 'node:assert/strict';
import test from 'node:test';
import { needsResize } from '../public/photo-resize.mjs';
import { shareText } from '../public/share-inbox.mjs';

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

test('shared text keeps title, text and link without repeating one inside another', () => {
  assert.equal(shareText({ title: 'Article', text: 'Read this https://a.example/x', url: 'https://a.example/x' }), 'Article\nRead this https://a.example/x');
  assert.equal(shareText({ url: 'https://a.example/x' }), 'https://a.example/x');
  assert.equal(shareText({ title: ' ', text: '' }), '');
  assert.equal(shareText(), '');
});
