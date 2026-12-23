import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

export const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
export const shot = async (page, name) => {
  if (!process.env.NOIDS_BROWSER_EVAL_SHOTS) return;
  await page.screenshot({ path: join(process.env.NOIDS_BROWSER_EVAL_SHOTS, name + '.png'), animations: 'disabled' });
};
export const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
export async function until(check, label, timeout = 15000) {
  const end = Date.now() + timeout;
  do {
    const result = await check();
    if (result) return result;
    await wait(70);
  } while (Date.now() < end);
  throw new Error('Timed out waiting for ' + label);
}

export async function site(t, handler) {
  const server = createServer(handler);
  await new Promise((resolve, reject) => server.once('error', reject).listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise(resolve => { server.close(resolve); server.closeAllConnections(); }));
  return 'http://127.0.0.1:' + server.address().port;
}

export const call = (id, name, args) => ({ role: 'assistant', tool_calls: [
  { id, type: 'function', function: { name, arguments: JSON.stringify(args) } },
] });
export const click = (page, name) => page.getByRole('button', { name, exact: true }).click();

export async function companion(t, options, nativePanel, existingApp) {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const app = existingApp || await fixture({ chatCount: 1, inlineWork: true, ...options });
  const profile = await mkdtemp(join(tmpdir(), 'noids-chromium-'));
  const path = fileURLToPath(new URL('../../browser-extension', import.meta.url));
  let context;
  t.after(async () => {
    await context?.close();
    if (!existingApp) await app.close();
    await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 });
  });
  context = await chromium.launchPersistentContext(profile, {
    channel: 'chromium', headless: !nativePanel && !process.env.NOIDS_BROWSER_EVAL_HEADFUL,
    args: ['--disable-extensions-except=' + path, '--load-extension=' + path, '--disable-background-networking', '--no-first-run',
      ...(nativePanel ? ['--force-device-scale-factor=1', '--window-size=1260,858', '--window-position=0,0', '--ozone-platform=x11'] : [])],
    viewport: nativePanel ? null : { width: 1240, height: 870 },
  });
  context.setDefaultTimeout(10000);
  const worker = context.serviceWorkers()[0] || await context.waitForEvent('serviceworker');
  const extension = new URL('panel.html', worker.url()).href;
  const desktop = context.pages()[0];
  const errors = [];
  context.on('weberror', e => errors.push(e.error().message));
  await desktop.goto(app.url);
  const panel = nativePanel ? await nativePanel({ context, worker, extension }) : await context.newPage();
  if (!nativePanel) {
    await panel.setViewportSize({ width: 354, height: 810 });
    await panel.goto(extension);
  }
  const post = async body => {
    const response = await fetch(app.url + '/api/browser-panel', {
      method: 'POST', headers: { origin: app.url, 'content-type': 'application/json' }, body: JSON.stringify(body),
    });
    assert.equal(response.status, 200, 'Desktop ' + body.op);
    return response.json();
  };
  const status = () => post({ op: 'status' });
  const pairingCode = async (skills = false) => {
    await desktop.locator('#history-toggle').click();
    await click(desktop, 'Browser sharing');
    if (skills) await desktop.getByLabel('Share saved skills with this panel').check();
    await shot(desktop, 'desktop-connect');
    await desktop.locator('.noids-by-code > summary').click();
    await click(desktop, 'Get pairing code');
    const codeInput = desktop.getByLabel('One-time pairing code');
    await codeInput.waitFor();
    return codeInput.inputValue();
  };
  const pair = async (skills = false) => {
    const code = await pairingCode(skills);
    // After Noids restarts, the panel retries for a few seconds before it lets go.
    await panel.locator('#setup').waitFor({ timeout: 20000 });
    await panel.locator('#by-code').evaluate(section => { section.open = true; });
    await panel.getByLabel('One-time pairing code').fill(code);
    await click(panel, 'Connect this chat');
    await until(async () => (await status()).paired, 'local pairing');
    await panel.locator('#add').waitFor();
  };
  const add = async url => {
    const tab = await context.newPage();
    await tab.goto(url);
    await tab.bringToFront();
    const count = await panel.locator('#choices li').count();
    await panel.locator('#add').evaluate(button => button.click());
    await until(async () => (await panel.locator('#choices li').count()) === count + 1, 'selected tab');
    return tab;
  };
  const share = async () => {
    await click(panel, 'Share these tabs');
    await panel.getByRole('button', { name: 'Resume sharing' }).waitFor();
    assert.equal((await status()).paused, true);
    await click(panel, 'Resume sharing');
    await until(async () => { const v = await status(); return v.session && !v.paused; }, 'resume');
    await panel.getByRole('button', { name: 'Pause sharing', exact: true }).waitFor();
    return status();
  };
  const send = async (text, page = panel) => {
    await page.getByLabel('Message this chat').fill(text);
    await page.getByLabel('Use shared tabs').check();
    await click(page, 'Send');
    await until(async () => !(await page.getByLabel('Message this chat').inputValue()), 'task admission');
  };
  return { app, context, worker, desktop, panel, post, status, pairingCode, pair, add, share, send, errors };
}

export function scenario(steps) {
  const transcript = [], issues = [];
  function respond(payload, { classification, decision }) {
    if (classification || decision || !payload.tools?.some(tool => tool.function?.name === 'browser_snapshot')) return;
    const results = payload.messages.filter(m => m.role === 'tool');
    const last = results.at(-1)?.content;
    let result;
    if (last) {
      try { result = JSON.parse(last).result; } catch {}
    }
    const index = transcript.length;
    const ref = prefix => {
      const match = result?.elements?.find(el => el.name.startsWith(prefix));
      if (!match) throw new Error('Missing control ' + prefix + ' at step ' + (index + 1));
      return match.ref;
    };
    try {
      const request = steps[index]?.({ last, result, ref, results, payload });
      transcript.push({ request: request?.[0], result });
      if (request) return call('browser-step-' + index, 'browser_' + request[0], request[1]);
      return { role: 'assistant', content: 'Checked the latest fixture evidence.' };
    } catch (error) {
      issues.push(error.message.slice(0, 150));
      return { role: 'assistant', content: 'Stopped for inspection.' };
    }
  }
  return { respond, transcript, issues };
}
