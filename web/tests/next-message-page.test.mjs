// The suggested next message in the real message box, in a real Chromium.
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;

test('the right arrow takes the suggestion, and emptying the box brings it back', { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 120000 }, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ introductionStatus: 'skipped', suggestReplies: true, respond: (body, { system, decision }) =>
    decision ? { role: 'assistant', content: JSON.stringify({ kind: 'reply', text: 'It will rain.' }) }
      : /next/i.test(system) && !body.tools?.length ? { role: 'assistant', content: JSON.stringify({ text: 'And tomorrow?' }) } : undefined });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-suggest-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.waitForFunction(() => !document.querySelector('#message').disabled, null, { timeout: 30000 });
  const value = () => page.locator('#message').inputValue();
  const suggested = () => page.waitForFunction(() => document.querySelector('.rich-composer .cm-placeholder')?.textContent === 'And tomorrow?', null, { timeout: 15000 });
  await page.locator('.rich-composer .cm-content').click();
  await page.keyboard.type('Weather today?');
  await page.keyboard.press('Enter');
  await suggested();
  await page.keyboard.press('ArrowRight');
  assert.equal(await value(), 'And tomorrow?');
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Backspace');
  await suggested();
  assert.equal(await value(), '');
  await page.keyboard.press('ArrowRight');
  assert.equal(await value(), 'And tomorrow?');
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Backspace');
  await page.keyboard.press('Tab');
  assert.equal((await value()).trim(), '', 'Tab does not take it');
  assert.deepEqual(errors, []);
});
