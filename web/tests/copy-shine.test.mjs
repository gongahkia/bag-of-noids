// The shine across copied text, in a real Chromium. The copy events are made by
// hand, so nobody's clipboard is touched.
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';
import { band } from '../public/copy-shine.mjs';

test('the band starts before the text and ends past it', () => {
  for (const [width, height] of [[4, 16], [600, 22], [700, 900]]) {
    const { half, from, to } = band(width, height);
    assert.ok(half >= 28 && half <= 110); assert.equal(from, -2 * half);
    assert.ok(to >= width * Math.cos(.35) + height * Math.sin(.35) - 1e-9);
  }
});

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
test('text you copy shines, in the chat and in the message box', { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 60000 }, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-shine-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.waitForFunction(() => document.body.dataset.connection === 'connected', null, { timeout: 30000 });
  await page.evaluate(() => {
    const text = document.createElement('article'); text.className = 'turn'; text.id = 'shine-sample';
    text.innerHTML = '<p>A starter needs <b>feeding</b> so its yeast has fresh food, and it stays lively for baking days all week long.</p><p>Feed it at eight.</p>';
    Object.assign(text.style, { position: 'fixed', left: '200px', top: '200px', width: '420px', background: '#fff', zIndex: 9 });
    document.body.append(text);
  });
  // Selects and copies in one step, since the page may still take the focus as
  // it settles, then holds the shine still part of the way across.
  const copy = (at, what) => page.evaluate(([at, what]) => {
    if (what === 'chat') { const p = document.querySelector('#shine-sample p'); document.activeElement?.blur(); getSelection().setBaseAndExtent(p.firstChild, 2, p.lastChild, 40); }
    if (what === 'field') { const field = document.querySelector('#shine-field'); field.focus(); field.setSelectionRange(13, 17); }
    document.dispatchEvent(new ClipboardEvent('copy', { bubbles: true }));
    const layer = document.querySelector('.copy-shine');
    if (!layer) return;
    for (const animation of [...layer.querySelectorAll('*')].flatMap(part => part.getAnimations())) { if (at === undefined) break; animation.pause(); animation.currentTime = at; }
    const { left, top, width, height } = layer.firstChild.getBoundingClientRect();
    return { left, top, width, height, rows: layer.firstChild.style.clipPath.split('M').length - 1 };
  }, [at, what]);
  const gone = () => page.waitForFunction(() => !document.querySelector('.copy-shine'), null, { timeout: 5000 });
  const shot = name => process.env.NOIDS_SHOTS ? page.screenshot({ path: join(process.env.NOIDS_SHOTS, name + '.png') }) : undefined;

  assert.equal(await copy(), undefined, 'nothing is selected');
  const chat = await copy(275, 'chat'); await shot('shine-chat');
  assert.ok(chat.left >= 199 && chat.top >= 199 && chat.width <= 421, JSON.stringify(chat)); assert.ok(chat.rows >= 3);
  assert.ok(await copy(undefined, 'chat'), 'copying again starts it again');
  assert.equal(await page.locator('.copy-shine').count(), 1);
  await gone();

  // Only the selected words of a field.
  await page.evaluate(() => {
    const field = document.createElement('textarea'); field.id = 'shine-field'; field.value = 'Remind me to feed the starter tonight';
    Object.assign(field.style, { position: 'fixed', left: '200px', top: '420px', width: '420px', height: '60px', zIndex: 9 });
    document.body.append(field);
  });
  const field = await copy(275, 'field'); await shot('shine-field');
  assert.ok(field.left > 230 && field.width > 15 && field.width < 80, JSON.stringify(field)); assert.equal(field.rows, 1);
  await copy(undefined, 'field'); await gone();

  // Off in App window, or with less motion.
  await page.evaluate(() => document.documentElement.setAttribute('data-still-copy', ''));
  assert.equal(await copy(undefined, 'chat'), undefined);
  await page.evaluate(() => document.documentElement.removeAttribute('data-still-copy'));
  await page.emulateMedia({ reducedMotion: 'reduce' });
  assert.equal(await copy(undefined, 'chat'), undefined);
  assert.deepEqual(errors, []);
});
