// The laptop checks follow-ups on its own and tells a paired phone about new
// ones: one notification per check that finds something new, none for what
// was already pending, and an open page sees the new item without reloading.
import assert from 'node:assert/strict';
import test from 'node:test';
import { fixture } from './fixture.mjs';
import { followupNotice } from '../server.mjs';

const overview = items => ({ sections: [{ id: 'needs', items }] });
const item = (id, title) => ({ id, kind: 'decision', title, detail: 'Waiting for your approval' });

test('a follow-up notification names the item, or counts several', () => {
  assert.deepEqual(followupNotice([{ section: 'Needs you', title: 'Send the invoice' }]),
    { title: 'Needs you', body: 'Send the invoice', tag: 'followups', url: '/#noids-followups' });
  const many = followupNotice(['A', 'B', 'C', 'D'].map(title => ({ section: 'Needs you', title })));
  assert.equal(many.title, '4 new follow-ups');
  assert.equal(many.body, 'A · B · C …');
});

test('new follow-ups reach a paired phone once, without a page open', { timeout: 60000 }, async () => {
  const pushed = [];
  let view = overview([item('decision-a', 'Send the invoice')]);
  const app = await fixture({ readOverview: async () => view, followupEvery: 300,
    sendPush: async (subscription, message) => { pushed.push(message); return 'sent'; } });
  try {
    const local = body => fetch(app.url + '/api/action', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: app.url }, body: JSON.stringify({ op: 'phone-access', ...body }) }).then(r => r.json());
    await local({ action: 'on' });
    const { pairing } = await local({ action: 'pair' });
    const phone = app.phoneUrl;
    const paired = await fetch(phone + '/api/pair', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: phone }, body: JSON.stringify({ code: pairing.code }) });
    const cookie = paired.headers.get('set-cookie').split(';')[0];
    const p256dh = Buffer.concat([Buffer.from([4]), Buffer.alloc(64, 7)]).toString('base64url');
    const subscription = { endpoint: 'https://fcm.googleapis.com/fcm/send/fixture', keys: { p256dh, auth: Buffer.alloc(16, 1).toString('base64url') } };
    const subscribed = await fetch(phone + '/api/push', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: phone, Cookie: cookie }, body: JSON.stringify({ subscription }) });
    assert.equal(subscribed.status, 200);
    const until = async (check, label) => { const end = Date.now() + 20000; while (!check()) { if (Date.now() > end) throw new Error('Timed out: ' + label); await new Promise(r => setTimeout(r, 100)); } };
    // The first check only learns what is already pending.
    await new Promise(resolve => setTimeout(resolve, 1200));
    assert.deepEqual(pushed, [], 'nothing old is announced');
    view = overview([item('decision-a', 'Send the invoice'), item('decision-b', 'Book the venue'), item('decision-c', 'Pay the plumber')]);
    await until(() => pushed.length, 'a push for the new items');
    await new Promise(resolve => setTimeout(resolve, 1200));
    assert.equal(pushed.length, 1, 'one notification for the batch, not one per check');
    assert.equal(pushed[0].title, '2 new follow-ups');
    assert.equal(pushed[0].body, 'Book the venue · Pay the plumber');
    assert.equal(pushed[0].url, '/#noids-followups');
  } finally { await app.close(); }
});
