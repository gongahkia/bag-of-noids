// The phone's saved state and page copy, in a real Chromium. Skipped unless
// NOIDS_BROWSER_EVAL_RUNTIME names the pinned Playwright runtime.
import assert from 'node:assert/strict';
import { readFile, mkdtemp, rm } from 'node:fs/promises';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 120000 };
const pub = new URL('../public/', import.meta.url);
const types = { '.mjs': 'text/javascript', '.js': 'text/javascript', '.css': 'text/css' };

async function laptop(t) {
  const state = { up: true, paired: true, hits: [] };
  const server = createServer(async (req, res) => {
    const path = new URL(req.url, 'http://x').pathname;
    state.hits.push(path);
    if (!state.up) { req.socket.destroy(); return; }
    if (path.startsWith('/api/')) { res.writeHead(state.paired ? 404 : 401); res.end(); return; }
    if (path === '/') { res.writeHead(200, { 'Content-Type': 'text/html', 'Cache-Control': 'no-store' }); res.end('<!doctype html><title>Buns</title><p id=page>Live page</p><script type=module src=/offline.mjs></script>'); return; }
    try {
      const body = await readFile(new URL('.' + path, pub));
      res.writeHead(200, { 'Content-Type': types[path.slice(path.lastIndexOf('.'))] || 'application/octet-stream', 'Cache-Control': 'no-store' });
      res.end(body);
    } catch { res.writeHead(404); res.end(); }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise(resolve => { server.close(resolve); server.closeAllConnections(); }));
  // *.localhost is a secure context that is not loopback by name, like a phone.
  return { ...state, state, url: `http://phone.localhost:${server.address().port}` };
}

async function chromium(t) {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-phone-'));
  const context = await chromium.launchPersistentContext(profile, { channel: 'chromium', headless: true,
    args: ['--host-resolver-rules=MAP phone.localhost 127.0.0.1', '--no-first-run'] });
  t.after(async () => { await context.close(); await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }); });
  return context;
}

// waitForFunction does not reliably wait for an async check.
async function until(page, check) {
  for (let i = 0; i < 100; i++) { if (await page.evaluate(check)) return; await new Promise(done => setTimeout(done, 50)); }
  assert.fail('waited too long for ' + check);
}

test('the phone keeps its last state and forgets it when unpaired', options, async t => {
  const app = await laptop(t);
  const page = (await chromium(t)).pages()[0];
  await page.goto(app.url);
  const run = body => page.evaluate(`(async () => { const m = await import('/offline.mjs'); ${body} })()`);
  assert.equal(await run(`const s = m.offlineStore(); s.remember({ state: { title: 'Plans' } }, 0); await new Promise(r => setTimeout(r, 200)); return (await s.load()).snapshot.state.title;`), 'Plans');
  assert.equal(await run(`return m.laptopState();`), 'reachable');
  app.state.paired = false;
  assert.equal(await run(`return m.laptopState();`), 'unpaired');
  assert.equal(await run(`const s = m.offlineStore(); await s.forget(); return (await s.load()) === undefined;`), true);
  app.state.up = false;
  assert.equal(await run(`return m.laptopState();`), 'unreachable');
});

test('the page and its files open from the copy while the laptop is down', options, async t => {
  const app = await laptop(t);
  const page = (await chromium(t)).pages()[0];
  await page.goto(app.url);
  await page.evaluate(async () => {
    await caches.open('hcb-shell-v1');
    await navigator.serviceWorker.register('/sw.js');
    const worker = await navigator.serviceWorker.ready;
    worker.active.postMessage({ type: 'keep', urls: ['/', '/offline.mjs', '/api/state'] });
  });
  await until(page, async () => (await (await caches.open('noids-shell-v1')).keys()).length >= 2);
  const kept = await page.evaluate(async () => (await (await caches.open('noids-shell-v1')).keys()).map(r => new URL(r.url).pathname).sort());
  assert.deepEqual(kept, ['/', '/offline.mjs'], 'API data is never kept');
  await until(page, async () => !(await caches.has('hcb-shell-v1')));
  app.state.up = false;
  await page.reload();
  assert.equal(await page.textContent('#page'), 'Live page');
  assert.equal(await page.evaluate(async () => typeof (await import('/offline.mjs')).offlineStore), 'function');
  // Forgetting removes the copy.
  await page.evaluate(() => navigator.serviceWorker.controller.postMessage({ type: 'forget' }));
  await until(page, async () => !(await caches.has('noids-shell-v1')));
});
