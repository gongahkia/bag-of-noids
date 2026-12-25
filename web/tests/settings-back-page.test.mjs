// Going into a settings page and back, and the phone menu, in a real Chromium.
// Skipped unless NOIDS_BROWSER_EVAL_RUNTIME names the pinned Playwright runtime.
import assert from 'node:assert/strict';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 120000 };

test('a phone goes back a page at a time, and closes the menu with a swipe', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' }), browser = await chromium.launch({ channel: 'chromium', headless: true });
  t.after(async () => { await browser.close(); await app.close(); });
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true }), page = await context.newPage(), errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.waitForFunction(() => /^(|Ready.*)$/.test(document.querySelector('#status')?.textContent || '') && !document.querySelector('#message')?.closest('[inert]') && !document.querySelector('#message')?.disabled, null, { timeout: 30000 });
  const title = text => page.waitForFunction(text => document.querySelector('#detail').open && document.querySelector('#detail-title').textContent === text, text, { timeout: 15000 });
  const row = name => page.locator('#detail .view-link').filter({ has: page.locator('strong', { hasText: new RegExp('^' + name + '$') }) }).first();
  const menu = () => page.evaluate(() => document.querySelector('#history').matches(':popover-open'));
  await page.locator('#history-toggle').tap();
  await page.locator('#history [data-route="/settings"]').tap(); await title('Settings');
  for (const name of ['Permissions', 'Devices', 'Models']) {
    await row(name).tap(); await title(name);
    await page.locator('#back-detail').tap(); await title('Settings');
  }
  await row('Usage').tap(); await title('Usage');
  assert.ok(await page.evaluate(() => document.querySelector('#detail').getBoundingClientRect().height === innerHeight), 'a page fills the phone');
  await page.evaluate(() => window.history.back()); await title('Settings');
  await page.evaluate(() => window.history.back());
  await page.waitForFunction(() => !document.querySelector('#detail').open);
  await page.locator('#history-toggle').tap(); await page.waitForTimeout(400); // the menu has slid in
  const touch = await context.newCDPSession(page);
  const swipe = async to => {
    await touch.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: 220, y: 600 }] });
    for (let x = 200; x >= to; x -= 20) await touch.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y: 600 }] });
    await touch.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  };
  await swipe(180); assert.equal(await menu(), true, 'a small move leaves it open');
  await swipe(80); assert.equal(await menu(), false);
  assert.deepEqual(errors, []);
});
