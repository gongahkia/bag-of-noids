import { el } from './activity.mjs';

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
  const byline = el('div', name, 'byline');
  if (Date.parse(message.at)) {
    const time = el('time', new Date(message.at).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }));
    time.dateTime = message.at;
    byline.append(time);
  }
  row.append(byline);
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
