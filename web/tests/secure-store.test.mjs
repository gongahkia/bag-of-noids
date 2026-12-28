// Settings › Secure Store and the approved sign-in, end to end through the
// local host and a stand-in extension, with synthetic sign-ins in an isolated
// fixture profile. The password must reach the extension's sign-in command
// and nothing else: not the page's state, the model, the activity history,
// or any file in the profile outside the test secrets folder.
import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { lookup } from 'node:dns/promises';
import { readdir, readFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { fixture } from './fixture.mjs';

const origin = 'chrome-extension://' + 'a'.repeat(32);
// Sharing needs a host that resolves to a public address: example.com is
// reserved for documentation. Without DNS the sign-in tests are skipped.
const tab = { id: 'tab-22222222', url: 'https://example.com' };
const offline = await lookup('example.com').then(() => false, () => 'example.com does not resolve here');
const password = 'Synthetic-Pass-7Qx!';
const username = 'casey.fixture@example.test';
const message = (id, name, args) => ({ role: 'assistant', tool_calls: [
  { id, type: 'function', function: { name, arguments: JSON.stringify(args) } },
] });

async function events(app) {
  const cancel = new AbortController();
  try {
    const response = await fetch(app.url + '/api/events', { signal: cancel.signal });
    const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
    let data = '';
    while (!data.includes('\n\n')) data += (await reader.read()).value;
    return data;
  } finally { cancel.abort(); }
}

async function files(root, skip) {
  const found = [];
  for (const entry of await readdir(root, { withFileTypes: true, recursive: true })) {
    const path = join(entry.parentPath, entry.name);
    if (entry.isFile() && !path.startsWith(skip)) found.push(path);
  }
  return found;
}

async function passwordNotSaved(root) {
  for (const path of await files(root, join(root, 'secrets'))) {
    // Windows refuses to read a file while the app has it locked. Wait, never skip it.
    for (let tries = 0; ; tries++) try {
      assert.ok(!(await readFile(path)).includes(password), 'password written to ' + path.slice(root.length));
      break;
    } catch (error) {
      // Work-control files come and go while a task finishes; one gone since the listing held nothing.
      if (error.code === 'ENOENT') break;
      if (error.code !== 'EBUSY') throw error;
      if (tries >= 100) throw new Error('still locked after 5 seconds: ' + path.slice(root.length), { cause: error });
      await new Promise(resolve => setTimeout(resolve, 50));
    }
  }
}

async function start(t, options) {
  const app = await fixture({ chatCount: 1, ...options });
  t.after(() => app.close());
  const initial = JSON.parse((await events(app)).match(/^data: (.*)$/m)[1]);
  const action = async (body, expected = 200) => {
    const response = await fetch(app.url + '/api/action', { method: 'POST', headers: { 'content-type': 'application/json', origin: app.url }, body: JSON.stringify({ context: initial.context, ...body }) });
    const value = await response.json();
    assert.equal(response.status, expected, body.op + ' ' + body.action + ': ' + (value.error || response.status));
    return value;
  };
  return { app, context: initial.context, action };
}

// Pairs a stand-in extension, shares the tab and resumes access.
async function share(app, context) {
  let token;
  const post = async (path, body, headers, expected = 200) => {
    const response = await fetch(app.url + '/api/browser-' + path, { method: 'POST', headers: { 'content-type': 'application/json', ...headers }, body: JSON.stringify(body) });
    const value = await response.json();
    assert.equal(response.status, expected, path + ' ' + body.op + ': ' + (value.error || response.status));
    return value;
  };
  const desktop = (body, code) => post('panel', { context, ...body }, { origin: app.url }, code);
  const extension = (body, code) => post('link', body, { origin, 'x-hcb-link': '1', ...(token ? { authorization: 'Bearer ' + token } : {}) }, code);
  const seen = [];
  const command = async name => {
    let version;
    for (let i = 0; i < 30; i++) {
      const next = await extension({ op: 'next', version });
      seen.push(JSON.stringify(next.view));
      version = next.view.version;
      if (next.command) { assert.equal(next.command.method, name); return next.command; }
    }
    throw new Error('Missing browser action ' + name);
  };
  const review = async () => {
    for (let i = 0; i < 160; i++) {
      const value = (await desktop({ op: 'status' })).review;
      if (value) return value;
      await new Promise(resolve => setTimeout(resolve, 50));
    }
    assert.fail('sign-in review not shown');
  };
  const offer = await desktop({ op: 'begin' });
  token = (await extension({ op: 'pair', code: offer.code.slice(offer.code.indexOf('-') + 1) })).token;
  const shared = await extension({ op: 'share', tabs: [tab], capture: false });
  const resuming = desktop({ op: 'resume', session: shared.session, policy: shared.policy });
  const access = await command('access');
  await extension({ op: 'reply', session: shared.session, id: access.id, result: { paused: false } });
  await resuming;
  const { session, policy } = await desktop({ op: 'status' });
  return { desktop, extension, command, review, seen, session, policy };
}

test('Secure Store adds, lists masked, edits and removes sign-ins on the laptop only', { timeout: 30000 }, async t => {
  const { app, action } = await start(t);
  assert.deepEqual(await action({ op: 'credentials' }), { credentials: [] });
  const { credentials: [added] } = await action({ op: 'credentials', action: 'add', site: 'https://www.shop.example.test/login', username, password });
  assert.deepEqual(added, { id: added.id, site: 'shop.example.test', username: 'c***re@e***.test' });
  await action({ op: 'credentials', action: 'add', site: 'shop.example.test', username, password }, 409);
  await action({ op: 'credentials', action: 'add', site: 'localhost', username, password }, 400);
  const details = await action({ op: 'credentials', action: 'details', id: added.id });
  assert.deepEqual(details, { id: added.id, site: 'shop.example.test', username });
  const edited = await action({ op: 'credentials', action: 'update', id: added.id, site: 'shop.example.test', username: 'casey2@example.test', password: '' });
  assert.equal(edited.credentials[0].username, 'c***y2@e***.test');
  await action({ op: 'credentials', action: 'details', id: '../index' }, 400);

  // A paired phone can neither read nor change saved sign-ins.
  await action({ op: 'phone-access', action: 'on' });
  const port = new URL(app.phoneUrl).port, phoneOrigin = `http://phone.localhost:${port}`;
  const { pairing } = await action({ op: 'phone-access', action: 'pair' });
  const paired = await fetch(app.phoneUrl + '/api/pair', { method: 'POST', headers: { 'content-type': 'application/json', origin: phoneOrigin }, body: JSON.stringify({ code: pairing.code, name: 'Test phone' }) });
  assert.equal(paired.status, 200);
  const cookie = paired.headers.get('set-cookie').split(';')[0];
  for (const body of [{ op: 'credentials' }, { op: 'credentials', action: 'details', id: added.id }, { op: 'credentials', action: 'remove', id: added.id }]) {
    const phone = await fetch(app.phoneUrl + '/api/action', { method: 'POST', headers: { 'content-type': 'application/json', origin: phoneOrigin, cookie }, body: JSON.stringify(body) });
    assert.equal(phone.status, 403);
    assert.doesNotMatch(await phone.text(), /casey|shop\.example/);
  }

  // Nothing the page can see carries the password, and no profile file but the test vault does.
  assert.doesNotMatch(await events(app), /Synthetic-Pass/);
  await passwordNotSaved(dirname(app.stateDir));
  await action({ op: 'credentials', action: 'remove', id: added.id });
  assert.deepEqual(await action({ op: 'credentials' }), { credentials: [] });
});

test('a browser task signs in only after approval, and the password never reaches the model, state or logs', { timeout: 60000, skip: offline }, async t => {
  let step = 0, tools;
  const { app, context, action } = await start(t, { inlineWork: true, respond: (payload, { classification }) => {
    if (classification || !payload.tools?.some(tool => tool.function?.name === 'browser_snapshot')) return;
    tools = payload.tools.map(tool => tool.function?.name);
    step++;
    if (step === 1) return message('read', 'browser_snapshot', { tab_id: tab.id });
    if (step === 2) return message('login', 'browser_sign_in', { tab_id: tab.id });
    return { role: 'assistant', content: 'Signed in.' };
  } });
  await action({ op: 'credentials', action: 'add', site: 'example.com', username, password });

  const { desktop, extension, command, review: nextReview, seen, session, policy } = await share(app, context);
  await extension({ op: 'send', id: randomUUID(), text: 'Sign in to the shop on the shared tab.', useTabs: true, session, policy });

  const snapshot = { tab_id: tab.id, url: tab.url, text: 'Welcome back', elements: [{ ref: 'r-' + randomUUID(), role: 'link', name: 'Help' }] };
  const read = await command('snapshot');
  await extension({ op: 'reply', session, id: read.id, result: snapshot });
  const review = await nextReview();
  assert.equal(review.action, 'sign_in');
  assert.equal(review.target, 'as c***re@e***.test');
  assert.equal(review.stale, false);
  assert.equal(review.page, false);
  // Nothing reaches the extension before the person approves.
  assert.equal((await extension({ op: 'next' })).command, undefined);
  await extension({ op: 'review', id: review.id, session, policy, approved: true });

  const signIn = await command('sign_in');
  assert.deepEqual(signIn.params, { tab_id: tab.id, credential: { site: 'example.com', username, password } });
  await extension({ op: 'reply', session, id: signIn.id, result: { ...snapshot, text: 'Your orders' } });
  for (let i = 0; i < 160 && step < 3; i++) await new Promise(resolve => setTimeout(resolve, 50));
  assert.ok(step >= 3, 'the model did not get the sign-in result');
  assert.ok(tools.includes('browser_sign_in'));

  const status = await desktop({ op: 'status' });
  assert.equal(status.history.filter(item => item.action === 'sign_in').length, 1);
  assert.doesNotMatch(JSON.stringify(status), /Synthetic-Pass|casey\.fixture/);
  assert.doesNotMatch(seen.join('\n'), /Synthetic-Pass/);
  assert.doesNotMatch(await events(app), /Synthetic-Pass/);
  assert.ok(app.payloads.length);
  assert.doesNotMatch(JSON.stringify(app.payloads), /Synthetic-Pass|casey\.fixture/);
  await passwordNotSaved(dirname(app.stateDir));
});

test('without a saved password the sign-in review cannot be approved', { timeout: 60000, skip: offline }, async t => {
  let step = 0;
  const { app, context } = await start(t, { inlineWork: true, respond: (payload, { classification }) => {
    if (classification || !payload.tools?.some(tool => tool.function?.name === 'browser_snapshot')) return;
    step++;
    if (step === 1) return message('login', 'browser_sign_in', { tab_id: tab.id });
    return { role: 'assistant', content: 'Paused for you to sign in.' };
  } });
  const { extension, review: nextReview, session, policy } = await share(app, context);
  await extension({ op: 'send', id: randomUUID(), text: 'Sign in to the shop.', useTabs: true, session, policy });
  const review = await nextReview();
  assert.equal(review.action, 'sign_in');
  assert.equal(review.stale, true);
  await extension({ op: 'review', id: review.id, session, policy, approved: true }, 409);
});
