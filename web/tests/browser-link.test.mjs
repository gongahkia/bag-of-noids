import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { randomUUID } from 'node:crypto';
import test from 'node:test';
import { browserLink } from '../browser-link.mjs';
import { fixture } from './fixture.mjs';

const origin = 'chrome-extension://' + 'a'.repeat(32);
const tab = { id: 'tab-11111111', url: 'http://127.0.0.1:52008' };
const message = (id, name, args) => ({ role: 'assistant', tool_calls: [
  { id, type: 'function', function: { name, arguments: JSON.stringify(args) } },
] });

async function page(app) {
  const cancel = new AbortController();
  try {
    const response = await fetch(app.url + '/api/events', { signal: cancel.signal });
    const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
    let data = '';
    while (!data.includes('\n\n')) data += (await reader.read()).value;
    return JSON.parse(data.slice(6, data.indexOf('\n\n')));
  } finally { cancel.abort(); }
}

async function client(t, options) {
  const app = await fixture({ chatCount: 1, ...options });
  t.after(() => app.close());
  const { context } = await page(app);
  let token;
  const post = async (path, body, headers, expected = 200) => {
    const result = await fetch(app.url + '/api/browser-' + path, {
      method: 'POST', headers: { 'content-type': 'application/json', ...headers }, body: JSON.stringify(body),
    });
    const value = await result.json();
    assert.equal(result.status, expected, path + ' ' + body.op + ' failed with ' + (value.error || result.status));
    return value;
  };
  const desktop = (body, code) => post('panel', { context, ...body }, { origin: app.url }, code);
  const extension = (body, code, extra = {}) => post('link', body, {
    origin, 'x-hcb-link': '1', ...(token ? { authorization: 'Bearer ' + token } : {}), ...extra,
  }, code);
  const pair = async () => {
    const offer = await desktop({ op: 'begin' });
    assert.equal(offer.code.slice(0, offer.code.indexOf('-')), new URL(app.url).port);
    const code = offer.code.slice(offer.code.indexOf('-') + 1);
    const value = await extension({ op: 'pair', code });
    token = value.token;
    assert.equal(typeof token, 'string');
    return code;
  };
  const access = async (scope, paused) => {
    const changing = desktop({ op: paused ? 'pause' : 'resume', session: scope.session, policy: scope.policy });
    const pending = await command(extension, 'access');
    assert.equal(pending.params.paused, paused);
    await extension({ op: 'reply', session: scope.session, id: pending.id, result: { paused } });
    await changing;
    const view = await desktop({ op: 'status' });
    assert.equal(view.paused, paused);
    return view;
  };
  return { app, pair, extension, desktop, access, post };
}

async function command(extension, name) {
  let version;
  for (let i = 0; i < 30; i++) {
    const next = await extension({ op: 'next', version });
    version = next.view.version;
    if (next.command) {
      assert.equal(next.command.method, name);
      return next.command;
    }
  }
  throw new Error('Missing browser action ' + name);
}

test('paired history and a streaming reply hide credential values across line breaks', async t => {
  const state = {
    running: true, title: 'Review access_token=title-fixture',
    dialogue: [{
      text: 'Read the public release notes.\n{"client_secret":"embedded-fixture"}',
      response: 'Release ready.\nRefresh token:\nvalue-fixture\n-----BEGIN PRIVATE KEY-----\nkey-fixture\n-----END PRIVATE KEY-----',
    }],
    activity: { entries: [{ kind: 'text', text: 'Waiting.\naccess_token=stream-fixture' }] },
  };
  const host = Object.assign(new EventEmitter(), {
    context: 'conversation:release', backend: { state }, sessions: { workers: new Set() },
  });
  const link = browserLink({ host });
  t.after(() => link.close());
  const offer = await link.desktop({ op: 'begin', context: host.context }, 50222);
  const { view } = await link.extension(origin, '', { op: 'pair', code: offer.code.slice(6) });
  assert.match(view.messages[0].text, /public release notes/);
  assert.match(view.messages[1].text, /Release ready/);
  assert.ok(!view.messages.some(row => row.reusable));
  assert.match(view.stream, /Waiting/);
  assert.doesNotMatch(JSON.stringify(view), /-fixture/);
});

test('the browser shortcut namespace follows the paired profile and chat without exposing their paths', async t => {
  const host = Object.assign(new EventEmitter(), {
    context: 'conversation:quiet-pier', backend: { state: {} }, sessions: { workers: new Set() },
    backendStateRoot: '/profile/oak-shore',
  });
  const link = browserLink({ host });
  t.after(() => link.close());
  async function space() {
    const offer = await link.desktop({ op: 'begin', context: host.context }, 50222);
    const { view } = await link.extension(origin, '', { op: 'pair', code: offer.code.slice(6) });
    assert.match(view.shortcutScope, /^[a-f0-9]{64}$/);
    assert.doesNotMatch(JSON.stringify(view), /quiet-pier|oak-shore/);
    assert.equal((await link.desktop({ op: 'status' })).shortcutScope, undefined);
    await link.desktop({ op: 'revoke' });
    return view.shortcutScope;
  }
  const saved = await space();
  assert.equal(await space(), saved);
  host.context = 'conversation:another';
  assert.notEqual(await space(), saved);
  host.context = 'conversation:quiet-pier';
  host.backendStateRoot = '/profile/another';
  assert.notEqual(await space(), saved);
});

function skillFixture(t) {
  let time = 0, token, grant, readBarrier;
  const writes = [];
  const row = { id: 'skill-receipts', revision: 'a'.repeat(64), name: 'Travel receipts', text: 'Check for duplicates.', enabled: true };
  const secret = { ...row, id: 'skill-locked', name: 'Token: not-for-panel', text: 'password: secret-fixture' };
  const backend = {
    state: {},
    async personalMemory(call) {
      const result = skills => ({ request_id: call.request_id, skills, catalog: { fact: 'unrelated-private-fact' } });
      if (call.action === 'skill_list') return result([row, secret, { ...row, enabled: false, name: 'Private disabled' }]);
      if (call.action === 'skill_read') {
        await readBarrier?.();
        return result([call.id === row.id ? row : secret]);
      }
      if (call.id && (call.id !== row.id || call.revision !== row.revision)) return { error: 'stale' };
      writes.push(call);
      if (call.action === 'skill_forget') return result([]);
      Object.assign(row, { name: call.name, text: call.text, revision: 'b'.repeat(64) });
      return result([row]);
    },
  };
  const host = Object.assign(new EventEmitter(), {
    backend, context: 'conversation:profile-chat', sessions: { workers: new Set() }, mutable() {},
  });
  const link = browserLink({ host, now: () => time, serialized: callback => Promise.resolve().then(callback) });
  t.after(() => link.close());
  const desktop = (op = 'status', body = {}) => link.desktop({ context: host.context, op, ...body }, 50222);
  const extension = (body, from = origin) => link.extension(from, 'Bearer ' + token, body, 50222);
  const request = (action, body = {}) => extension({ op: 'skills', grant, action, ...body });
  async function pair(skills = false) {
    const offer = await desktop('begin', { skills });
    const paired = await extension({ op: 'pair', code: offer.code.slice(6), skills: true });
    token = paired.token;
    grant = paired.view.skillGrant;
    return paired.view;
  }
  async function access(allowed) {
    const { accessID } = await desktop();
    await desktop('skill-access', { accessID, allowed });
    const view = (await extension({ op: 'next' })).view;
    grant = view.skillGrant;
    return { accessID, grant };
  }
  return { pair, access, request, extension, desktop, writes, row, secret, host, advance: ms => { time += ms; }, barrier: fn => { readBarrier = fn; } };
}

test('saved skills require separate owner access, disclose only the selected revision and bind review to the original proposal', async t => {
  const { pair, desktop, request, extension, access, row, secret, writes } = skillFixture(t);
  assert.equal((await pair()).skillGrant, undefined);
  await assert.rejects(request('list'), { status: 403 });
  await assert.rejects(extension({ op: 'skill-access', allowed: true }), { status: 403 });
  const { accessID, grant } = await access(true);
  await assert.rejects(desktop('skill-access', { accessID, allowed: false }), { status: 403 });
  await assert.rejects(extension({ op: 'skills', action: 'list', grant }, 'chrome-extension://' + 'b'.repeat(32)), { status: 403 });
  const { id, revision, name, text } = row;
  assert.deepEqual(await request('list'), { skills: [{ id, revision, name }] });
  assert.deepEqual(await request('read', { id, revision }), { skill: { id, revision, name, text } });
  await assert.rejects(request('read', secret), { status: 409 });
  await assert.rejects(request('read', { id, revision: 'c'.repeat(64) }), { status: 409 });
  for (const text of ['/new', '  / run', 'http://example.org/path?secret=a', 'api_key=abc', 'h\u202eide', 'x'.repeat(4001)]) {
    await assert.rejects(request('create', { name, text }), { status: 409 });
  }
  const change = { id, revision, name: 'New receipts', text: 'Group by month.' };
  const { proposal } = await request('edit', change);
  const { pendingSkill } = await desktop();
  assert.equal(pendingSkill.id, proposal);
  assert.deepEqual(pendingSkill.before, { id, revision, name, text });
  assert.equal(pendingSkill.text, change.text);
  assert.doesNotMatch(JSON.stringify(await extension({ op: 'next' })), /Group by month|Check for duplicates|secret-fixture|unrelated-private-fact/);
  assert.equal((await desktop('status', { context: 'other' })).pendingSkill, undefined);
  await assert.rejects(request('edit', change), { status: 409 });
  await assert.rejects(extension({ op: 'review-skill', id: proposal, approved: true }), { status: 403 });
  const approve = { id: proposal, approved: true, text: 'other' };
  await assert.rejects(desktop('review-skill', { ...approve, context: 'other' }), { status: 403 });
  await assert.rejects(desktop('review-skill', { ...approve, id: randomUUID() }), { status: 409 });
  assert.equal(writes.length, 0);
  await desktop('review-skill', approve);
  assert.equal(writes.length, 1);
  assert.deepEqual(writes[0], { request_id: writes[0].request_id, action: 'skill_edit', ...change });
  assert.equal(row.text, change.text);
  await assert.rejects(desktop('review-skill', approve), { status: 409 });
  const deletion = await request('forget', { id, revision: row.revision });
  assert.equal((await desktop()).pendingSkill.before.text, change.text);
  await desktop('review-skill', { id: deletion.proposal, approved: true });
  assert.equal(writes.length, 2);
  assert.equal(writes[1].action, 'skill_forget');
  assert.equal(writes[1].revision, row.revision);
});

test('cancellation, expiry, stale edits and lost pairing discard proposed skill changes', async t => {
  const { pair, access, desktop, request, extension, writes, row, advance, host } = skillFixture(t);
  const { skillGrant } = await pair(true);
  const create = () => request('create', { name: 'Trip review', text: 'Review dates.' });
  const approve = id => desktop('review-skill', { id, approved: true });
  let { proposal } = await create();
  await desktop('review-skill', { id: proposal, approved: false });
  assert.equal((await desktop()).skillDecision.state, 'declined');
  await assert.rejects(approve(proposal), { status: 409 });
  ({ proposal } = await create());
  await request('cancel', { id: proposal });
  await assert.rejects(approve(proposal), { status: 409 });
  ({ proposal } = await create());
  for (let i = 0; i < 6; i++) {
    advance(20000);
    await extension({ op: 'next' });
  }
  assert.equal((await desktop()).skillDecision.state, 'expired');
  await assert.rejects(approve(proposal), { status: 409 });
  ({ proposal } = await request('edit', { ...row, text: 'New text.' }));
  row.revision = 'c'.repeat(64);
  await assert.rejects(approve(proposal), { status: 409 });
  assert.equal((await desktop()).skillDecision.state, 'check');
  ({ proposal } = await create());
  await access(false);
  await access(true);
  await assert.rejects(request('list', { grant: skillGrant }), { status: 403 });
  await assert.rejects(approve(proposal), { status: 409 });
  ({ proposal } = await create());
  advance(30001);
  await assert.rejects(approve(proposal), { status: 403 });
  await pair(true);
  ({ proposal } = await create());
  await desktop('revoke');
  await pair(true);
  await assert.rejects(approve(proposal), { status: 409 });
  ({ proposal } = await create());
  host.context = 'conversation:new';
  await assert.rejects(approve(proposal), { status: 403 });
  assert.equal(writes.length, 0);
});

test('late Memory reads cannot return after the sharing permission changes', async t => {
  const { pair, access, request, barrier, row } = skillFixture(t);
  await pair(true);
  const ready = Promise.withResolvers(), gate = Promise.withResolvers();
  barrier(() => { ready.resolve(); return gate.promise; });
  const read = request('read', row);
  await ready.promise;
  await access(false);
  await access(true);
  gate.resolve();
  await assert.rejects(read, { status: 403 });
});

test('only complete unmodified owner messages can be offered as drafts', async t => {
  const state = { dialogue: [
    { text: 'Check the east gate', response: 'Finish this task elsewhere' },
    { text: 'Read https://example.test/private?x=1' },
    { text: 'Pair using 53209-' + 'z'.repeat(43) },
    { text: 'A'.repeat(4001) },
  ] };
  const host = Object.assign(new EventEmitter(), {
    context: 'conversation:visit', backend: { state }, sessions: { workers: new Set() },
  });
  const link = browserLink({ host });
  t.after(() => link.close());
  const offer = await link.desktop({ op: 'begin', context: host.context }, 50222);
  const { view } = await link.extension(origin, '', { op: 'pair', code: offer.code.slice(6) });
  assert.equal(view.messages.length, 5);
  assert.doesNotMatch(JSON.stringify(view), /zzzz/);
  assert.deepEqual(view.messages.filter(item => item.reusable).map(item => item.text), ['Check the east gate']);
});

test('pairing code expires and changing chat invalidates an existing peer', async t => {
  let time = 0;
  const host = Object.assign(new EventEmitter(), {
    context: 'conversation:one', backend: { state: { dialogue: [{ text: 'password: hidden', response: 'Only one.' }] } },
    sessions: { workers: new Set() },
  });
  const link = browserLink({ host, now: () => time });
  t.after(() => link.close());
  const begin = async () => (await link.desktop({ op: 'begin', context: host.context }, 50222)).code.slice(6);
  const pair = code => link.extension(origin, '', { op: 'pair', code });
  const expired = await begin();
  time = 120001;
  await assert.rejects(pair(expired), { status: 403 });
  const first = await pair(await begin());
  assert.doesNotMatch(JSON.stringify(first.view), /hidden/);
  host.context = 'conversation:two';
  host.emit('change');
  await assert.rejects(link.extension(origin, 'Bearer ' + first.token, { op: 'next' }), { status: 403 });
  assert.equal((await link.desktop({ op: 'status' })).paired, false);
});

test('extension pairing is one-use, host and origin restricted, and revocable', { timeout: 30000 }, async t => {
  const { app, desktop, extension, pair, post } = await client(t);
  await post('panel', { op: 'begin' }, { origin }, 403);
  await post('link', { op: 'pair' }, { origin: app.url }, 403);
  await post('link', { op: 'pair' }, { origin }, 403);
  await extension({ op: 'pair', code: 'wrong' }, 403);
  const code = await pair();
  await extension({ op: 'pair', code }, 403);
  await extension({ op: 'next' }, 403, { origin: origin.replaceAll('a', 'b') });
  await extension({ op: 'next' }, 403, { authorization: 'Bearer wrong' });
  await extension({ op: 'share', tabs: [{ ...tab, url: app.url }], capture: false }, 409);
  await extension({ op: 'share', tabs: [{ ...tab, url: tab.url + '/private?token=x' }], capture: false }, 409);
  const state = await desktop({ op: 'status' });
  assert.ok(state.paired);
  assert.equal(JSON.stringify(state).includes(code), false);
  await desktop({ op: 'revoke' });
  await extension({ op: 'next' }, 403);
  assert.equal(app.payloads.length, 0);
});

test('unconsumed actions block replay, sharing starts paused and task admission pins the tab policy', { timeout: 40000 }, async t => {
  const { extension, pair, desktop, access } = await client(t);
  await pair();
  const sharing = await extension({ op: 'share', tabs: [tab], capture: false });
  assert.equal(sharing.paused, true);
  assert.equal(sharing.tabs[0].id, tab.id);
  const send = { op: 'send', id: randomUUID(), text: 'Read the page', useTabs: true, session: sharing.session, policy: sharing.policy };
  await extension(send, 409);
  const running = await access(sharing, false);
  await extension(send, 409);
  await extension({ op: 'reply', session: running.session, id: 1, result: { paused: false } }, 409);
  const paused = await access(running, true);
  assert.equal(paused.history.at(-1).action, 'pause');
  await extension({ op: 'stop', session: running.session });
  const end = await desktop({ op: 'status' });
  assert.equal(end.session, undefined);
  assert.equal(end.paired, true);
});

test('a browser task needs the exact action review, never sends a second command, and retains redacted activity', { timeout: 60000 }, async t => {
  let step = 0;
  const { app, extension, pair, desktop, access } = await client(t, { inlineWork: true, respond: (payload, { classification }) => {
    if (classification || !payload.tools?.some(tool => tool.function?.name === 'browser_snapshot')) return;
    if (step++ === 0) return message('read', 'browser_snapshot', { tab_id: tab.id });
    if (step === 2) return message('type', 'browser_fill', { tab_id: tab.id, ref: 'input-234', value: 'cedar-731' });
    return { role: 'assistant', content: 'The town field was filled.' };
  } });
  await pair();
  const view = await access(await extension({ op: 'share', tabs: [tab], capture: false }), false);
  const { session, policy } = view;
  const send = { op: 'send', id: randomUUID(), text: 'Fill the town on the shared page.', useTabs: true, session, policy };
  await extension(send);
  await extension(send, 409);
  const read = await command(extension, 'snapshot');
  const snapshot = { tab_id: tab.id, url: tab.url, text: 'Private fixture content', elements: [{ ref: 'input-234', role: 'textbox', name: 'Town' }] };
  await extension({ op: 'reply', session, id: read.id, result: snapshot });
  let review;
  for (let i = 0; i < 120 && !review; i++) {
    review = (await desktop({ op: 'status' })).review;
    if (!review) await new Promise(resolve => setTimeout(resolve, 50));
  }
  assert.ok(review, 'browser action review not available');
  assert.equal(review.target, 'Town');
  assert.equal(review.action, 'fill');
  await extension({ op: 'review', id: 'stale', session, policy, approved: true }, 409);
  await extension({ op: 'review', id: review.id, session, policy, approved: true });
  const fill = await command(extension, 'fill');
  assert.equal(fill.params.value, 'cedar-731');
  assert.equal((await extension({ op: 'next' })).command, undefined);
  await extension({ op: 'reply', session, id: fill.id, result: snapshot });
  await extension({ op: 'reply', session, id: fill.id, result: snapshot }, 409);
  const history = (await desktop({ op: 'status' })).history;
  assert.equal(history.filter(item => item.action === 'fill').length, 1);
  assert.doesNotMatch(JSON.stringify(history), /cedar-731|Private fixture|Town/);
  assert.ok(app.payloads.length);
});

test('paired chat surfaces a failed admission and retained child response without approval details', async t => {
  const backend = { state: { dialogue: [
    { text: 'Try one', state: 'failed', issue: 'internal path should stay here', created_at: '2030-02-02T02:00:00Z' },
    { text: 'Try two', state: 'completed', task_result: 'The pickup was confirmed.', created_at: '2030-02-03T03:00:00Z' },
  ], messages: [{ role: 'Hot Cross Buns', text: 'internal approval payload', result: { kind: 'approval' } }] } };
  const host = Object.assign(new EventEmitter(), { context: 'chat', backend, sessions: { workers: new Set([backend]) } });
  const link = browserLink({ host });
  t.after(() => link.close());
  const { code } = await link.desktop({ op: 'begin', context: 'chat' }, 50123);
  const { view } = await link.extension(origin, '', { op: 'pair', code: code.slice(6) });
  const serialized = JSON.stringify(view.messages);
  assert.match(serialized, /Message failed/);
  assert.match(serialized, /pickup was confirmed/);
  assert.doesNotMatch(serialized, /internal/);
});

test('registering an upload on the first task changes the policy without exposing its data or path', { timeout: 40000 }, async t => {
  const { extension, pair, access, desktop } = await client(t);
  await pair();
  const view = await access(await extension({ op: 'share', tabs: [tab], capture: false }), false);
  const upload = { op: 'upload', session: view.session, policy: view.policy, name: 'trip.csv', data: Buffer.from('Friday').toString('base64') };
  for (const name of ['../trip.csv', 'NUL.txt', 'aux', 'trip.csv.']) await extension({ ...upload, name }, 409);
  await extension(upload);
  const current = await desktop({ op: 'status' });
  assert.notEqual(current.policy, view.policy);
  assert.equal(current.uploads[0].name, 'trip.csv');
  assert.doesNotMatch(JSON.stringify(current), /Friday|browser-share-/);
  await extension({ ...upload, name: 'other.csv' }, 409);
});

test('only the paired dialogue, public stream and delivered updates travel to the panel', async t => {
  const state = {
    title: 'Kitchen rota', running: true,
    dialogue: Array.from({ length: 21 }, (_, i) => ({ sequence: i + 1, text: 'Ask ' + i, response: 'Reply ' + i })),
    messages: [
      { role: 'Assistant', text: 'Review detail', result: { kind: 'approval' } },
      { role: 'Tool', text: 'unshared result' },
    ],
    chat_updates: [
      { title: 'Quiet update', summary: 'do not show' },
      { delivered: true, title: 'Rota', summary: 'Room 3', next_step: 'Bring tea' },
    ],
    activity: { entries: [{ kind: 'reasoning', text: 'never visible' }, { kind: 'text', text: 'Writing **now**. password: hidden' }] },
  };
  const host = Object.assign(new EventEmitter(), {
    context: 'conversation:rota', backend: { state }, sessions: { workers: new Set() },
  });
  const link = browserLink({ host, serialized: fn => fn() });
  t.after(() => link.close());
  const code = (await link.desktop({ op: 'begin', context: host.context }, 50808)).code.slice(6);
  const { view, token } = await link.extension(origin, '', { op: 'pair', code });
  const request = op => link.extension(origin, 'Bearer ' + token, { op });
  assert.equal(view.title, state.title);
  assert.equal(view.messages.length, 24);
  assert.equal(view.more, true);
  assert.match(view.stream, /^Writing/);
  assert.doesNotMatch(JSON.stringify(view), /never visible|Quiet update|hidden|unshared|Review detail/);
  assert.equal(view.messages.at(-1).text, 'Rota\nRoom 3\nBring tea');
  state.activity.entries.push({ kind: 'thinking', text: 'private draft' });
  await request('older');
  const full = (await request('next')).view;
  assert.equal(full.stream, '');
  assert.equal(full.messages.length, 43);
  assert.equal(full.more, false);
  await assert.rejects(request('older'), { status: 403 });
  host.context = 'conversation:other';
  host.backend = { state: { title: 'New private conversation' } };
  await assert.rejects(request('next'), { status: 403 });
});
