// The rules for messages a phone writes while the laptop sleeps
// (public/send-later.mjs). The browser journey is in send-later-page.test.mjs.
import assert from 'node:assert/strict';
import test from 'node:test';
import { alreadySent, readyToSend, newItem, contextConversation, OUTBOX_LIMIT } from '../public/send-later.mjs';

const item = newItem({ text: 'Book the dentist', context: 'conversation:c1', title: 'Errands', now: 5, id: '00000000-0000-4000-8000-000000000001' });
const plain = { context: 'conversation:c1', text: '', uploads: [] };

test('a waiting message keeps what it needs to go out later', () => {
  assert.deepEqual(item, { id: '00000000-0000-4000-8000-000000000001', text: 'Book the dentist', context: 'conversation:c1', title: 'Errands', at: 5, order: 0, state: 'waiting' });
  assert.equal(newItem({ text: 'x', context: 'c', title: 'y'.repeat(500) }).title.length, 120);
  assert.match(newItem({ text: 'x', context: 'c' }).id, /^[a-f0-9-]{36}$/);
  assert.equal(OUTBOX_LIMIT, 20);
  assert.equal(contextConversation('conversation:abc'), 'abc');
  assert.equal(contextConversation('workspace:/tmp/w'), undefined);
});

test('it goes out only to its own chat, connected, with a plain draft', () => {
  const ready = { connected: true, context: 'conversation:c1', draft: plain, pending: undefined };
  assert.equal(readyToSend(item, ready), true);
  assert.equal(readyToSend(item, { ...ready, connected: false }), false, 'laptop still asleep');
  assert.equal(readyToSend(item, { ...ready, context: 'conversation:c2' }), false, 'another chat is open');
  assert.equal(readyToSend(item, { ...ready, draft: undefined }), false, 'draft not loaded yet');
  assert.equal(readyToSend(item, { ...ready, pending: { id: 'x' } }), false, 'another message is unconfirmed');
  assert.equal(readyToSend({ ...item, state: 'failed' }, ready), false, 'a failed message waits for Send again');
  assert.equal(readyToSend({ ...item, state: 'sending' }, ready), false, 'one already going out');
  for (const extra of [{ uploads: [{ id: 'f' }] }, { correction: { id: 'k' } }, { response_quote: { id: 'q' } }, { reply_to_task_id: 't' }, { reply_to_update_id: 'u' }]) {
    assert.equal(readyToSend(item, { ...ready, draft: { ...plain, ...extra } }), false, JSON.stringify(extra));
  }
});

test('a message the laptop already took is recognised by its receipt', () => {
  assert.equal(alreadySent(item, { uploadResult: { request_id: item.id } }), true);
  assert.equal(alreadySent(item, { uploadResult: { request_id: item.id, error: 'The chat is busy.' } }), false);
  assert.equal(alreadySent(item, { uploadResult: { request_id: 'other' } }), false);
  assert.equal(alreadySent(item, undefined), false);
});
