// Follow-ups Hot Cross Buns raises in the main chat, in a real Chromium.
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.HCB_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set HCB_BROWSER_EVAL_RUNTIME to run', timeout: 240000 };
const due = new Date(Date.now() - 60 * 60 * 1000).toISOString();

test('the main chat raises what needs you, asks about it, and puts it off', options, async t => {
  const overview = { sections: [
    { id: 'needs', items: [{ id: 'decision-r1-1', kind: 'decision', title: 'Send the quarterly invoice', detail: 'Waiting for your approval' }] },
    { id: 'next', items: [{ id: 'check-weekly', kind: 'check', title: 'Weekly inbox review', detail: 'Due now', at: due }] },
  ] };
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 2, introductionStatus: 'skipped', readOverview: async () => overview });
  const profile = await mkdtemp(join(tmpdir(), 'hcb-chromium-followups-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  const card = page.getByRole('article', { name: 'Follow-ups from Hot Cross Buns' });
  await card.waitFor({ timeout: 30000 });
  assert.match(await card.innerText(), /2 things to follow up on[\s\S]*Send the quarterly invoice[\s\S]*Weekly inbox review/);
  await page.waitForFunction(() => !document.querySelector('#message').disabled, null, { timeout: 30000 });
  await card.getByRole('button', { name: 'Ask about Send the quarterly invoice' }).click();
  assert.equal(await page.locator('#message').inputValue(), 'Let’s follow up on “Send the quarterly invoice” (Waiting for your approval). What should I do next?');
  await page.waitForFunction(() => document.activeElement === document.querySelector('#message') || !!document.querySelector('.rich-composer')?.contains(document.activeElement), null, { timeout: 5000 });

  await card.getByRole('button', { name: 'Not now' }).click();
  await card.waitFor({ state: 'detached', timeout: 15000 });
  // Still put off after a reload (followups.test.mjs covers new items).
  await page.reload();
  await page.waitForFunction(() => !document.querySelector('#message').disabled, null, { timeout: 30000 });
  await page.waitForTimeout(1500);
  assert.equal(await card.count(), 0);
  assert.deepEqual(errors, []);
});
