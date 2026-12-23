import { animateSurfaceHeight } from './surface-motion.mjs';
import { element } from './text.mjs';
import { icon } from './icons.mjs';

export function scheduledPane({ request, events, background, description = '' }) {
  const root = element('aside', undefined, 'task-inspector scheduled-pane'); root.id = 'scheduled-tasks';
  root.setAttribute('popover', 'auto'); root.setAttribute('aria-labelledby', 'scheduled-title');
  const trigger = element('button', undefined, 'quiet icon-button'); trigger.type = 'button'; trigger.append(icon('clock'));
  trigger.setAttribute('popovertarget', root.id);
  trigger.setAttribute('aria-label', 'Scheduled tasks'); trigger.title = 'Scheduled tasks';
  const header = element('div', undefined, 'section-head'), title = element('h2', 'Scheduled tasks'); title.id = 'scheduled-title';
  const close = element('button', undefined, 'quiet icon-button'); close.type = 'button'; close.append(icon('close'));
  close.setAttribute('aria-label', 'Close scheduled tasks'); close.setAttribute('popovertarget', root.id); close.setAttribute('popovertargetaction', 'hide'); header.append(title, close);
  const note = element('p', description, 'hint'); note.hidden = !description;
  const error = element('p', undefined, 'issue'); error.setAttribute('role', 'alert'); error.hidden = true;
  const health = element('p', undefined, 'hint'), list = element('div'), actions = element('div', undefined, 'task-links');
  const refresh = button('Refresh', () => void perform({ action: 'refresh' })); actions.append(refresh);
  const dismiss = () => root.hidePopover();
  if (background) actions.prepend(button('Background checks & start at login', () => { dismiss(); return background(); }));
  root.append(header);
  root.append(note, error, health, list, actions);
  let busy = false, fingerprint = '';
  function button(text, action) { const node = element('button', text, 'quiet'); node.type = 'button'; node.addEventListener('click', () => void action()); return node; }
  async function perform(value) {
    if (busy) return;
    busy = true; error.hidden = true; refresh.disabled = true;
    try { update(await request(value)); if (['inspect', 'edit'].includes(value.action)) dismiss(); }
    catch (issue) { error.textContent = issue.message; error.hidden = false; }
    finally { busy = false; refresh.disabled = false; }
  }
  function update(value = {}) {
    trigger.hidden=!(value.entries?.length);
    const next = JSON.stringify(value); if (next === fingerprint) return; fingerprint = next;
    health.textContent = value.issue || (value.running === false ? 'Background checks are stopped. Checks need this computer awake and the local service running.' : ''); health.hidden = !health.textContent;
    const expanded = new Set([...list.children].filter(row => row.open).map(row => row.dataset.taskId));
    list.replaceChildren();
    for (const task of value.entries || []) {
      const row = element('details', undefined, 'task-item'), head = element('summary'), heading = element('span', undefined, 'task-heading');
      let due = '';
      const slot = task.next_due || task.offline_slot;
      if (slot && task.enabled) {
        try { due = new Date(slot).toLocaleString(undefined, { timeZone: task.timezone || undefined, month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }); } catch { due = slot; }
      }
      const timing = due && [task.catch_up || task.late ? 'Overdue' : task.state === 'offline' ? 'Scheduled while offline' : 'Next', due, task.timezone].filter(Boolean).join(' · ');
      heading.append(element('span', task.title, 'task-name'), element('span', task.enabled ? timing || task.state || 'Scheduled' : 'Paused', 'task-status'));
      row.dataset.taskId = task.id; row.open = expanded.has(task.id);
      const chevron = icon('chevron-right'); chevron.classList.add('disclosure-icon');
      head.append(heading, chevron); row.append(head);
      row.append(element('p',task.watch_url?'Web page watch':task.kind==='event'?'Event-triggered task':task.kind==='once'?'One-time task':'Recurring task','hint'));
      if (task.watch_url) row.append(element('p', task.watch_url, 'hint'));
      if (task.catch_up) row.append(element('p', 'One catch-up run is due when background checks resume.', 'hint'));
      else if (task.late) row.append(element('p', 'This run is due. The scheduler has yet to start it.', 'hint'));
      if (task.state === 'offline' && !task.catch_up && task.missed) row.append(element('p', task.missed === 'run_once' ? 'Noids catches up once if it misses a run.' : 'Noids skips runs missed while offline.', 'hint'));
      if (task.outcome) row.append(element('p', task.outcome, 'hint'));
      row.append(element('p', task.timing || 'Recurring task · ' + task.timezone, 'hint'));
      if (task.issue) row.append(element('p', task.issue, 'issue'));
      if (task.next_action && (task.issue || task.state === 'offline' || task.state === 'daily limit' || task.state === 'shared limit')) row.append(element('p', task.next_action, 'hint'));
      const controls = element('div', undefined, 'task-links');
      if (task.kind === 'event' && events) controls.append(button('Event endpoint', () => { dismiss(); events(task); }));
      for (const [label, action] of [['Details', 'inspect'], ...(!['completed','ended'].includes(task.state)?[[task.enabled ? 'Pause' : 'Resume', task.enabled ? 'pause' : 'resume']]:[]), ...(task.editable && task.kind !== 'event' ? [['Edit timing', 'edit']] : [])]) controls.append(button(label, () => perform({ action, id: task.id, digest: task.digest })));
      row.append(controls); list.append(row);
    }
    if (!list.children.length) list.append(element('p', 'No scheduled tasks yet. Ask me to remind you or check on something regularly.', 'task-empty hint'));
  }
  root.addEventListener('toggle', event => { if (event.newState === 'open') void perform({ action: 'refresh' }); });
  function open() { root.showPopover(); }
  update();
  animateSurfaceHeight(root);
  return { element: root, trigger, update, open };
}
