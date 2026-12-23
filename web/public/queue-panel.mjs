// Messages queued while a reply runs, shown as a bar above the message box.
// Collapsed it names the next message; open, it lists each one with a drag
// handle and a menu. The queue itself lives in Go (bridge_queue.go): every
// change here is a queue action, and the list redraws from the next state.
import { element } from './text.mjs';
import { icon } from './icons.mjs';

const IMAGE = /\.(png|jpe?g|gif|webp|heic|heif|avif|bmp|tiff?|svg)$/i;

export function queuedLabel(item) {
  const inputs = (item.inputs || []).map(name => IMAGE.test(name) ? '[Image]' : '[' + name + ']');
  return [...inputs, (item.text || '').trim()].filter(Boolean).join(' ');
}
export function queuedCount(count) { return count === 1 ? '1 message queued' : count + ' messages queued'; }

function interruptedNote(item) {
  if (!item.can_resume) return 'Interrupted · no safe checkpoint, so sending starts it again';
  if (item.needs === 'browser') return 'Paused · share its browser tabs again, then resume';
  if (item.needs === 'desktop') return 'Paused · allow computer access again, then resume';
  return 'Interrupted · can resume from its checkpoint';
}

function iconButton(name, label, className) {
  const node = element('button', undefined, className);
  node.type = 'button'; node.setAttribute('aria-label', label); node.title = label;
  node.append(icon(name));
  return node;
}

// act(item, action, extra) sends one queue action and resolves once Go accepts it.
export function queuePanel({ act }) {
  const root = element('div', undefined, 'queue-panel'); root.hidden = true;
  const bar = element('button', undefined, 'queue-bar'); bar.type = 'button'; bar.setAttribute('aria-expanded', 'false');
  const barCount = element('span', '', 'queue-count'), barNext = element('span', '', 'queue-next');
  const barChevron = icon('chevron-down'); barChevron.classList.add('queue-chevron');
  bar.append(barCount, barNext, barChevron);
  const card = element('div', undefined, 'queue-card'); card.hidden = true; card.id = 'queue-card-' + Math.random().toString(36).slice(2);
  bar.setAttribute('aria-controls', card.id);
  const head = element('button', undefined, 'queue-head'); head.type = 'button'; head.setAttribute('aria-expanded', 'true');
  const headCount = element('span', '', 'queue-count');
  const headChevron = icon('chevron-up'); headChevron.classList.add('queue-chevron');
  head.append(headCount, headChevron);
  const intro = element('p', 'Hot Cross Buns restarted. These messages wait for you: send, resume or remove each one, and the queue continues on its own.', 'queue-intro');
  const issue = element('p', '', 'queue-issue'); issue.hidden = true; issue.setAttribute('role', 'alert');
  const list = element('ol', undefined, 'queue-list');
  const foot = element('div', undefined, 'queue-foot');
  const clear = element('button', 'Clear all', 'queue-clear'); clear.type = 'button';
  foot.append(clear);
  card.append(head, intro, issue, list, foot);
  root.append(card, bar);

  let items = [], idle = false, open = false, busy = false, key = '', editing, menu, drag;

  function setOpen(value) {
    open = value;
    card.hidden = !open; bar.hidden = open;
    bar.setAttribute('aria-expanded', String(open));
    if (!open) closeMenu();
  }
  bar.addEventListener('click', () => { setOpen(true); head.focus(); });
  head.addEventListener('click', () => { setOpen(false); bar.focus(); });

  function fail(error) { issue.textContent = error?.message || String(error); issue.hidden = false; }
  async function perform(item, action, extra) {
    if (busy) return false;
    busy = true; issue.hidden = true; root.dataset.busy = 'true';
    try { await act(item, action, extra); return true; }
    catch (error) { fail(error); return false; }
    finally { busy = false; delete root.dataset.busy; }
  }

  function closeMenu() { menu?.remove(); menu = undefined; for (const node of list.querySelectorAll('.queue-more[aria-expanded]')) node.setAttribute('aria-expanded', 'false'); }
  function openMenu(item, index, trigger) {
    const same = menu?.dataset.item === item.id;
    closeMenu();
    if (same) return;
    menu = element('div', undefined, 'queue-menu'); menu.dataset.item = item.id; menu.setAttribute('role', 'menu');
    const entry = (label, run) => {
      const node = element('button', label); node.type = 'button'; node.setAttribute('role', 'menuitem');
      node.addEventListener('click', () => { closeMenu(); void run(); });
      menu.append(node);
    };
    entry('Edit', () => { editing = { id: item.id, text: item.text || '' }; draw(true); list.querySelector('.queue-edit')?.focus(); });
    if (item.can_resume && idle) entry('Resume from checkpoint', () => perform(item, 'resume'));
    if (idle) entry(item.interrupted ? 'Send again' : 'Send now', () => perform(item, 'run'));
    if (index > 0) entry('Move up', () => perform(item, 'earlier'));
    if (index + 1 < items.length) entry('Move down', () => perform(item, 'later'));
    entry('Remove', () => perform(item, 'remove'));
    // The menu hangs from the panel, not the row, so the scrolling list never clips it.
    const at = trigger.getBoundingClientRect(), frame = root.getBoundingClientRect();
    menu.style.top = Math.round(at.bottom - frame.top + 2) + 'px';
    root.append(menu); trigger.setAttribute('aria-expanded', 'true');
    menu.querySelector('button')?.focus();
    menu.addEventListener('keydown', event => {
      const entries = [...menu.querySelectorAll('button')], at = entries.indexOf(document.activeElement);
      if (event.key === 'Escape') { event.preventDefault(); closeMenu(); trigger.focus(); }
      else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
        event.preventDefault();
        entries[(at + (event.key === 'ArrowDown' ? 1 : -1) + entries.length) % entries.length]?.focus();
      }
    });
  }
  list.addEventListener('scroll', closeMenu, { passive: true });
  document.addEventListener('pointerdown', event => { if (menu && !menu.contains(event.target) && !event.target.closest?.('.queue-more')) closeMenu(); });

  function editor(item) {
    const row = element('li', undefined, 'queue-item queue-editing'); row.dataset.id = editing.id;
    const field = element('textarea', undefined, 'queue-edit'); field.value = editing.text; field.rows = 3;
    field.setAttribute('aria-label', 'Edit queued message');
    field.addEventListener('input', () => { editing.text = field.value; });
    const actions = element('div', undefined, 'queue-edit-actions');
    const cancel = element('button', 'Cancel', 'quiet'); cancel.type = 'button';
    const save = element('button', 'Save', 'send approval-primary'); save.type = 'button';
    cancel.addEventListener('click', () => { editing = undefined; draw(true); });
    const submit = async () => {
      if (!item) return;
      if (!field.value.trim()) { fail('Enter a message, or remove this one instead.'); return; }
      if (await perform(item, 'edit', { text: field.value })) { editing = undefined; draw(true); }
    };
    save.addEventListener('click', () => void submit());
    field.addEventListener('keydown', event => {
      if (event.key === 'Escape') { event.preventDefault(); cancel.click(); }
      else if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) { event.preventDefault(); void submit(); }
    });
    if (!item) { save.hidden = true; row.append(element('p', 'This message started before your edit was saved. Copy your text if you still need it.', 'queue-note')); }
    actions.append(cancel, save);
    row.prepend(field); row.append(actions);
    return row;
  }

  function row(item, index) {
    const node = element('li', undefined, 'queue-item'); node.dataset.id = item.id;
    const body = element('div', undefined, 'queue-body');
    body.append(element('span', queuedLabel(item), 'queue-text'));
    if (item.interrupted) body.append(element('span', interruptedNote(item), 'queue-note'));
    const handle = iconButton('menu', 'Reorder. Drag, or use the arrow keys', 'queue-handle');
    const more = iconButton('ellipsis', 'Message actions', 'queue-more'); more.setAttribute('aria-haspopup', 'menu');
    more.addEventListener('click', () => openMenu(item, index, more));
    handle.addEventListener('keydown', event => {
      if (event.key === 'ArrowUp' && index > 0) { event.preventDefault(); void perform(item, 'earlier'); }
      else if (event.key === 'ArrowDown' && index + 1 < items.length) { event.preventDefault(); void perform(item, 'later'); }
    });
    handle.addEventListener('pointerdown', event => startDrag(event, item, node));
    node.append(body, handle, more);
    return node;
  }

  // Dragging uses pointer events so a finger on a phone moves rows as a mouse does.
  function startDrag(event, item, node) {
    if (busy || items.length < 2 || event.button > 0) return;
    event.preventDefault();
    closeMenu();
    drag = { item, node, startY: event.clientY, target: undefined, placement: undefined };
    node.classList.add('queue-dragging');
    event.currentTarget.setPointerCapture?.(event.pointerId);
    const handle = event.currentTarget;
    const move = moved => {
      node.style.translate = '0 ' + (moved.clientY - drag.startY) + 'px';
      for (const other of list.querySelectorAll('.queue-item')) delete other.dataset.drop;
      const over = [...list.querySelectorAll('.queue-item')].find(other => {
        if (other === node) return false;
        const box = other.getBoundingClientRect();
        return moved.clientY >= box.top && moved.clientY <= box.bottom;
      });
      if (!over) { drag.target = undefined; return; }
      const box = over.getBoundingClientRect();
      drag.target = over.dataset.id; drag.placement = moved.clientY < box.top + box.height / 2 ? 'before' : 'after';
      over.dataset.drop = drag.placement;
    };
    const end = () => {
      handle.removeEventListener('pointermove', move); handle.removeEventListener('pointerup', end); handle.removeEventListener('pointercancel', end);
      node.classList.remove('queue-dragging'); node.style.translate = '';
      for (const other of list.querySelectorAll('.queue-item')) delete other.dataset.drop;
      const { target, placement } = drag; drag = undefined;
      if (target && target !== item.id) void perform(item, 'move', { target_id: target, placement });
      draw(true);
    };
    handle.addEventListener('pointermove', move); handle.addEventListener('pointerup', end); handle.addEventListener('pointercancel', end);
  }

  clear.addEventListener('click', async () => {
    // Go has no bulk removal; remove from the end so the next message to run
    // stays first until the very last step.
    for (const item of [...items].reverse()) if (!await perform(item, 'remove')) return;
  });

  function draw(force) {
    const next = JSON.stringify([items.map(item => [item.id, item.text, item.inputs, item.interrupted, item.can_resume, item.needs]), idle, editing?.id]);
    if (!force && (next === key || drag)) return;
    key = next;
    const menuFor = menu?.dataset.item;
    closeMenu();
    const rows = items.map((item, index) => editing?.id === item.id ? editor(item) : row(item, index));
    if (editing && !items.some(item => item.id === editing.id)) rows.push(editor());
    list.replaceChildren(...rows);
    const label = queuedCount(items.length);
    barCount.textContent = label; headCount.textContent = label;
    barNext.replaceChildren();
    if (items.length) barNext.append(element('span', 'Next: ', 'queue-next-label'), queuedLabel(items[0]));
    clear.hidden = !items.length;
    const remembered = menuFor && items.findIndex(item => item.id === menuFor);
    if (remembered >= 0 && open) openMenu(items[remembered], remembered, list.querySelector(`[data-id="${CSS.escape(menuFor)}"] .queue-more`));
  }

  function render(queue = [], { idle: nowIdle = false, recovered = false } = {}) {
    items = queue; idle = nowIdle;
    intro.hidden = !recovered;
    root.hidden = !items.length && !editing;
    if (!items.length && !editing) { setOpen(false); issue.hidden = true; }
    draw(false);
    if (editing) setOpen(true);
  }

  return { element: root, render, get open() { return open; }, setOpen };
}
