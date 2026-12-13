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
