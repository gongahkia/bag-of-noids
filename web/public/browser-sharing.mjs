import { activity, button, el } from './browser-activity.mjs';
import { pageNoid } from './page-noids.mjs';
import { browserCard } from './browser-card.mjs';

export function browserSharing({ context, events, open, dialog }) {
  if (location.hostname !== '127.0.0.1') return;
  const root = el('div', '', 'noids');
  const setup = el('section', '', 'noids-setup');
  const intro = el('h2', 'Use your own Chromium tabs');
  const steps = el('ol');
  const install = el('li');
  install.append('Open ', el('code', 'chrome://extensions'), ', turn on Developer mode and choose Load unpacked. Select the ',
    el('code', 'browser-extension'), ' folder in your local Bag of Noids installation.');
  steps.append(install,
    el('li', 'On any site, click the Noids toolbar icon or press Alt + Shift + H (Option + Shift + H on Mac), then choose Connect to Bag of Noids. This chat asks you to allow it.'),
    el('li', 'Add the tabs Noids may use. Sharing starts paused, and each change to a page needs your approval.'));
  const byCode = el('details', '', 'noids-by-code');
  byCode.append(el('summary', 'Use a pairing code instead'), el('p', 'For a panel that cannot reach Noids on its own. Get a one-use code here and paste it in the panel.', 'hint'));
  const code = el('input'), expiry = el('output');
  code.type = 'password';
  code.autocomplete = 'off';
  code.readOnly = true;
  code.setAttribute('aria-label', 'One-time pairing code');
  const problem = el('p', '', 'noids-problem');
  problem.setAttribute('role', 'alert');
  let until, timer, state = {}, reading, dirty;
  const library = el('section', '', 'noids-skills'), choice = el('label'), allow = el('input');
  allow.type = 'checkbox';
  allow.setAttribute('aria-describedby', 'browser-skill-scope');
  choice.append(allow, ' Share saved skills with this panel');
  const scope = el('p', 'Type / to use enabled skills from Memory across chats. This only fills a draft.');
  scope.id = 'browser-skill-scope';
  library.append(choice, scope);
  allow.addEventListener('change', async () => {
    if (!state.paired) return;
    allow.disabled = true;
    const saved = await send({ op: 'skill-access', accessID: state.accessID, allowed: allow.checked });
    if (!saved) allow.checked = !!state.skillAccess;
    allow.disabled = false;
  });
  const actions = el('div', '', 'noids-row');
  const get = button('Get pairing code', async () => {
    const selected = context();
    const offer = await send({ op: 'begin', skills: allow.checked });
    if (!offer || selected !== context() || !dialog.open) return;
    code.value = offer.code;
    until = offer.expires;
    countdown();
  });
  const copy = button('Copy code', async () => {
    try { await navigator.clipboard.writeText(code.value); copy.textContent = 'Copied'; }
    catch { code.focus(); code.select(); problem.textContent = 'Copy the selected pairing code with your keyboard.'; }
  });
  const cancel = button('Cancel pairing', () => send({ op: 'revoke' }), 'noids-quiet');
  actions.append(get, copy, cancel);
  byCode.append(code, actions, expiry);
  setup.append(intro, steps, library, byCode);
  // Approvals happen in the chat and the side panel, and messages go through
  // the chat's own box; this dialog only connects and controls sharing.
  const monitor = activity(send, { reviews: false });
  root.append(problem, setup, monitor.root);
  // While tabs are shared, the chat's message box can use them, as in the panel.
  const useTabs = el('label', '', 'composer-tabs');
  const useTabsBox = el('input');
  useTabsBox.type = 'checkbox';
  useTabs.append(useTabsBox, ' Use shared tabs');
  useTabs.hidden = true;
  let sharedSession, tabsOptOut = false;
  useTabsBox.addEventListener('change', () => { tabsOptOut = !useTabsBox.checked; });
  document.querySelector('#composer .compose-trailing')?.prepend(useTabs);
  // Sends a message through the browser link when shared tabs should be used.
  async function route(text) {
    if (useTabs.hidden || !useTabsBox.checked || !state.session || state.running) return false;
    const sent = await send({ op: 'send', session: state.session, policy: state.policy, text, useTabs: true, id: crypto.randomUUID() });
    if (!sent) throw new Error(problem.textContent || 'The shared tabs could not be used. Try again.');
    return true;
  }

  function skills(previous) {
    if (state.paired !== previous.paired) {
      if (state.paired) monitor.root.after(library);
      else byCode.before(library);
    }
    if (state.paired) allow.checked = !!state.skillAccess;
    else if (previous.paired || previous.pairing && !state.pairing) allow.checked = false;
    allow.disabled = !!state.pairing;
  }

  function countdown() {
    clearTimeout(timer);
    const remaining = Math.ceil((until - Date.now()) / 1000);
    if (!remaining || remaining < 0) forget();
    else {
      expiry.textContent = 'One use · expires in ' + remaining + ' seconds';
      timer = setTimeout(countdown, 1000);
    }
    copy.hidden = code.hidden = !code.value;
    cancel.hidden = !code.value && !state.pairing;
    get.hidden = !!code.value;
  }
  function forget() {
    clearTimeout(timer);
    code.value = '';
    expiry.textContent = '';
    copy.textContent = 'Copy code';
    until = 0;
  }
  function enter() {
    open(root);
    refresh();
  }
  const menu = button('Browser sharing', enter, 'quiet browser-menu');
  menu.prepend(pageNoid('browser'));
  const trigger = button('Browser', enter, 'quiet noids-linked');
  trigger.hidden = true;
  document.querySelector('.history-settings').append(menu);
  document.querySelector('.top-actions').prepend(trigger);

  // A panel that chose Connect waits for this answer. Noids asks in the chat
  // itself, at the end of the conversation, so the request reads as a turn.
  const ask = el('article', '', 'turn noids-ask');
  ask.setAttribute('role', 'alertdialog');
  ask.setAttribute('aria-label', 'Connect browser panel');
  const askRow = el('div', '', 'noids-ask-actions');
  const deny = button('Deny', () => send({ op: 'deny' }), 'approval-choice');
  const allowAsk = button('Allow', () => send({ op: 'allow', skills: false }), 'approval-choice approval-primary');
  askRow.append(deny, allowAsk);
  const askFrom = el('p', '', 'hint');
  ask.append(el('p', 'A browser panel is asking to join this chat. If you just chose Connect in the Bag of Noids extension, allow it here. You still choose which tabs to share.'), askFrom, askRow);
  ask.hidden = true;
  document.getElementById('active-work').after(ask);
  const card = browserCard({ request, anchor: document.getElementById('active-work') });

  async function request(body) {
    const response = await fetch('/api/browser-panel', {
      method: 'POST', headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ context: context(), ...body }), signal: AbortSignal.timeout(28000),
    });
    const result = await response.json();
    if (!response.ok) throw new Error(result.error || 'Check the current browser connection.');
    return result;
  }
  async function send(body) {
    problem.textContent = '';
    try { return await request(body); }
    catch (error) { problem.textContent = error.message; return false; }
    finally { void refresh(); }
  }
  async function refresh() {
    if (reading) { dirty = true; return; }
    reading = true;
    try {
      const previous = state;
      state = await request({ op: 'status' });
      if (!state.pairing) forget();
      trigger.hidden = !state.paired;
      const asking = !!state.asking && ask.hidden;
      ask.hidden = !state.asking;
      askFrom.textContent = state.askingFrom ? 'Extension ID ends in ' + state.askingFrom + '. The waiting panel shows the same.' : '';
      if (asking) ask.scrollIntoView({ block: 'nearest', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
      // One name for the button; a dot shows when it needs you or is paused.
      trigger.textContent = 'Browser';
      trigger.dataset.state = state.review ? 'review' : state.paused ? 'paused' : '';
      trigger.setAttribute('aria-label', 'Browser sharing · ' + (state.review ? 'review needed' : state.paused ? 'paused' : 'connected'));
      setup.hidden = state.paired;
      countdown();
      monitor.update(state);
      if (state.session !== sharedSession) { sharedSession = state.session; tabsOptOut = false; }
      useTabs.hidden = !state.session;
      useTabsBox.checked = !!state.session && !tabsOptOut;
      card.update(state);
      skills(previous);
      if (state.issue && !state.paired) problem.textContent = state.issue;
    } catch {
      const previous = state;
      state = {};
      card.update(state);
      skills(previous);
      problem.textContent = 'Browser disconnected. Check the page before trying again.';
    }
    finally {
      reading = false;
      if (dirty) { dirty = false; void refresh(); }
    }
  }
  dialog.addEventListener('close', forget);
  document.addEventListener('keydown', event => {
    if (event.key === 'Escape' && state.session && !state.paused && dialog.open && root.isConnected) {
      event.preventDefault();
      void send({ op: 'pause', session: state.session });
    }
  }, true);
  events.addEventListener('open', refresh);
  events.addEventListener('browser-link', refresh);
  countdown();
  // The current connection, for the Devices page.
  const status = () => request({ op: 'status' });
  // Continues a task whose shared tabs ended when the app closed.
  async function resume(item) {
    if (!state.session) {
      enter();
      throw new Error('Share the tabs this task needs, then resume it.');
    }
    await request({ op: 'resume-task', id: item.id });
  }
  return { enter, route, resume, status };
}
