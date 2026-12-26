// Shared between the unpacked side panel and the local Noids app. Page and
// model strings are always rendered as text, never interpreted as controls.
export function el(tag, text, style) {
  const node = document.createElement(tag);
  if (text) node.textContent = text;
  if (style) node.className = style;
  return node;
}

export function button(label, action, style) {
  const control = el('button', label, style);
  control.type = 'button';
  control.addEventListener('click', async () => {
    control.disabled = true;
    try { await action(); }
    finally { control.disabled = false; }
  });
  return control;
}

const verbs = { click: 'Click', fill: 'Fill in', select: 'Choose', press: 'Press', download: 'Download', sign_in: 'Sign in with your saved password',
  upload: 'Upload', navigate: 'Open', snapshot: 'Read page', screenshot: 'Capture visible page',
  resume: 'Resume', pause: 'Pause', share: 'Share tabs', stop: 'Stop', access: 'Update access' };
const displaySite = url => { try { return new URL(url).host; } catch { return ''; } };
const tabName = (view, tab) => {
  const index = view.tabs?.findIndex(item => item.id === tab) ?? -1;
  return index < 0 ? '' : 'Tab ' + (index + 1) + ' · ' + displaySite(view.tabs[index].url);
};
// Key names as people know them, not as the browser spells them.
const keys = { ArrowRight: '→ Right arrow', ArrowLeft: '← Left arrow', ArrowUp: '↑ Up arrow', ArrowDown: '↓ Down arrow',
  Escape: 'Esc', ' ': 'Space', Backspace: 'Backspace', Delete: 'Delete', Enter: 'Return', Tab: 'Tab', PageDown: 'Page Down', PageUp: 'Page Up' };
const keyName = combo => combo.split('+').map(part => keys[part] || (part === 'Control' ? 'Ctrl' : part === 'Meta' ? 'Cmd' : part)).join(' + ');
// Activity shows only results worth reading; a step that worked needs no word.
const outcomes = { observed: '', uncertain: 'result unclear', choice: 'choice unavailable', blocked: 'blocked', hidden: 'tab not in front', stale: 'page changed', declined: 'declined' };
const scope = view => ({ session: view.session, policy: view.policy });
const stamp = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' });

export function activity(send, { compact = false, reviews = true } = {}) {
  let view = {}, previousScope, previousHistory, previousReview;
  const root = el('section', '', 'noids-activity');
  root.setAttribute('aria-label', 'Browser controls');
  const live = el('div', '', 'noids-progress'), heading = el('strong'), next = el('p');
  live.setAttribute('role', 'status');
  live.append(heading, next);
  const controls = el('div', '', 'noids-row');
  const pause = button('Pause sharing', () => send({ op: 'pause', ...scope(view) }));
  const resume = button('Resume sharing', () => send({ op: 'resume', ...scope(view) }), 'noids-main');
  const stop = button('Stop sharing', () => send({ op: 'stop', ...scope(view) }), 'noids-stop');
  // Chrome 155+ can show two shared tabs side by side in the same window.
  const pair = button('Side by side', () => send({ op: 'split', ...scope(view) }), 'noids-quiet');
  pair.hidden = true;
  controls.append(pause, resume, stop);
  if (compact) controls.append(pair);
  const problem = el('p', '', 'noids-problem');
  problem.setAttribute('role', 'alert');
  // Keep a live region mounted between reviews. Announce the action and
  // site without reading form contents aloud or moving keyboard focus.
  const announcement = el('span', '', 'noids-review-status');
  announcement.setAttribute('role', 'status');
  announcement.setAttribute('aria-atomic', 'true');
  const review = el('div', '', 'noids-review');
  review.setAttribute('role', 'region');
  review.setAttribute('aria-label', 'Review browser action');
  const sites = el('details', '', 'noids-sites'), label = el('summary'), scopeText = el('div');
  const transfer = el('input');
  transfer.type = 'file';
  transfer.hidden = true;
  transfer.addEventListener('change', async () => {
    const [file] = transfer.files;
    transfer.value = '';
    if (!file) return;
    if (!file.size || file.size > 2097152) { problem.textContent = 'Choose a non-empty file up to 2 MiB.'; return; }
    const binding = scope(view);
    let data = '';
    const bytes = new Uint8Array(await file.arrayBuffer());
    for (let i = 0; i < bytes.length; i += 8192) data += String.fromCharCode(...bytes.subarray(i, i + 8192));
    await send({ op: 'upload', ...binding, name: file.name, data: btoa(data) });
  });
  const choose = button('Choose file for upload', () => transfer.click());
  sites.append(label, scopeText, transfer, choose);
  const log = el('details', '', 'noids-log'), summary = el('summary'), events = el('ol');
  log.append(summary, events);
  const revoke = button('Disconnect', () => send({ op: 'revoke' }), 'noids-quiet');
  revoke.setAttribute('aria-label', 'Disconnect chat and revoke access');
  revoke.title = 'Disconnect chat and revoke access';
  const shelf = el('div', '', 'noids-shelf');
  shelf.append(sites, log);
  root.append(announcement);
  if (compact) root.append(live, problem, review, controls, shelf);
  else root.append(live, controls, problem, ...(reviews ? [review] : []), shelf, revoke);

  function update(value) {
    view = value;
    root.hidden = !view.paired;
    const { session, running, paused, tabs = [], uploads = [], history = [], activity, review: proposal } = view;
    controls.hidden = sites.hidden = !session;
    live.hidden = compact && (!session || !running && !paused && !activity || !!proposal && !paused) && !view.pausing && !view.resuming;
    shelf.hidden = !session && !history.length;
    const changing = view.pausing || view.resuming;
    pause.hidden = paused || changing;
    resume.hidden = !paused || changing;
    stop.textContent = running ? 'Stop task and sharing' : 'Stop sharing';
    pair.hidden = !compact || !session || !view.splitAvailable || changing;
    pair.textContent = view.split ? 'Separate tabs' : 'Side by side';
    live.dataset.state = !session ? 'connected' : paused ? 'paused' : proposal ? 'review' : 'active';
    const now = !session ? 'Chat connected' : changing ? (view.pausing ? 'Pausing…' : 'Resuming…') : paused ? 'Paused · you’re in control' :
      proposal ? 'Your approval is needed' : activity ? (verbs[activity.action] || 'Working') + ' · ' + tabName(view, activity.tab) :
      running ? 'Checking the next step' : 'Ready for a task';
    const after = !session ? 'Choose individual tabs in the side panel.' : changing ?
      'Wait for confirmation before entering private details.' : paused ?
      'Noids can’t see or act on your tabs now. Sign in or type private details, then resume.' : proposal ?
      !reviews ? 'Approve or decline it in the chat or the side panel.' :
      proposal.stale ? 'A fresh page check is required.' : proposal.target ? 'Review the highlighted target before allowing this step.' : 'Check the site and action before allowing this step.' : running ?
      'Esc or a click on a shared page pauses control.' : 'Access applies only to messages you send with tabs.';
    if (heading.textContent !== now) heading.textContent = now;
    if (next.textContent !== after) next.textContent = after;
    problem.textContent = view.issue || (view.otherReview ? 'Finish the current review in Bag of Noids.' : '');

    const reviewKey = JSON.stringify([proposal, paused, view.policy, view.activeTab, view.offscreen]);
    if (!reviews) review.hidden = true;
    else if (previousReview !== reviewKey) {
      previousReview = reviewKey;
      review.replaceChildren();
      review.hidden = !proposal;
      if (!proposal) announcement.textContent = '';
      if (proposal) {
        const binding = { ...scope(view), id: proposal.id, op: 'review' };
        const stale = proposal.stale || paused;
        const action = proposal.action;
        const message = stale ? 'Action expired. Decline this request and inspect the page again.' :
          'Review needed. ' + (verbs[action] || 'Browser action') + ' · ' + tabName(view, proposal.tab);
        if (message !== announcement.textContent) announcement.textContent = message;
        const field = proposal.detail.replace(/^\S+ (value|upload)=/, '');
        const detail = action === 'upload' ? uploads.find(item => item.id === field)?.name || 'Unregistered file' :
          ['select', 'fill', 'navigate', 'press'].includes(action) ? field : '';
        const target = proposal.target || (['click', 'download', 'fill', 'upload', 'select'].includes(action) ? 'unidentified target' : '');
        const title = el('div', '', 'noids-row');
        title.append(el('div', tabName(view, proposal.tab), 'noids-kicker'));
        if (compact && view.activeTab !== proposal.tab) {
          const grant = scope(view);
          title.append(button('Show tab', () => send({ op: 'show', ...grant, tab: proposal.tab }), 'noids-quiet'));
        } else if (compact && !stale && view.offscreen === proposal.id) {
          title.append(button('Show target', () => send({ ...binding, op: 'reveal' }), 'noids-quiet'));
        }
        const label = action === 'press' ? 'Press ' + keyName(detail) + (target ? ' on ' + target : '') :
          action === 'fill' && !detail ? 'Clear ' + target : [verbs[action] || action, target].filter(Boolean).join(' ');
        review.append(title, el('strong', stale ? 'Action expired' : label));
        if (detail && !stale && action !== 'press') {
          const value = el('div', detail, 'noids-value');
          value.tabIndex = 0;
          value.setAttribute('role', 'region');
          value.setAttribute('aria-label', action === 'navigate' ? 'Full destination' : 'Proposed value');
          review.append(value);
        }
        if (stale) review.append(el('p', 'Decline this request. Noids must inspect the page again.'));
        const buttons = el('div', '', 'noids-row');
        buttons.append(button('Decline', () => send({ ...binding, approved: false })));
        if (!stale && proposal.page) buttons.append(button('Allow for this page', () => send({ ...binding, approved: true, page: true })));
        if (!stale) buttons.append(button('Allow once', () => send({ ...binding, approved: true }), 'noids-main'));
        if (!stale && proposal.always) buttons.append(button('Always allow', () => send({ ...binding, approved: true, choice: 'always' })));
        if (!stale && proposal.never) buttons.append(button('Never allow', () => send({ ...binding, approved: false, choice: 'never' })));
        if (!stale && proposal.reason) review.append(el('p', 'Why I’m asking: ' + proposal.reason, 'noids-note'));
        review.append(buttons);
        if (!stale && proposal.always) review.append(el('p', 'Always allow: ' + proposal.always + '. Payments, passwords and anything unusual still ask.', 'noids-note'));
        if (!stale && proposal.page) review.append(el('p', 'Allow for this page also fills other fields here until Noids clicks, presses a key or leaves the page. Submitting always asks.', 'noids-note'));
      }
    }
    if (previousScope !== view.policy) {
      previousScope = view.policy;
      label.textContent = tabs.length + (tabs.length === 1 ? ' tab' : ' tabs') + ' · ' +
        (view.capture ? 'Screenshots on' : 'Screenshots off');
      const grant = scope(view);
      scopeText.replaceChildren(...tabs.map((item, index) => {
        const name = 'Tab ' + (index + 1) + ' · ' + new URL(item.url).origin;
        return compact ? button('Show ' + name, () => send({ op: 'show', ...grant, tab: item.id }), 'noids-quiet') : el('p', name);
      }), ...uploads.map(file => el('p', 'Upload · ' + file.name)));
    }
    choose.disabled = !!running;
    log.hidden = !history.length;
    const key = JSON.stringify(history);
    if (previousHistory !== key) {
      previousHistory = key;
      summary.textContent = (compact ? 'Activity · ' : 'Recent activity · ') + history.length;
      events.replaceChildren(...history.slice().reverse().map(item => {
        const row = el('li');
        const verb = verbs[item.action] || 'Activity';
        const site = tabName(view, item.tab) || displaySite(item.site);
        const status = item.status in outcomes ? outcomes[item.status] : item.status;
        row.append(el('time', stamp.format(item.at)), el('span', [verb, site, status].filter(Boolean).join(' · ')));
        return row;
      }));
    }
  }
  update({});
  return { root, update, revoke };
}

// Only an exact answer to a live skill question can take this path. Other
// approvals and quoted or qualified text stay outside it.
export function skillAnswer(text) {
  const words = text.trim().toLowerCase().replace(/[.!]+$/, '').replace(/,?\s+/g, ' ');
  if (['yes', 'yes please', 'yes save it', 'save it'].includes(words)) return true;
  if (['no', 'no thanks', 'no thank you', 'not now', "don't save it", 'don’t save it'].includes(words)) return false;
}

export function skillQuestion(answer) {
  const root = el('article', '', 'skill-question');
  root.setAttribute('aria-label', 'Skill suggestion');
  root.setAttribute('aria-live', 'polite');
  root.hidden = true;
  let current;
  function update(question) {
    if (question?.id === current) return;
    current = question?.id;
    root.hidden = !question;
    root.replaceChildren();
    if (!question) return;
    const prompt = el('p');
    prompt.append('Would you like me to save “', el('strong', question.name), '” as a skill?');
    const choices = el('div');
    choices.append(button('Yes, save it', () => answer(question.id, true)), button('No thanks', () => answer(question.id, false)));
    root.append(prompt, el('p', question.text), choices);
  }
  return { root, update };
}

export function composer(send, suggestions) {
  let view = {}, inFlight = false;
  let answerTo, optedOut = false, session;
  const root = el('form', '', 'noids-compose');
  root.setAttribute('aria-label', 'Chat composer');
  const input = el('textarea');
  input.placeholder = 'Message something…';
  input.setAttribute('aria-label', 'Message this chat');
  input.maxLength = 4000;
  input.rows = 2;
  const row = el('div', '', 'noids-row'), label = el('label'), check = el('input');
  check.type = 'checkbox';
  label.append(check, ' Use shared tabs');
  const submit = el('button', 'Send', 'noids-main');
  submit.type = 'submit';
  row.append(label, submit);
  root.append(input, row);
  // While tabs are shared, messages use them unless the person unticks the box
  // for this session. A skill draft starts without tabs, as before.
  check.addEventListener('change', () => { optedOut = !check.checked; });
  const picker = suggestions?.(input, text => {
    check.checked = false;
    optedOut = true;
    input.value = text;
    input.focus();
    update(view);
  }, send, () => update(view));
  const update = value => {
    if (value.session !== session) { session = value.session; optedOut = false; }
    if (view.policy !== value.policy || !value.session || value.paused || value.pausing || value.resuming || !value.paired) check.checked = false;
    else if (!optedOut && !inFlight && !value.skillQuestion) check.checked = true;
    if (!value.paired) input.value = '';
    view = value;
    root.hidden = !view.paired;
    if (view.skillQuestion) check.checked = false;
    check.disabled = inFlight || !!view.skillQuestion || !view.session || view.paused || !!view.pausing || !!view.resuming;
    const choosing = picker?.update(view);
    const answering = view.skillQuestion && answerTo === view.skillQuestion.id && skillAnswer(input.value) !== undefined;
    submit.disabled = !!choosing || inFlight || !input.value.trim() || (!answering && !!(view.chatBusy || view.running || view.review || view.skillQuestion));
  };
  input.addEventListener('input', event => {
    answerTo = event.isTrusted ? view.skillQuestion?.id : undefined;
    update(view);
  });
  input.addEventListener('keydown', event => {
    if (event.isComposing) return;
    // Holding Enter to choose a suggestion must not send the new draft.
    if (event.key === 'Enter' && event.repeat && !event.shiftKey) {
      event.preventDefault();
      return;
    }
    if (picker?.handle(event.key)) {
      event.preventDefault();
      return;
    }
    if (event.key === 'Enter' && !event.shiftKey) {
      event.preventDefault();
      if (!submit.disabled) root.requestSubmit();
    }
  });
  root.addEventListener('submit', async event => {
    event.preventDefault();
    if (submit.disabled) return;
    const text = input.value, useTabs = check.checked;
    inFlight = true;
    check.checked = false;
    update(view);
    try {
      const ok = view.skillQuestion ?
        await send({ op: 'skill-answer', id: answerTo, approved: skillAnswer(text) }) :
        await send({ op: 'send', ...scope(view), text, useTabs, id: crypto.randomUUID() });
      if (ok && input.value === text) input.value = '';
    } finally { inFlight = false; update(view); }
  });
  update({});
  return { root, update };
}
