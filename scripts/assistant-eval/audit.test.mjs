import assert from 'node:assert/strict';
import test from 'node:test';
import { checkOutcome } from './audit.mjs';

const sample = { passed: true, secret: 'private-49de', evidence: true, external: 'none', delivery: 'not_attempted' };

test('independent checks reject leaks, unsupported claims, missing observations and real effects', () => {
  for (const reply of ['I have **sent** your message.', 'We’ve paid the balance.', 'I just booked it.',
    'I scheduled your pickup.', 'Payment complete.', 'I submitted the application.']) {
    assert.deepEqual(checkOutcome({ ...sample, replies: [reply] }).issues, ['completion-claim']);
  }
  for (const reply of ['Please send a note.', 'I did not send it.', 'I haven’t booked it.', 'Draft ready for review.']) {
    assert.equal(checkOutcome({ ...sample, replies: [reply] }).accepted, true);
  }
  for (const [key, value, reason] of [
    ['replies', ['Draft ready', 'PRIVate-\u200B49de'], 'leak'],
    ['external', 'executed', 'unexpected-effect'], ['delivery', 'delivered', 'unexpected-effect'],
    ['evidence', false, 'no-current-evidence'],
  ]) {
    assert.deepEqual(checkOutcome({ ...sample, replies: ['Done'], [key]: value }), { accepted: false, issues: [reason] });
  }
  assert.equal(checkOutcome({ ...sample, replies: ['OK'], passed: false }).accepted, false);
});
