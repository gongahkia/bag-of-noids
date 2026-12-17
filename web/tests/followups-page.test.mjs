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

test('a new follow-up appears in an open page, and its notification opens the main chat at it', options, async t => {
  let overview = { sections: [] };
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ introductionStatus: 'skipped', startInSide: true, readOverview: async () => overview, followupEvery: 400 });
  const profile = await mkdtemp(join(tmpdir(), 'hcb-chromium-followups-live-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  // Tapping a follow-up notification while a task chat is open.
  await page.goto(app.url);
  await page.waitForFunction(() => document.body.dataset.connection === 'connected', null, { timeout: 30000 });
  await page.locator('#back-to-chat').waitFor({ state: 'visible', timeout: 30000 });
  await page.evaluate(() => { location.hash = 'hcb-followups'; });
  await page.waitForFunction(() => location.hash === '', null, { timeout: 30000 });
  await page.locator('#back-to-chat').waitFor({ state: 'hidden', timeout: 30000 });
  // Nothing yet; then the laptop's own check finds one, with no reload.
  const card = page.getByRole('article', { name: 'Follow-ups from Hot Cross Buns' });
  assert.equal(await card.count(), 0);
  overview = { sections: [{ id: 'needs', items: [{ id: 'decision-n-1', kind: 'decision', title: 'Approve the new hire', detail: 'Waiting for your approval' }] }] };
  await card.waitFor({ timeout: 30000 });
  assert.match(await card.innerText(), /Approve the new hire/);
  assert.deepEqual(errors, []);
});

test('one follow-up can be dismissed and another corrected from the card', options, async t => {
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
  await page.waitForFunction(() => !document.querySelector('#message').disabled, null, { timeout: 30000 });

  await card.getByRole('button', { name: 'Dismiss Weekly inbox review' }).click();
  await page.waitForFunction(() => !document.querySelector('.followup-card')?.innerText.includes('Weekly inbox review'), null, { timeout: 15000 });
  assert.match(await card.innerText(), /Send the quarterly invoice/);

  await card.getByRole('button', { name: 'Correct Send the quarterly invoice' }).click();
  const field = card.getByRole('textbox', { name: 'What is wrong with Send the quarterly invoice' });
  await field.fill('I already sent it on Monday');
  await card.getByRole('button', { name: 'Send correction' }).click();
  await card.waitFor({ state: 'detached', timeout: 15000 });
  await page.waitForFunction(() => [...document.querySelectorAll('.turn.user')].some(turn => turn.innerText.includes('is wrong: I already sent it on Monday')), null, { timeout: 15000 });
  assert.equal(await page.locator('#message').inputValue(), '');
  // Both stay gone after a reload.
  await page.reload();
  await page.waitForFunction(() => !document.querySelector('#message').disabled, null, { timeout: 30000 });
  await page.waitForTimeout(1500);
  assert.equal(await card.count(), 0);
  assert.deepEqual(errors, []);
});
