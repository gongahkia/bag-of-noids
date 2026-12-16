// The bread in the top bar, in a real Chromium: it draws in 3D, opens the
// customizer, saves the look on the laptop, and shows it after a reload.
import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.HCB_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set HCB_BROWSER_EVAL_RUNTIME to run', timeout: 240000 };

test('the bread can be changed and every screen shows the saved look', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'hcb-chromium-bread-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  const avatar = page.locator('#bread-avatar');
  // Drawn in 3D once the page is up (WebGL; software rendering in headless Chromium).
  await page.locator('#bread-avatar.bread-avatar-ready canvas').waitFor({ timeout: 30000 });
  assert.equal(await avatar.getAttribute('aria-label'), 'Hot Cross Buns: Here. Change your bread');
  const drawn = await page.evaluate(() => {
    const canvas = document.querySelector('#bread-avatar canvas');
    return canvas.width > 0 && canvas.height > 0;
  });
  assert.ok(drawn);

  await avatar.click();
  const dialog = page.getByRole('dialog', { name: 'Your bread' });
  await dialog.waitFor();
  assert.equal(await dialog.getByRole('button', { name: 'Hot cross bun', exact: true }).getAttribute('aria-pressed'), 'true');
  await dialog.getByRole('button', { name: 'Croissant', exact: true }).click();
  await dialog.getByRole('button', { name: 'Ube', exact: true }).click();
  await dialog.getByRole('button', { name: 'Glazed', exact: true }).click();
  await dialog.getByRole('button', { name: 'Glasses', exact: true }).click();
  await dialog.getByRole('button', { name: 'Laptop', exact: true }).click();
  assert.equal(await dialog.locator('.bread-mood').textContent(), 'Working on the laptop');
  // Cancel keeps the old look.
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await dialog.waitFor({ state: 'detached' });
  await avatar.click();
  assert.equal(await dialog.getByRole('button', { name: 'Hot cross bun', exact: true }).getAttribute('aria-pressed'), 'true');
  await dialog.getByRole('button', { name: 'Toast', exact: true }).click();
  await dialog.getByLabel('Any colour').fill('#336699');
  await dialog.getByRole('button', { name: 'Seeded', exact: true }).click();
  await dialog.getByRole('button', { name: 'Beret', exact: true }).click();
  await dialog.getByRole('button', { name: 'Save' }).click();
  await dialog.waitFor({ state: 'detached' });

  const look = { kind: 'toast', color: '#336699', texture: 'seeded', accessory: 'beret' };
  assert.deepEqual(JSON.parse(await readFile(join(app.userData, 'avatar.json'), 'utf8')), { version: 1, look });
  // Every screen gets the look with the app state.
  await page.reload();
  await page.locator('#bread-avatar.bread-avatar-ready canvas').waitFor({ timeout: 30000 });
  await avatar.click();
  await dialog.waitFor();
  assert.equal(await dialog.getByRole('button', { name: 'Toast', exact: true }).getAttribute('aria-pressed'), 'true');
  assert.equal(await dialog.getByRole('button', { name: 'Beret', exact: true }).getAttribute('aria-pressed'), 'true');
  assert.equal(await dialog.getByLabel('Any colour').inputValue(), '#336699');
  await page.keyboard.press('Escape');
  await dialog.waitFor({ state: 'detached' });
  assert.deepEqual(errors, []);
});
