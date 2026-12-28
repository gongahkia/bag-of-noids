// Answering a plan's questions and stopping a plan, in a real Chromium. Skipped
// unless NOIDS_BROWSER_EVAL_RUNTIME names the pinned Playwright runtime.
import assert from 'node:assert/strict';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 120000 };

async function open(t) {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ planningQuestions: true, chatCount: 1, introductionStatus: 'skipped' });
  const browser = await chromium.launch({ channel: 'chromium', headless: true });
  t.after(async () => { await browser.close(); await app.close(); });
  const page = await (await browser.newContext({ viewport: { width: 1280, height: 820 } })).newPage();
  await page.goto(app.url);
  await page.waitForFunction(() => document.body.dataset.connection === 'connected' && !document.querySelector('#message').disabled, null, { timeout: 60000 });
  await page.locator('#composer').getByRole('textbox').first().fill('Plan how to improve the parser');
  await page.locator('#send').click();
  await page.waitForFunction(() => document.querySelector('#send').dataset.action === 'stop' && !document.querySelector('#send').disabled && !document.querySelector('#plan-mode').hidden, null, { timeout: 30000 });
  return { app, page };
}

test('answers to a plan started from the main chat are sent, and leave no draft behind', options, async t => {
  const { app, page } = await open(t);
  await page.locator('#plan-mode').click();
  await page.getByRole('button', { name: 'Answer plan questions' }).click({ timeout: 30000 });
  await page.getByLabel('JSON', { exact: true }).check();
  await page.getByRole('button', { name: 'Continue with answers' }).click();
  await page.waitForFunction(() => !document.querySelector('dialog[open]'), null, { timeout: 30000 });
  for (let i = 0; i < 100 && !app.payloads.some(p => JSON.stringify(p).includes('Answers to the pending plan questions')); i++) await page.waitForTimeout(100);
  assert.ok(app.payloads.some(p => JSON.stringify(p).includes('Answers to the pending plan questions')), 'the answers reach the model');
  await page.waitForFunction(() => !document.querySelector('#message').value && !document.body.innerText.includes('Request a plan revision'), null, { timeout: 30000 });
});

test('stop puts away a plan that waits for review', options, async t => {
  const { page } = await open(t);
  await page.waitForFunction(() => document.querySelector('#send').getAttribute('aria-label') === 'Stop task' && !document.querySelector('#send').disabled);
  await page.waitForTimeout(1500); // the plan is ready, nothing runs any more
  await page.locator('#send').click();
  await page.waitForFunction(() => document.querySelector('#send').dataset.action === 'send' && document.querySelector('#plan-mode').hidden, null, { timeout: 30000 });
});
