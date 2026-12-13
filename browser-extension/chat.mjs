import { el } from './activity.mjs';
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
    const current = view.stream || (view.chatBusy && !view.review && !view.otherReview ? 'Working…' : '');
    if (current !== live.textContent) live.textContent = current;
    if (!view.paired) { last = undefined; latest.hidden = following = true; }
    else if (following) end();
    else if (anchor?.isConnected) chat.scrollTop += anchor.getBoundingClientRect().top - offset;
  };
}

// Owner-saved shortcuts and earlier requests only fill an editable draft.
export function earlierRequests(input, draft) {
  const saved = shortcuts(input, draft);
  const tray = el('div', '', 'earlier'), hint = el('p'), list = el('div');
  list.id = 'earlier-requests';
  list.setAttribute('role', 'listbox');
  list.setAttribute('aria-label', 'Earlier requests');
  hint.setAttribute('role', 'status');
  input.title = 'Type / for shortcuts and earlier requests, then a space to filter';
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
    if (!current) return input.removeAttribute('aria-activedescendant');
    input.setAttribute('aria-activedescendant', current.id);
    current.scrollIntoView({ block: 'nearest' });
  }
  function update(view) {
    const shortcuts = saved(view);
    // Leave slash commands and absolute paths available as ordinary messages.
    tray.hidden = !view.paired || input.value !== '/' && !input.value.startsWith('/ ');
    const filter = input.value.slice(1).trim().toLowerCase();
    const matches = new Map();
    if (!tray.hidden) {
      for (const { name, text } of shortcuts) {
        if ([name, text].some(value => value.toLowerCase().includes(filter))) matches.set(text, name);
      }
      const count = matches.size;
      for (const entry of (view.messages || []).toReversed()) {
        if (entry.role === 'You' && entry.reusable && entry.text !== '/' && !entry.text.startsWith('/ ') &&
            !matches.has(entry.text) && entry.text.toLowerCase().includes(filter)) matches.set(entry.text, '');
        if (matches.size === count + 8) break;
      }
    }
    const next = [...matches];
    const label = next.length ? (shortcuts.length ? 'Shortcuts and earlier requests' : 'Earlier requests') + ' · Space to search' : 'No matching requests · Esc to cancel';
    if (label !== hint.textContent) hint.textContent = label;
    if (next.length !== items.length || next.some(([text, name], i) => text !== items[i][0] || name !== items[i][1])) {
      items = next;
      list.replaceChildren(...items.map(([text, name], i) => {
        const row = el('div');
        if (name) row.append(el('strong', name), ' · ');
        row.append(text);
        row.setAttribute('role', 'option');
        row.id = list.id + '-' + i;
        row.addEventListener('click', () => draft(text));
        return row;
      }));
      select(0);
    }
    return !tray.hidden;
  }
  function handle(key) {
    if (tray.hidden) return false;
    if (key === 'Escape') draft('');
    else if (key === 'Enter') { if (items.length) draft(items[index][0]); }
    else if (items.length && key === 'ArrowDown') select((index + 1) % items.length);
    else if (items.length && key === 'ArrowUp') select((index + items.length - 1) % items.length);
    else return false;
    return true;
  }
  return { update, handle };
}
