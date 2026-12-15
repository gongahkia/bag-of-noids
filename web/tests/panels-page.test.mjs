// Backend panels drawn by the full page in a real Chromium. Skipped unless
// HCB_BROWSER_EVAL_RUNTIME names the pinned Playwright runtime.
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.HCB_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set HCB_BROWSER_EVAL_RUNTIME to run', timeout: 180000 };

test('settings panels from the backend open as grouped rows', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1 });
  const profile = await mkdtemp(join(tmpdir(), 'hcb-chromium-panels-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.waitForFunction(() => /^(|Ready.*)$/.test(document.querySelector('#status')?.textContent || '') && !document.querySelector('#message')?.closest('[inert]'), null, { timeout: 30000 });
  for (const [route, title] of [['/permissions', /permission/i], ['/connections', /connect/i]]) {
    // Routes are app actions: the backend answers with the panel to draw.
    const answer = await page.evaluate(async route => {
      const context = await new Promise(resolve => { const events = new EventSource('/api/events'); events.onmessage = ({ data }) => { events.close(); resolve(JSON.parse(data).context); }; });
      const response = await fetch('/api/action', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ op: 'navigate', route, context }) });
      return response.ok ? 'ok' : (await response.json()).error;
    }, route);
    assert.equal(answer, 'ok', route);
    await page.locator('#detail[open] #detail-title').filter({ hasText: title }).waitFor({ timeout: 30000 });
    const rows = await page.locator('#detail-body .settings-row').count();
    assert.ok(rows > 0, route + ' shows grouped setting rows');
    await page.locator('#back-detail').click();
  }
  assert.deepEqual(errors, []);
});
