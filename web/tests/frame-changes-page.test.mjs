// The main page receives patches instead of full state frames and ends up
// showing exactly what a freshly loaded page shows. Real Chromium; skipped
// unless NOIDS_BROWSER_EVAL_RUNTIME names the pinned Playwright runtime.
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 240000 };

test('a chat sends patches and the page matches a fresh load', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  // A long chat (30 earlier turns) where every reply is "A continuing conversation."
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped', conversationalReplies: true, dialogueCount: 30 });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-frames-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  // A second reader on the same stream records what is sent.
  await page.evaluate(() => {
    window.__frames = [];
    const events = new EventSource('/api/events?changes=1');
    events.onmessage = ({ data }) => window.__frames.push(['full', data.length]);
    events.addEventListener('patch', ({ data }) => window.__frames.push(['patch', data.length]));
  });
  const composer = page.getByRole('textbox', { name: 'Message', exact: true });
  const replies = page.locator('#transcript').getByText('A continuing conversation.', { exact: true });
  await page.locator('#transcript article').first().waitFor();
  const before = await replies.count();
  for (const n of [1, 2, 3]) {
    await composer.click();
    await composer.pressSequentially('Question number ' + n);
    await composer.press('Enter');
    await page.locator('#transcript').getByText('Question number ' + n, { exact: true }).waitFor({ timeout: 60000 });
    await page.waitForFunction(([want]) => [...document.querySelectorAll('#transcript *')].filter(node => node.childElementCount === 0 && node.textContent === 'A continuing conversation.').length >= want, [before + n], { timeout: 60000 });
  }
  await page.waitForTimeout(1500);
  const frames = await page.evaluate(() => window.__frames);
  const patches = frames.filter(([kind]) => kind === 'patch'), fulls = frames.filter(([kind]) => kind === 'full');
  assert.ok(patches.length >= 3, 'patches were sent: ' + JSON.stringify(frames.slice(0, 12)));
  const largestFull = Math.max(...fulls.map(([, size]) => size));
  const meanPatch = patches.reduce((sum, [, size]) => sum + size, 0) / patches.length;
  assert.ok(meanPatch < largestFull / 2, `patches are smaller (mean ${meanPatch | 0} vs full ${largestFull})`);
  const shown = await page.locator('#transcript').innerText();
  const fresh = await context.newPage();
  await fresh.goto(app.url);
  await fresh.locator('#transcript').getByText('Question number 3', { exact: true }).waitFor();
  await fresh.waitForTimeout(500);
  assert.equal(shown, await fresh.locator('#transcript').innerText());
  assert.deepEqual(errors, []);
  console.log(`frames: ${fulls.length} full (largest ${largestFull} bytes), ${patches.length} patches (mean ${meanPatch | 0} bytes)`);
});
