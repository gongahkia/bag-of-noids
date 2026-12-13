import { safeText } from './private-text.mjs';

const limit = 16;
const visible = value => typeof value === 'string' && value.trim() && !/\p{Bidi_Control}/u.test(value) && value === safeText(value);
const valid = entry => visible(entry?.name) && entry.name.length <= 48 && !/[\r\n]/.test(entry.name) &&
  visible(entry.text) && entry.text !== '/' && !entry.text.startsWith('/ ');

// Only an explicit save writes to the extension's own origin. The local app
// supplies a namespace, never the contents of a shortcut or a storage path.
export function shortcuts(input, draft) {
  const byID = id => document.getElementById('shortcut-' + id);
  const open = document.getElementById('shortcuts');
  const dialog = byID('editor'), form = dialog.querySelector('form');
  const problem = form.querySelector('[role=alert]'), save = form.querySelector('[type=submit]');
  const select = byID('select'), name = byID('name'), text = byID('text'), remove = byID('delete');
  input.form.querySelector('[type=submit]').before(open);
  let key, items = [], broken = false, confirming = false;

  function read() {
    items = [];
    broken = false;
    if (!key) return;
    try {
      const raw = localStorage.getItem(key);
      if (raw === null) return;
      const rows = JSON.parse(raw);
      if (!Array.isArray(rows) || rows.length > limit || !rows.every(valid)) throw new Error();
      items = rows;
    } catch { broken = true; }
  }
  function close() {
    dialog.close();
    name.value = text.value = problem.textContent = '';
    select.replaceChildren();
  }
  function edit() {
    const item = items[select.selectedIndex - 1];
    confirming = false;
    name.value = item?.name || '';
    text.value = item?.text || (input.value === '/' || input.value.startsWith('/ ') ? '' : input.value);
    save.disabled = broken;
    remove.hidden = !item && !broken;
    remove.textContent = broken ? 'Reset shortcuts' : 'Delete';
    problem.textContent = broken ? 'Saved shortcuts are unreadable. Reset only to discard them for this chat.' : '';
  }
  function write(next) {
    try {
      if (next.length) localStorage.setItem(key, JSON.stringify(next));
      else localStorage.removeItem(key);
    } catch {
      problem.textContent = 'This browser could not update shortcuts. Check local storage.';
      return;
    }
    items = next;
    broken = false;
    close();
    draft(input.value);
  }
  open.addEventListener('click', () => {
    read();
    draft(input.value);
    select.replaceChildren(new Option('New shortcut'), ...items.map(item => new Option(item.name)));
    edit();
    dialog.showModal();
    name.focus();
  });
  byID('close').addEventListener('click', close);
  dialog.addEventListener('keydown', event => {
    // Also let Escape reach the global browser takeover handler.
    if (event.key === 'Escape') { event.preventDefault(); close(); }
  });
  dialog.addEventListener('cancel', close);
  select.addEventListener('change', edit);
  form.addEventListener('input', () => {
    if (confirming) {
      confirming = false;
      remove.textContent = broken ? 'Reset shortcuts' : 'Delete';
    }
  });
  remove.addEventListener('click', () => {
    if (!key || !dialog.open) return;
    if (!confirming) {
      confirming = true;
      remove.textContent = 'Confirm delete';
      return;
    }
    write(items.filter((_, i) => i !== select.selectedIndex - 1));
  });
  form.addEventListener('submit', event => {
    event.preventDefault();
    if (!key || broken || !dialog.open) return;
    const item = { name: name.value.trim(), text: text.value.trim() };
    const rest = items.filter((_, i) => i !== select.selectedIndex - 1);
    if (!valid(item)) problem.textContent = 'Use plain text. Remove sensitive fields, private links and slash searches.';
    else if (rest.some(other => other.name.toLowerCase() === item.name.toLowerCase())) problem.textContent = 'Choose a different name.';
    else if (rest.length >= limit) problem.textContent = 'Remove a shortcut to save another.';
    else write([item, ...rest]);
  });

  return view => {
    const scope = view.paired && /^[a-f0-9]{64}$/.test(view.shortcutScope) ? 'hcb-shortcuts-' + view.shortcutScope : undefined;
    if (scope !== key) {
      close();
      key = scope;
      read();
    }
    open.hidden = !key;
    open.disabled = !!(view.running || view.chatBusy || view.review || view.otherReview || view.pausing || view.resuming);
    if (open.disabled && dialog.open) close();
    return items;
  };
}
