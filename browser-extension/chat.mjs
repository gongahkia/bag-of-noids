import { el, skillQuestion } from './activity.mjs';
import { shortcuts } from './shortcuts.mjs';

// A small text-only subset. Links, images and markup are never loaded from
// a reply or a page, even if a model repeats instructions from the web.
function messageText(node, text) {
  let code;
  for (const line of text.split('\n')) {
    if (/^\s*```/.test(line)) {
      if (code) code = null;
      else { code = el('pre'); node.append(code); }
      continue;
    }
    if (code) { code.append(document.createTextNode(line + '\n')); continue; }
    if (!line.trim()) continue;
    const heading = /^#{1,6}\s+/.test(line);
    const part = el(heading ? 'strong' : 'p');
    const visible = line.replace(/^#{1,6}\s+/, '').replace(/^\s*[-*]\s+/, '• ');
    for (const piece of visible.split(/(\*\*[^*]+\*\*|`[^`]+`)/g)) {
      if (piece.startsWith('**') && piece.endsWith('**') && piece.length > 4) part.append(el('strong', piece.slice(2, -2)));
      else if (piece.startsWith('`') && piece.endsWith('`') && piece.length > 2) part.append(el('code', piece.slice(1, -1)));
      else part.append(document.createTextNode(piece));
    }
    node.append(part);
  }
}

function bubble(message) {
  const row = el('article', '', message.role === 'You' ? 'mine' : '');
  const name = message.role === 'HCB' ? 'Hot Cross Buns' : message.role;
  row.setAttribute('aria-label', name);
  if (Date.parse(message.at)) {
    row.title = name + ' · ' + new Date(message.at).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });
  }
  if (message.role === 'Update') row.append(el('div', name, 'meta'));
  if (message.role === 'You') row.append(el('p', message.text));
  else messageText(row, message.text);
  return row;
}

export function conversation(send) {
  const get = id => document.getElementById(id);
  const chat = get('chat'), messages = get('messages'), live = get('live'), older = get('older'), latest = get('latest');
  let since = 0, ticker;
  const elapsed = () => { const s = Math.max(0, Math.round((Date.now() - since) / 1000)); return s < 60 ? s + 's' : Math.floor(s / 60) + 'm ' + (s % 60) + 's'; };
  const show = text => { if (text !== live.textContent) live.textContent = text; };
  const offer = skillQuestion((id, approved) => send({ op: 'skill-answer', id, approved }));
  live.after(offer.root);
  let last, following = true;
  let rows = new Map();
  const end = () => { chat.scrollTop = chat.scrollHeight; latest.hidden = following = true; };
  latest.addEventListener('click', end);
  chat.addEventListener('scroll', () => {
    following = chat.scrollTop + chat.clientHeight >= chat.scrollHeight - 42;
    latest.hidden = following;
  });
  new ResizeObserver(() => { if (following) end(); }).observe(chat);
  older.addEventListener('click', async () => {
    older.disabled = true;
    await send({ op: 'older' });
    older.disabled = false;
  });

  return view => {
    get('conversation').textContent = view.title || '';
    chat.hidden = !view.paired;
    const value = JSON.stringify(view.messages || []);
    const changed = last !== value;
    // Retain the visible row when more history comes in or an old turn
    // drops out of the window. Unchanged rows should not be re-announced.
    const top = chat.getBoundingClientRect().top;
    const anchor = changed && !following && [...rows.values()].find(row => row.getBoundingClientRect().bottom >= top);
    const offset = anchor && anchor.getBoundingClientRect().top;
    older.hidden = !view.more;
    if (changed) {
      last = value;
      const next = new Map();
      for (const message of view.messages || []) {
        const key = JSON.stringify(message);
        next.set(key, rows.get(key) || bubble(message));
      }
      for (const [key, row] of rows) if (!next.has(key)) row.remove();
      if (view.paired && !next.size) {
        next.set('welcome', el('p', 'This chat is connected to Hot Cross Buns. Ask a question here or share a tab to work on a page.', 'welcome'));
      }
      let cursor = messages.firstChild;
      for (const row of next.values()) {
        if (row !== cursor) messages.insertBefore(row, cursor);
        cursor = row.nextSibling;
      }
      rows = next;
    }
    offer.update(view.skillQuestion);
    // Like the main chat: a breathing mark and a running time while HCB works,
    // then the reply streams in behind a breathing caret.
    const working = !view.skillQuestion && !view.stream && view.chatBusy && !view.review && !view.otherReview;
    if (working && !since) since = Date.now();
    if (!working) since = 0;
    clearInterval(ticker);
    if (working) ticker = setInterval(() => show('Working · ' + elapsed()), 1000);
    show(view.skillQuestion ? '' : view.stream || (working ? 'Working · ' + elapsed() : ''));
    live.dataset.state = working ? 'working' : view.stream ? 'streaming' : '';
    if (!view.paired) { last = undefined; latest.hidden = following = true; }
    else if (following) end();
    else if (anchor?.isConnected) chat.scrollTop += anchor.getBoundingClientRect().top - offset;
  };
}

// A shortcut fetches a reviewed skill. Earlier requests are unsaved chat text.
export function earlierRequests(input, draft, send, redraw) {
  const saved = shortcuts(input, draft, send, redraw);
  const tray = el('div', '', 'earlier'), hint = el('p'), list = el('div');
  list.id = 'earlier-requests';
  list.setAttribute('role', 'listbox');
  list.addEventListener('keydown', event => {
    if (event.isComposing || event.ctrlKey || event.metaKey || event.altKey) return;
    if (event.key === 'Enter' && event.repeat) return event.preventDefault();
    if (event.key === 'Home' && items.length) select(0);
    else if (event.key === 'End' && items.length) select(items.length - 1);
    else if (!handle(event.key)) return;
    event.preventDefault();
  });
  hint.setAttribute('role', 'status');
  input.title = 'Type / for saved skills and earlier requests, then a space to filter';
  input.setAttribute('aria-description', input.title + '. Use the arrow keys and Enter to edit.');
  input.setAttribute('aria-autocomplete', 'list');
  input.setAttribute('aria-controls', list.id);
  tray.append(hint, list);
  input.before(tray);

  let items = [], index = 0;
  function select(i) {
    index = i;
    const current = list.children[i];
    Array.from(list.children).forEach(row => row.setAttribute('aria-selected', String(row === current)));
    for (const owner of [input, list]) {
      if (current) owner.setAttribute('aria-activedescendant', current.id);
      else owner.removeAttribute('aria-activedescendant');
    }
    current?.scrollIntoView({ block: 'nearest' });
  }
  function update(view) {
    // Leave slash commands and absolute paths available as ordinary messages.
    tray.hidden = !view.paired || !!view.skillQuestion || input.value !== '/' && !input.value.startsWith('/ ');
    const filter = input.value.slice(1).trim().toLowerCase();
    const { rows, loading, error } = saved.update(view, !tray.hidden);
    const next = [];
    if (!tray.hidden && !loading) {
      for (const row of rows) {
        if (row.name.toLowerCase().includes(filter)) next.push(row);
      }
      const seen = new Set();
      for (const entry of (view.messages || []).toReversed()) {
        if (entry.role === 'You' && entry.reusable && entry.text !== '/' && !entry.text.startsWith('/ ') &&
            !seen.has(entry.text) && entry.text.toLowerCase().includes(filter)) {
          next.push({ text: entry.text });
          seen.add(entry.text);
        }
        if (seen.size === 8) break;
      }
    }
    const title = rows.length ? 'Skills and earlier requests' : 'Earlier requests';
    if (list.getAttribute('aria-label') !== title) list.setAttribute('aria-label', title);
    const label = loading ? 'Checking Memory…' : error || (next.length ?
      title + ' · Space to search' : 'No matching requests · Esc to cancel');
    if (label !== hint.textContent) hint.textContent = label;
    if (next.length !== items.length || next.some((row, i) => row.id !== items[i].id || row.name !== items[i].name || row.revision !== items[i].revision || row.text !== items[i].text)) {
      items = next;
      list.tabIndex = items.length ? 0 : -1;
      list.replaceChildren(...items.map((item, i) => {
        const row = el('div');
        if (item.name) row.append(el('strong', item.name), item.legacy ? ' · Old draft' : ' · Skill');
        else row.append(item.text);
        row.setAttribute('role', 'option');
        row.id = list.id + '-' + i;
        row.addEventListener('click', () => choose(item));
        return row;
      }));
      select(0);
    }
    return !tray.hidden;
  }
  function choose(item) {
    if (item.id) void saved.insert(item);
    else draft(item.text);
  }
  function handle(key) {
    if (tray.hidden) return false;
    if (key === 'Escape') draft('');
    else if (key === 'Enter') { if (items.length) choose(items[index]); }
    else if (items.length && key === 'ArrowDown') select((index + 1) % items.length);
    else if (items.length && key === 'ArrowUp') select((index + items.length - 1) % items.length);
    else return false;
    return true;
  }
  return { update, handle };
}
