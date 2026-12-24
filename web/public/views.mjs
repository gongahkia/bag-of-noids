import { element, copyTextButton } from './text.mjs';
import { icon } from './icons.mjs';
import { brandIcon, modelSource } from './brands.mjs';
import { settingsRow, settingsSection, rowSelect, statusDot, ago } from './settings-list.mjs';

// One settings row with a switch: the label names the setting and the hint
// below it says what it does now.
function toggleRow(className, title) {
  const box = element('section', undefined, className + ' settings-toggle');
  const label = element('label');
  const text = element('span', undefined, 'settings-text');
  const hint = element('small', 'Checking…', 'hint');
  text.append(element('strong', title), hint);
  const input = element('input', undefined, 'switch'); input.type = 'checkbox'; input.disabled = true; input.setAttribute('role', 'switch');
  label.append(text, input);
  box.append(label);
  return { box, input, hint };
}
function action(label, glyph, description, run) {
  const node = element('button', undefined, 'view-link'); node.type = 'button';
  const text = element('span'); text.append(element('strong', label), element('small', description));
  node.append(icon(glyph), text, icon('chevron-right')); node.addEventListener('click', run); return node;
}
// "Run in the background": keeps Bag of Noids available after this window
// closes, so scheduled work, triggers and notifications continue.
function backgroundToggle(request) {
  const { box, input, hint } = toggleRow('background-service', 'Run in the background');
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

function suggestToggle(request) {
  const { box, input, hint } = toggleRow('suggest-replies', 'Suggest my next message');
  const show = value => { input.checked = !!value.enabled; input.disabled = false; hint.textContent = value.enabled ? 'After a reply, the chat model guesses what you might ask next. Press Tab or click it to use it. Each guess is a small extra model call.' : 'Off. The message box stays empty.'; };
  request({ action: 'status' }).then(show, error => { hint.textContent = error.message; });
  input.addEventListener('change', () => { input.disabled = true; request({ action: input.checked ? 'on' : 'off' }).then(show, error => { hint.textContent = error.message; input.checked = !input.checked; input.disabled = false; }); });
  return box;
}

// Requests a day across everything on this computer. Saved as it changes.
function dailyLimitRow(request) {
  const row = settingsRow({ glyph: 'chart-no-axes-combined', title: 'Daily limit', detail: 'Stops new requests for the day once it is reached.' }), hint = row.querySelector('small');
  const show = ({ requests }) => {
    const amounts = [...new Set([0, 100, 250, 500, 1000, requests])].sort((a, b) => a - b);
    row.querySelector('select')?.remove();
    row.append(rowSelect('Daily limit', amounts.map(value => [String(value), value ? value.toLocaleString() + ' requests' : 'No limit']), String(requests), value => request({ requests: Number(value) }).then(show, failed)));
  };
  const failed = error => { hint.textContent = error.message; };
  request({}).then(show, failed); return row;
}

function notificationToggle(request) {
  const { box, input, hint } = toggleRow('desktop-notifications', 'Notifications');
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
  const { box: toggle, input, hint } = toggleRow('phone-toggle', 'Allow phone access');
  toggle.querySelector('label').prepend(icon('link'));
  const steps = element('ol', undefined, 'phone-steps');
  const pairing = element('div', undefined, 'phone-pairing');
  const platform = platformName(navigator);
  const here = settingsRow({ glyph: 'laptop', title: 'This computer', detail: statusDot(['Active', platform].filter(Boolean).join(' · ')) });
  settingsSection(box, 'This device', [here, toggle, steps, pairing],
    'Phones reach Bag of Noids privately through Tailscale. Only devices you pair here can use it.');
  const devices = settingsSection(box, 'Phones and computers');
  devices.classList.add('phone-devices');
  const empty = element('p', 'No phones or browsers are paired yet.', 'settings-note');
  devices.after(empty);
  let browserRow;
  if (browser) {
    browserRow = settingsRow({ glyph: 'puzzle', title: 'Bag of Noids extension', detail: 'Checking…', run: browser.open, label: 'Browser extension' });
    browser.status().then(state => {
      browserRow.querySelector('small').replaceWith(state.paired ? statusDot(state.paused ? 'Connected · sharing paused' : 'Connected · Chromium', state.paused ? 'paused' : 'on') : element('small', 'Not connected. Get it and pair it in Browser sharing.'));
    }, () => { browserRow.querySelector('small').textContent = 'Browser sharing is not available here.'; });
  }
  const act = body => request(body).then(show, error => { hint.textContent = error.message; input.disabled = false; });
  function show(value) {
    input.checked = !!value.enabled; input.disabled = false;
    hint.textContent = value.enabled
      ? (value.listening ? `Listening privately on this laptop (port ${value.listening}). Only paired devices can use it.` : 'On, but not listening yet.')
      : 'Off. Bag of Noids is only reachable from this laptop.';
    steps.replaceChildren();
    pairing.replaceChildren();
    devices.replaceChildren();
    steps.hidden = pairing.hidden = !value.enabled;
    if (value.enabled) {
      const command = element('code', `tailscale serve --bg ${value.listening || value.port}`);
      const run = element('li');
      run.append('On this laptop, run ', command, ' ', copyTextButton('Copy the Tailscale command', () => command));
      steps.append(element('li', 'Install Tailscale on this laptop and your phone, and sign in to both with the same account.'), run,
        element('li', 'On your phone, open the https://…ts.net address Tailscale prints, then pair below.'));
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
      summary.append(icon('smartphone'), name, icon('chevron-right'));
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
      body.append(element('small', 'Paired ' + (device.created ? new Date(device.created).toLocaleDateString() : '') + '. A share key lets an Apple Shortcut on this phone add to your draft.', 'hint'), actions);
      if (value.share_key && value.share_device === device.id) {
        // Shown this once; only its hash is kept.
        const key = element('code', value.share_key, 'phone-share-key');
        const shown = element('div', undefined, 'phone-share');
        const line = element('p');
        line.append(key, ' ', copyTextButton('Copy the share key', () => key));
        shown.append(line, element('p', `Paste it into the Bag of Noids Shortcut on ${device.name}. It is shown only now. It can add to your draft and nothing else; Stop sharing turns it off.`, 'hint'));
        body.append(shown);
        item.open = true;
      }
      item.append(summary, body);
      devices.append(item);
    }
    if (browserRow) devices.append(browserRow);
    if (value.enabled && !value.pairing) {
      const pair = settingsRow({ glyph: 'plus', title: 'Pair a phone', tone: 'link', run: () => { pair.disabled = true; act({ action: 'pair' }); } });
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
  const { box, input, hint } = toggleRow('phone-notifications', 'Notifications on this phone');
  const supported = !!serviceWorker && 'PushManager' in globalThis && 'Notification' in globalThis;
  const save = subscription => fetcher('/api/push', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ subscription }) })
    .then(async response => { if (!response.ok) throw new Error((await response.json().catch(() => ({}))).error || 'Could not save notifications.'); });
  const show = (on, text) => { input.checked = on; input.disabled = !supported; hint.textContent = text; };
  if (!supported) { show(false, 'This browser cannot show notifications. On iPhone, add Bag of Noids to the Home Screen (Share → Add to Home Screen) and open it from there.'); return box; }
  // A failed registration has only the browser's own wording; say what to do.
  const ready = serviceWorker.register('/sw.js').then(() => serviceWorker.ready, () => { throw new Error('This browser could not set up notifications. Open Bag of Noids in Safari or Chrome on your phone (on iPhone, from its Home Screen icon) and try again.'); });
  const offText = 'Off. Turn on to hear about finished tasks and reviews while the app is closed.';
  ready.then(registration => registration.pushManager.getSubscription())
    .then(existing => show(!!existing, existing ? 'On. Tasks that finish and actions that need review appear on this phone.' : offText),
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
        show(true, 'On. Tasks that finish and actions that need review appear on this phone.');
      } else {
        await (await registration.pushManager.getSubscription())?.unsubscribe();
        await save(null);
        show(false, offText);
      }
    } catch (error) { show(!input.checked, error.message); }
  });
  return box;
}

export function settingsView({ state = {}, navigate, backend, reactionMode = 'subtle', setReactionMode, backgroundService, desktopNotifications, phoneAccess, phoneNotifications, secureStore, factoryReset, suggestReplies, dailyLimit }) {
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
  group().append(settingsRow({ title: 'Chat model', trail: current, run: () => navigate('/model') }));
  const groups = [
    ['Assistant', [
      ['Models', 'cpu', 'Choose the chat model and manage providers.', () => navigate('/model')],
      ['Noids', 'users', 'Agents with a job and a look of their own.', () => backend('/noids')],
      ['Your details & time zone', 'message-circle', 'Look over what I know about you, in the chat.', () => navigate('/introduction')],
      ['Voice', 'mic', 'Talk to your noid and hear it reply.', () => navigate('/voice')],
      ['Memory & privacy settings', 'brain', 'What it learns from chats, and how it finds things again.', () => backend('/memory')],
      ['Skills', 'book-open', 'Saved steps for doing one job your way.', () => backend('/routines')],
      ['Scheduled runs', 'calendar-days', 'Prompts and skills that run at a set time.', () => navigate('/scheduled')],
    ]],
    ['Connectors', [
      ['Connections', 'link', 'Accounts, connected sources, and their permissions.', () => navigate('/connections')],
      ['Web search', 'search', 'Choose a search service and check its access.', () => backend('/search')],
      ['Friends’ bags', 'message-circle', 'Let your bag talk to the bags of people you know.', () => backend('/basket')],
      ['Your laptops', 'smartphone', 'Ask on one laptop and have another of yours do it.', () => backend('/laptops')],
      ['Plugins', 'puzzle', 'Switch features on or off, and change their settings and checks.', () => backend('/extensions')],
    ]],
    ['Access on this device', [
      ['Permissions', 'eye', 'What your noid may do without asking.', () => backend('/permissions')],
      ['Browser access', 'globe', 'The browsers, tabs and sites it can use.', () => backend('/browser')],
      // Laptop only: saved passwords stay in this Mac's Keychain (secure-store.mjs).
      ...(secureStore ? [['Secure Store', 'shield-check', 'Passwords your noid can use to sign in.', secureStore]] : []),
      ...(phoneAccess ? [['Devices', 'smartphone', 'This computer, and the phones and browsers paired with it.', () => navigate('/devices')]] : []),
    ]],
    ['Data', [
      ['Usage', 'chart-no-axes-combined', 'How much your chat models have been asked.', () => backend('/usage')],
      ['Data & backups', 'folder-search', 'Back up, restore, and choose how long things are kept.', () => backend('/data')],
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
      save.append(icon('download'), text); box.append(save);
    }
    if (desktopNotifications) box.append(notificationToggle(desktopNotifications));
    if (phoneNotifications) box.append(phoneNotificationsPanel());
  }
  if (setReactionMode) {
    const box = group('Conversation');
    if (suggestReplies) box.append(suggestToggle(suggestReplies));
    const row = element('label', undefined, 'settings-toggle settings-choice');
    const text = element('span', undefined, 'settings-text');
    text.append(element('strong', 'Reactions'), element('small', 'Small noid reactions on your messages. Only changes this browser.', 'hint'));
    const select = element('select', undefined, 'settings-select'); select.setAttribute('aria-label', 'Reactions');
    for (const [value, text] of [['off', 'Off'], ['subtle', 'Subtle'], ['expressive', 'Expressive']]) {
      const option = element('option', text); option.value = value; select.append(option);
    }
    select.value = reactionMode; select.addEventListener('change', () => setReactionMode(select.value));
    row.append(text, select);
    box.append(row);
  }
  const last = group(); // permanent: each opens a review before anything is deleted
  last.classList.add('settings-permanent');
  last.append(settingsRow({ glyph: 'trash-2', title: 'Delete chats and memory', detail: 'Every chat and what Bag of Noids remembered from them. Scheduled runs and settings stay.', tone: 'danger', trail: 'chevron', run: () => backend('/data plan chats') }));
  if (factoryReset) last.append(settingsRow({ glyph: 'rotate-ccw', title: 'Factory reset', detail: 'Delete everything Bag of Noids keeps on this computer and start fresh.', tone: 'danger', trail: 'chevron', run: factoryReset }));
  return root;
}
