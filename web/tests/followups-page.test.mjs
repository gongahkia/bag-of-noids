// Follow-ups Bag of Noids raises in the main chat, in a real Chromium.
import assert from 'node:assert/strict';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 240000 };
const due = new Date(Date.now() - 60 * 60 * 1000).toISOString();

test('the main chat raises what needs you, asks about it, and puts it off', options, async t => {
  const overview = { sections: [
    { id: 'needs', items: [{ id: 'decision-r1-1', kind: 'decision', title: 'Send the quarterly invoice', detail: 'Waiting for your approval' }] },
    { id: 'next', items: [{ id: 'check-weekly', kind: 'check', title: 'Weekly inbox review', detail: 'Due now', at: due }] },
  ] };
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 2, introductionStatus: 'skipped', readOverview: async () => overview });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-followups-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  const card = page.getByRole('article', { name: 'Follow-ups from Bag of Noids' });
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
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-followups-live-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  // Tapping a follow-up notification while a task chat is open.
  await page.goto(app.url);
  await page.waitForFunction(() => document.body.dataset.connection === 'connected', null, { timeout: 30000 });
  await page.locator('#back-to-chat').waitFor({ state: 'visible', timeout: 30000 });
  await page.evaluate(() => { location.hash = 'noids-followups'; });
  await page.waitForFunction(() => location.hash === '', null, { timeout: 30000 });
  await page.locator('#back-to-chat').waitFor({ state: 'hidden', timeout: 30000 });
  // Nothing yet; then the laptop's own check finds one, with no reload.
  const card = page.getByRole('article', { name: 'Follow-ups from Bag of Noids' });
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
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-followups-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  const card = page.getByRole('article', { name: 'Follow-ups from Bag of Noids' });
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

test('every follow-up kind uses the one card: a logo where one fits, Markdown bodies, and long ones fold', options, async t => {
  const long = 'Confirmed: the one-time catch-up reminder arrived once at **1:20:35 PM Singapore time**, ' + 'and nothing else was delivered twice. '.repeat(12);
  const overview = { sections: [
    { id: 'needs', items: [
      { id: 'inbox-nvidia', kind: 'inbox', title: 'Check NVIDIA stock next week', detail: 'Unread · Scheduled Work needs attention: `OPENAI_API_KEY` is required', image: 'brand:nvidia' },
      // detail stays one short line (terminal views); body is the card's longer Markdown.
      { id: 'inbox-acceptance', kind: 'inbox', title: 'Noids acceptance check', detail: 'Unread · ' + long.slice(0, 200), body: long + '\n\n**Next:**\n- Check the log\n- Close the task' },
    ] },
    { id: 'delayed', items: [{ id: 'check-late', kind: 'check_delay', title: 'Weekly review', detail: 'The check is overdue.', image: 'https://127.0.0.1/never.png' }] },
  ] };
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 2, introductionStatus: 'skipped', readOverview: async () => overview });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-followups-card-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [], remote = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('request', request => { if (!request.url().startsWith(app.url) && !request.url().startsWith('data:')) remote.push(request.url()); });
  await page.goto(app.url);
  const card = page.getByRole('article', { name: 'Follow-ups from Bag of Noids' });
  await card.waitFor({ timeout: 30000 });
  const cards = card.locator('li.info-card');
  assert.equal(await cards.count(), 3);
  for (const index of [0, 1, 2]) {
    assert.equal(await cards.nth(index).locator('.info-card-eyebrow').count(), 1);
    assert.equal(await cards.nth(index).locator('.info-card-title').count(), 1);
  }
  // The NVIDIA logo comes from this app; a picture that cannot be fetched leaves none.
  const logo = cards.nth(0).locator('img.info-card-image');
  assert.equal(await logo.getAttribute('src'), '/brands/nvidia-color.png');
  await page.waitForFunction(() => document.querySelector('li.info-card img.info-card-image')?.naturalWidth > 0, null, { timeout: 15000 });
  assert.equal(await cards.nth(2).locator('img').count(), 0);
  // Markdown, not raw asterisks; the long body folds behind More.
  assert.equal(await cards.nth(0).locator('.info-card-body code').innerText(), 'OPENAI_API_KEY');
  const body = cards.nth(1).locator('.info-card-body');
  assert.equal(await body.locator('strong').first().innerText(), '1:20:35 PM Singapore time');
  assert.doesNotMatch(await body.innerText(), /\*\*/);
  assert.equal(await body.locator('li').count(), 2, 'the next step list renders');
  const folded = await body.evaluate(node => node.scrollHeight > node.clientHeight + 2);
  assert.ok(folded, 'the long body is clamped');
  await cards.nth(1).getByRole('button', { name: 'More' }).click();
  assert.ok(await body.evaluate(node => node.scrollHeight <= node.clientHeight + 2), 'More shows all of it');
  assert.equal(await cards.nth(1).getByRole('button', { name: 'Less' }).getAttribute('aria-expanded'), 'true');
  // Only this app's own pictures: unknown names are refused.
  assert.equal((await page.request.get(app.url + '/api/followup-image/' + 'a'.repeat(64))).status(), 404);
  assert.equal((await page.request.get(app.url + '/api/followup-image/..%2F..%2Fetc%2Fpasswd')).status(), 404);
  // A picture this server kept is served from here, as a picture only.
  const key = createHash('sha256').update('https://example.com/logo.png').digest('hex');
  await mkdir(join(app.userData, 'followup-images'), { recursive: true });
  await writeFile(join(app.userData, 'followup-images', key), await readFile(new URL('../public/brands/nvidia-color.png', import.meta.url)));
  const kept = await page.request.get(app.url + '/api/followup-image/' + key);
  assert.equal(kept.status(), 200);
  assert.equal(kept.headers()['content-type'], 'image/png');
  assert.equal(kept.headers()['x-content-type-options'], 'nosniff');
  assert.deepEqual(remote, []);
  assert.deepEqual(errors, []);
});
