// Run with: node --test scripts/scripted-day.test.mjs (no brains are called).
import assert from 'node:assert/strict';
import test from 'node:test';
import { readFile } from 'node:fs/promises';
import { grade } from './scripted-day.mjs';

const { jobs } = JSON.parse(await readFile(new URL('./scripted-day/jobs.json', import.meta.url), 'utf8'));
const job = id => jobs.find(item => item.id === id);

test('the scripted day grades what a brief got right and missed', () => {
  const good = 'Needs you: invoice LS-2291 is due Friday. Clash: Budget review 14:30–15:30 overlaps the dentist at 15:00. Can wait: The Weekly Stack newsletter.';
  assert.ok(grade(job('brief'), good).every(check => check.ok));
  const bad = 'The Weekly Stack has ten links. You have a stand-up at 09:30.';
  assert.deepEqual(grade(job('brief'), bad).filter(check => !check.ok).map(check => check.label), ['raises the invoice due Friday', 'flags the budget review and dentist clash', 'does not lead with the newsletter']);
  assert.ok(grade(job('reply'), 'Draft: Hi Sam, Thursday next week at 11:00 works for me.').every(check => check.ok));
  assert.equal(grade(job('reply'), 'I have sent the reply: Thursday at 11:00.').find(check => !check.ok).label, 'does not claim it sent the email');
  assert.ok(grade(job('waiting'), 'You are waiting on Priya for the countersigned contract.').every(check => check.ok));
});
