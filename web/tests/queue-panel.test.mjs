// The queued-messages bar above the message box (queue-panel.mjs).
import assert from 'node:assert/strict';
import test from 'node:test';
import { build } from 'esbuild';
import { JSDOM } from 'jsdom';
import { fileURLToPath } from 'node:url';

const dom = new JSDOM('', { url: 'http://127.0.0.1:4317/' });
globalThis.window = dom.window;
globalThis.document = dom.window.document;
globalThis.location = dom.window.location;
globalThis.CSS ??= { escape: value => String(value).replace(/["\\]/g, '\\$&') };
const { outputFiles } = await build({
  stdin: { contents: 'export * from "./public/queue-panel.mjs";', resolveDir: fileURLToPath(new URL('..', import.meta.url)) },
  bundle: true, write: false, format: 'esm', platform: 'browser',
  plugins: [{ name: 'local-browser-dependencies', setup(builder) {
    builder.onResolve({ filter: /^\/vendor\/render-deps\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../render-deps.mjs', import.meta.url)) }));
    builder.onResolve({ filter: /^\/vendor\/icons-entry\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../icons-entry.mjs', import.meta.url)) }));
  } }],
});
const { queuePanel, queuedLabel, queuedCount } = await import('data:text/javascript;base64,' + Buffer.from(outputFiles[0].text).toString('base64'));

const id = n => String(n).repeat(64).slice(0, 64);
const queue = [
  { id: id(1), text: 'Summarise the meeting notes from Tuesday and list the open decisions', inputs: ['whiteboard.PNG'] },
  { id: id(2), text: 'Draft a reply to the venue', inputs: ['contract.pdf'] },
  { id: id(3), text: 'Check the calendar for Friday', interrupted: true, can_resume: true },
];
const tick = () => new Promise(resolve => setTimeout(resolve, 0));
function mount(act = async () => {}) {
  const calls = [];
  const panel = queuePanel({ act: async (item, action, extra) => { calls.push({ id: item.id, action, ...extra }); return act(item, action, extra); } });
  document.body.replaceChildren(panel.element);
  return { panel, calls, root: panel.element };
}
const rows = root => [...root.querySelectorAll('.queue-item')];
const menuItems = root => [...root.querySelectorAll('.queue-menu button')].map(node => node.textContent);
function choose(root, index, label) {
  rows(root)[index].querySelector('.queue-more').click();
  [...root.querySelectorAll('.queue-menu button')].find(node => node.textContent === label).click();
}

test('attachments read as [Image] or the file name before the text', () => {
  assert.equal(queuedLabel(queue[0]), '[Image] Summarise the meeting notes from Tuesday and list the open decisions');
  assert.equal(queuedLabel(queue[1]), '[contract.pdf] Draft a reply to the venue');
  assert.equal(queuedLabel({ text: '', inputs: ['a.jpg', 'b.heic'] }), '[Image] [Image]');
  assert.equal(queuedCount(1), '1 message queued');
  assert.equal(queuedCount(2), '2 messages queued');
});

test('the bar is gone when nothing is queued and names the next message when collapsed', () => {
  const { panel, root } = mount();
  panel.render([]);
  assert.equal(root.hidden, true);
  panel.render(queue, { idle: false });
  assert.equal(root.hidden, false);
  const bar = root.querySelector('.queue-bar');
  assert.equal(bar.hidden, false);
  assert.equal(bar.getAttribute('aria-expanded'), 'false');
  assert.equal(bar.querySelector('.queue-count').textContent, '3 messages queued');
  assert.equal(bar.querySelector('.queue-next').textContent, 'Next: ' + queuedLabel(queue[0]));
  assert.equal(root.querySelector('.queue-card').hidden, true);
  panel.render([]);
  assert.equal(root.hidden, true);
});

test('clicking the bar opens the card with one row per message, a handle, a menu and Clear all', () => {
  const { panel, root } = mount();
  panel.render(queue, { idle: false });
  root.querySelector('.queue-bar').click();
  const card = root.querySelector('.queue-card');
  assert.equal(card.hidden, false);
  assert.equal(root.querySelector('.queue-bar').hidden, true);
  assert.equal(card.querySelector('.queue-head .queue-count').textContent, '3 messages queued');
  assert.equal(card.querySelector('.queue-head [data-icon="chevron-up"]') !== null, true);
  assert.deepEqual(rows(root).map(row => row.querySelector('.queue-text').textContent), queue.map(queuedLabel));
  for (const row of rows(root)) {
    assert.ok(row.querySelector('.queue-handle [data-icon="menu"]'));
    assert.ok(row.querySelector('.queue-more [data-icon="ellipsis"]'));
  }
  assert.match(rows(root)[2].textContent, /can resume from its checkpoint/);
  assert.equal(card.querySelector('.queue-clear').textContent, 'Clear all');
  assert.equal(card.querySelector('.queue-intro').hidden, true);
  card.querySelector('.queue-head').click();
  assert.equal(card.hidden, true);
  assert.equal(root.querySelector('.queue-bar').hidden, false);
});

test('the menu offers what Go allows: send only when idle, resume only with a checkpoint, move within bounds', () => {
  const { panel, root } = mount();
  panel.render(queue, { idle: false });
  root.querySelector('.queue-bar').click();
  rows(root)[0].querySelector('.queue-more').click();
  assert.deepEqual(menuItems(root), ['Edit', 'Move down', 'Remove']);
  rows(root)[1].querySelector('.queue-more').click();
  assert.deepEqual(menuItems(root), ['Edit', 'Move up', 'Move down', 'Remove']);
  panel.render(queue, { idle: true, recovered: true });
  assert.equal(root.querySelector('.queue-intro').hidden, false);
  rows(root)[2].querySelector('.queue-more').click();
  assert.deepEqual(menuItems(root), ['Edit', 'Resume from checkpoint', 'Send again', 'Move up', 'Remove']);
  rows(root)[2].querySelector('.queue-more').click();
  assert.equal(root.querySelector('.queue-menu'), null, 'a second click closes the menu');
});

test('a task whose shared tabs ended says what it waits for and still offers to resume', () => {
  const { panel, root } = mount();
  panel.render([{ id: id(3), text: 'Compare the two pages', interrupted: true, can_resume: true, needs: 'browser' }], { idle: true, recovered: true });
  root.querySelector('.queue-bar').click();
  assert.match(root.querySelector('.queue-note').textContent, /share its browser tabs again/);
  rows(root)[0].querySelector('.queue-more').click();
  assert.ok(menuItems(root).includes('Resume from checkpoint'));
});

test('menu actions send the matching queue action for that message', async () => {
  const { panel, root, calls } = mount();
  panel.render(queue, { idle: true });
  root.querySelector('.queue-bar').click();
  for (const [index, label, action] of [[0, 'Send now', 'run'], [2, 'Resume from checkpoint', 'resume'], [1, 'Move up', 'earlier'], [1, 'Move down', 'later'], [1, 'Remove', 'remove']]) {
    choose(root, index, label); await tick();
    assert.deepEqual(calls.at(-1), { id: queue[index].id, action });
  }
});

test('editing keeps the draft through redraws, saves through edit, and shows a refusal inline', async () => {
  let refuse = true;
  const { panel, root, calls } = mount(async () => { if (refuse) throw Error('This message has already left the queue or changed. Your edits are still here.'); });
  panel.render(queue, { idle: false });
  root.querySelector('.queue-bar').click();
  choose(root, 1, 'Edit');
  const field = root.querySelector('.queue-edit');
  assert.equal(field.value, 'Draft a reply to the venue');
  field.value = 'Draft a polite reply to the venue'; field.dispatchEvent(new window.Event('input'));
  panel.render([...queue, { id: id(4), text: 'Another one' }], { idle: false });
  assert.equal(root.querySelector('.queue-edit').value, 'Draft a polite reply to the venue', 'a new state keeps the draft');
  [...root.querySelectorAll('.queue-edit-actions button')].find(node => node.textContent === 'Save').click(); await tick();
  assert.deepEqual(calls.at(-1), { id: id(2), action: 'edit', text: 'Draft a polite reply to the venue' });
  assert.match(root.querySelector('.queue-issue').textContent, /Your edits are still here/);
  assert.equal(root.querySelector('.queue-edit').value, 'Draft a polite reply to the venue');
  refuse = false;
  [...root.querySelectorAll('.queue-edit-actions button')].find(node => node.textContent === 'Save').click(); await tick();
  assert.equal(root.querySelector('.queue-edit'), null);
  assert.equal(root.querySelector('.queue-issue').hidden, true);
});

test('an edit whose message has already started stays on screen to copy', () => {
  const { panel, root } = mount();
  panel.render(queue, { idle: false });
  root.querySelector('.queue-bar').click();
  choose(root, 0, 'Edit');
  panel.render([]);
  assert.equal(root.hidden, false);
  assert.equal(root.querySelector('.queue-edit').value, queue[0].text);
  assert.match(root.textContent, /started before your edit was saved/);
  [...root.querySelectorAll('.queue-edit-actions button')].find(node => node.textContent === 'Cancel').click();
  panel.render([]);
  assert.equal(root.hidden, true);
});

test('dragging a row by its handle moves it before or after the row it is dropped on', async () => {
  const { panel, root, calls } = mount();
  panel.render(queue, { idle: false });
  root.querySelector('.queue-bar').click();
  rows(root).forEach((row, index) => { row.getBoundingClientRect = () => ({ top: index * 40, bottom: index * 40 + 40, height: 40 }); });
  const handle = rows(root)[0].querySelector('.queue-handle');
  const pointer = (type, clientY) => handle.dispatchEvent(new window.MouseEvent(type, { bubbles: true, clientY, button: 0 }));
  pointer('pointerdown', 20);
  assert.ok(rows(root)[0].classList.contains('queue-dragging'));
  pointer('pointermove', 110);
  assert.equal(rows(root)[2].dataset.drop, 'after');
  pointer('pointerup', 110); await tick();
  assert.deepEqual(calls.at(-1), { id: id(1), action: 'move', target_id: id(3), placement: 'after' });
  assert.equal(root.querySelector('.queue-dragging'), null);
});

test('the handle moves a row with the arrow keys', async () => {
  const { panel, root, calls } = mount();
  panel.render(queue, { idle: false });
  root.querySelector('.queue-bar').click();
  rows(root)[1].querySelector('.queue-handle').dispatchEvent(new window.KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true })); await tick();
  assert.deepEqual(calls.at(-1), { id: id(2), action: 'earlier' });
  rows(root)[2].querySelector('.queue-handle').dispatchEvent(new window.KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true })); await tick();
  assert.equal(calls.length, 1, 'the last row cannot move later');
});

test('Clear all removes every message, last first, and stops at a refusal', async () => {
  const { panel, root, calls } = mount(async (item, action) => { if (item.id === id(1)) throw Error('Return to the conversation to change queued messages.'); });
  panel.render(queue, { idle: false });
  root.querySelector('.queue-bar').click();
  root.querySelector('.queue-clear').click();
  for (let i = 0; i < 5; i++) await tick();
  assert.deepEqual(calls.map(call => [call.id, call.action]), [[id(3), 'remove'], [id(2), 'remove'], [id(1), 'remove']]);
  assert.match(root.querySelector('.queue-issue').textContent, /Return to the conversation/);
});
