// Pages and buttons that plugins add (web/plugin-screens.mjs). A plugin sends
// data that names these components; everything here is drawn by the app, so a
// plugin's page looks like Settings and can't bring its own HTML, styles or
// scripts. The list of components is fixed: see docs/PLUGIN-SCREENS.md.
import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { card, cardBody } from './card.mjs';
import { settingsSection, settingsRow, rowAction, rowSelect, rowSwitch, statusDot } from './settings-list.mjs';

const STATUS = { on: ['On', 'on'], off: ['Off', 'off'], warn: ['Needs a look', 'paused'] };

function fieldRow(item, send) {
  const input = element('input', undefined, 'plugin-field');
  input.type = 'text'; input.maxLength = 2000; input.value = item.value || ''; input.placeholder = item.hint || '';
  input.setAttribute('aria-label', item.title);
  const save = () => { if (input.value !== (item.value || '')) { item.value = input.value; send('change', item.id, input.value); } };
  input.addEventListener('change', save);
  input.addEventListener('keydown', event => { if (event.key === 'Enter') { event.preventDefault(); save(); } });
  return settingsRow({ title: item.title, detail: item.detail, trail: input });
}

function buttonRow(item, send) {
  const tone = item.tone === 'danger' ? 'danger' : 'link';
  const press = () => send('press', item.id);
  const row = settingsRow({ glyph: item.icon, title: item.title, detail: item.detail, tone, run: () => {
    if (!item.confirm) return press();
    // Asked in place, in the row itself.
    const ask = settingsRow({ glyph: item.icon, title: item.confirm });
    const cancel = rowAction('Cancel', 'Cancel', () => { ask.replaceWith(row); row.focus(); });
    ask.append(cancel, rowAction(item.title, item.title, () => { ask.replaceWith(row); press(); }, item.tone));
    row.replaceWith(ask); cancel.focus();
  } });
  return row;
}

const draw = {
  text: item => { const node = cardBody(item.body); node.classList.add('plugin-text'); return node; },
  row: item => {
    const row = settingsRow({ glyph: item.icon, title: item.title, detail: item.detail, trail: item.value,
      ...(item.tone === 'danger' ? { tone: 'danger' } : {}) });
    if (item.tone === 'done') row.classList.add('plugin-done');
    if (STATUS[item.status]) row.append(statusDot(...STATUS[item.status]));
    return row;
  },
  button: buttonRow,
  switch: (item, send) => settingsRow({ glyph: item.icon, title: item.title, detail: item.detail, trail: rowSwitch(item.title, item.on, on => send('change', item.id, on)) }),
  choice: (item, send) => settingsRow({ glyph: item.icon, title: item.title, detail: item.detail,
    trail: rowSelect(item.title, item.choices.map(choice => [choice, choice]), item.value, value => send('change', item.id, value)) }),
  field: fieldRow,
  card: item => card({ title: item.title, body: [item.detail, item.body].filter(Boolean).join('\n\n') }),
  progress: item => {
    const bar = element('progress', undefined, 'plugin-progress'); bar.max = 1; bar.value = item.amount;
    bar.setAttribute('aria-label', item.title);
    const row = settingsRow({ title: item.title, detail: item.detail, trail: Math.round(item.amount * 100) + '%' });
    row.querySelector('.settings-text').append(bar);
    return row;
  },
  table: item => {
    const wrap = element('div', undefined, 'plugin-table'), table = element('table'), head = element('tr');
    for (const name of item.columns) { const cell = element('th', name); cell.scope = 'col'; head.append(cell); }
    const top = element('thead'), body = element('tbody'); top.append(head);
    for (const cells of item.rows) { const row = element('tr'); for (const cell of cells) row.append(element('td', cell)); body.append(row); }
    table.append(top, body); wrap.append(table); return wrap;
  },
};

// Cards and text stand on their own; everything else sits in a grouped list.
const LOOSE = new Set(['text', 'card']);

export function drawPage(page, send) {
  const root = element('div', undefined, 'plugin-page');
  if (page.note) root.append(cardBody(page.note));
  for (const section of page.sections) {
    if (section.title) root.append(element('h3', section.title));
    let group;
    for (const item of section.items) {
      if (!Object.hasOwn(draw, item.type)) continue; // the backend refuses unknown types
      const node = draw[item.type](item, send);
      if (item.id) for (const control of node.matches('button') ? [node] : node.querySelectorAll('input,select')) control.dataset.item = item.id;
      if (LOOSE.has(item.type)) { group = undefined; root.append(node); }
      else { group ??= settingsSection(root); group.append(node); }
    }
    if (section.note) root.append(element('p', section.note, 'settings-note'));
  }
  return root;
}

export function pluginScreens({ request, openDetail, menu, composer, readDraft, writeDraft, changed = () => {}, closeMenu = () => {}, look = () => {} }) {
  let entries = [], reading = false, again = false, shown;
  // One quiet line above the message box for what a button said, with Undo
  // when it rewrote the draft.
  const notice = element('div', undefined, 'plugin-notice'); notice.hidden = true; notice.setAttribute('role', 'status');
  let noticeTimer;
  function say(message, undo) {
    clearTimeout(noticeTimer);
    notice.replaceChildren(element('span', message)); notice.hidden = !message;
    if (undo) notice.append(rowAction('Undo', 'Undo the change to your message', () => { undo(); notice.hidden = true; }));
    noticeTimer = setTimeout(() => { notice.hidden = true; }, undo ? 20000 : 8000);
  }

  // Shows an answer: a page in the panel, a new draft, or one line.
  function answer(entry, value, view) {
    if (value.page) {
      if (view) view.show(value.page); else open(entry, value.page);
    }
    let undo;
    if (typeof value.draft === 'string') {
      const before = readDraft();
      if (writeDraft(value.draft)) undo = () => writeDraft(before);
    }
    const message = value.message || (undo ? entry.title + ' changed your message.' : '');
    if (message) { if (view?.live()) view.say(message); else say(message, undo); }
    changed();
  }

  function open(entry, first) {
    const root = element('section', undefined, 'settings-view plugin-view');
    const status = element('p', '', 'hint plugin-status'); status.setAttribute('role', 'status');
    const body = element('div');
    root.append(body, status, element('p', 'From the ' + entry.plugin_name + ' plugin', 'settings-note'));
    let turn = 0;
    // Leaving a field saves it, often because a button is being clicked: a
    // redraw between press and release would swallow that click.
    let held, waiting;
    root.addEventListener('pointerdown', () => { held = true; });
    const released = () => { setTimeout(() => { held = false; const next = waiting; waiting = undefined; if (next) view.show(next); }, 0); if (!root.isConnected) stop(); };
    const stop = () => { for (const name of ['pointerup', 'pointercancel']) window.removeEventListener(name, released, true); };
    for (const name of ['pointerup', 'pointercancel']) window.addEventListener(name, released, true);
    const view = shown = {
      live: () => root.isConnected,
      say: text => { status.textContent = text; },
      show(page) {
        if (held) { waiting = page; return; }
        const active = root.contains(document.activeElement) ? document.activeElement : undefined, item = active?.dataset.item;
        // Someone may be typing in another field while an answer arrives.
        const typed = active?.matches('.plugin-field') ? { value: active.value, start: active.selectionStart, end: active.selectionEnd } : undefined;
        body.replaceChildren(drawPage(page, send));
        const next = item && [...body.querySelectorAll('[data-item]')].find(node => node.dataset.item === item);
        if (next && typed && next.matches('.plugin-field')) { next.value = typed.value; next.focus({ preventScroll: true }); next.setSelectionRange(typed.start, typed.end); }
        else next?.focus({ preventScroll: true });
      },
    };
    async function send(event, item, value) {
      const mine = ++turn; waiting = undefined; status.textContent = ''; root.setAttribute('aria-busy', 'true');
      try {
        const result = await request({ action: 'press', plugin: entry.plugin, hash: entry.hash, kind: entry.kind, name: entry.name, event, item, value,
          ...(entry.kind === 'button' ? { [entry.place === 'reply' ? 'reply' : 'draft']: entry.given || '' } : {}) });
        // A later press has its own, newer answer.
        if (mine === turn && view === shown && root.isConnected) answer(entry, result, view);
      } catch (error) {
        if (mine !== turn || !root.isConnected) return;
        status.textContent = error.message;
        if (event !== 'open') void refresh();
      } finally { if (mine === turn) root.removeAttribute('aria-busy'); }
    }
    openDetail(entry.title, root);
    if (first) view.show(first);
    else { body.append(element('p', 'Opening…', 'hint')); void send('open').then(() => { if (body.firstElementChild?.textContent === 'Opening…') body.replaceChildren(); }); }
  }

  async function press(entry, given, button) {
    if (button) button.disabled = true;
    say(entry.title + '…');
    try {
      const result = await request({ action: 'press', plugin: entry.plugin, hash: entry.hash, kind: 'button', name: entry.name, event: 'press', [entry.place === 'reply' ? 'reply' : 'draft']: given });
      // The person kept typing: their words win over the plugin's.
      if (typeof result.draft === 'string' && entry.place === 'composer' && readDraft() !== given) { delete result.draft; result.message = 'You changed your message, so ' + entry.title + ' left it alone.'; }
      say('');
      answer({ ...entry, given }, result);
    } catch (error) { say(error.message); void refresh(); }
    finally { if (button) button.disabled = false; }
  }

  function iconButton(entry, given) {
    const node = element('button', undefined, 'quiet icon-button plugin-button');
    node.type = 'button'; node.title = entry.title; node.setAttribute('aria-label', entry.title); node.append(icon(entry.icon));
    node.addEventListener('click', () => void press(entry, given(), node));
    return node;
  }

  function place() {
    for (const node of [...menu.querySelectorAll('.plugin-page-link'), ...composer.querySelectorAll('.plugin-button')]) node.remove();
    for (const entry of entries.filter(entry => entry.kind === 'page')) {
      const node = element('button', undefined, 'quiet plugin-page-link'); node.type = 'button'; node.append(icon(entry.icon), entry.title);
      if (entry.description) node.title = entry.description;
      node.addEventListener('click', () => { closeMenu(); open(entry); });
      menu.append(node);
    }
    // Two fit beside the attach button; the rest stay in the command palette.
    const before = composer.querySelector('.compose-trailing');
    for (const entry of entries.filter(entry => entry.place === 'composer').slice(0, 2)) before.before(iconButton(entry, readDraft));
  }

  async function refresh() {
    if (reading) { again = true; return; }
    reading = true;
    try {
      const listed = await request({ action: 'list' }), next = listed.entries || [];
      look(listed.window);
      if (JSON.stringify(next) !== JSON.stringify(entries)) { entries = next; place(); changed(); }
    } catch { /* an unreadable list leaves the last one in place */ }
    finally { reading = false; if (again) { again = false; void refresh(); } }
  }

  return {
    notice, refresh,
    key: () => entries.filter(entry => entry.place === 'reply').map(entry => entry.plugin + entry.name + entry.hash).join(' '),
    replyButtons: read => entries.filter(entry => entry.place === 'reply').map(entry => iconButton(entry, read)),
    commands: () => entries.filter(entry => entry.place !== 'reply').map(entry => ({ label: entry.title, group: entry.plugin_name,
      action: () => entry.kind === 'page' ? open(entry) : void press(entry, readDraft()) })),
  };
}
