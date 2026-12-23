// A paired phone writes while the laptop is unreachable and the messages go
// out, once each and in order, when it answers. Real Chromium posing as a
// phone at phone.localhost; skipped unless NOIDS_BROWSER_EVAL_RUNTIME names the
// pinned Playwright runtime.
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 180000 };

async function pairedPhone(t) {
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' });
  t.after(() => app.close());
  const local = body => fetch(app.url + '/api/action', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: app.url }, body: JSON.stringify({ op: 'phone-access', ...body }) }).then(r => r.json());
  await local({ action: 'on' });
  const port = new URL(app.phoneUrl).port, origin = `http://phone.localhost:${port}`;
  const { pairing } = await local({ action: 'pair' });
  const paired = await fetch(app.phoneUrl + '/api/pair', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: origin }, body: JSON.stringify({ code: pairing.code, name: 'Test phone' }) });
  assert.equal(paired.status, 200);
  const [name, value] = paired.headers.get('set-cookie').split(';')[0].split('=');
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-send-later-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, hasTouch: true, viewport: { width: 390, height: 844 },
    args: ['--host-resolver-rules=MAP phone.localhost 127.0.0.1', '--no-first-run'] });
  t.after(async () => { await context.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  await context.addCookies([{ name, value, domain: 'phone.localhost', path: '/', httpOnly: true, sameSite: 'Strict' }]);
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return { app, context, page, origin, errors };
}

// Ready once the laptop's state has arrived and the box is usable (the plain
// HTML box is enabled before any script runs).
const ready = page => page.waitForFunction(() => document.body.dataset.connection === 'connected' && !!document.querySelector('.rich-composer') && !document.querySelector('#message').disabled, null, { timeout: 60000 });
// How many times a message appears in the chat the phone shows.
const shown = (page, text) => page.evaluate(text => [...document.querySelectorAll('#transcript [data-message-id]')].filter(node => node.textContent.includes(text)).length, text);

test('messages written while the laptop is unreachable go out once it answers', options, async t => {
  const { app, context, page, origin, errors } = await pairedPhone(t);
  await page.goto(origin);
  const box = page.locator('#message');
  await ready(page);

  // The laptop becomes unreachable. Chromium's offline mode alone keeps
  // connections to this host working, so its API is refused as well.
  const unreachable = route => route.abort('internetdisconnected');
  await page.route('**/api/**', unreachable);
  await context.setOffline(true);
  // The page notices the lost connection and keeps the box open.
  await page.waitForFunction(() => document.querySelector('#send').getAttribute('aria-label') === 'Send when your laptop wakes', null, { timeout: 15000 });
  for (const text of ['Book the dentist for Tuesday', 'Also renew the parking permit']) {
    await page.locator('.rich-composer').click();
    await page.keyboard.type(text);
    await page.locator('#send').click();
    await page.waitForFunction(text => [...document.querySelectorAll('.send-later-text')].some(node => node.textContent === text), text);
  }
  assert.equal(await page.locator('.send-later-title').textContent(), '2 waiting for your laptop');
  assert.deepEqual(await page.locator('.send-later-state').allTextContents(), ['Waiting to send', 'Waiting to send']);
  assert.equal(await box.inputValue(), '', 'the box is cleared for the next message');
  // Kept in this browser, not on the laptop.
  const kept = await page.evaluate(async () => (await (await import('/send-later.mjs')).sendLater().list()).map(item => item.text));
  assert.deepEqual(kept, ['Book the dentist for Tuesday', 'Also renew the parking permit']);

  await page.unroute('**/api/**', unreachable);
  await context.setOffline(false);
  await page.waitForFunction(() => document.querySelector('#send-later').hidden, null, { timeout: 60000 });
  await page.waitForFunction(() => document.querySelector('#transcript').textContent.includes('Also renew the parking permit'), null, { timeout: 60000 });
  const transcript = await page.locator('#transcript').textContent();
  assert.ok(transcript.indexOf('Book the dentist for Tuesday') < transcript.indexOf('Also renew the parking permit'), 'in the order written');
  // Each reached the model once, even after the page settles and reconnects.
  await page.waitForTimeout(1500);
  assert.equal(await shown(page, 'Book the dentist for Tuesday'), 1);
  assert.equal(await shown(page, 'Also renew the parking permit'), 1);
  // A fresh full state from the laptop agrees.
  await page.reload();
  await ready(page);
  assert.equal(await shown(page, 'Book the dentist for Tuesday'), 1);
  assert.equal(await shown(page, 'Also renew the parking permit'), 1);
  assert.deepEqual(await page.evaluate(async () => (await (await import('/send-later.mjs')).sendLater().list()).length), 0);
  assert.deepEqual(errors, []);
});

test('a message that was being sent when the page closed is not sent again on its own', options, async t => {
  const { app, page, origin, errors } = await pairedPhone(t);
  await page.goto(origin);
  await ready(page);
  const conversation = await page.evaluate(async () => {
    const { sendLater, newItem } = await import('/send-later.mjs');
    const later = sendLater();
    const item = newItem({ text: 'Maybe already sent', context: 'conversation:unused', title: 'Chat' });
    await later.put({ ...item, state: 'sending' });
    return item.id;
  });
  assert.ok(conversation);
  await page.reload();
  await page.locator('.send-later-item[data-state="failed"]').waitFor();
  assert.match(await page.locator('.send-later-issue').textContent(), /may have been sent/);
  assert.equal(await shown(page, 'Maybe already sent'), 0);
  await page.getByRole('button', { name: 'Remove' }).click();
  await page.waitForFunction(() => document.querySelector('#send-later').hidden);
  assert.deepEqual(errors, []);
});
