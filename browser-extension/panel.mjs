import { activity, button, composer, el } from './activity.mjs';

const $ = id => document.getElementById(id);
const port = chrome.runtime.connect({ name: 'hcb-panel' });
const waiting = new Map();
const send = data => new Promise(resolve => {
  const request = crypto.randomUUID();
  $('error').textContent = '';
  waiting.set(request, resolve);
  port.postMessage({ request, data });
});

const monitor = activity(send), editor = composer(send);
$('setup').after(monitor.root);
document.body.append(editor.root);
let view = {}, chat, tabs;

function render(state) {
  view = state.view;
  $('error').textContent = state.trouble || '';
  $('badge').textContent = !view.paired ? 'Offline' : !view.session ? 'Connected' : view.paused ? 'Paused' : 'Shared';
  $('badge').dataset.active = String(!!view.paired);
  $('setup').hidden = !!view.paired;
  $('selection').hidden = !view.paired || !!view.session;
  $('add').disabled = state.opening || state.choices.length >= 8;
  $('share').disabled = state.opening || !state.choices.length;
  $('share').textContent = state.opening ? 'Connecting…' : 'Group and share';
  if (view.session || !view.paired) $('capture').checked = false;
  const list = JSON.stringify(state.choices);
  if (tabs !== list) {
    tabs = list;
    $('choices').replaceChildren(...state.choices.map(({ id, url }, index) => {
      const row = el('li');
      const remove = button('Remove', () => send({ op: 'remove', id }), 'hcb-quiet');
      remove.setAttribute('aria-label', 'Remove tab ' + (index + 1));
      row.append(el('span', (index + 1) + ' · ' + url), remove);
      return row;
    }));
  }
  monitor.update(view);
  editor.update(view);
  const messages = JSON.stringify(view.messages || []);
  if (chat === messages) return;
  chat = messages;
  const log = $('chat');
  log.hidden = !view.paired || !view.messages?.length;
  const nearEnd = log.scrollTop + log.clientHeight >= log.scrollHeight - 30;
  log.replaceChildren(...(view.messages || []).map(message => {
    const row = el('article', '', message.role === 'You' ? 'mine' : '');
    row.append(el('strong', message.role), el('p', message.text));
    return row;
  }));
  if (nearEnd) log.scrollTop = log.scrollHeight;
}
port.onMessage.addListener(message => {
  if (message.type === 'state') return render(message);
  if (message.error) $('error').textContent = message.error;
  waiting.get(message.request)?.(!message.error);
  waiting.delete(message.request);
});
port.onDisconnect.addListener(() => {
  for (const resolve of waiting.values()) resolve(false);
  waiting.clear();
  render({ view: {}, choices: [], trouble: 'Panel disconnected. Close other HCB panels and reopen from the toolbar.' });
  $('pair').querySelector('button').disabled = true;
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
$('add').addEventListener('click', () => send({ op: 'add' }));
$('share').addEventListener('click', () => send({ op: 'share', capture: $('capture').checked }));
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && view.session && !view.paused) {
    event.preventDefault();
    void send({ op: 'pause', session: view.session });
  }
});
