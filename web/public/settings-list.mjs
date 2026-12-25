// Grouped settings lists: a grey heading over a rounded card of rows, with
// helper text under the card. Each row has a noid, a title over a grey
// line, and a value, chevron, menu or text action at the end.
import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { pageNoid } from './page-noids.mjs';

// A heading, a card holding `rows`, and an optional note under the card.
// Returns the card so callers can add rows later.
export function settingsSection(parent, title, rows = [], note) {
  if (title) parent.append(element('h3', title));
  const card = element('div', undefined, 'settings-group');
  card.append(...rows.filter(Boolean));
  parent.append(card);
  if (note) parent.append(typeof note === 'string' ? element('p', note, 'settings-note') : note);
  return card;
}

// One row. With `run` the whole row is a button; without it, the row only
// shows a setting and its `trail` holds the control.
// `noid` names one from page-noids.mjs; a plugin's own rows give a `glyph` instead.
// tone: 'link' draws the title as a text action, 'danger' as a red one.
export function settingsRow({ noid, glyph, mark, title, detail, trail, tone, run, label }) {
  const row = element(run ? 'button' : 'div', undefined, 'view-link settings-row' + (tone ? ' settings-row-' + tone : '') + (run ? '' : ' settings-static'));
  if (run) { row.type = 'button'; row.addEventListener('click', run); }
  if (label) row.dataset.label = label;
  if (mark) row.append(mark);
  else if (noid) row.append(pageNoid(noid));
  else if (glyph) row.append(icon(glyph));
  const text = element('span', undefined, 'settings-text');
  text.append(element('strong', title));
  if (detail != null && detail !== '') text.append(typeof detail === 'string' ? element('small', detail) : detail);
  row.append(text);
  const end = trail === undefined ? (run && !tone ? 'chevron' : null) : trail;
  if (end === 'chevron') row.append(icon('chevron-right'));
  else if (typeof end === 'string') row.append(element('span', end, 'settings-value'));
  else if (end) row.append(end);
  return row;
}

// A text action at the end of a row, such as Revoke or Turn on.
export function rowAction(text, label, run, tone) {
  const node = element('button', text, 'settings-action' + (tone === 'danger' ? ' settings-action-danger' : ''));
  node.type = 'button';
  if (label && label !== text) node.setAttribute('aria-label', label);
  node.addEventListener('click', event => { event.stopPropagation(); run(); });
  return node;
}

// A compact menu at the end of a row, such as "Ask ⌄" or "Allow ⌄".
export function rowSelect(label, options, value, change) {
  const select = element('select', undefined, 'settings-select');
  select.setAttribute('aria-label', label);
  for (const [key, text] of options) { const option = element('option', text); option.value = key; select.append(option); }
  select.value = value;
  select.addEventListener('change', () => change(select.value));
  return select;
}

// An on/off switch at the end of a row. It shows the new state at once; the
// page is drawn again with the saved one.
export function rowSwitch(label, on, change) {
  const input = element('input', undefined, 'switch');
  input.type = 'checkbox'; input.checked = on;
  input.setAttribute('role', 'switch'); input.setAttribute('aria-label', label);
  input.addEventListener('change', () => change(input.checked));
  return input;
}

// "● Active" and similar states.
export function statusDot(text, tone = 'on') {
  const node = element('small', undefined, 'settings-status settings-status-' + tone);
  node.append(element('span', undefined, 'settings-dot'), text);
  return node;
}

// "30m ago", "3d ago" for a past time; '' when unknown.
export function ago(value, now = Date.now()) {
  const time = Date.parse(value);
  if (!Number.isFinite(time)) return '';
  const minutes = Math.max(0, Math.round((now - time) / 60000));
  if (minutes < 1) return 'Just now';
  if (minutes < 60) return minutes + 'm ago';
  if (minutes < 1440) return Math.round(minutes / 60) + 'h ago';
  const days = Math.round(minutes / 1440);
  return days < 30 ? days + 'd ago' : new Date(time).toLocaleDateString();
}
