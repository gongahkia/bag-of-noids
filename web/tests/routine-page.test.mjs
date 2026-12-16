// "Do this regularly…" from a response's menu, in a real Chromium. Skipped
// unless HCB_BROWSER_EVAL_RUNTIME names the pinned Playwright runtime.
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.HCB_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set HCB_BROWSER_EVAL_RUNTIME to run', timeout: 180000 };

test('a response can become a routine, sent as an exact request to review', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1, dialogueCount: 2, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'hcb-chromium-routine-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'], timezoneId: 'Asia/Singapore' });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.waitForFunction(() => document.body.dataset.connection === 'connected' && !document.querySelector('#message').disabled, null, { timeout: 60000 });
  const response = page.locator('#transcript article', { hasText: 'A quiet note 1.' }).first();
  await response.waitFor({ timeout: 30000 });
  const openMenu = async () => {
    await response.hover();
    await response.getByRole('button', { name: 'React to this response' }).click();
    await page.getByRole('button', { name: 'Do this regularly…' }).click();
  };
  // Not offered for your own messages.
  const mine = page.locator('#transcript article.turn.user', { hasText: 'A thought for the day 1' }).first();
  await mine.hover();
  await mine.getByRole('button', { name: 'React to this message' }).click();
  assert.equal(await page.getByRole('button', { name: 'Do this regularly…' }).isVisible(), false);
  await page.keyboard.press('Escape');

  // Cancel sends nothing.
  await openMenu();
  const dialog = page.getByRole('dialog', { name: 'Do this regularly' });
  await dialog.waitFor();
  assert.match(await dialog.locator('.routine-request').textContent(), /A thought for the day 1/);
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await dialog.waitFor({ state: 'detached' });
  assert.equal(await page.locator('#transcript', { hasText: 'Make this a routine' }).count(), 0);

  await openMenu();
  await dialog.getByLabel('How often').selectOption('week');
  await dialog.getByLabel('On', { exact: true }).selectOption('1');
  await dialog.getByLabel('At').fill('09:00');
  assert.equal(await dialog.locator('.routine-summary').textContent(), 'Runs every Monday at 09:00.');
  assert.match(await dialog.innerText(), /Times are in Asia\/Singapore/);
  await dialog.getByLabel('How often').selectOption('month');
  assert.equal(await dialog.getByLabel('On', { exact: true }).isVisible(), false, 'the weekday only shows for weekly');
  await dialog.getByLabel('How often').selectOption('week');
  await dialog.getByRole('button', { name: 'Ask to schedule it' }).click();
  await dialog.waitFor({ state: 'detached' });
  const sent = page.locator('#transcript article.turn.user', { hasText: 'Make this a routine' });
  await sent.waitFor({ timeout: 30000 });
  const text = await sent.innerText();
  assert.match(text, /every Monday at 09:00 \(Asia\/Singapore; cron "0 9 \* \* 1"\)/);
  assert.match(text, /A thought for the day 1/);
  assert.match(text, /Propose it as a scheduled check for me to review/);
  assert.deepEqual(errors, []);
});
