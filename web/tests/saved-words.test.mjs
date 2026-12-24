// Text saved in place must reach the page before the action pressed after it.
import assert from 'node:assert/strict';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { build } from 'esbuild';
import { fileURLToPath } from 'node:url';
const result = await build({ entryPoints: [fileURLToPath(new URL('../public/saved-words.mjs', import.meta.url))], bundle: true, write: false, platform: 'browser', format: 'esm',
  plugins: [{ name: 'vendor', setup(builder) { builder.onResolve({ filter: /^\/vendor\// }, ({ path }) => ({ path: fileURLToPath(new URL('..' + path.slice('/vendor'.length), import.meta.url)) })); } }] });
globalThis.window = new JSDOM('').window; globalThis.document = window.document;
const { savedWords } = await import('data:text/javascript;base64,' + Buffer.from(result.outputFiles[0].contents).toString('base64'));

test('an action pressed after typing waits for the save and finds its row on the new page', async () => {
  let page = { id: 'old', title: 'Weekly review', rows: [{ label: 'What it does' }, { label: 'Disable' }] };
  const from = page, sent = [];
  const words = savedWords({ panel: () => page, busy: () => false, run: operation => operation() });
  words.hold(async () => { sent.push('saved'); setTimeout(() => { page = { ...page, id: 'work', notice: 'Working…' }; }, 5); setTimeout(() => { page = { id: 'new', title: 'Weekly review', rows: [{ label: 'Undo' }, { label: 'What it does' }, { label: 'Disable' }] }; }, 70); });
  assert.equal(words.waiting(), true);
  assert.deepEqual(await words.place(from, 1), { id: 'new', row: 2 });
  assert.deepEqual(sent, ['saved']); assert.equal(words.waiting(), false);
  await assert.rejects(words.place({ ...from, title: 'Another' }, 0), /This view changed/);
  await new Promise(resolve => setTimeout(resolve, 300)); assert.deepEqual(sent, ['saved']); // saved once
});
test('words whose save failed stay in their box until the saved text changes', () => {
  const { window } = new JSDOM('<body></body>'); globalThis.document = window.document;
  let page = { id: 'one', title: 'Research' };
  const words = savedWords({ panel: () => page, busy: () => false, run() {} }), draw = saved => {
    document.body.innerHTML = '<textarea data-words="Its look"></textarea>';
    const box = document.querySelector('textarea'); box.value = saved; box.dataset.saved = saved; words.restore(); return box;
  };
  words.hold(() => {}, { label: 'Its look', text: 'a teapot', was: 'a clock' });
  page = { id: 'work', title: 'Research', notice: 'Working…' }; assert.equal(draw('a clock').value, 'a teapot');
  page = { id: 'two', title: 'Research', notice: 'it could not be drawn just now; it stays as it was' };
  const box = draw('a clock'); assert.equal(box.value, 'a teapot'); assert.equal(box.dataset.retry, 'true');
  assert.equal(draw('a round teapot').value, 'a round teapot'); // saved this time
  assert.equal(draw('a clock').value, 'a clock');
  words.hold(() => {}, { label: 'Its look', text: 'a teapot', was: 'a clock' });
  page = { id: 'three', title: 'Another noid' }; draw('a clock');
  page = { id: 'four', title: 'Research' }; assert.equal(draw('a clock').value, 'a clock'); // left the page: forgotten
});
