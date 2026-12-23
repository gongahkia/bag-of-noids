// Tapping a phone notification opens the chat, review or update it is about.
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { noticeURL } from '../push.mjs';
import { fixture } from './fixture.mjs';

test('notification addresses name the notice in the laptop format', () => {
  assert.equal(noticeURL({ kind: 'review', id: 'r1', chat: 'work-1' }, 'p1'), '/#noids-notice=review&profile=p1&id=r1&chat=work-1');
  assert.equal(noticeURL({ kind: 'update', id: 'u1' }, 'p1'), '/#noids-notice=update&profile=p1&id=u1');
  assert.equal(noticeURL({ kind: 'chat', chat: 'work-2' }, 'p1'), '/#noids-notice=chat&profile=p1&chat=work-2');
  assert.equal(noticeURL({ kind: 'other', chat: 'x' }, 'p1'), '/');
  assert.equal(noticeURL({ kind: 'chat', chat: 'x' }, undefined), '/');
  assert.equal(noticeURL(undefined, 'p1'), '/');
});

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 180000 };

test('a chat notice opens that chat at load and from the service worker', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 3, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-notice-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  const current = () => page.evaluate(() => new Promise(resolve => {
    const events = new EventSource('/api/events'); events.onmessage = ({ data }) => { events.close(); resolve(JSON.parse(data).state?.conversation_id); };
  }));
  const { profile: owner } = await (await fetch(app.url + '/api/notification-profile')).json();
  await page.goto(app.url + '/#noids-notice=chat&profile=' + owner + '&chat=work-fixture-001');
  await page.waitForFunction(() => !location.hash, null, { timeout: 30000 });
  for (let i = 0; i < 50 && await current() !== 'work-fixture-001'; i++) await page.waitForTimeout(200);
  assert.equal(await current(), 'work-fixture-001');
  // While open: the service worker's message after a tap.
  await page.evaluate(owner => navigator.serviceWorker.dispatchEvent(new MessageEvent('message', { data: { type: 'open', url: '/#noids-notice=chat&profile=' + owner + '&chat=work-fixture-002' } })), owner);
  await page.waitForFunction(() => !location.hash, null, { timeout: 30000 });
  for (let i = 0; i < 50 && await current() !== 'work-fixture-002'; i++) await page.waitForTimeout(200);
  assert.equal(await current(), 'work-fixture-002');
  // Anything but a notice address is ignored.
  await page.evaluate(() => navigator.serviceWorker.dispatchEvent(new MessageEvent('message', { data: { type: 'open', url: 'https://elsewhere.invalid/' } })));
  await page.waitForTimeout(500);
  assert.equal(new URL(page.url()).host, new URL(app.url).host);
  // A notice for another profile opens nothing.
  await page.goto(app.url + '/#noids-notice=chat&profile=someone-else&chat=work-fixture-000');
  await page.waitForFunction(() => !location.hash, null, { timeout: 30000 });
  await page.waitForTimeout(1000);
  assert.equal(await current(), 'work-fixture-002');
  assert.match(await page.textContent('#status'), /different Bag of Noids profile/);
  assert.deepEqual(errors, []);
});
