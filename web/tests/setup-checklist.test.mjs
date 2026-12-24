import assert from 'node:assert/strict';
import test from 'node:test';
import { setupChecklist } from '../setup-checklist.mjs';
import { followups } from '../followups.mjs';

test('the checklist raises only the next missing step, from what is actually true', async () => {
  let signed = false, clock = 0;
  const state = { subscription_google: false, daily_brief: false, google: [{ service: 'Gmail', ok: false, detail: 'Connect Gmail in Codex.' }, { service: 'Google Calendar', ok: true, detail: 'ok' }] };
  const reads = [];
  const checklist = setupChecklist({
    now: () => clock,
    clis: { list: async () => [{ kind: 'codex', name: 'Codex', installed: true, signed_in: signed }] },
    read: async args => { reads.push(args.join(' ')); return { subscription_google: state.subscription_google, daily_brief: state.daily_brief, ...(args.includes('--google') ? { google: state.google } : {}) }; },
  });
  const step = async () => (await checklist.items())[0];

  assert.equal((await step()).id, 'setup:coding');
  assert.equal((await step()).title, 'Sign in with ChatGPT'); assert.deepEqual((await step()).action, { kind: 'sign-in', label: 'Sign in' });
  assert.deepEqual(reads, [], 'nothing else is read before a subscription is signed in');

  signed = true;
  const google = await step();
  assert.equal(google.id, 'setup:google');
  assert.equal(google.action.kind, 'use-subscription-google');

  state.subscription_google = true;
  assert.equal((await step()).id, 'setup:google-check');
  assert.equal(reads.filter(value => value.includes('--google')).length, 1, 'the Gmail and Calendar read is reused for six hours');
  checklist.changed();
  const broken = await step();
  assert.equal(broken.id, 'setup:google-check');
  assert.equal(broken.title, 'Gmail isn’t answering yet');
  assert.equal(broken.detail, 'Connect Gmail in Codex.');

  state.google[0].ok = true;
  clock += 6 * 60 * 60 * 1000;
  const brief = await step();
  assert.equal(brief.id, 'setup:brief');
  assert.match(brief.action.text, /daily brief each weekday/);

  state.daily_brief = true;
  assert.equal(await step(), undefined, 'a finished setup raises nothing');
  assert.equal(reads.filter(value => value.includes('--google')).length, 3);
});

test('once setup is done, notifications that reach nowhere are the last step', async () => {
  let reach = { desktop: false, phones: 0 };
  const checklist = setupChecklist({
    clis: { list: async () => [{ kind: 'codex', name: 'Codex', installed: true, signed_in: true }] },
    read: async () => ({ subscription_google: true, daily_brief: true, google: [{ service: 'Gmail', ok: true, detail: 'ok' }] }),
    notifications: async () => reach,
  });
  const step = (await checklist.items())[0];
  assert.equal(step.id, 'setup:notifications');
  assert.equal(step.action.kind, 'notifications-on');
  reach = { desktop: true, phones: 0 };
  assert.deepEqual(await checklist.items(), []);
  reach = { desktop: false, phones: 1 };
  assert.deepEqual(await checklist.items(), [], 'a paired phone that can be notified is enough');
});

test('a dismissed setup step stays away while it is unchanged, and comes first otherwise', async () => {
  const setupItem = { id: 'setup:brief', section: 'Setup', kind: 'setup', title: 'Want a short brief each morning?', detail: 'x', action: { kind: 'ask', label: 'Yes, set it up', text: 'Set up a brief.' } };
  const raised = followups({ read: async () => ({ sections: [{ id: 'needs', items: [{ id: 'a', title: 'Approve the invoice' }] }] }), setup: async () => [setupItem] });
  await raised.refresh(true);
  assert.deepEqual(raised.current().items.map(item => item.id), ['setup:brief', 'needs:a']);
  assert.equal(raised.current().items[0].action.label, 'Yes, set it up');
  await raised.drop('setup:brief');
  await raised.refresh(true);
  assert.deepEqual(raised.current().items.map(item => item.id), ['needs:a']);
});

test('signing in with ChatGPT gives a model to someone who has none, once', async () => {
  let signing = false, signed = false, model = false, told = 0; const reads = [];
  const checklist = setupChecklist({
    clis: { list: async () => [{ kind: 'codex', name: 'Codex', installed: true, signed_in: signed, signing_in: signing }] },
    read: async args => { reads.push(args[0]); if (args[0] === 'use-codex') model = true; return { subscription_google: false, daily_brief: false, model }; },
    gotModel: () => { told++; },
  });
  signing = true;
  assert.equal((await checklist.items())[0].title, 'Finish signing in');
  assert.deepEqual(reads, []);
  signed = true;
  assert.equal((await checklist.items())[0].id, 'setup:google');
  await checklist.items();
  assert.deepEqual(reads, ['check', 'use-codex', 'check', 'check']);
  assert.equal(told, 1, 'the open chat hears about its model once');
});
