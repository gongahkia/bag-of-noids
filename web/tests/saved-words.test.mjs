// Text saved in place must reach the page before the action pressed after it.
import assert from 'node:assert/strict';
import test from 'node:test';
import { savedWords } from '../public/saved-words.mjs';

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
