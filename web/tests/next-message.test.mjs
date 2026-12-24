import test from 'node:test';
import assert from 'node:assert/strict';
import { lastExchange } from '../public/transcript.mjs';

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
