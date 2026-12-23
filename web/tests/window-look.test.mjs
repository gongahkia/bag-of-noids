import assert from 'node:assert/strict';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { applyWindowLook } from '../public/window-look.mjs';

test('The App window plugin changes the page and puts it back', () => {
  const root = new JSDOM('').window.document.documentElement;
  applyWindowLook({ accent: 'Ocean', text_size: 'Large', width: 'Wide', send_motion: false, copy_shine: false }, root);
  assert.equal(root.style.getPropertyValue('--accent'), '#2f5f8a');
  assert.equal(root.style.fontSize, '18px');
  assert.equal(root.style.getPropertyValue('--measure'), '56rem');
  assert.ok(root.hasAttribute('data-still-send')); assert.ok(root.hasAttribute('data-still-copy'));
  // Unknown values and a plugin that is off leave the usual look.
  applyWindowLook({ accent: 'url(x)', text_size: '99px' }, root);
  assert.equal(root.style.length, 0);
  applyWindowLook(undefined, root);
  assert.ok(!root.hasAttribute('data-still-send')); assert.ok(!root.hasAttribute('data-still-copy'));
});
