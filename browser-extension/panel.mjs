import { conversation, earlierRequests } from './chat.mjs';
import { activity, button, composer, el } from './activity.mjs';
import { sidePanelBread } from './bread.mjs';

const $ = id => document.getElementById(id);
const port = chrome.runtime.connect({ name: 'noids-panel' });
const waiting = new Map();
const send = data => new Promise(resolve => {
  const request = crypto.randomUUID();
  $('error').textContent = '';
  waiting.set(request, resolve);
  port.postMessage({ request, data });
});

const monitor = activity(send, { compact: true }), editor = composer(send, earlierRequests), chat = conversation(send);
$('selection').after(monitor.root);
const submit = editor.root.querySelector('[type=submit]');
submit.title = submit.textContent;
submit.setAttribute('aria-label', submit.textContent);
submit.append($('send-icon').content.cloneNode(true));
const revoke = monitor.revoke;
revoke.hidden = true;
document.querySelector('header').append(revoke);
document.body.append(editor.root);
let view = {}, tabs;
const bread = sidePanelBread({ slot: document.querySelector('header .bread'), send });

function render(state) {
  view = state.view;
  bread.update(view);
  $('error').textContent = state.trouble || '';
  $('badge').textContent = !view.paired ? 'Not connected' : !view.session ? 'Connected' : view.paused ? 'Paused' : 'Shared';
  $('badge').dataset.active = String(!!view.paired);
  $('badge').dataset.paused = String(!!view.paused);
  $('setup').hidden = !!view.paired;
  $('connect').disabled = !!state.connecting;
  $('connect').textContent = state.connecting ? 'Waiting for you to allow it in Bag of Noids…' : 'Connect to Bag of Noids';
  $('connect-id').textContent = state.connecting ? 'Check that the card in Bag of Noids shows extension ID ending in ' + chrome.runtime.id.slice(-6) + '.' : '';
  revoke.hidden = !view.paired;
  $('selection-options').hidden = !state.choices.length;
  document.body.classList.toggle('paired', !!view.paired);
  $('selection').hidden = !view.paired || !!view.session;
  $('add').disabled = $('add-all').disabled = state.opening || state.choices.length >= 20;
  $('share').disabled = state.opening || !state.choices.length;
  $('share').textContent = state.opening ? 'Connecting…' : 'Share these tabs';
  if (view.session || !view.paired) $('capture').checked = false;
  const list = JSON.stringify(state.choices);
  if (tabs !== list) {
    tabs = list;
    $('choices').replaceChildren(...state.choices.map(({ id, url, title }, index) => {
      const row = el('li');
      const remove = button('Remove', () => send({ op: 'remove', id }), 'noids-quiet');
      remove.setAttribute('aria-label', 'Remove tab ' + (index + 1));
      // The page title says which tab this is; the site says what Noids may reach.
      let site = url;
      try { site = new URL(url).host; } catch {}
      const name = el('span', '', 'choice-name');
      name.append(el('strong', title || site), el('small', (index + 1) + ' · ' + site));
      name.title = url;
      row.append(name, remove);
      return row;
    }));
  }
  monitor.update(view);
  editor.update(view);
  chat(view);
}
port.onMessage.addListener(message => {
  if (message.type === 'state') return render(message);
  if (message.error) $('error').textContent = message.error;
  waiting.get(message.request)?.(message.error ? false : message.result ?? true);
  waiting.delete(message.request);
});
port.onDisconnect.addListener(() => {
  for (const resolve of waiting.values()) resolve(false);
  waiting.clear();
  render({ view: {}, choices: [], trouble: 'Panel disconnected. Close other Noids panels and reopen from the toolbar.' });
  $('pair').querySelector('button').disabled = $('connect').disabled = true;
});

$('pair').addEventListener('submit', async event => {
  event.preventDefault();
  const code = $('code').value;
  $('code').value = '';
  event.submitter.disabled = true;
  const ok = await send({ op: 'pair', code });
  event.submitter.disabled = false;
  if (ok) $('add').focus();
});
$('connect').addEventListener('click', async () => {
  if (await send({ op: 'connect' })) $('add').focus();
});
$('add').addEventListener('click', () => send({ op: 'add' }));
// Chrome asks for https site access only when the person chooses this.
// It must be requested straight from the click. The extension still acts
// only on tabs the person shares, each kept on its own site.
$('add-all').addEventListener('click', () => {
  chrome.permissions.request({ origins: ['https://*/*'] }).then(granted => {
    if (granted) return send({ op: 'add-all' });
    $('error').textContent = 'Chrome did not grant access to other tabs. Add tabs one at a time instead.';
  }, () => { $('error').textContent = 'Chrome could not ask for access to other tabs.'; });
});
$('share').addEventListener('click', () => send({ op: 'share', capture: $('capture').checked }));
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && view.session && !view.paused) {
    event.preventDefault();
    void send({ op: 'pause', session: view.session });
  }
});
