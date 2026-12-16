import assert from 'node:assert/strict';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { focusPath, restoreFocus } from '../public/transcript-focus.mjs';

const page = html => { const dom = new JSDOM(`<div id=t>${html}</div>`); return { doc: dom.window.document, root: dom.window.document.getElementById('t') }; };
const message = (id, labels) => `<article data-message-id="${id}">${labels.map(label => `<button aria-label="${label}">${label}</button>`).join('')}</article>`;

test('focus returns to the same control of the same message after a redraw', () => {
  const { doc, root } = page(message('a', ['Copy', 'Reply']) + message('b', ['Copy', 'Reply']));
  root.querySelectorAll('button')[3].focus();
  const at = focusPath(doc.activeElement, root);
  assert.deepEqual(at, { id: 'b', index: 1, label: 'Reply' });
  root.innerHTML = message('a', ['Copy', 'Reply']) + message('b', ['Copy', 'Reply']);
  restoreFocus(root, at);
  assert.equal(doc.activeElement, root.querySelectorAll('button')[3]);
});

test('a control that moved is found by its name, and a removed message drops focus', () => {
  const { doc, root } = page(message('a', ['Copy', 'Reply']));
  root.querySelectorAll('button')[1].focus();
  const at = focusPath(doc.activeElement, root);
  root.innerHTML = message('a', ['React', 'Copy', 'Reply']);
  restoreFocus(root, at);
  assert.equal(doc.activeElement.getAttribute('aria-label'), 'Reply');
  doc.activeElement.blur();
  root.innerHTML = message('c', ['Reply']);
  restoreFocus(root, at);
  assert.equal(doc.activeElement, doc.body);
});

test('focus outside a message is not tracked', () => {
  const { doc, root } = page('<button>Loose</button>');
  assert.equal(focusPath(root.querySelector('button'), root), undefined);
  assert.ok(doc);
});
