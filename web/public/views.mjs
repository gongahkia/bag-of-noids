import { element, copyTextButton } from './text.mjs';
import { icon } from './icons.mjs';
import { emptyPage, pageNoid } from './page-noids.mjs';
import { brandIcon, modelSource } from './brands.mjs';
import { settingsRow, settingsSection, rowSelect, statusDot, ago } from './settings-list.mjs';

// One settings row with a switch: the label names the setting and the hint
// below it says what it does now.
function toggleRow(className, title, noid) {
  const box = element('section', undefined, className + ' settings-toggle');
  const label = element('label');
  const text = element('span', undefined, 'settings-text');
  const hint = element('small', 'Checking…', 'hint');
  text.append(element('strong', title), hint);
  const input = element('input', undefined, 'switch'); input.type = 'checkbox'; input.disabled = true; input.setAttribute('role', 'switch');
  label.append(pageNoid(noid), text, input);
  box.append(label);
  return { box, input, hint };
}
function action(label, noid, description, run) {
  const node = element('button', undefined, 'view-link'); node.type = 'button';
  const text = element('span'); text.append(element('strong', label)); if (description) text.append(element('small', description));
  node.append(pageNoid(noid), text, icon('chevron-right')); node.addEventListener('click', run); return node;
}
// "Run in the background": keeps Bag of Noids available after this window
// closes, so scheduled work, triggers and notifications continue.
function backgroundToggle(request) {
  const { box, input, hint } = toggleRow('background-service', 'Run in the background', 'power');
  const show = value => {
    input.checked = !!value.installed; input.disabled = value.supported === false;
    hint.textContent = value.stopping ? 'Stopping the background service. Start Bag of Noids again from the app when you need it.'
      : value.supported === false ? 'Not available on this system.'
      : value.installed ? (value.service ? 'Running in the background while you are signed in. Closing this window keeps it available.'
        : 'Starts at sign-in. It takes over after you close the window you started now.')
      : 'Off. Scheduled runs wait while Bag of Noids is closed.';
  };
  request({ action: 'status' }).then(show, error => { hint.textContent = error.message; });
  input.addEventListener('change', () => {
    input.disabled = true;
    request({ action: input.checked ? 'install' : 'remove' }).then(show, error => { hint.textContent = error.message; input.checked = !input.checked; input.disabled = false; });
  });
  return box;
}

function drawAnswersToggle(request) {
  const { box, input, hint } = toggleRow('draw-answers', 'Draw noids for answers', 'question');
  const show = value => { input.checked = !!value.enabled; input.disabled = false; hint.textContent = value.enabled ? 'When your noid asks you to pick, each answer gets its own. A small extra request to your chat model.' : 'Off. Answers get plain noids.'; };
  request({ action: 'status' }).then(show, error => { hint.textContent = error.message; });
  input.addEventListener('change', () => { input.disabled = true; request({ action: input.checked ? 'on' : 'off' }).then(show, error => { hint.textContent = error.message; input.checked = !input.checked; input.disabled = false; }); });
  return box;
}

function suggestToggle(request) {
  const { box, input, hint } = toggleRow('suggest-replies', 'Suggest my next message', 'idea');
  const show = value => { input.checked = !!value.enabled; input.disabled = false; hint.textContent = value.enabled ? 'Shown in grey in the message box. Press the right arrow key to use it. Each one is a small extra request to your chat model.' : 'Off. The message box stays empty.'; };
  request({ action: 'status' }).then(show, error => { hint.textContent = error.message; });
  input.addEventListener('change', () => { input.disabled = true; request({ action: input.checked ? 'on' : 'off' }).then(show, error => { hint.textContent = error.message; input.checked = !input.checked; input.disabled = false; }); });
  return box;
}

// Requests a day across everything on this computer. Saved as it changes.
function dailyLimitRow(request) {
  const row = settingsRow({ noid: 'limit', title: 'Daily limit', detail: 'Stops new requests for the day once it is reached.' }), hint = row.querySelector('small');
  const show = ({ requests }) => {
    const amounts = [...new Set([0, 100, 250, 500, 1000, requests])].sort((a, b) => a - b);
    row.querySelector('select')?.remove();
    row.append(rowSelect('Daily limit', amounts.map(value => [String(value), value ? value.toLocaleString() + ' requests' : 'No limit']), String(requests), value => request({ requests: Number(value) }).then(show, failed)));
  };
  const failed = error => { hint.textContent = error.message; };
  request({}).then(show, failed); return row;
}

function notificationToggle(request) {
  const { box, input, hint } = toggleRow('desktop-notifications', 'Notifications', 'bell');
  const show = value => {
    input.checked = !!value.enabled; input.disabled = value.supported === false;
    hint.textContent = value.supported === false ? 'Not available on this system.' : value.enabled
      ? 'Tells you when something finishes or needs you while this window is closed. Starts with the next chat you open.'
      : 'Off. Results wait in the app until you open it.';
  };
  request({ action: 'status' }).then(show, error => { hint.textContent = error.message; });
  input.addEventListener('change', () => {
    input.disabled = true;
    request({ action: input.checked ? 'on' : 'off' }).then(show, error => { hint.textContent = error.message; input.checked = !input.checked; input.disabled = false; });
  });
  return box;
}

// "Mac", "Windows" and so on for the computer this page runs on.
function platformName(navigator = globalThis.navigator) {
  const name = navigator?.userAgentData?.platform || navigator?.platform || '';
  return /mac/i.test(name) ? 'macOS' : /win/i.test(name) ? 'Windows' : /linux/i.test(name) ? 'Linux' : name;
}

// Devices: this computer, then the phones and browsers paired with it. Each
// paired phone opens in place to show its share key and Remove.
export function devicesView(request, { browser, navigator } = {}) {
  const box = element('div', undefined, 'settings-view phone-access');
  const { box: toggle, input, hint } = toggleRow('phone-toggle', 'Allow phone access', 'connections');
  const steps = element('ol', undefined, 'phone-steps');
  const pairing = element('div', undefined, 'phone-pairing');
  const platform = platformName(navigator);
  const here = settingsRow({ noid: 'laptops', title: 'This computer', detail: statusDot(['Active', platform].filter(Boolean).join(' · ')) });
  settingsSection(box, 'This device', [here, toggle, steps, pairing]);
  const devices = settingsSection(box, 'Phones and computers');
  devices.classList.add('phone-devices');
  const empty = emptyPage('devices', 'No phones yet');
  devices.after(empty);
  let browserRow;
  if (browser) {
    browserRow = settingsRow({ noid: 'plugins', title: 'Bag of Noids extension', detail: 'Checking…', run: browser.open, label: 'Browser extension' });
    browser.status().then(state => {
      browserRow.querySelector('small').replaceWith(state.paired ? statusDot(state.paused ? 'Connected · sharing paused' : 'Connected', state.paused ? 'paused' : 'on') : element('small', 'Not connected'));
    }, () => { browserRow.querySelector('small').textContent = 'Browser sharing is not available here.'; });
  }
  const act = body => request(body).then(show, error => { hint.textContent = error.message; input.disabled = false; });
  function show(value) {
    input.checked = !!value.enabled; input.disabled = false;
    hint.textContent = value.enabled
      ? (value.listening ? 'Only phones you pair can connect.' : 'On, but not ready yet.')
      : 'Use Bag of Noids from your phone.';
    steps.replaceChildren();
    pairing.replaceChildren();
    devices.replaceChildren();
    steps.hidden = pairing.hidden = !value.enabled;
    if (value.enabled) {
      const command = element('code', `tailscale serve --bg ${value.listening || value.port}`);
      const run = element('li');
      run.append('On this computer, run ', command, ' ', copyTextButton('Copy the Tailscale command', () => command));
      steps.append(element('li', 'Install Tailscale on this computer and your phone, and sign in to both with the same account.'), run,
        element('li', 'On your phone, open the https://…ts.net address it shows, then choose Pair a phone here.'));
      if (value.pairing) {
        const code = element('p', undefined, 'phone-code');
        code.append(element('span', 'Code: '), element('strong', value.pairing.code));
        const minutes = Math.max(1, Math.round((value.pairing.expires - Date.now()) / 60000));
        pairing.append(code, element('p', `Enter it on your phone within ${minutes} min. It works once.`, 'hint'));
      }
    }
    for (const device of value.enabled ? value.devices : []) {
      const item = element('details', undefined, 'settings-device');
      const seen = [device.seen ? 'Used ' + ago(device.seen) : 'Paired', 'Phone', device.notifications ? 'notifications on' : '', device.sharing ? 'share key on' : ''].filter(Boolean).join(' · ');
      const summary = element('summary', undefined, 'view-link settings-row');
      const name = element('span', undefined, 'settings-text');
      name.append(element('strong', device.name), element('small', seen, 'hint'));
      summary.append(pageNoid('devices'), name, icon('chevron-right'));
      const remove = element('button', 'Remove', 'settings-action settings-action-danger');
      remove.type = 'button';
      remove.setAttribute('aria-label', 'Remove ' + device.name);
      remove.addEventListener('click', () => { remove.disabled = true; act({ action: 'remove', id: device.id }); });
      // A share key for an Apple Shortcut on this device (docs/PHONE-ACCESS.md).
      const share = element('button', device.sharing ? 'New share key' : 'Make a share key', 'settings-action');
      share.type = 'button';
      share.setAttribute('aria-label', (device.sharing ? 'New share key for ' : 'Make a share key for ') + device.name);
      share.addEventListener('click', () => { share.disabled = true; act({ action: 'share-key', id: device.id }); });
      const actions = element('span', undefined, 'phone-device-actions');
      actions.append(share);
      if (device.sharing) {
        const stop = element('button', 'Stop sharing', 'settings-action');
        stop.type = 'button';
        stop.setAttribute('aria-label', 'Stop sharing from ' + device.name);
        stop.addEventListener('click', () => { stop.disabled = true; act({ action: 'stop-sharing', id: device.id }); });
        actions.append(stop);
      }
      actions.append(remove);
      const body = element('div', undefined, 'settings-device-body');
      body.append(element('small', 'A share key lets an Apple Shortcut on this phone add to your message.', 'hint'), actions);
      if (value.share_key && value.share_device === device.id) {
        // Shown this once; only its hash is kept.
        const key = element('code', value.share_key, 'phone-share-key');
        const shown = element('div', undefined, 'phone-share');
        const line = element('p');
        line.append(key, ' ', copyTextButton('Copy the share key', () => key));
        shown.append(line, element('p', `Paste it into the Bag of Noids Shortcut on ${device.name}. You only see it once.`, 'hint'));
        body.append(shown);
        item.open = true;
      }
      item.append(summary, body);
      devices.append(item);
    }
    if (browserRow) devices.append(browserRow);
    if (value.enabled && !value.pairing) {
      const pair = settingsRow({ noid: 'add', title: 'Pair a phone', tone: 'link', run: () => { pair.disabled = true; act({ action: 'pair' }); } });
      devices.append(pair);
    }
    devices.hidden = !devices.childElementCount;
    devices.previousElementSibling.hidden = devices.hidden;
    empty.hidden = !devices.hidden;
  }
  request({ action: 'status' }).then(show, error => { hint.textContent = error.message; });
  input.addEventListener('change', () => { input.disabled = true; act({ action: input.checked ? 'on' : 'off' }); });
  return box;
}

// Push notifications on a paired phone. iOS shows them only for an app added
// to the Home Screen.
export function phoneNotificationsPanel({ serviceWorker = globalThis.navigator?.serviceWorker, fetcher = globalThis.fetch } = {}) {
  const { box, input, hint } = toggleRow('phone-notifications', 'Notifications on this phone', 'bell');
  const supported = !!serviceWorker && 'PushManager' in globalThis && 'Notification' in globalThis;
  const save = subscription => fetcher('/api/push', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ subscription }) })
    .then(async response => { if (!response.ok) throw new Error((await response.json().catch(() => ({}))).error || 'Could not save notifications.'); });
  const show = (on, text) => { input.checked = on; input.disabled = !supported; hint.textContent = text; };
  if (!supported) { show(false, 'This browser cannot show notifications. On iPhone, add Bag of Noids to the Home Screen (Share → Add to Home Screen) and open it from there.'); return box; }
  // A failed registration has only the browser's own wording; say what to do.
  const ready = serviceWorker.register('/sw.js').then(() => serviceWorker.ready, () => { throw new Error('This browser could not set up notifications. Open Bag of Noids in Safari or Chrome on your phone (on iPhone, from its Home Screen icon) and try again.'); });
  const offText = 'Hear about finished tasks and anything that needs you.';
  ready.then(registration => registration.pushManager.getSubscription())
    .then(existing => show(!!existing, existing ? 'Finished tasks and anything that needs you.' : offText),
      error => { show(false, error.message); input.disabled = true; });
  input.addEventListener('change', async () => {
    input.disabled = true;
    try {
      const registration = await ready;
      if (input.checked) {
        if (await Notification.requestPermission() !== 'granted') throw new Error('Notifications are blocked for this app in your phone settings.');
        const { key } = await (await fetcher('/api/push')).json();
        const subscription = await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
        await save(subscription.toJSON());
        show(true, 'Finished tasks and anything that needs you.');
      } else {
        await (await registration.pushManager.getSubscription())?.unsubscribe();
        await save(null);
        show(false, offText);
      }
    } catch (error) { show(!input.checked, error.message); }
  });
  return box;
}

export function settingsView({ state = {}, navigate, backend, reactionMode = 'subtle', setReactionMode, backgroundService, desktopNotifications, phoneAccess, phoneNotifications, secureStore, factoryReset, leaveCopy, suggestReplies, drawAnswers, dailyLimit }) {
  const root = element('section', undefined, 'settings-view');
  const group = title => {
    if (title) root.append(element('h3', title));
    const box = element('div', undefined, 'settings-group');
    root.append(box);
    return box;
  };
  // Show the model by the name the picker uses, not its internal identifier.
  const chosen = state.composer?.models?.find(item => item.provider === state.provider && item.model === state.model);
  const source = modelSource(chosen || { provider: state.provider, model: state.model });
  const current = element('span', undefined, 'settings-trail');
  if (state.model) current.append(brandIcon(source.brand, source.fallback));
  current.append(element('span', chosen?.label || state.model || 'No model selected', 'settings-value'), icon('chevron-right'));
  if (leaveCopy) group().append(settingsRow({ noid: 'restore', title: 'Go back to your usual chats', detail: 'You’re in a restored copy.', run: leaveCopy }));
  group().append(settingsRow({ noid: 'chats', title: 'Chat model', trail: current, run: () => navigate('/model') }));
  const groups = [
    ['Assistant', [
      ['Noids', 'noids', 'Helpers you give one job each.', () => backend('/noids')],
      ['Your details & time zone', 'details', 'Opens in the chat.', () => navigate('/introduction')],
      ['Voice', 'voice', '', () => navigate('/voice')],
      ['Memory & privacy settings', 'memory', '', () => backend('/memory')],
      ['Skills', 'skills', 'Saved steps for doing one job your way.', () => backend('/routines')],
      ['Scheduled runs', 'scheduled', '', () => navigate('/scheduled')],
    ]],
    ['Connectors', [
      ['Connections', 'connections', 'Gmail, Slack, Notion and others.', () => navigate('/connections')],
      ['Web search', 'search', '', () => backend('/search')],
      ['Friends’ bags', 'friends', 'Let your bag talk to the bags of people you know.', () => backend('/basket')],
      ['Your laptops', 'laptops', 'Ask on one laptop and have another of yours do it.', () => backend('/laptops')],
      ['Plugins', 'plugins', 'Switch features on or off.', () => backend('/extensions')],
    ]],
    ['Access on this device', [
      ['Permissions', 'permissions', 'What your noid may do without asking.', () => backend('/permissions')],
      ['Browser access', 'browser', '', () => backend('/browser')],
      // Laptop only: saved passwords stay in this Mac's Keychain (secure-store.mjs).
      ...(secureStore ? [['Secure Store', 'secure', 'Passwords your noid can use to sign in.', secureStore]] : []),
      ...(phoneAccess ? [['Devices', 'devices', 'Use it from your phone.', () => navigate('/devices')]] : []),
    ]],
    ['Data', [
      ['Usage', 'usage', '', () => backend('/usage')],
      ['Data & backups', 'data', '', () => backend('/data')],
    ]],
  ];
  for (const [name, links] of groups) {
    const box = group(name);
    for (const link of links) box.append(action(...link));
    if (name === 'Data' && dailyLimit) box.append(dailyLimitRow(dailyLimit));
  }
  if (backgroundService || desktopNotifications || phoneNotifications) {
    const box = group('This device');
    if (backgroundService) box.append(backgroundToggle(backgroundService));
    if (backgroundService) {
      // A local text file of recent logs and app status, for the person to read first.
      const save = element('a', undefined, 'view-link'); save.href = '/api/diagnostics'; save.download = '';
      const text = element('span'); text.append(element('strong', 'Save diagnostics'), element('small', 'A text file to send when something goes wrong. Read it before you share it.'));
      save.append(pageNoid('report'), text); box.append(save);
    }
    if (desktopNotifications) box.append(notificationToggle(desktopNotifications));
    if (phoneNotifications) box.append(phoneNotificationsPanel());
  }
  if (setReactionMode) {
    const box = group('Conversation');
    if (suggestReplies) box.append(suggestToggle(suggestReplies));
    if (drawAnswers) box.append(drawAnswersToggle(drawAnswers));
    const row = element('label', undefined, 'settings-toggle settings-choice');
    const text = element('span', undefined, 'settings-text');
    text.append(element('strong', 'Reactions'), element('small', 'From your noid, on your messages.', 'hint'));
    const select = element('select', undefined, 'settings-select'); select.setAttribute('aria-label', 'Reactions');
    for (const [value, text] of [['off', 'Off'], ['subtle', 'Subtle'], ['expressive', 'Expressive']]) {
      const option = element('option', text); option.value = value; select.append(option);
    }
    select.value = reactionMode; select.addEventListener('change', () => setReactionMode(select.value));
    row.append(pageNoid('heart'), text, select);
    box.append(row);
  }
  const last = group(); // permanent: each opens a review before anything is deleted
  last.classList.add('settings-permanent');
  last.append(settingsRow({ noid: 'delete', title: 'Delete chats and memory', detail: 'Every chat and what Bag of Noids remembered from them. Scheduled runs and settings stay.', tone: 'danger', trail: 'chevron', run: () => backend('/data plan chats') }));
  if (factoryReset) last.append(settingsRow({ noid: 'reset', title: 'Factory reset', detail: 'Delete everything Bag of Noids keeps on this computer and start fresh.', tone: 'danger', trail: 'chevron', run: factoryReset }));
  return root;
}
