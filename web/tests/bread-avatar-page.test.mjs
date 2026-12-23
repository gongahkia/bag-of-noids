// The bread at the top of the chat, in a real Chromium: it draws in 3D, opens the
// customizer, saves the look on the laptop, and shows it after a reload.
import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';
import { DEFAULT_LOOK, lookKey } from '../public/bread-look.mjs';

async function until(check, timeout = 30000) {
  const end = Date.now() + timeout;
  while (!(await check())) { if (Date.now() > end) throw new Error('Timed out'); await new Promise(resolve => setTimeout(resolve, 200)); }
}

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 240000 };

test('the bread can be changed and every screen shows the saved look', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  // The model decides what fits the request and calls the bread tool itself.
  const respond = ({ messages, tools }, { prompt }) => {
    const update = 'bag_of_noids_app_update';
    if (!prompt.includes('in a beret') || !tools?.some(tool => tool.function?.name === update)) return;
    if (messages.some(message => message.role === 'tool')) return { role: 'assistant', content: 'I’m a croissant in a beret now, coffee in hand.' };
    return { role: 'assistant', tool_calls: [{ id: 'bread', type: 'function', function: { name: update,
      arguments: JSON.stringify({ setting: 'bread', value: { kind: 'croissant', hat: 'beret', held: 'coffee' } }) } }] };
  };
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped', inlineWork: true, respond });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-bread-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  const avatar = page.locator('#bread-avatar');
  // Drawn in 3D once the page is up (WebGL; software rendering in headless Chromium).
  await page.locator('#bread-avatar.bread-avatar-ready canvas').waitFor({ timeout: 30000 });
  assert.equal(await avatar.getAttribute('aria-label'), 'Bag of Noids: Here. Change your bread');
  const drawn = await page.evaluate(() => {
    const canvas = document.querySelector('#bread-avatar canvas');
    return canvas.width > 0 && canvas.height > 0;
  });
  assert.ok(drawn);

  await avatar.click();
  const dialog = page.getByRole('dialog', { name: 'Your bread' });
  await dialog.waitFor();
  // Only its name and a new look at random are chosen here; the rest is asked for in the chat.
  assert.equal(await dialog.getByRole('textbox').count(), 1);
  assert.equal(await dialog.getByRole('textbox', { name: 'Name' }).inputValue(), 'Bag of Noids');
  // No Save or Cancel: every change is saved as it is made.
  assert.deepEqual(await dialog.getByRole('button').evaluateAll(nodes => nodes.map(node => node.getAttribute('aria-label'))), ['Surprise me', 'Close']);
  assert.equal(await dialog.getByText('Saved', { exact: true }).count(), 0);
  for (const gone of ['Describe it', 'Presets', 'Try a mood', 'Loaf', 'Apply']) assert.equal(await dialog.getByText(gone, { exact: true }).count(), 0, gone);
  // A name saves shortly after typing stops, with the window still open.
  await dialog.getByRole('textbox', { name: 'Name' }).fill('Pip');
  await until(async () => (await page.locator('#bread-name').textContent()) === 'Pip');
  assert.equal(JSON.parse(await readFile(join(app.userData, 'avatar.json'), 'utf8')).look.name, 'Pip');
  // Surprise me picks and saves a new look (some of these are sure to change) and keeps the name.
  const undo = dialog.getByRole('button', { name: 'Undo the last new look' });
  assert.equal(await undo.count(), 0);
  for (let i = 0; i < 4; i++) await dialog.getByRole('button', { name: 'Surprise me' }).click();
  // Undo appears after a new look and steps back one look at a time, saving each.
  // Looks save just after each click: read the fourth once nothing more changes.
  const stored = async () => JSON.parse(await readFile(join(app.userData, 'avatar.json'), 'utf8')).look;
  let fourth;
  await until(async () => { const last = fourth && lookKey(fourth); fourth = await stored(); await new Promise(resolve => setTimeout(resolve, 400)); return lookKey(fourth) === last; });
  await undo.click();
  await until(async () => lookKey(JSON.parse(await readFile(join(app.userData, 'avatar.json'), 'utf8')).look) !== lookKey(fourth));
  await dialog.getByRole('button', { name: 'Surprise me' }).click();
  assert.equal(await undo.isVisible(), true);
  await dialog.getByRole('button', { name: 'Close' }).click();
  await dialog.waitFor({ state: 'detached' });
  const saved = JSON.parse(await readFile(join(app.userData, 'avatar.json'), 'utf8')).look;
  assert.equal(saved.name, 'Pip');
  assert.notEqual(lookKey(saved), lookKey(DEFAULT_LOOK));

  // Asked for in the chat: the look changes, the name stays, and the reply shows.
  await page.waitForFunction(() => document.body.dataset.connection === 'connected' && !!document.querySelector('.rich-composer') && !document.querySelector('#message').disabled, null, { timeout: 60000 });
  await page.locator('.rich-composer').click();
  await page.keyboard.type('Make my bread a croissant in a beret, holding coffee');
  await page.locator('#send').click();
  await until(async () => JSON.parse(await readFile(join(app.userData, 'avatar.json'), 'utf8')).look.hat === 'beret');
  const look = JSON.parse(await readFile(join(app.userData, 'avatar.json'), 'utf8')).look;
  assert.deepEqual([look.kind, look.hat, look.held, look.name], ['croissant', 'beret', 'coffee', 'Pip']);
  await page.getByText('I’m a croissant in a beret now, coffee in hand.').waitFor({ timeout: 30000 });
  // Every screen gets the look with the app state.
  await page.reload();
  await page.locator('#bread-avatar.bread-avatar-ready canvas').waitFor({ timeout: 30000 });
  assert.equal(await page.locator('#bread-name').textContent(), 'Pip');
  assert.equal(await page.evaluate(() => document.querySelector('#bread-avatar').getAttribute('aria-label')), 'Pip: Here. Change your bread');
  assert.deepEqual(errors, []);
});

test('the app, tab and notification icons become the bread', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-bread-icon-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  const bundled = await readFile(new URL('../public/icon-512.png', import.meta.url));
  await page.goto(app.url);
  // The page draws the default bun as icons without being asked.
  await until(async () => { try { return JSON.parse(await readFile(join(app.userData, 'avatar.json'), 'utf8')).icon?.for === lookKey(DEFAULT_LOOK); } catch { return false; } });
  const size = async path => page.evaluate(async path => {
    const bitmap = await createImageBitmap(await (await fetch(path)).blob());
    return [bitmap.width, bitmap.height];
  }, path);
  assert.deepEqual(await size('/icon-512.png'), [512, 512]);
  assert.deepEqual(await size('/icon-192.png'), [192, 192]);
  assert.deepEqual(await size('/favicon.png'), [32, 32]);
  assert.notDeepEqual(Buffer.from(await page.evaluate(async () => [...new Uint8Array(await (await fetch('/icon-512.png')).arrayBuffer())])), bundled);
  const manifest = await page.evaluate(async () => (await fetch('/manifest.webmanifest')).json());
  assert.deepEqual(manifest.icons.map(icon => icon.src), ['/icon-192.png?v=1', '/icon-512.png?v=1']);
  await page.waitForFunction(() => document.querySelector('link[rel="icon"]').getAttribute('href') === '/favicon.png?v=1');
  // A new look is drawn again.
  await page.evaluate(() => fetch('/api/action', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ op: 'avatar', look: { kind: 'croissant', color: '#9b7cc4' } }) }));
  await until(async () => JSON.parse(await readFile(join(app.userData, 'avatar.json'), 'utf8')).icon?.for === lookKey({ kind: 'croissant', color: '#9b7cc4' }));
  await page.waitForFunction(() => document.querySelector('link[rel="icon"]').getAttribute('href') === '/favicon.png?v=2');
  assert.deepEqual(errors, []);
});


test('the bread sits in the middle, faces you and looks at the pointer', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-bread-follow-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'], viewport: { width: 1000, height: 700 } });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.locator('#bread-avatar.bread-avatar-ready canvas').waitFor({ timeout: 30000 });
  // The same module the top bar and the extension draw with, in the circle and in the preview.
  await page.evaluate(async () => {
    const module = await import('/vendor/bread-entry.mjs');
    window.testBreads = {};
    for (const kind of ['loaf', 'bun', 'toast', 'croissant', 'baguette', 'brioche']) {
      for (const stage of [false, true]) {
        const canvas = document.createElement('canvas');
        canvas.style.cssText = `position:fixed;left:450px;top:300px;width:${stage ? 180 : 40}px;height:${stage ? 180 : 40}px`;
        document.body.append(canvas);
        window.testBreads[kind + (stage ? '-preview' : '')] = module.mountBread(canvas, { look: { kind }, stage });
      }
    }
  });
  for (const [name, face] of Object.entries(await page.evaluate(() => Object.fromEntries(Object.entries(window.testBreads).map(([name, bread]) => [name, bread.face]))))) {
    // The circle shows the whole bread head on in its middle, face near the
    // centre; the preview shows the whole character, face in the middle across.
    const centred = name.endsWith('-preview') ? Math.abs(face.x - 0.5) < 0.03 && face.y > 0.15 && face.y < 0.6 : Math.abs(face.x - 0.5) < 0.06 && face.y > 0.25 && face.y < 0.58;
    assert.ok(centred, `${name}: face at ${JSON.stringify(face)}`);
  }
  const gaze = () => page.evaluate(() => window.testBreads.loaf.gaze);
  // Pointer to the right and below: it turns that way, within its limits.
  await page.mouse.move(950, 650);
  await page.waitForFunction(() => window.testBreads.loaf.gaze.x > 0.6);
  let seen = await gaze();
  assert.ok(seen.x <= 1 && seen.y > 0.4 && seen.y <= 1, JSON.stringify(seen));
  await page.mouse.move(20, 20);
  await page.waitForFunction(() => window.testBreads.loaf.gaze.x < -0.6 && window.testBreads.loaf.gaze.y < -0.4);
  // Pointer leaves the window: back to facing forward.
  await page.evaluate(() => document.dispatchEvent(new PointerEvent('pointerout', { bubbles: true, relatedTarget: null })));
  await page.waitForFunction(() => Math.hypot(window.testBreads.loaf.gaze.x, window.testBreads.loaf.gaze.y) < 0.01);
  // Asleep, it does not follow.
  await page.evaluate(() => window.testBreads.loaf.setMood('sleeping'));
  await page.mouse.move(950, 650);
  await page.waitForTimeout(600);
  seen = await gaze();
  assert.ok(Math.hypot(seen.x, seen.y) < 0.01, JSON.stringify(seen));

  // With reduced motion the page's bread faces forward and does not follow.
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.evaluate(async () => {
    const module = await import('/vendor/bread-entry.mjs');
    const canvas = document.createElement('canvas');
    canvas.style.cssText = 'position:fixed;left:0;top:0;width:40px;height:40px';
    document.body.append(canvas);
    window.stillBread = module.mountBread(canvas, { motion: !matchMedia('(prefers-reduced-motion: reduce)').matches });
  });
  await page.mouse.move(900, 600);
  await page.mouse.move(950, 650);
  await page.waitForTimeout(600);
  seen = await page.evaluate(() => window.stillBread.gaze);
  assert.deepEqual(seen, { x: 0, y: 0 });
  await page.evaluate(() => { for (const bread of [...Object.values(window.testBreads), window.stillBread]) bread.dispose(); });
  assert.deepEqual(errors, []);
});

test('every extra draws on every kind of bread', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-bread-extras-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'] });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.locator('#bread-avatar.bread-avatar-ready canvas').waitFor({ timeout: 30000 });
  const failed = await page.evaluate(async () => {
    const module = await import('/vendor/bread-entry.mjs'), failures = [];
    for (const [kind] of module.KINDS) {
      for (const [slot] of module.EXTRA_SLOTS) {
        for (const [id] of module.EXTRAS[slot]) {
          // Each drawn on its own canvas and freed: Chromium keeps few WebGL contexts.
          const canvas = document.createElement('canvas');
          canvas.style.cssText = 'position:fixed;left:0;top:0;width:60px;height:60px';
          document.body.append(canvas);
          try { module.mountBread(canvas, { look: { kind, [slot]: id }, motion: false }).dispose(); }
          catch (error) { failures.push(`${kind} ${slot}.${id}: ${error.message}`); }
          canvas.remove();
        }
      }
    }
    return failures;
  });
  assert.deepEqual(failed, []);
  assert.deepEqual(errors, []);
});

test('the bread floats at the top centre of the chat with its name', options, async t => {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped' });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-bread-perch-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true, args: ['--no-first-run'], viewport: { width: 1200, height: 800 } });
  t.after(async () => { await context.close(); await app.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  const page = context.pages()[0], errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(app.url);
  await page.locator('#bread-avatar.bread-avatar-ready canvas').waitFor({ timeout: 30000 });
  const layout = () => page.evaluate(() => {
    const box = id => document.getElementById(id).getBoundingClientRect();
    const bread = box('bread-avatar'), name = box('bread-name'), paper = document.querySelector('.paper').getBoundingClientRect();
    const menu = box('history-toggle'), actions = document.querySelector('.top-actions').getBoundingClientRect();
    return { bread: [bread.left, bread.right, bread.width], name: [name.left, name.right, name.top, name.bottom], paper: [paper.left, paper.right],
      title: box('title').top, menu: menu.right, actions: actions.left, text: document.getElementById('bread-name').textContent, menuText: document.getElementById('history-toggle').textContent.trim() };
  });
  for (const width of [1200, 375, 320]) {
    await page.setViewportSize({ width, height: 800 });
    await page.evaluate(() => scrollTo(0, 0));
    const at = await layout(), middle = (at.paper[0] + at.paper[1]) / 2;
    // Centred over the conversation, its name under it, clear of the menu, the
    // other top-bar buttons and the first line of the chat.
    assert.ok(Math.abs((at.bread[0] + at.bread[1]) / 2 - middle) < 1, `${width}: ${JSON.stringify(at)}`);
    assert.ok(Math.abs((at.name[0] + at.name[1]) / 2 - middle) < 1, `${width}: ${JSON.stringify(at)}`);
    assert.ok(at.bread[2] >= (width > 520 ? 70 : 55), `${width}: ${JSON.stringify(at)}`);
    assert.ok(at.menu < at.bread[0] && at.bread[1] < at.actions, `${width}: ${JSON.stringify(at)}`);
    assert.ok(at.name[3] < at.title, `${width}: ${JSON.stringify(at)}`);
    assert.equal(at.text, 'Bag of Noids');
    assert.equal(at.menuText, '');
  }
  // It stays put as the chat scrolls under it, and still opens Your bread.
  await page.setViewportSize({ width: 1200, height: 400 });
  await page.evaluate(() => { document.querySelector('.paper').style.minHeight = '3000px'; scrollTo(0, 800); });
  assert.equal(await page.evaluate(() => getComputedStyle(document.querySelector('.bread-perch')).position), 'fixed');
  await page.locator('#bread-avatar').click();
  await page.locator('dialog.bread-customizer[open]').waitFor();
  // A name given in Your bread shows under the bread.
  // A name typed just before closing is still saved.
  await page.getByRole('textbox', { name: 'Name' }).fill('Sir Crumbs');
  await page.keyboard.press('Escape');
  await until(async () => (await page.locator('#bread-name').textContent()) === 'Sir Crumbs');
  assert.match(await page.locator('#bread-avatar').getAttribute('aria-label'), /^Sir Crumbs: /);
  assert.deepEqual(errors, []);
});
