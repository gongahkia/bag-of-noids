import { chromium } from 'playwright';
import { createInterface } from 'node:readline';
import { lookup } from 'node:dns/promises';
import { isIP } from 'node:net';
import { rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { basename, resolve } from 'node:path';

const maxTextBytes = 32 * 1024;
const maxElements = 128;
const maxArtifactBytes = 8 * 1024 * 1024;
const scratchDirectory = process.env.HOT_CROSS_BUNS_BROWSER_SCRATCH;

let browser;
let starting;
let closing = false;
let context;
let managed = false;
let origins = new Set();
let tabSequence = 0;
let managedPolicyApplied = false;
const pageIDs = new WeakMap();
const pages = new Map();
const refs = new Map();

function fail(message) {
  throw new Error(message);
}

function tabID(page) {
  let id = pageIDs.get(page);
  if (!id) {
    id = `tab-${++tabSequence}`;
    pageIDs.set(page, id);
    pages.set(id, page);
  }
  return id;
}

function pageFor(tabID) {
  const page = pages.get(tabID);
  if (!page || page.isClosed()) fail('browser tab is unavailable');
  return page;
}

function allowedURL(value) {
  let parsed;
  try { parsed = new URL(value); } catch { return false; }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return false;
  const port = parsed.port || (parsed.protocol === 'http:' ? '80' : '443');
  return origins.has(`${parsed.protocol}//${parsed.hostname.toLowerCase()}:${port}`);
}

function ipv6Groups(value) {
  let address = value.toLowerCase();
  if (isIP(address) !== 6) return null;
  const lastColon = address.lastIndexOf(':');
  const tail = address.slice(lastColon + 1);
  if (isIP(tail) === 4) {
    const bytes = tail.split('.').map(Number);
    address = `${address.slice(0, lastColon)}:${((bytes[0] << 8) | bytes[1]).toString(16)}:${((bytes[2] << 8) | bytes[3]).toString(16)}`;
  }
  const parts = address.split('::');
  if (parts.length > 2) return null;
  const left = parts[0] === '' ? [] : parts[0].split(':');
  const right = parts.length === 1 || parts[1] === '' ? [] : parts[1].split(':');
  const zeroes = 8 - left.length - right.length;
  if (zeroes < 0 || (parts.length === 1 && zeroes !== 0)) return null;
  const groups = [...left, ...Array(zeroes).fill('0'), ...right];
  if (groups.length !== 8 || groups.some(group => !/^[0-9a-f]{1,4}$/.test(group))) return null;
  return groups.map(group => Number.parseInt(group, 16));
}

function mappedIPv4Address(groups) {
  if (!groups || groups.slice(0, 5).some(group => group !== 0) || groups[5] !== 0xffff) return null;
  return `${groups[6] >> 8}.${groups[6] & 0xff}.${groups[7] >> 8}.${groups[7] & 0xff}`;
}

function publicIPv4Address(parts) {
  const [a, b, c] = parts;
  if (a === 0 || a === 10 || a === 127 || a >= 224) return false;
  if (a === 100 && b >= 64 && b <= 127) return false;
  if (a === 169 && b === 254) return false;
  if (a === 172 && b >= 16 && b <= 31) return false;
  if (a === 192 && b === 0 && c <= 255) return false;
  if (a === 192 && b === 2) return false;
  if (a === 192 && b === 88 && c === 99) return false;
  if (a === 192 && b === 168) return false;
  if (a === 198 && (b === 18 || b === 19 || b === 51)) return false;
  if (a === 203 && b === 0 && c === 113) return false;
  return true;
}

function publicAddress(value) {
  const address = value.toLowerCase();
  if (isIP(address) === 4) return publicIPv4Address(address.split('.').map(Number));
  const groups = ipv6Groups(address);
  if (!groups) return false;
  const mapped = mappedIPv4Address(groups);
  if (mapped) return publicIPv4Address(mapped.split('.').map(Number));
  const allZero = groups.every(group => group === 0);
  if (allZero || (groups.slice(0, 7).every(group => group === 0) && groups[7] === 1)) return false;
  if ((groups[0] & 0xfe00) === 0xfc00 || (groups[0] & 0xffc0) === 0xfe80 || (groups[0] & 0xff00) === 0xff00) return false;
  return !(groups[0] === 0x2001 && groups[1] === 0x0db8);
}

function loopbackAddress(value) {
  const address = value.toLowerCase();
  if (isIP(address) === 4) return /^127\./.test(address);
  const groups = ipv6Groups(address);
  const mapped = mappedIPv4Address(groups);
  if (mapped) return /^127\./.test(mapped);
  return groups !== null && groups.slice(0, 7).every(group => group === 0) && groups[7] === 1;
}

async function safeRequestURL(value) {
  if (!allowedURL(value)) return false;
  let parsed;
  try { parsed = new URL(value); } catch { return false; }
  const hostname = parsed.hostname.toLowerCase();
  const networkHost = hostname.replace(/^\[|\]$/g, '');
  let addresses;
  try {
    addresses = isIP(networkHost) ? [{ address: networkHost }] : await lookup(networkHost, { all: true, verbatim: true });
  } catch {
    return false;
  }
  if (!addresses.length) return false;
  const loopbackOrigin = networkHost === 'localhost' || loopbackAddress(networkHost);
  return addresses.every(item => loopbackOrigin ? loopbackAddress(item.address) : publicAddress(item.address));
}

async function applyPolicy(page) {
  if (managed && !managedPolicyApplied) {
    managedPolicyApplied = true;
    await context.route('**/*', async route => {
      if (await safeRequestURL(route.request().url())) return route.continue();
      return route.abort('blockedbyclient');
    });
    if (typeof context.routeWebSocket === 'function') {
      await context.routeWebSocket('**/*', async route => {
        if (!(await safeRequestURL(route.url()))) return route.close();
        return route.connectToServer();
      });
    }
    // Managed contexts begin with only Hot Cross Buns's initial page. Any new page is
    // a popup, and is immediately closed rather than becoming agent-visible.
    context.on('page', candidate => {
      if (candidate !== page) void candidate.close();
    });
    return;
  }
  if (page.__hotCrossBunsPolicyApplied) return;
  page.__hotCrossBunsPolicyApplied = true;
  await page.route('**/*', async route => {
    const request = route.request();
    if (await safeRequestURL(request.url())) return route.continue();
    return route.abort('blockedbyclient');
  });
  if (typeof page.routeWebSocket === 'function') {
    await page.routeWebSocket('**/*', async route => {
      if (!(await safeRequestURL(route.url()))) return route.close();
      return route.connectToServer();
    });
  }
  page.on('popup', popup => { void popup.close(); });
}

async function knownPages() {
  const result = [];
  for (const item of context.pages()) {
    if (item.isClosed()) continue;
    const id = tabID(item);
    result.push({ id, title: await item.title().catch(() => ''), url: item.url() });
  }
  return result;
}

function truncate(value, limit) {
  const bytes = Buffer.from(value, 'utf8');
  if (bytes.length <= limit) return { value, truncated: false };
  return { value: bytes.subarray(0, Math.max(0, limit - 14)).toString('utf8') + '\n[truncated]', truncated: true };
}

async function clearRefs(state) {
  if (!state) return;
  const handles = [...state.entries.values()];
  state.entries.clear();
  state.url = '';
  const releasing = handles.map(item => item.handle.dispose());
  if (state.unchanged) releasing.push(state.unchanged.dispose());
  state.unchanged = null;
  await Promise.allSettled(releasing);
}

// Evaluated inside the managed page. Block observations of an authentication
// step as a whole, including surrounding text and visible one-time codes.
function privatePage(capture) {
  // Check visible credential labels even when the value is in a separate
  // text node. The page must also be safe to capture as an image.
  const privateText = /\b(?:authorization|password|passcode|passphrase|api[-_ ]?key|(?:access|refresh|auth|id|session)[-_ ]?token|client[-_ ]?secret|one[-_ ]time[-_ ]code|verification[-_ ]code|otp)["']?\s*(?:[:=]|$)|\bbearer\s+\S+|-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-|gh[pousr]_|github_pat_|eyJ)[\w.-]{10,}/i;
  if (privateText.test(document.title)) return true;
  const identity = /username|user[-_ ]?id|password|passwd|passphrase|passcode|passkey|webauthn|(?:access|refresh|auth|id|session)[-_ ]?token|one[-_ ]?time|otp|verification[-_ ]?code|secret|auth[-_ ]?code|api[-_ ]?key|card[-_ ]?(number|expiry)|cc-|cvv|cvc|security[-_ ]?code/i;
  const roots = [document];
  let count = 0;
  for (const root of roots) {
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
    for (let node; (node = walker.nextNode());) {
      if (++count > 50000) return true;
      const text = node.nodeType === Node.TEXT_NODE;
      const el = text ? node.parentElement || root.host : node;
      if (!el || text && el.matches('script,style,noscript,template')) continue;
      if (privateText.test(text ? node.nodeValue : el.getAttribute('aria-label') || '') &&
          el.getClientRects().length && el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) return true;
      if (text) continue;
      if (el.shadowRoot) roots.push(el.shadowRoot);
      if (!el.matches('iframe,object,embed,input,textarea,select,[contenteditable],[data-private]') ||
          !el.getClientRects().length || !el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) continue;
      if (capture || el.matches('input[type=password],[data-private]')) return true;
      const linked = (el.getAttribute('aria-labelledby') || '').split(/\s+/).slice(0, 12)
        .map(id => id && root.getElementById(id)?.textContent);
      const hints = ['id', 'name', 'autocomplete', 'aria-label', 'title', 'placeholder'].map(key => el.getAttribute(key));
      if (identity.test([...hints, ...linked, ...Array.from(el.labels || [], label => label.innerText)].join(' '))) return true;
    }
  }
  return false;
}

async function publicPage(page, capture = false) {
  if (await page.evaluate(privatePage, capture)) fail('browser refuses a private or sign-in page. Use private takeover first.');
}

// Keep field contents inside this document. Only the equality decision
// crosses the browser boundary. A target can stay put while a form changes.
function guardForms(elements) {
  const owner = el => el.form || el.closest('form') || el.getRootNode();
  const parents = new Map(elements.map(el => [el, owner(el)]));
  const fields = root => {
    const editable = '[contenteditable]:not([contenteditable=false])';
    if (root instanceof HTMLFormElement) {
      // Editors submitted by page scripts are absent from form.elements.
      return [...root.elements].filter(el => el.matches('input,textarea,select,button'))
        .concat([...root.querySelectorAll(editable)].filter(el => owner(el) === root));
    }
    return [...root.querySelectorAll('input,textarea,select,' + editable)].filter(el => owner(el) === root);
  };
  const state = el => JSON.stringify([el.type, el.name, el.disabled, el.readOnly, el.checked,
    el.isContentEditable ? el.innerHTML : el.value, el.getAttribute('contenteditable'),
    el.formMethod, el.formEnctype, el.formTarget, el.formNoValidate, el.formAction,
    el instanceof HTMLSelectElement && [...el.selectedOptions].map(o => [o.index, o.value, o.label, o.matches(':disabled')])]);
  const snapshots = new Map();
  for (const root of new Set(parents.values())) {
    const controls = fields(root);
    if (controls.length <= 1024) snapshots.set(root, controls.map(el => [el, state(el), el.files]));
  }
  return target => {
    const root = parents.get(target), previous = snapshots.get(root);
    if (!previous || owner(target) !== root) return false;
    const current = fields(root);
    return previous.length === current.length && previous.every(([el, value, files], i) =>
      current[i] === el && el.files === files && state(el) === value);
  };
}

// A label and a raw value can point at different choices. Resolve and
// set by identity in one turn, then check for immediate and delayed rejection.
async function selectChoice(el, requested) {
  if (!(el instanceof HTMLSelectElement) || el.multiple || el.matches(':disabled')) return 'blocked';
  const matches = [...el.options].filter(item => item.value === requested || item.label === requested);
  if (matches.length !== 1) return 'blocked';
  const [option] = matches;
  if (option.matches(':disabled') || option.closest('[hidden],[aria-hidden=true],[aria-disabled=true]') ||
      getComputedStyle(option).display === 'none') return 'blocked';
  const { value, label } = option;
  el.selectedIndex = option.index;
  el.dispatchEvent(new Event('input', { bubbles: true }));
  el.dispatchEvent(new Event('change', { bubbles: true }));
  const accepted = () => el.isConnected && el.selectedOptions.length === 1 &&
    el.selectedOptions[0] === option && option.value === value && option.label === label;
  if (!accepted()) return 'uncertain';
  await new Promise(resolve => setTimeout(resolve, 200));
  return accepted() ? 'observed' : 'uncertain';
}

function describeElement(element) {
  if (!element.isConnected || !element.getClientRects().length ||
      !element.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }) ||
      element.closest('[inert],[hidden],[aria-hidden=true],[data-private]') ||
      element.parentElement?.closest('[contenteditable]')) return null;
  const tag = element.localName;
  const type = tag === 'input' ? element.type : '';
  const identity = [element.id, element.getAttribute('name'), element.getAttribute('autocomplete'),
    element.getAttribute('aria-label'), element.placeholder].join(' ').toLowerCase();
  const sensitive = type === 'password' || type === 'file' || /username|password|webauthn|one-time-code|cc-|passcode|secret|api[-_ ]?key|otp/.test(identity);
  const role = element.getAttribute('role') || (element.isContentEditable ? 'textbox' : tag === 'a' ? 'link' : tag);
  const options = tag === 'select' ? ' · ' + [...element.options].filter(o => !o.closest('[hidden],[aria-hidden=true]')).slice(0, 20).map(item => item.label).join(' / ') : '';
  function publicLabel(node) {
    const hidden = '[contenteditable],[data-private],textarea';
    if (!node || node.closest(hidden)) return '';
    if (!node.querySelector(hidden)) return node.innerText;
    // A wrapping label can contain the editor it describes.
    const walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);
    const parts = [];
    for (let child; (child = walker.nextNode()) && parts.length < 64;) {
      const el = child.parentElement;
      if (el && !el.closest(hidden + ',script,style,template,[hidden],[aria-hidden=true]') && el.getClientRects().length) {
        parts.push(child.nodeValue.slice(0, 512));
      }
    }
    return parts.join(' ');
  }
  const name = ((element.getAttribute('aria-label') || publicLabel(element.labels?.[0]) ||
    (!['textarea', 'select'].includes(tag) && publicLabel(element)) || element.placeholder || element.name || '') + options)
    .trim().replace(/\s+/g, ' ').slice(0, 512);
  const link = element.closest('a[href]');
  const base = document.querySelector('base[target]')?.target || '_self';
  const target = link ? link.target || base : element.form ? element.formTarget || element.form.target || base : '_self';
  const leavesTab = typeof target !== 'string' || target.toLowerCase() !== '_self';
  const stamp = JSON.stringify([location.href, link?.href, target, element.type, element.name, element.checked,
    element.form?.action, element.form?.method, element.form?.enctype, element.form?.noValidate,
    element.formAction, element.formTarget, element.multiple, element.download,
    element.closest('tr,li,[role=row]')?.innerText.slice(0, 512),
    tag === 'select' && [...element.options].map(option => [option.value, option.label, option.matches(':disabled'), option.hidden])]);
  return { role, name, disabled: element.matches(':disabled,[aria-disabled=true]'), focused: element === document.activeElement, sensitive, leavesTab, stamp };
}

async function snapshot(tabID) {
  const page = pageFor(tabID);
  await applyPolicy(page);
  const prior = refs.get(tabID);
  const generation = (prior?.generation || 0) + 1;
  await clearRefs(prior);
  await publicPage(page);
  const url = page.url();
  const text = truncate(await page.evaluate(maximum => {
    const root = document.querySelector('dialog:modal') || document.body;
    if (!root) return '';
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    let value = '', count = 0;
    for (let node; (node = walker.nextNode()) && ++count <= 8000 && value.length <= maximum;) {
      const parent = node.parentElement;
      if (!parent || parent.closest('input,script,style,textarea,noscript,template,[contenteditable],[data-private],[aria-hidden=true]') ||
          !parent.getClientRects().length || !parent.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) continue;
      const part = node.nodeValue.trim();
      if (part) value += (value ? '\n' : '') + part.slice(0, maximum + 1);
    }
    return value.replace(/\b(?:authorization|bearer|password|passcode|api[_ -]?key|token|secret|one[- ]time code|cookie|otp)\b[^\n]*/gi, '[private]');
  }, maxTextBytes), maxTextBytes);
  // A live nth() locator would silently choose a replacement in the same
  // position. Retain the original element and its meaning until the next read.
  const selected = await page.evaluateHandle(limit => {
    const root = document.querySelector('dialog:modal') || document;
    return [...root.querySelectorAll('a[href],button,input,textarea,select,summary,[contenteditable]:not([contenteditable=false]),[role="button"],[role="link"]')]
      .filter(el => el.getClientRects().length).slice(0, limit);
  }, maxElements);
  const unchanged = await page.evaluateHandle(guardForms, selected);
  const handles = [...(await selected.getProperties()).values()];
  await selected.dispose();
  const state = { generation, url, unchanged, entries: new Map() };
  refs.set(tabID, state);
  const metadata = await Promise.all(handles.map(async (handle, index) => {
    const description = await handle.evaluate(describeElement).catch(() => null);
    if (!description) { await handle.dispose(); return; }
    const ref = 'e' + generation + '-' + (index + 1);
    state.entries.set(ref, { handle, description });
    const { stamp, leavesTab, ...publicFields } = description;
    return { ref, ...publicFields };
  }));
  await publicPage(page);
  if (url !== page.url()) {
    await clearRefs(state);
    fail('browser page changed while reading it; request a fresh browser snapshot');
  }
  return { tab_id: tabID, url: url.split(/[?#]/)[0], title: await page.title().catch(() => ''), text: text.value,
    elements: metadata.filter(Boolean), truncated: text.truncated };
}

async function locatorFor(tabID, ref, method) {
  await publicPage(pageFor(tabID));
  const state = refs.get(tabID);
  const item = state?.entries.get(ref);
  const current = item && await item.handle.evaluate(describeElement).catch(() => null);
  if (!current || current.disabled || pageFor(tabID).url() !== state.url || JSON.stringify(current) !== JSON.stringify(item.description) ||
      !await state.unchanged.evaluate((check, target) => check(target), item.handle).catch(() => false)) {
    fail('browser element ref is stale; request a fresh browser snapshot');
  }
  if (method === 'click' && current.leavesTab) fail('browser cannot activate a link or form targeting another window');
  if (current.sensitive && method !== 'upload') fail('browser refuses sensitive fields; use private takeover to sign in');
  return item.handle;
}

async function readDownload(download) {
  const stream = await download.createReadStream();
  if (!stream) fail('browser download stream is unavailable');
  const chunks = [];
  let size = 0;
  for await (const chunk of stream) {
    size += chunk.length;
    if (size > maxArtifactBytes) {
      stream.destroy();
      fail('browser download exceeds 8 MiB');
    }
    chunks.push(chunk);
  }
  return { name: download.suggestedFilename() || 'download', data: Buffer.concat(chunks).toString('base64') };
}

async function start(params) {
  if (browser) fail('browser driver is already started');
  managed = params.mode === 'managed';
  if (managed) {
    browser = await chromium.launch({ headless: !params.headed });
    context = await browser.newContext({ acceptDownloads: true, serviceWorkers: 'block' });
    const page = await context.newPage();
    if (params.initial_page) {
      const rejectDownload = download => { void download.cancel(); };
      page.on('download', rejectDownload);
      try {
        await page.goto(params.initial_page, { waitUntil: 'domcontentloaded', timeout: 10000 });
      } finally {
        page.off('download', rejectDownload);
      }
    }
  } else {
    if (typeof params.cdp_endpoint !== 'string') fail('browser CDP endpoint is required');
    browser = await chromium.connectOverCDP(params.cdp_endpoint);
    context = browser.contexts()[0];
    if (!context) fail('attached Chromium browser has no default context');
  }
  await knownPages();
  return { mode: params.mode };
}

async function dispatch(method, params = {}) {
  switch (method) {
    case 'start': starting = start(params); return starting;
    case 'invalidate_references': {
      // Preserve monotonically increasing generations: clearing the entire map
      // would let a later snapshot accidentally reuse a pre-takeover ref.
      for (const value of refs.values()) { await clearRefs(value); value.generation++; }
      return { ok: true };
    }
    case 'set_origins': {
      if (params.origins !== null && !Array.isArray(params.origins)) fail('browser origins are invalid');
      origins = new Set((params.origins || []).map(item => item.url));
      return { ok: true };
    }
    case 'candidate_tabs': return knownPages();
    case 'snapshot': return snapshot(params.tab_id);
    case 'screenshot': {
      const page = pageFor(params.tab_id);
      await applyPolicy(page);
      await publicPage(page, true);
      const png = (await page.screenshot({ type: 'png' })).toString('base64');
      await publicPage(page, true);
      return { png };
    }
    case 'navigate': {
      if (!(await safeRequestURL(params.url))) fail('browser URL origin is not approved for this session or no longer resolves to an approved address');
      const page = pageFor(params.tab_id);
      await applyPolicy(page);
      await page.goto(params.url, { waitUntil: 'domcontentloaded', timeout: 30000 });
      return snapshot(params.tab_id);
    }
    case 'click': {
      const page = pageFor(params.tab_id);
      await applyPolicy(page);
      const locator = await locatorFor(params.tab_id, params.ref, method);
      let unexpectedDownload;
      const rejectDownload = download => {
        unexpectedDownload = download;
        void download.cancel();
      };
      page.on('download', rejectDownload);
      try {
        await locator.click({ timeout: 10000 });
        await page.waitForTimeout(100);
      } finally {
        page.off('download', rejectDownload);
      }
      if (unexpectedDownload) fail('browser click triggered a download; use browser_download so the developer can approve it explicitly');
      return snapshot(params.tab_id);
    }
    case 'fill': {
      const page = pageFor(params.tab_id);
      await applyPolicy(page);
      const locator = await locatorFor(params.tab_id, params.ref, method);
      await locator.fill(params.value, { timeout: 10000 });
      await page.waitForTimeout(200);
      const accepted = await locator.evaluate((el, value) =>
        el.isConnected && (el.isContentEditable ? el.innerText : el.value) === value, params.value).catch(() => false);
      if (!accepted) fail('browser field change is uncertain. Verify the page before continuing');
      return snapshot(params.tab_id);
    }
    case 'select': {
      const page = pageFor(params.tab_id);
      await applyPolicy(page);
      const locator = await locatorFor(params.tab_id, params.ref, method);
      const choice = await locator.evaluate(selectChoice, params.value);
      if (choice === 'blocked') fail('choose one unambiguous available option in a single-select field');
      if (choice !== 'observed') fail('browser choice is uncertain. Verify the page before continuing');
      return snapshot(params.tab_id);
    }
    case 'press': {
      const page = pageFor(params.tab_id);
      await applyPolicy(page);
      if (!['Enter', 'Space', 'Escape', 'Tab', 'ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End', 'PageDown', 'PageUp'].includes(params.key)) fail('browser key is not permitted');
      await publicPage(page);
      const state = refs.get(params.tab_id);
      if (state?.url !== page.url()) fail('browser keyboard target is stale; request a fresh browser snapshot');
      const focused = [...state.entries].find(([, item]) => item.description.focused);
      if (focused) await locatorFor(params.tab_id, focused[0], ['Enter', 'Space'].includes(params.key) ? 'click' : 'press');
      else if (['Enter', 'Space'].includes(params.key) || !await page.evaluate(() => document.activeElement === document.body)) {
        fail('browser keyboard target is stale; request a fresh browser snapshot');
      }
      if (await page.evaluate(() => document.activeElement?.matches('input[type=password],input[type=file],[autocomplete=username],[autocomplete=one-time-code],[data-private]'))) fail('browser refuses keyboard input on private controls');
      await page.keyboard.press(params.key);
      return snapshot(params.tab_id);
    }
    case 'download': {
      const page = pageFor(params.tab_id);
      await applyPolicy(page);
      const locator = await locatorFor(params.tab_id, params.ref, method);
      const [download] = await Promise.all([page.waitForEvent('download', { timeout: 30000 }), locator.click({ timeout: 10000 })]);
      await clearRefs(refs.get(params.tab_id));
      return readDownload(download);
    }
    case 'upload': {
      const page = pageFor(params.tab_id);
      await applyPolicy(page);
      const locator = await locatorFor(params.tab_id, params.ref, method);
      if (!(await locator.evaluate(node => node.tagName.toLowerCase() === 'input' && (node.getAttribute('type') || '').toLowerCase() === 'file'))) fail('browser upload requires a file input from the latest snapshot');
      await locator.setInputFiles(params.path, { timeout: 10000 });
      await page.waitForTimeout(200);
      const accepted = await locator.evaluate((el, name) =>
        el.isConnected && el.files?.length === 1 && el.files[0].name === name, basename(params.path)).catch(() => false);
      if (!accepted) fail('browser upload is uncertain. Verify the page before continuing');
      return snapshot(params.tab_id);
    }
    case 'close': {
      if (browser) await browser.close();
      browser = undefined;
      return { ok: true };
    }
    default: fail('browser driver method is unsupported');
  }
}

const lines = createInterface({ input: process.stdin, crlfDelay: Infinity });
async function shutdown() {
  if (closing) return;
  closing = true;
  let exitCode = 0;
  try {
    await starting?.catch(() => {});
    if (browser) await browser.close();
    // The Go parent also owns cleanup, but may have been killed. Remove only
    // its explicitly assigned scratch root after closing our browser. Attached
    // browser profiles live elsewhere and are never removed here.
    if (scratchDirectory) {
      if (resolve(scratchDirectory) !== resolve(tmpdir()) || !basename(scratchDirectory).startsWith('.process-')) fail('invalid browser scratch directory');
      await rm(scratchDirectory, { recursive: true, force: true, maxRetries: 10, retryDelay: 50 });
    }
  } catch (error) {
    exitCode = 1;
    process.stderr.write(`Browser shutdown cleanup failed: ${error instanceof Error ? error.message : 'unknown failure'}\n`);
  } finally {
    process.exit(exitCode);
  }
}
// The parent closes stdin even when an operation is stuck. Cleanup must not
// wait for that operation's response, nor lose to an EPIPE from its late reply.
lines.on('close', () => { void shutdown(); });
process.stdout.on('error', () => { void shutdown(); });
lines.on('line', async line => {
  if (closing) return;
  let request;
  try {
    request = JSON.parse(line);
    const result = await dispatch(request.method, request.params);
    if (!closing) process.stdout.write(JSON.stringify({ id: request.id, result }) + '\n');
  } catch (error) {
    if (!closing) process.stdout.write(JSON.stringify({ id: request?.id || 0, error: error instanceof Error ? error.message : 'browser driver failed' }) + '\n');
  }
});
