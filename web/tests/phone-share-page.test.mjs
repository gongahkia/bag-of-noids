// Sharing from a phone Shortcut, seen on the laptop's open page, in a real
// Chromium. Skipped unless NOIDS_BROWSER_EVAL_RUNTIME names the pinned
// Playwright runtime.
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 180000 };

test('Settings shows a share key once, and shared text joins what is being typed', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-share-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const local = body => fetch(app.url + '/api/action', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: app.url }, body: JSON.stringify({ op: 'phone-access', ...body }) }).then(r => r.json());
  await local({ action: 'on' });
  const { pairing } = await local({ action: 'pair' });
  await fetch(app.phoneUrl + '/api/pair', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: app.phoneUrl }, body: JSON.stringify({ code: pairing.code, name: 'Test phone' }) });

  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.waitForFunction(() => document.body.dataset.connection === 'connected' && !document.querySelector('#message').disabled, null, { timeout: 60000 });
  await page.keyboard.press('ControlOrMeta+k');
  await page.locator('dialog[open] input').fill('Settings');
  await page.getByRole('option', { name: /^Settings/ }).first().click();
  // Devices lists the paired phone; its row opens to show the share key.
  await page.getByRole('button', { name: /^Devices/ }).click();
  await page.locator('#detail-body details.settings-device summary', { hasText: 'Test phone' }).click({ timeout: 30000 });
  const make = page.getByRole('button', { name: 'Make a share key for Test phone' });
  await make.waitFor({ timeout: 30000 });
  await make.click();
  const key = (await page.locator('.phone-share-key').textContent({ timeout: 15000 })).trim();
  assert.match(key, /^hcbs_[A-Za-z0-9_-]{43}$/);
  assert.match(await page.locator('.phone-share').innerText(), /only see it once/);
  await page.getByRole('button', { name: 'Stop sharing from Test phone' }).waitFor();
  assert.equal(await page.getByRole('button', { name: 'New share key for Test phone' }).count(), 1);
  await page.evaluate(() => document.querySelector('dialog#detail[open]')?.close());
  await page.waitForFunction(() => !document.querySelector('dialog#detail[open]') && !!document.querySelector('.rich-composer') && !document.querySelector('#message').disabled);

  // Typed here and not yet saved; then the phone shares.
  await page.locator('.rich-composer').click();
  await page.keyboard.type('Typed here');
  const sent = await fetch(app.phoneUrl + '/api/share', { method: 'POST', headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + key }, body: JSON.stringify({ text: 'From my phone', url: 'https://example.com/a' }) });
  assert.equal(sent.status, 200);
  await page.waitForFunction(() => document.querySelector('#message').value.includes('From my phone'), null, { timeout: 15000 });
  assert.equal(await page.locator('#message').inputValue(), 'Typed here\n\nFrom my phone\nhttps://example.com/a');
  assert.match(await page.locator('.rich-composer').innerText(), /Typed here[\s\S]*From my phone/, 'shown in the editor too');
  assert.deepEqual(errors, []);
});
