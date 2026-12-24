// The factory reset page: nothing runs until RESET is typed; a refusal is
// shown and leaves the page usable; a started reset waits for the laptop,
// forgets this browser's saved state and reopens the app.
import assert from 'node:assert/strict';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { build } from 'esbuild';
import { fileURLToPath } from 'node:url';
const { window } = new JSDOM('');
globalThis.document = window.document; globalThis.window = window;
const result = await build({
  stdin: { contents: 'export {resetView} from "./public/reset-view.mjs"; export {settingsView} from "./public/views.mjs"', resolveDir: fileURLToPath(new URL('..', import.meta.url)), loader: 'js' },
  bundle: true, write: false, platform: 'browser', format: 'esm',
  plugins: [{ name: 'icons', setup(builder) {
    builder.onResolve({ filter: /^\/vendor\/render-deps\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../render-deps.mjs', import.meta.url)) }));
    builder.onResolve({ filter: /^\/vendor\/icons-entry\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../icons-entry.mjs', import.meta.url)) }));
  } }],
});
const { resetView, settingsView } = await import('data:text/javascript;base64,' + Buffer.from(result.outputFiles[0].contents).toString('base64'));
const type = (field, text) => { field.value = text; field.dispatchEvent(new window.Event('input')); };
const settle = () => new Promise(done => setTimeout(done, 0));

test('the reset button stays off until RESET is typed, and a refusal is shown', async () => {
  const calls = [];
  const view = resetView({ request: async body => { calls.push(body); throw new Error('Bag of Noids is still working on something.'); }, wait: async () => {}, reachable: async () => true, forget() {}, open() {} });
  assert.equal(view.button.disabled, true);
  type(view.field, 'reset');
  assert.equal(view.button.disabled, true);
  type(view.field, 'RESET');
  assert.equal(view.button.disabled, false);
  view.button.click(); await settle();
  assert.deepEqual(calls, [{ op: 'factory-reset', confirm: 'RESET' }]);
  assert.match(view.status.textContent, /still working/);
  assert.equal(view.field.disabled, false);
  assert.equal(view.button.disabled, false);
});

test('a started reset waits for the laptop, then forgets this browser and reopens', async () => {
  const steps = [];
  let checks = 0;
  const view = resetView({ request: async () => ({ resetting: true }), wait: async () => {}, reachable: async () => ++checks > 2,
    forget: () => steps.push('forget'), open: () => steps.push('open') });
  type(view.field, 'RESET');
  view.button.click();
  for (let i = 0; i < 10 && steps.length < 2; i++) await settle();
  assert.equal(checks, 3);
  assert.deepEqual(steps, ['forget', 'open']);
  assert.match(view.status.textContent, /Resetting/);
});

test('Settings offers both deletions last, and factory reset only on the laptop', () => {
  const routes = [];
  let reset = 0;
  const laptop = settingsView({ navigate() {}, backend: route => routes.push(route), factoryReset: () => { reset++; } });
  const row = (root, text) => [...root.querySelectorAll('button')].find(node => node.querySelector('strong')?.textContent === text);
  row(laptop, 'Delete chats and memory').click();
  row(laptop, 'Factory reset').click();
  assert.deepEqual(routes, ['/data plan chats']);
  assert.equal(reset, 1);
  assert.equal(laptop.lastElementChild, row(laptop, 'Factory reset').parentElement);
  assert.equal(laptop.lastElementChild, row(laptop, 'Delete chats and memory').parentElement);
  assert.ok(row(laptop, 'Factory reset').classList.contains('settings-row-danger'));
  const phone = settingsView({ navigate() {}, backend() {}, phoneNotifications: true });
  assert.equal(row(phone, 'Factory reset'), undefined);
  assert.ok(row(phone, 'Delete chats and memory'));
});
