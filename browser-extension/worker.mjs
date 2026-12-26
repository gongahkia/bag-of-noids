import { eligibleSite, pairCode, rulesFor } from './scope.mjs';

const panelURL = chrome.runtime.getURL('panel.html');
const groupTitle = 'Noids';
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const fault = message => { throw new Error(message); };
const problem = code => Object.assign(new Error('Check the shared tabs and try again.'), { code });
const mutations = new Set(['navigate', 'click', 'press', 'fill', 'select', 'download', 'upload', 'sign_in']);
let panel, peer, group, choices = [], view = {}, trouble = '', opening = false, connecting = false, activation = 0, focused;
const defaultPort = 4317;

chrome.action.onClicked.addListener(tab => {
  if (!tab.incognito) chrome.sidePanel.open({ windowId: tab.windowId }).catch(() => {});
});

async function post(binding, body) {
  const headers = { 'content-type': 'application/json', 'x-hcb-link': '1' };
  if (binding.token) headers.authorization = 'Bearer ' + binding.token;
  const res = await fetch('http://127.0.0.1:' + binding.port + '/api/browser-link', {
    method: 'POST', headers, body: JSON.stringify(body), credentials: 'omit', redirect: 'error',
    cache: 'no-store', referrerPolicy: 'no-referrer', signal: AbortSignal.timeout(15000),
  });
  if (!res.ok && body.op === 'skills') fault(res.status === 403 ?
    'Allow saved skills in Browser sharing in Noids.' : 'This skill is unavailable or changed. Reopen it in Skills.');
  if (res.status === 403) throw Object.assign(new Error('Pair again from the selected chat in Bag of Noids.'), { code: 'revoked' });
  if (!res.ok) fault('Check the current approval, scope or task in Bag of Noids.');
  return res.json();
}

// The browser may show this badge on an unrelated tab. Keep it generic,
// including when an error, a field value or a site name is available.
let lastTitle;
function toolbar() {
  const state = view.pausing || view.resuming ? ['…', 'Changing access'] :
    view.paused ? ['II', 'Paused', '#84560d'] :
    view.review || view.otherReview ? ['?', 'Review needed', '#84560d'] :
    view.issue || trouble ? ['!', 'Check the side panel', '#872d20'] :
    view.running || view.chatBusy ? ['…', 'Working'] : [''];
  const [text, label, color = '#485841'] = state;
  const title = label ? 'Bag of Noids · ' + label : chrome.runtime.getManifest().action.default_title;
  if (title === lastTitle) return;
  lastTitle = title;
  void Promise.all([
    chrome.action.setTitle({ title }),
    chrome.action.setBadgeBackgroundColor({ color }),
    chrome.action.setBadgeText({ text }),
  ]).catch(() => { lastTitle = undefined; });
}
toolbar();

// The in-page glow and pill follow the task: shown while Noids works or waits
// for approval on these tabs, removed when it stops or the person takes over.
function presenceText(current) {
  if (!current?.key || view.paused || view.pausing) return '';
  if (view.review && !view.review.stale) return 'Bag of Noids needs your approval\nCheck the side panel';
  if (view.running) return 'Bag of Noids is working\nClick the page or press Esc to take over';
  return '';
}
function present(current) {
  const text = presenceText(current);
  if (!current || current.presence === text) return;
  current.presence = text;
  const key = current.key;
  for (const item of current.items) if (item.documentId && key) void run(item, 'presence', { text }, key).catch(() => {});
}

function publish() {
  toolbar();
  present(group);
  const splitAvailable = typeof chrome.tabs.createSplit === 'function' && (group?.items.length || 0) >= 2;
  const split = !!group?.items.some(item => (item.split ?? -1) !== -1);
  panel?.postMessage({ type: 'state', view: { ...view, activeTab: group?.active, offscreen: group?.offscreen, splitAvailable, split }, trouble, opening, connecting,
    choices: choices.map(({ id, url, title }) => ({ id, url, title })) });
}

// Only cleanup metadata survives suspension. Never persist access, chat or
// browser observations. Don't disturb a tab the person moved out of our group.
async function removeGroup(saved) {
  if (!saved) return;
  await chrome.declarativeNetRequest.updateSessionRules({ removeRuleIds: saved.rules });
  const ours = [];
  for (const id of saved.ids) {
    const tab = await chrome.tabs.get(id).catch(() => {});
    if (tab && tab.groupId === saved.groupId) ours.push(id);
  }
  // One call, so two tabs shown side by side leave the group together.
  if (ours.length) await chrome.tabs.ungroup(ours).catch(() => {});
  await chrome.storage.session.remove('cleanup');
}
// The toolbar icon is the person's noid once the side panel has drawn it
// (noid.mjs keeps 16 and 32 pixel PNGs in local storage).
async function showNoidIcon() {
  const { noidIcon } = await chrome.storage.local.get('noidIcon');
  if (!noidIcon?.[16] || !noidIcon?.[32]) return;
  const imageData = {};
  for (const size of [16, 32]) {
    const bytes = Uint8Array.from(atob(noidIcon[size]), c => c.charCodeAt(0));
    const bitmap = await createImageBitmap(new Blob([bytes], { type: 'image/png' }));
    const canvas = new OffscreenCanvas(size, size), context = canvas.getContext('2d');
    context.drawImage(bitmap, 0, 0, size, size);
    imageData[size] = context.getImageData(0, 0, size, size);
  }
  await chrome.action.setIcon({ imageData });
}
void showNoidIcon().catch(() => {});
chrome.storage.onChanged.addListener((changes, area) => { if (area === 'local' && changes.noidIcon) void showNoidIcon().catch(() => {}); });
let cleaning = chrome.storage.session.get('cleanup').then(({ cleanup }) => removeGroup(cleanup));

async function check(item, current) {
  const actual = await chrome.tabs.get(item.tabId).catch(() => {});
  if (!actual || !peer || actual.incognito || eligibleSite(actual.url, peer.port) !== item.url ||
      actual.pendingUrl && eligibleSite(actual.pendingUrl, peer.port) !== item.url ||
      current && (current !== group || actual.groupId !== current.groupId || actual.windowId !== current.windowId)) throw problem('scope');
  return actual;
}

// A native dialog can block the renderer. Expire queued calls in both
// contexts and keep the worker responsive enough to relinquish access.
async function bounded(promise, ms, code) {
  let timer;
  const expiry = new Promise((_, reject) => { timer = setTimeout(() => reject(problem(code)), ms); });
  try { return await Promise.race([promise, expiry]); }
  finally { clearTimeout(timer); }
}

async function run(item, op, params, gate) {
  if (!item.documentId) throw problem('stale');
  const timeout = ['highlight', 'clear'].includes(op) ? 1800 : 11500;
  const [reply] = await bounded(chrome.scripting.executeScript({
    target: { tabId: item.tabId, documentIds: [item.documentId] },
    world: 'ISOLATED',
    func: request => globalThis.noidsPage?.(request),
    args: [{ op, key: gate, site: item.url, params: params || {}, expires: Date.now() + timeout }],
  }), timeout, mutations.has(op) ? 'uncertain' : 'timeout');
  if (!reply?.result) throw problem('stale');
  if (reply.result.error) throw problem(reply.result.error);
  return reply.result;
}
function lock(current) {
  if (!current) return;
  current.key = undefined;
  current.mark = current.offscreen = current.presence = undefined;
  current.lock = Promise.allSettled(current.items.map(item => {
    const pending = run(item, 'off');
    item.documentId = undefined;
    return pending;
  }));
}
function clearGroup() {
  const old = group;
  group = undefined;
  if (!old) return cleaning;
  lock(old);
  // The panel may close while rules are still being installed. Cleanup
  // must happen after that attempt, including a partially failed install.
  cleaning = cleaning.then(async () => {
    await old.install?.catch(() => {});
    await removeGroup(old.saved);
  });
  return cleaning;
}

async function end(binding, message) {
  if (!binding || binding !== peer) return;
  peer = undefined;
  await chrome.storage.session.remove('hcbPeer').catch(() => {});
  choices = [];
  view = {};
  trouble = message;
  const closed = clearGroup();
  publish();
  await Promise.allSettled([closed, post(binding, { op: 'revoke' })]);
}

async function stopSharing(binding) {
  if (!binding || binding !== peer) return;
  const current = group;
  if (!current) { publish(); return; }
  lock(current);
  const session = current.session;
  await Promise.allSettled([clearGroup(), session ? post(binding, { op: 'stop', session }) : undefined]);
  publish();
}

// A worker the browser restarted resumes the pairing it had.
chrome.storage.session.get('hcbPeer').then(({ hcbPeer }) => {
  if (peer || !Number.isInteger(hcbPeer?.port) || typeof hcbPeer.token !== 'string') return;
  const binding = { port: hcbPeer.port, token: hcbPeer.token };
  peer = binding;
  view = {};
  publish();
  listen(binding).catch(() => end(binding, 'Disconnected. Verify any unfinished action before pairing again.'));
}).catch(() => {});

const maxTabs = 20;
async function addTab(tab) {
  if (group || opening || choices.length >= maxTabs) fault('Stop sharing first or choose up to twenty tabs.');
  if (!tab) [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  const url = tab && eligibleSite(tab.url, peer.port);
  if (!url || tab.incognito) fault('On a regular HTTPS page, click the Noids toolbar icon to allow access, then add that tab.');
  if (tab.groupId !== -1 || tab.pinned || choices.length && choices[0].windowId !== tab.windowId) {
    fault('Choose an unpinned tab outside a tab group in the same window.');
  }
  if (choices.some(item => item.tabId === tab.id)) fault('This tab is already on the list.');
  choices.push({ tabId: tab.id, windowId: tab.windowId, id: 'tab-' + crypto.randomUUID(), url, title: (tab.title || '').slice(0, 120) });
}

// Every regular tab in the current window that Noids may reach. Tabs the
// person cannot share (pinned, grouped, private, other schemes) are skipped.
async function addAllTabs() {
  if (group || opening) fault('Stop sharing first.');
  const [active] = await chrome.tabs.query({ active: true, currentWindow: true });
  const windowId = choices[0]?.windowId ?? active?.windowId;
  const tabs = await chrome.tabs.query({ windowId });
  let added = 0;
  for (const tab of tabs.sort((a, b) => a.index - b.index)) {
    if (choices.length >= maxTabs) break;
    if (choices.some(item => item.tabId === tab.id) || tab.groupId !== -1 || tab.pinned || tab.incognito ||
        !eligibleSite(tab.url, peer.port)) continue;
    choices.push({ tabId: tab.id, windowId: tab.windowId, id: 'tab-' + crypto.randomUUID(), url: eligibleSite(tab.url, peer.port), title: (tab.title || '').slice(0, 120) });
    added++;
  }
  if (!added) fault('No other regular tabs in this window can be shared.');
}

async function share(binding, capture) {
  if (opening || group || !choices.length) fault('Choose tabs first.');
  opening = true;
  publish();
  const items = choices.slice();
  try {
    await cleaning;
    for (const item of items) if ((await check(item)).groupId !== -1) throw problem('scope');
    const ids = items.map(item => item.tabId);
    const groupId = await chrome.tabs.group({ tabIds: ids });
    const rules = rulesFor(items);
    const saved = { ids, groupId, rules: rules.map(rule => rule.id) };
    if (binding !== peer) { await removeGroup(saved); return; }
    const current = group = { groupId, saved, items, windowId: items[0].windowId, capture, lastID: 0 };
    current.install = (async () => {
      await chrome.storage.session.set({ cleanup: saved });
      if (binding !== peer || group !== current) throw problem('scope');
      await chrome.declarativeNetRequest.updateSessionRules({ addRules: rules });
      if (binding !== peer || group !== current) throw problem('scope');
      await chrome.tabGroups.update(groupId, { title: groupTitle, color: 'grey' });
    })();
    await current.install;
    for (const item of items) {
      const tab = await check(item, current);
      item.split = tab.splitViewId ?? -1;
      if (tab.active) current.active = item.id;
    }
    await post(binding, { op: 'share', tabs: items.map(({ id, url }) => ({ id, url })), capture });
    choices = [];
  } catch {
    // Closing the panel during setup cancels sharing but keeps the pairing.
    if (!panel && binding === peer) { choices = []; await clearGroup(); }
    else await end(binding, 'Sharing could not start. Check the tabs, then reconnect.');
  } finally {
    opening = false;
    publish();
  }
}

function required(current, key) {
  if (group !== current || !key || key !== current.key) throw problem('paused');
}

async function attach(item, current, key, resume = false) {
  await check(item, current);
  required(current, key);
  const [frame] = await chrome.scripting.executeScript({
    target: { tabId: item.tabId, frameIds: [0] }, world: 'ISOLATED', files: ['page.js'],
  });
  required(current, key);
  item.documentId = frame.documentId;
  await run(item, 'arm', { resume }, key);
  required(current, key);
  if (current.presence) await run(item, 'presence', { text: current.presence }, key).catch(() => {});
}

async function takeover(current) {
  if (!peer || !current || !current.key || group !== current) return;
  lock(current);
  const binding = peer;
  view = { ...view, paused: true, pausing: true };
  publish();
  await post(binding, { op: 'pause', session: current.session }).catch(() => end(binding, 'Takeover interrupted. Check the page before reconnecting.'));
}

chrome.runtime.onMessage.addListener((message, sender) => {
  if (sender.id !== chrome.runtime.id || !sender.tab || sender.frameId !== 0 ||
      !group?.key || message.key !== group.key) return;
  const item = group.items.find(item => item.tabId === sender.tab.id);
  if (!item) return;
  if (message.type === 'takeover') return void takeover(group);
  const review = view.review;
  if (message.type !== 'target' || item.documentId !== sender.documentId || !review || review.stale ||
      review.id !== group.mark || review.tab !== item.id || message.ref !== reviewRef(review)) return;
  group.offscreen = message.inView ? undefined : review.id;
  publish();
});

chrome.tabs.onActivated.addListener(({ tabId, windowId }) => {
  activation++;
  if (group?.windowId === windowId) {
    group.active = group.items.find(item => item.tabId === tabId)?.id;
    publish();
  }
});
chrome.tabs.onDetached.addListener(id => {
  if (group?.items.some(item => item.tabId === id)) void end(peer, 'A shared tab moved to another window. Check the result before reconnecting.');
});
chrome.tabs.onRemoved.addListener(id => {
  if (group?.items.some(item => item.tabId === id)) void end(peer, 'A shared tab closed. Check the result before reconnecting.');
  choices = choices.filter(item => item.tabId !== id);
  publish();
});
chrome.tabs.onUpdated.addListener((id, change, tab) => {
  const current = group;
  const item = current?.items.find(item => item.tabId === id);
  if (!item || !peer) return;
  if (tab.groupId !== current.groupId || change.url && eligibleSite(change.url, peer.port) !== item.url) {
    void end(peer, 'A tab left its shared group or site. Check the result before reconnecting.');
    return;
  }
  if ('splitViewId' in change) {
    item.split = change.splitViewId;
    publish();
  }
  if (change.status === 'loading') item.documentId = undefined;
  if (change.status === 'complete' && current.key && !item.documentId) {
    const key = current.key;
    attach(item, current, key).catch(() => { if (current.key === key) void takeover(current); });
  }
});

async function access(current, paused) {
  if (current.key) lock(current);
  await current.lock;
  if (!paused) {
    const key = current.key = crypto.randomUUID();
    for (const item of current.items) await attach(item, current, key, true);
    required(current, key);
  }
  await chrome.tabGroups.update(current.groupId, { title: groupTitle, color: paused ? 'grey' : 'cyan' });
  return { paused };
}

async function observe(current, item, key) {
  for (let i = 0; i < 40; i++) {
    required(current, key);
    if ((await check(item, current)).status === 'complete') {
      if (!item.documentId) await attach(item, current, key);
      const { result } = await run(item, 'snapshot', { tab_id: item.id }, key);
      required(current, key);
      return result;
    }
    await wait(125);
  }
  throw problem('timeout');
}

async function capture(current, item, key) {
  const start = activation;
  if (!current.capture) throw problem('blocked');
  if (!(await check(item, current)).active) throw problem('hidden'); // Chrome captures only the tab in front
  await run(item, 'capture', {}, key);
  required(current, key);
  await wait(80);
  const raw = await chrome.tabs.captureVisibleTab(current.windowId, { format: 'png' })
    .catch(() => { throw problem('hidden'); }) // Chrome also wants a toolbar click on the tab first
    .finally(() => run(item, 'captured', {}, key).catch(() => {}));
  if (!(await check(item, current)).active || start !== activation) throw problem('hidden');
  await run(item, 'capture', {}, key);
  required(current, key);
  if (!raw.startsWith('data:image/png;base64,') || raw.length > 2796226) throw problem('blocked');
  return { png: raw.slice(raw.indexOf(',') + 1) };
}

async function dispatch(current, command) {
  const { id, session, method, params } = command;
  if (!current || current.session !== session || !Number.isSafeInteger(id) || id <= current.lastID) throw problem('stale');
  current.lastID = id;
  if (method === 'access') return access(current, params.paused);
  const key = current.key;
  required(current, key);
  const item = current.items.find(item => item.id === params.tab_id);
  if (!item) throw problem('scope');
  if (method === 'snapshot') return observe(current, item, key);
  if (method === 'screenshot') return capture(current, item, key);
  if (!mutations.has(method)) throw problem('blocked');
  await check(item, current);
  required(current, key);
  const performed = await run(item, method, params, key);
  required(current, key);
  if (method === 'download') return performed.result;
  if (method === 'sign_in') return signedIn(current, item, key);
  if (!performed.acted) throw problem('uncertain');
  // Field operations observe the value after settling inside the document.
  if (!['fill', 'select', 'upload'].includes(method)) await wait(280);
  try { return await observe(current, item, key); }
  catch { throw problem('uncertain'); }
}

// After a sign-in the page usually moves on. A page that still shows a
// private field (the next step of a two-step sign-in, a code) cannot be read,
// so the reply says so instead of describing it.
async function signedIn(current, item, key) {
  await wait(1200);
  try { return await observe(current, item, key); }
  catch (error) {
    if (error?.code !== 'private') throw problem('uncertain');
    return { tab_id: item.id, url: item.url, title: '', elements: [], truncated: false,
      text: 'The saved sign-in was filled and submitted. This page still shows a private field, such as a password or a code. Use browser_sign_in again for a password step, or pause for the user.' };
  }
}

const reviewRef = review => review?.focus || review?.detail.split(' ')[0];

async function mark(current, review) {
  if (!current?.key || current.mark === review?.id) return;
  current.mark = review?.id;
  current.offscreen = undefined;
  const key = current.key;
  for (const item of current.items) {
    if (!item.documentId) continue;
    const ref = reviewRef(review);
    if (review && !review.stale && item.id === review.tab && /^r-[a-f0-9-]+$/.test(ref)) {
      // Fills and choices show the proposed value beside the field; keys show their name.
      const value = ['fill', 'select', 'press'].includes(review.action) ? String(review.detail || '').replace(/^\S+ (value|key)=/, '').slice(0, 200) : '';
      const outcome = await run(item, 'highlight', { ref, action: review.action, value }, key).catch(() => null);
      if (outcome?.inView === false && group === current && key === current.key && current.mark === review.id) {
        current.offscreen = review.id;
        publish();
      }
    } else await run(item, 'clear', {}, key).catch(() => {});
  }
}
// A poll that fails on the network (sleep, a brief restart) is retried before
// the pairing ends. The app ends a pairing it has not heard from in 30 s, and
// a refused token is never retried.
const pollPauses = [1000, 2000, 4000, 8000];
async function poll(binding, body) {
  for (let attempt = 0; ; attempt++) {
    try { return await post(binding, body); }
    catch (error) {
      const network = error?.name === 'TypeError' || error?.name === 'TimeoutError' || error?.name === 'AbortError';
      if (!network || binding !== peer || attempt >= pollPauses.length) throw error;
      await wait(pollPauses[attempt]);
    }
  }
}
async function listen(binding) {
  while (binding === peer) {
    const { command, view: update } = await poll(binding, { op: 'next', version: view.version });
    if (binding !== peer) return;
    if (update.session && !group) throw problem('scope');
    if (update.session && group) {
      if (group.session && group.session !== update.session || update.capture !== group.capture ||
          group.items.length !== update.tabs.length || group.items.some(t => !update.tabs.some(v => v.id === t.id && new URL(v.url).origin === t.url))) throw problem('scope');
      group.session = update.session;
    } else if (group?.session) await clearGroup();
    view = update;
    publish();
    // Show tab in the chat card: bring that shared tab and its window forward.
    if (update.focus?.id && update.focus.id !== focused) {
      focused = update.focus.id;
      const item = group?.items.find(entry => entry.id === update.focus.tab);
      if (item) void chrome.tabs.update(item.tabId, { active: true })
        .then(tab => chrome.windows.update(tab.windowId, { focused: true })).catch(() => {});
    }
    if (command) {
      const frame = { op: 'reply', session: command.session, id: command.id };
      const current = group;
      try {
        frame.result = await bounded(dispatch(current, command), 14000, mutations.has(command.method) ? 'uncertain' : 'timeout');
      } catch (error) {
        frame.error = error.code || (mutations.has(command.method) ? 'uncertain' : 'blocked');
        if (command.method === 'access') throw error;
        if (['private', 'uncertain', 'timeout'].includes(frame.error)) void takeover(current);
      }
      await post(binding, frame);
    } else await mark(group, view.review);
  }
}

async function joined(binding, owner, token, initial) {
  binding.token = token;
  if (!owner || owner !== panel || peer) return post(binding, { op: 'revoke' });
  peer = binding;
  choices = [];
  view = initial;
  await chrome.storage.local.set({ hcbPort: binding.port }).catch(() => {});
  // Session storage is memory-only, cleared when the browser quits, and not
  // readable by page scripts. It lets a restarted worker keep this pairing.
  await chrome.storage.session.set({ hcbPeer: { port: binding.port, token } }).catch(() => {});
  // Start with the tab the panel was opened on, when it can be shared.
  await addTab().catch(() => {});
  publish();
  listen(binding).catch(() => end(binding, 'Disconnected. Verify any unfinished action before pairing again.'));
}

async function input(data) {
  trouble = '';
  if (data.op === 'pair') {
    const binding = pairCode(data.code);
    if (peer || connecting || !binding) fault('Paste the full pairing code from Bag of Noids.');
    const owner = panel;
    const { token, view: initial } = await post(binding, { op: 'pair', code: binding.code });
    delete binding.code;
    return joined(binding, owner, token, initial);
  }
  // One-click pairing: ask the local app, then wait while the person allows
  // or denies it in the chat. Only the app's port is remembered, never access.
  if (data.op === 'connect') {
    if (peer || connecting) fault('Already connecting.');
    const owner = panel;
    const { hcbPort } = await chrome.storage.local.get('hcbPort');
    let binding, ask;
    for (const port of [...new Set([hcbPort, defaultPort].filter(Number.isInteger))]) {
      try { ask = await post({ port }, { op: 'request' }); binding = { port }; break; } catch {}
    }
    if (!ask?.request) fault('Open Bag of Noids on this computer and try again, or use a pairing code.');
    connecting = true;
    publish();
    try {
      for (const until = Date.now() + 120000; Date.now() < until && owner === panel && !peer;) {
        const reply = await post(binding, { op: 'claim', request: ask.request })
          .catch(() => fault('Bag of Noids declined or the request expired. Choose Connect to ask again.'));
        if (reply.token) return await joined(binding, owner, reply.token, reply.view);
        await wait(800);
      }
      fault('No answer from Bag of Noids. Choose Connect to ask again.');
    } finally {
      connecting = false;
    }
  }
  if (!peer) fault('Pair with a local chat first.');
  const binding = peer;
  if (data.op === 'skill-answer') {
    if (!view.skillQuestion || data.id !== view.skillQuestion.id) fault('That question has changed.');
    return post(binding, data);
  }
  if (data.op === 'skills') {
    if (!view.skillGrant || data.grant !== view.skillGrant) fault('Check saved skill access in Noids.');
    const result = await post(binding, data);
    if (binding !== peer || data.grant !== view.skillGrant) fault('Saved skill access changed.');
    return result;
  }
  if (data.op === 'reveal') {
    const current = group, key = current?.key, review = view.review;
    const item = current?.items.find(tab => tab.id === review?.tab);
    if (!item || !key || review.stale || review.id !== data.id || current.offscreen !== review.id ||
        current.session !== data.session || view.policy !== data.policy) fault('That review has changed.');
    const tab = await check(item, current);
    required(current, key);
    if (!tab.active || view.review?.id !== data.id || view.review.stale) fault('Return to the current review and shared tab.');
    const result = await run(item, 'reveal', { ref: reviewRef(review), action: review.action }, key).catch(() => null);
    required(current, key);
    if (!result?.inView) fault('The target is covered or has changed. Decline and inspect the page again.');
    if (current.offscreen === data.id) current.offscreen = undefined;
    return;
  }
  if (data.op === 'show') {
    const current = group, item = current?.items.find(tab => tab.id === data.tab);
    if (!item || !current.session || current.session !== data.session || view.policy !== data.policy) fault('That selection has changed.');
    await check(item, current);
    if (group !== current || peer !== binding) fault('Sharing has ended.');
    await chrome.tabs.update(item.tabId, { active: true });
    return;
  }
  if (data.op === 'split') {
    const current = group;
    if (!current?.session || current.session !== data.session || view.policy !== data.policy || current.items.length < 2) fault('That selection has changed.');
    if (typeof chrome.tabs.createSplit !== 'function') fault('Side by side needs Chrome 155 or later.');
    const tabs = [];
    for (const item of current.items) tabs.push({ item, tab: await check(item, current) });
    if (group !== current || peer !== binding) fault('Sharing has ended.');
    // Layout only: the tabs keep their window, group, sites and access.
    const splitOf = ({ item, tab }) => (item.split ?? -1) !== -1 ? item.split : tab.splitViewId ?? -1;
    const joined = tabs.find(entry => splitOf(entry) !== -1);
    if (joined) {
      const id = splitOf(joined);
      await chrome.tabs.unsplit(id);
      for (const entry of tabs) if (splitOf(entry) === id) entry.item.split = -1;
      return;
    }
    tabs.sort((a, b) => a.tab.index - b.tab.index);
    let at = Math.max(0, tabs.findIndex(({ tab }) => tab.active));
    if (at === tabs.length - 1) at--;
    const pair = tabs.slice(at, at + 2);
    const id = await chrome.tabs.createSplit(pair.map(({ tab }) => tab.id))
      .catch(() => fault('Move the two shared tabs next to each other, then try again.'));
    for (const { item } of pair) item.split = typeof id === 'number' ? id : 0;
    return;
  }
  if (data.op === 'add') return addTab();
  if (data.op === 'add-all') return addAllTabs();
  if (data.op === 'remove' && !opening) { choices = choices.filter(item => item.id !== data.id); return; }
  if (data.op === 'share') return share(binding, !!data.capture);
  if (data.op === 'revoke') return end(binding, '');
  if (data.op === 'pause') return takeover(group);
  if (data.op === 'stop') lock(group);
  if (['older', 'send', 'stop', 'review', 'resume', 'upload', 'avatar'].includes(data.op)) return post(binding, data);
  fault('Unavailable browser operation.');
}

chrome.runtime.onConnect.addListener(port => {
  if (port.name !== 'noids-panel' || port.sender?.id !== chrome.runtime.id || port.sender.url !== panelURL || panel) {
    port.disconnect();
    return;
  }
  panel = port;
  publish();
  port.onMessage.addListener(async ({ request, data }) => {
    if (panel !== port) return;
    let error = '', result;
    try {
      const reply = await input(data);
      if (data.op === 'skills' && data.grant === view.skillGrant) result = reply;
    }
    catch (e) { error = e.name === 'Error' ? e.message : 'Connection interrupted. Check your chat and tabs before trying again.'; }
    if (panel !== port) return;
    publish();
    port.postMessage({ type: 'reply', request, error, result });
  });
  // Closing the panel stops sharing tabs, as before, but keeps the chat
  // pairing, so reopening it needs no new Allow in Bag of Noids.
  port.onDisconnect.addListener(() => {
    if (panel !== port) return;
    panel = undefined;
    choices = [];
    void stopSharing(peer);
  });
});
