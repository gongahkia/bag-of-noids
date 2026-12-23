// Searching every chat for what was said in it, from the command palette, in
// a real Chromium. Skipped unless NOIDS_BROWSER_EVAL_RUNTIME names the pinned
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

test('a chat is found by what was said in it, and opens on the words', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  // Retained chat 1 holds the dialogue; the main chat (chat 0) does not.
  const app = await fixture({ chatCount: 2, dialogueCount: 3, dialogueIn: 1, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-search-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.waitForFunction(() => document.body.dataset.connection === 'connected' && !document.querySelector('#message').disabled, null, { timeout: 60000 });

  const search = async words => {
    await page.keyboard.press('Escape');
    await page.keyboard.press('ControlOrMeta+k');
    await page.locator('dialog[open] input').fill('Search all chats');
    await page.getByRole('option', { name: /^Search all chats/ }).click();
    await page.waitForFunction(() => document.querySelector('dialog[open] input')?.placeholder.startsWith('Search all chats'));
    await page.locator('dialog[open] input').fill(words);
  };
  // Indexing old chats happens in the background shortly after start.
  const found = page.locator('dialog[open] .palette-option', { hasText: 'Retained chat 1' });
  const end = Date.now() + 60000;
  for (;;) {
    await search('little room reading');
    try { await found.waitFor({ timeout: 4000 }); break; } catch { if (Date.now() > end) throw new Error('the chat was never found by its dialogue'); }
  }
  assert.equal(await found.locator('small').first().textContent(), 'Said in this chat');
  assert.match(await found.locator('.palette-snippet').textContent(), /little room for reading/);
  assert.equal(await page.locator('dialog[open] .palette-option', { hasText: 'Retained chat 0' }).count(), 0, 'the main chat did not say it');
  // Every word must appear.
  await page.locator('dialog[open] input').fill('little room spaceship');
  await page.waitForFunction(() => document.querySelector('dialog[open] .palette-empty') && !document.querySelector('dialog[open] .palette-empty').hidden && document.querySelector('dialog[open] .palette-empty').textContent === 'No matching past work');

  // Opening it goes to that chat with Find in this chat on the words.
  await page.locator('dialog[open] input').fill('little room reading');
  await found.click();
  await page.waitForFunction(() => document.querySelector('dialog[open] input')?.placeholder === 'Find in this chat…', null, { timeout: 30000 });
  assert.equal(await page.locator('dialog[open] input').inputValue(), 'little room reading');
  await page.locator('#back-to-chat').waitFor({ state: 'visible' });
  assert.deepEqual(errors, []);
});
