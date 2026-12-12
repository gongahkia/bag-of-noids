import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { join } from 'node:path';
import { companion, runtime, site, scenario, until } from './browser-extension-fixture.mjs';

const enabled = runtime && process.env.HCB_BROWSER_EVAL_NATIVE === '1';
test('toolbar activation opens an actual side panel with activeTab and synchronizes a real review', {
  timeout: 100000, skip: !enabled && 'Run inside the private Xvfb fixture with HCB_BROWSER_EVAL_NATIVE=1.',
}, async t => {
  const { DISPLAY, XAUTHORITY, WAYLAND_DISPLAY, HCB_BROWSER_EVAL_SHOTS } = process.env;
  assert.ok(process.platform === 'linux' && /^:\d+$/.test(DISPLAY) && XAUTHORITY?.includes('/xvfb-run.') && !WAYLAND_DISPLAY,
    'Use xvfb-run with a fresh local virtual display');
  const x = (...args) => execFileSync('xdotool', args, { encoding: 'utf8', timeout: 5000 }).trim();
  const host = await site(t, (req, res) => res.end('<!doctype html><meta charset=utf-8><title>Calendar</title>' +
    '<style>body{font:18px system-ui;max-width:32em;margin:12vh auto}button{font:inherit;padding:10px 16px;margin-top:20px}</style>' +
    '<h1>Calendar</h1><p>Tuesday · afternoon pickup</p><button onclick="this.innerText=\'No conflicts\'">Check conflicts</button>'));
  let tab_id, page;
  const plan = scenario([
    () => ['snapshot', { tab_id }],
    ({ ref }) => ['click', { tab_id, ref: ref('Check conflicts') }],
    ({ result }) => { assert.match(result.text, /No conflicts/); return ['screenshot', { tab_id }]; },
    ({ result }) => { assert.match(JSON.stringify(result), /screenshot\.png/); },
  ]);
  const link = await companion(t, plan, async ({ context, worker, extension }) => {
    page = await context.newPage();
    await page.goto(host.replace('127.0.0.1', 'localhost'));
    await page.bringToFront();
    const active = () => worker.evaluate(async () => !!(await chrome.tabs.query({ active: true, currentWindow: true }))[0]?.url);
    assert.equal(await active(), false);
    const window = x('search', '--onlyvisible', '--class', 'Chromium').split('\n').at(-1);
    x('windowfocus', '--sync', window);
    x('key', 'alt+shift+h');
    await until(() => worker.evaluate(async () => (await chrome.runtime.getContexts({})).some(c => c.contextType === 'SIDE_PANEL')), 'side panel context');
    assert.ok(await active());
    return panelControls(context, page, extension);
  });
  const panel = link.panel;
  await panel.value('#code', await link.pairingCode());
  await panel.click('#pair button');
  await until(async () => (await link.status()).paired, 'connection');
  await page.bringToFront();
  await panel.click('#add');
  await panel.click('#capture');
  await panel.click('#share');
  await panel.click('.hcb-activity button', 'Resume sharing');
  const view = await until(async () => {
    const v = await link.status();
    return v.session && !v.paused && !v.resuming && v;
  }, 'resumed session');
  assert.equal(view.capture, true);
  tab_id = view.tabs[0].id;
  const request = 'Check the calendar for conflicts and show me a visual confirmation.';
  await panel.value('.hcb-compose textarea', request);
  await panel.click('.hcb-compose input');
  await panel.click('.hcb-compose button', 'Send');
  await until(async () => (await link.status()).review?.action === 'click', 'review');
  await page.waitForFunction(() => !!document.querySelector('html > div[aria-hidden=true]'));
  await panel.wait('.hcb-review button', 'Allow once');
  await panel.visibleMessage(request);
  if (HCB_BROWSER_EVAL_SHOTS) execFileSync('import',
    ['-display', DISPLAY, '-window', 'root', join(HCB_BROWSER_EVAL_SHOTS, 'native-review.png')], { timeout: 5000 });
  await panel.click('.hcb-review button', 'Allow once');
  await page.getByText('No conflicts').waitFor();
  await until(async () => (await link.status()).review?.action === 'screenshot', 'separate capture review');
  assert.equal((await link.status()).history.some(item => item.action === 'screenshot'), false);
  await panel.wait('.hcb-review strong', 'Capture visible page');
  await panel.click('.hcb-review button', 'Allow once');
  await until(async () => !(await link.status()).running, 'native task completion');
  assert.deepEqual(plan.issues, []);
  assert.ok((await link.status()).history.some(item => item.action === 'screenshot' && item.status === 'observed'));
  await panel.visibleMessage('Checked the latest fixture evidence.');
  if (HCB_BROWSER_EVAL_SHOTS) execFileSync('import',
    ['-display', DISPLAY, '-window', 'root', join(HCB_BROWSER_EVAL_SHOTS, 'native-chat.png')], { timeout: 5000 });
  await panel.click('.hcb-activity button', 'Stop sharing');
  await until(async () => !(await link.status()).session, 'native stop');
});

// Chromium exposes the native side panel as a target outside the Playwright
// tab list. Attach only to this unpacked fixture's exact extension page.
async function panelControls(context, page, url) {
  const cdp = await context.newCDPSession(page);
  const target = await until(async () => (await cdp.send('Target.getTargets')).targetInfos
    .find(t => t.type === 'page' && t.url === url), 'unpacked extension target');
  const { sessionId } = await cdp.send('Target.attachToTarget', { targetId: target.targetId });
  let seq = 0;
  const evaluate = async (fn, ...args) => {
    const id = ++seq;
    const expression = '(' + fn.toString() + ')(...' + JSON.stringify(args) + ')';
    const result = new Promise((resolve, reject) => {
      const timer = setTimeout(() => { stop(); reject(new Error('No response from native panel')); }, 5000);
      const stop = () => { clearTimeout(timer); cdp.off('Target.receivedMessageFromTarget', receive); };
      const receive = event => {
        if (event.sessionId !== sessionId) return;
        const data = JSON.parse(event.message);
        if (data.id !== id) return;
        stop();
        if (data.error || data.result?.exceptionDetails) reject(new Error('Native control unavailable'));
        else resolve(data.result?.result?.value);
      };
      cdp.on('Target.receivedMessageFromTarget', receive);
    });
    await cdp.send('Target.sendMessageToTarget', { sessionId,
      message: JSON.stringify({ id, method: 'Runtime.evaluate', params: { expression, returnByValue: true } }) });
    return result;
  };
  function find(selector, text, activate) {
    const node = [...document.querySelectorAll(selector)].find(item => item.getClientRects().length &&
      !item.disabled && (!text || item.textContent === text));
    if (node && activate) node.click();
    return !!node;
  }
  return {
    visibleMessage: text => until(() => evaluate(value => {
      const chat = document.querySelector('#chat').getBoundingClientRect();
      const line = [...document.querySelectorAll('#messages p')].find(row => row.textContent === value);
      const rect = line?.getBoundingClientRect();
      const compose = document.querySelector('.hcb-compose textarea').getBoundingClientRect();
      return !!rect && rect.height > 0 && rect.top >= chat.top && rect.bottom <= chat.bottom &&
        chat.bottom <= compose.top && compose.bottom <= innerHeight;
    }, text), 'chat in view'),
    wait: (selector, text) => until(() => evaluate(find, selector, text, false), selector),
    click: (selector, text) => until(() => evaluate(find, selector, text, true), selector),
    value: (selector, value) => evaluate((name, text) => {
      const field = document.querySelector(name);
      field.value = text;
      field.dispatchEvent(new Event('input', { bubbles: true }));
    }, selector, value),
  };
}
