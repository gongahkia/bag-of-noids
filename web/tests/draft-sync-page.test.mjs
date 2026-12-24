// Live draft sync between a laptop page and a paired phone page: two
// contexts of one Chromium (never two browsers), synthetic profile only.
// Skipped unless NOIDS_BROWSER_EVAL_RUNTIME names the pinned Playwright runtime.
import assert from 'node:assert/strict';
import test from 'node:test';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 240000 };

const ready = page => page.waitForFunction(() => document.body.dataset.connection === 'connected' && !!document.querySelector('.rich-composer') && !document.querySelector('#message').disabled, null, { timeout: 60000 });
const text = page => page.locator('#message').inputValue();
const until = (page, wanted, timeout = 10000) => page.waitForFunction(wanted => document.querySelector('#message').value === wanted, wanted, { timeout });

async function twoDevices(t) {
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
  const browser = await chromium.launch({ channel: 'chromium', headless: true, args: ['--host-resolver-rules=MAP phone.localhost 127.0.0.1', '--no-first-run'] });
  t.after(() => browser.close());
  const laptopContext = await browser.newContext();
  const phoneContext = await browser.newContext({ hasTouch: true, viewport: { width: 390, height: 844 } });
  await phoneContext.addCookies([{ name, value, domain: 'phone.localhost', path: '/', httpOnly: true, sameSite: 'Strict' }]);
  const laptop = await laptopContext.newPage(), phone = await phoneContext.newPage(), errors = [];
  for (const page of [laptop, phone]) page.on('pageerror', error => errors.push(error.message));
  await laptop.goto(app.url);
  await phone.goto(origin);
  await ready(laptop);
  await ready(phone);
  return { app, laptop, phone, phoneContext, errors };
}

test('typing on one device appears on the other within moments, and both can type at once', options, async t => {
  const { laptop, phone, errors } = await twoDevices(t);

  // Laptop to phone, timed.
  await laptop.locator('.rich-composer').click();
  const started = Date.now();
  await laptop.keyboard.type('Remind Sam about Friday');
  await until(phone, 'Remind Sam about Friday');
  const delay = Date.now() - started;
  t.diagnostic(`laptop to phone: ${delay} ms including typing`);
  assert.ok(delay < 8000, `took ${delay} ms`);

  // Phone to laptop, measured from the last keystroke.
  await phone.locator('.rich-composer').click();
  await phone.keyboard.press('End');
  await phone.keyboard.type(' at 3pm');
  const typed = Date.now();
  await until(laptop, 'Remind Sam about Friday at 3pm');
  t.diagnostic(`phone to laptop after the last keystroke: ${Date.now() - typed} ms`);

  // The laptop's caret stays where it was when the phone adds text before it.
  await laptop.evaluate(() => { const box = document.querySelector('#message'); box.setSelectionRange(box.value.length, box.value.length); });
  await phone.evaluate(() => { const box = document.querySelector('#message'); box.setSelectionRange(0, 0); });
  await phone.keyboard.type('Please ');
  await until(laptop, 'Please Remind Sam about Friday at 3pm');
  assert.equal(await laptop.evaluate(() => document.querySelector('#message').selectionStart), 'Please Remind Sam about Friday at 3pm'.length);

  // Both type at the same moment, at different places: both are kept.
  await Promise.all([
    (async () => { await laptop.keyboard.type(', thanks'); })(),
    (async () => { await phone.keyboard.type('kindly '); })(),
  ]);
  const both = 'Please kindly Remind Sam about Friday at 3pm, thanks';
  await until(laptop, both);
  await until(phone, both);
  assert.deepEqual(errors, []);
});

test('the phone catches up after being offline, and a sent draft clears on both', options, async t => {
  const { app, laptop, phone, phoneContext, errors } = await twoDevices(t);
  await laptop.locator('.rich-composer').click();
  await laptop.keyboard.type('Agenda');
  await until(phone, 'Agenda');

  // The phone loses the laptop and types; the laptop types too.
  const unreachable = route => route.abort('internetdisconnected');
  await phone.route('**/api/**', unreachable);
  await phoneContext.setOffline(true);
  await phone.waitForFunction(() => document.body.dataset.connection !== 'connected', null, { timeout: 30000 });
  await phone.locator('.rich-composer').click();
  await phone.evaluate(() => { const box = document.querySelector('#message'); box.setSelectionRange(0, 0); });
  await phone.keyboard.type('Monday ');
  await laptop.keyboard.type(': budget');
  await until(laptop, 'Agenda: budget');
  // Back online: both edits are kept on both.
  await phone.unroute('**/api/**', unreachable);
  await phoneContext.setOffline(false);
  await until(phone, 'Monday Agenda: budget', 60000);
  await until(laptop, 'Monday Agenda: budget', 15000);

  // An attachment added on the laptop shows on the phone.
  const abort = new AbortController();
  const stream = await fetch(app.url + '/api/events', { signal: abort.signal });
  const reader = stream.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = '';
  while (!buffer.includes('\n\n')) buffer += (await reader.read()).value;
  abort.abort();
  const { context } = JSON.parse(buffer.slice(buffer.indexOf('data: ') + 6, buffer.indexOf('\n\n')));
  const upload = await fetch(app.url + '/api/attachment?context=' + encodeURIComponent(context) + '&name=notes.txt', { method: 'POST', headers: { 'Content-Type': 'application/octet-stream', Origin: app.url }, body: 'synthetic notes' });
  assert.equal(upload.status, 200, await upload.clone().text());
  await phone.waitForFunction(() => document.querySelector('#attachments')?.innerText.includes('notes.txt'), null, { timeout: 15000 });

  // Sending from the laptop clears the phone's box too.
  await laptop.locator('#send').click();
  await until(laptop, '', 15000);
  await until(phone, '', 15000);
  await phone.waitForFunction(() => !document.querySelector('#attachments')?.innerText.includes('notes.txt'), null, { timeout: 15000 });
  assert.equal(await text(phone), '');
  assert.deepEqual(errors, []);
});

test('the message being replied to shows on both devices, and removing it clears both', options, async t => {
  const { laptop, phone, errors } = await twoDevices(t);
  // A message of one's own to reply to.
  await laptop.locator('.rich-composer').click();
  await laptop.keyboard.type('Plan the offsite');
  await laptop.locator('#send').click();
  await until(laptop, '', 15000);
  const reply = laptop.locator('article.turn.user [aria-label="Reply to this message"]').first();
  await reply.waitFor({ timeout: 30000 });
  await reply.click({ force: true });
  await laptop.waitForSelector('.composer-citation', { timeout: 10000 });
  await phone.waitForFunction(() => document.querySelector('.composer-citation')?.innerText.includes('Plan the offsite'), null, { timeout: 15000 });

  // Typing on the phone keeps the quote on both.
  await phone.locator('.rich-composer').click();
  await phone.keyboard.type('Which dates work?');
  await until(laptop, 'Which dates work?');
  assert.ok(await laptop.locator('.composer-citation').count());

  // Removing the quote on the laptop removes it on the phone.
  await laptop.locator('.composer-citation [aria-label="Remove quote"]').click();
  await laptop.waitForFunction(() => !document.querySelector('.composer-citation'), null, { timeout: 10000 });
  await phone.waitForFunction(() => !document.querySelector('.composer-citation'), null, { timeout: 15000 });
  assert.equal(await text(phone), 'Which dates work?');
  assert.deepEqual(errors, []);
});

test('typing before the draft has loaded keeps the caret where it is', options, async t => {
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' }); t.after(() => app.close());
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const browser = await chromium.launch({ channel: 'chromium', headless: true, args: ['--no-first-run'] }); t.after(() => browser.close());
  const page = await browser.newPage(); let release, asked; const held = new Promise(resolve => { release = resolve; }), waiting = new Promise(resolve => { asked = resolve; });
  await page.route('**/api/action', async route => { if (route.request().postDataJSON()?.op === 'draft') { asked(); await held; } await route.continue(); });
  await page.goto(app.url); await waiting; await ready(page);
  await page.locator('.rich-composer').click(); await page.keyboard.type('Remind Sam');
  const saved = page.waitForResponse(response => response.request().postDataJSON?.()?.op === 'save');
  release(); await saved;
  await page.keyboard.type(' about Friday');
  await until(page, 'Remind Sam about Friday');
});
