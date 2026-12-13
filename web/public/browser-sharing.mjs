import { activity, button, composer, el } from './browser-activity.mjs';

export function browserSharing({ context, events, open, dialog }) {
  if (location.hostname !== '127.0.0.1') return;
  const root = el('div', '', 'hcb');
  const setup = el('section', '', 'hcb-setup');
  const intro = el('h2', 'Use your own Chromium tabs');
  const steps = el('ol');
  const install = el('li');
  install.append('Open ', el('code', 'chrome://extensions'), ', turn on Developer mode and choose Load unpacked. Select the ',
    el('code', 'browser-extension'), ' folder in your local Hot Cross Buns installation.');
  steps.append(install,
    el('li', 'Click the HCB toolbar icon on a site or press Alt + Shift + H (Option + Shift + H on Mac). Paste the code in the panel to share recent messages in this chat.'),
    el('li', 'Add tabs individually and review the sites. Sharing starts paused. Each browser change needs your approval.'));
  const code = el('input'), expiry = el('output');
  code.type = 'password';
  code.autocomplete = 'off';
  code.readOnly = true;
  code.setAttribute('aria-label', 'One-time pairing code');
  const problem = el('p', '', 'hcb-problem');
  problem.setAttribute('role', 'alert');
  let until, timer, state = {}, reading, dirty, previousProposal;
  const library = el('section', '', 'hcb-skills'), choice = el('label'), allow = el('input');
  allow.type = 'checkbox';
  allow.setAttribute('aria-describedby', 'browser-skill-scope');
  choice.append(allow, ' Share saved skills with this panel');
  const scope = el('p', 'The panel can read enabled text skills across chats in this profile. Review each change here. No tab access or schedules are included.');
  scope.id = 'browser-skill-scope';
  const proposal = el('div', '', 'hcb-review'), result = el('p');
  result.setAttribute('role', 'status');
  library.append(choice, scope, proposal, result);
  allow.addEventListener('change', async () => {
    if (!state.paired) return;
    allow.disabled = true;
    const saved = await send({ op: 'skill-access', accessID: state.accessID, allowed: allow.checked });
    if (!saved) allow.checked = !!state.skillAccess;
    allow.disabled = false;
  });
  const actions = el('div', '', 'hcb-row');
  const get = button('Get pairing code', async () => {
    const selected = context();
    const offer = await send({ op: 'begin', skills: allow.checked });
    if (!offer || selected !== context() || !dialog.open) return;
    code.value = offer.code;
    until = offer.expires;
    countdown();
  }, 'hcb-main');
  const copy = button('Copy code', async () => {
    try { await navigator.clipboard.writeText(code.value); copy.textContent = 'Copied'; }
    catch { code.focus(); code.select(); problem.textContent = 'Copy the selected pairing code with your keyboard.'; }
  });
  const cancel = button('Cancel pairing', () => send({ op: 'revoke' }), 'hcb-quiet');
  actions.append(get, copy, cancel);
  setup.append(intro, steps, library, code, actions, expiry);
  const monitor = activity(send), editor = composer(send);
  root.append(problem, setup, monitor.root, editor.root);

  function skills(previous) {
    if (state.paired !== previous.paired) {
      if (state.paired) monitor.root.after(library);
      else code.before(library);
    }
    if (state.paired) allow.checked = !!state.skillAccess;
    else if (previous.paired || previous.pairing && !state.pairing) allow.checked = false;
    allow.disabled = !!state.pairing;
    const item = state.pendingSkill;
    result.textContent = ({ saved: 'Skill saved in Memory.', removed: 'Skill removed from Memory.', declined: 'Change declined.',
      saving: 'Saving…', expired: 'Review expired.', cancelled: 'Request cancelled.', check: 'Check Memory before trying again.' })[state.skillDecision?.state] || '';
    result.hidden = !result.textContent;
    proposal.hidden = !item;
    if (previousProposal === item?.id) return;
    previousProposal = item?.id;
    proposal.replaceChildren();
    if (!item) return;
    const removing = item.action === 'forget';
    proposal.append(el('h2', removing ? 'Forget this skill?' : item.before ? 'Change this skill?' : 'Save this skill?'),
      el('p', 'This change affects future chats. Existing messages and drafts stay as they are.'));
    const show = (heading, skill) => {
      const text = el('div', skill.text, 'hcb-value');
      text.tabIndex = 0;
      proposal.append(el('p', heading, 'hcb-kicker'), el('strong', skill.name), text);
    };
    if (item.before) show('In Memory', item.before);
    if (!removing) show('From the side panel', item);
    const row = el('div', '', 'hcb-row');
    const decide = approved => send({ op: 'review-skill', id: item.id, approved });
    row.append(button('Decline', () => decide(false)), button(removing ? 'Forget skill' : 'Save skill', () => decide(true), removing ? 'hcb-stop' : 'hcb-main'));
    proposal.append(row);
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
  const menu = button('Browser sharing', enter, 'quiet');
  const trigger = button('Browser', enter, 'quiet hcb-linked');
  trigger.hidden = true;
  document.querySelector('.history-settings').append(menu);
  document.querySelector('.top-actions').prepend(trigger);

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
      trigger.textContent = state.review ? 'Review browser' : state.pendingSkill ? 'Review skill' : state.paused ? 'Browser paused' : 'Browser';
      trigger.setAttribute('aria-label', 'Browser sharing · ' + (state.review ? 'review needed' : state.pendingSkill ? 'review skill' : state.paused ? 'paused' : 'connected'));
      setup.hidden = state.paired;
      countdown();
      monitor.update(state);
      editor.update(state);
      skills(previous);
      if (state.issue && !state.paired) problem.textContent = state.issue;
    } catch {
      const previous = state;
      state = {};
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
  return { enter };
}
