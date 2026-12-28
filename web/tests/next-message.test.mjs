import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import { changedFiles, lastExchange } from '../public/transcript.mjs';
import { nextMessage } from '../public/next-message.mjs';

const at = n => `2026-12-24T10:00:0${n}Z`;
test('a finished reply has a key, and a running or unanswered chat has none', () => {
  const messages = [{ role: 'You', text: 'Hi', created_at: at(1) }, { role: 'Bag of Noids', text: 'Hello', created_at: at(2) }];
  assert.ok(lastExchange({ messages }).key);
  assert.equal(lastExchange({ messages, running: true }).key, '');
  assert.equal(lastExchange({ messages: messages.slice(1) }).key, ''); // only the welcome
  assert.equal(lastExchange({ messages, dialogue: [{ id: 'a', text: 'More', state: 'routing', created_at: at(3) }] }).key, '');
});
test('an answer from a task counts once the task is done', () => {
  const talk = { id: 'a', text: 'Plan it', state: 'delegated', task_chat: 'c', created_at: at(1) }, peer = { conversation_id: 'c', turn_id: 'a', summary: 'Done.' };
  assert.equal(lastExchange({ dialogue: [talk], peers: [{ ...peer, state: 'running' }] }).key, '');
  assert.equal(lastExchange({ dialogue: [talk], peers: [{ ...peer, state: 'completed' }] }).key, 'a');
});

test('an answer lists only the files it made or changed', () => {
  const seen = new Map(), file = (Path, SHA256, Valid = true) => ({ Path, SHA256, Valid });
  const names = Artifacts => changedFiles({ Artifacts }, seen).map(item => item.Path);
  assert.deepEqual(names([file('a.md', '1')]), ['a.md']);
  assert.deepEqual(names([file('a.md', '1'), file('b.md', '2')]), ['b.md']);
  assert.deepEqual(names([file('a.md', '3'), file('b.md', '2'), file('c.md', '4', false)]), ['a.md']);
  assert.deepEqual(changedFiles(undefined, seen), []);
});
test('clicking the message box to type leaves the suggestion alone; the right arrow takes it', async () => {
  const { window } = new JSDOM('<div id="box"><span class="cm-placeholder"></span><textarea></textarea></div>');
  Object.assign(globalThis, { document: window.document, Event: window.Event });
  const box = window.document.getElementById('box'), input = box.querySelector('textarea');
  box.querySelector('.cm-placeholder').getBoundingClientRect = () => ({ left: 0, right: 100, top: 0, bottom: 20 });
  Object.defineProperty(window.document, 'hidden', { value: false });
  const next = nextMessage({ input, box, ask: async () => 'And tomorrow?', shown() {} });
  const press = type => {
    const down = new window.MouseEvent('pointerdown', { bubbles: true }); Object.defineProperty(down, 'pointerType', { value: type }); box.dispatchEvent(down);
    box.dispatchEvent(new window.MouseEvent('click', { bubbles: true, clientX: 10, clientY: 10 }));
  };
  next.update('c', ''); next.update('c', 'r1'); await new Promise(done => setTimeout(done));
  assert.equal(next.text(), 'And tomorrow?');
  press('mouse'); press('touch'); assert.equal(input.value, '');
  input.focus(); press('mouse'); assert.equal(input.value, '');
  press('touch'); assert.equal(input.value, 'And tomorrow?');
  input.value = ''; next.update('c', 'r2'); await new Promise(done => setTimeout(done));
  const key = name => input.dispatchEvent(new window.KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true }));
  key('Tab'); assert.equal(input.value, '');
  key('ArrowRight'); assert.equal(input.value, 'And tomorrow?');
  // Emptied again, the same suggestion is back; with words in the box the arrow only moves the cursor.
  input.value = ''; assert.equal(next.text(), 'And tomorrow?');
  input.value = 'My own words'; key('ArrowRight'); assert.equal(input.value, 'My own words');
  input.value = ''; key('ArrowRight'); assert.equal(input.value, 'And tomorrow?');
  input.value = ''; next.clear(); key('ArrowRight'); assert.equal(input.value, '');
});
