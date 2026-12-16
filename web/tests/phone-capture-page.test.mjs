// Photos from the phone camera, in a real Chromium. Skipped unless HCB_BROWSER_EVAL_RUNTIME names
// the pinned Playwright runtime.
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.HCB_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set HCB_BROWSER_EVAL_RUNTIME to run', timeout: 240000 };

async function open(t, contextOptions = {}) {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'hcb-chromium-capture-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'], ...contextOptions });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.getByRole('textbox', { name: 'Message', exact: true }).waitFor();
  await page.waitForFunction(() => !document.querySelector('#message').disabled, null, { timeout: 30000 });
  return { app, page, errors };
}
const uploads = page => page.evaluate(() => document.querySelector('#attachments')?.innerText || '');

test('the camera button shows on touch screens and large photos are shrunk to fit', options, async t => {
  const { page, errors } = await open(t, { hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 } });
  await page.locator('#camera').waitFor({ state: 'visible' });
  // A photo larger than the 4 MiB image limit, as a camera might take.
  const size = await page.evaluate(async () => {
    const canvas = Object.assign(document.createElement('canvas'), { width: 2200, height: 2200 });
    const context = canvas.getContext('2d'), pixels = context.createImageData(2200, 2200);
    for (let i = 0; i < pixels.data.length; i++) pixels.data[i] = (i % 4 === 3) ? 255 : Math.random() * 255;
    context.putImageData(pixels, 0, 0);
    const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/png'));
    const input = document.querySelector('#camera-input'), transfer = new DataTransfer();
    transfer.items.add(new File([blob], 'IMG_0001.png', { type: 'image/png' }));
    input.files = transfer.files;
    input.dispatchEvent(new Event('change'));
    return blob.size;
  });
  assert.ok(size > 4 * 1024 * 1024, 'the test photo is over the limit: ' + size);
  await page.waitForFunction(() => /IMG_0001\.jpg/.test(document.querySelector('#attachments')?.innerText || ''), null, { timeout: 60000 });
  assert.equal(await page.textContent('#status'), '');
  assert.ok(!(await uploads(page)).includes('IMG_0001.png'));
  assert.deepEqual(errors, []);
});

test('the camera button stays hidden with a mouse', options, async t => {
  const { page } = await open(t);
  assert.equal(await page.locator('#camera').isVisible(), false);
});
