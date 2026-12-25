import { emptyPage, pageNoid } from './page-noids.mjs';
import { animateSurfaceHeight } from './surface-motion.mjs';
import { element } from './text.mjs';
import { icon } from './icons.mjs';

export function scheduledPane({ request, events, background, skill }) {
  const root = element('aside', undefined, 'task-inspector scheduled-pane'); root.id = 'scheduled-tasks';
  root.setAttribute('popover', 'auto'); root.setAttribute('aria-labelledby', 'scheduled-title');
  const trigger = element('button', undefined, 'quiet icon-button'); trigger.type = 'button'; trigger.append(icon('clock'));
  trigger.setAttribute('popovertarget', root.id);
  trigger.setAttribute('aria-label', 'Scheduled runs'); trigger.title = 'Scheduled runs';
  const header = element('div', undefined, 'section-head'), title = element('h2', 'Scheduled runs'); title.id = 'scheduled-title';
  const close = element('button', undefined, 'quiet icon-button'); close.type = 'button'; close.append(icon('close'));
  close.setAttribute('aria-label', 'Close scheduled runs'); close.setAttribute('popovertarget', root.id); close.setAttribute('popovertargetaction', 'hide'); header.append(title, close);
  const error = element('p', undefined, 'issue'); error.setAttribute('role', 'alert'); error.hidden = true;
  const health = element('p', undefined, 'hint'), list = element('div'), actions = element('div', undefined, 'pane-actions');
  const refresh = button('Refresh', () => void perform({ action: 'refresh' })); actions.append(refresh);
  const dismiss = () => root.hidePopover();
  if (background) actions.prepend(button('Background checks & start at login', () => { dismiss(); return background(); }));
  root.append(header);
  root.append(error, health, list, actions);
  let busy = false, fingerprint = '', last = {};
  const redraw = () => { fingerprint = ''; update(last); };
  function button(text, action) { const node = element('button', text, 'quiet'); node.type = 'button'; node.addEventListener('click', () => void action()); return node; }
  async function perform(value) {
    if (busy) { redraw(); return; } // a switch flipped meanwhile goes back
    busy = true; error.hidden = true; refresh.disabled = true;
    try { update(await request(value)); if (['inspect', 'edit'].includes(value.action)) dismiss(); }
    catch (issue) { redraw(); error.textContent = issue.message; error.hidden = false; }
    finally { busy = false; refresh.disabled = false; }
  }
  function update(value = {}) {
    trigger.hidden=!(value.entries?.length);
    const next = JSON.stringify(value); if (next === fingerprint) return; fingerprint = next;
    health.textContent = value.issue || (value.running === false ? 'Background checks are stopped. Checks need this computer awake and the local service running.' : ''); health.hidden = !health.textContent;
    const entries = value.entries || []; last = value; list.replaceChildren(...entries.map(row));
    // nothing listed: one centred line says why, or that there is nothing yet.
    if (!entries.length && health.hidden) list.append(emptyPage('scheduled', 'No scheduled runs'));
    health.classList.toggle('pane-empty', !entries.length);
    if (!entries.length && !health.hidden) health.prepend(pageNoid('scheduled', { mood: 'sleeping' }));
  }
  const act = (action, task) => perform({ action, id: task.id, digest: task.digest });
  function when(date, zone) {
    try { return new Date(date).toLocaleString(undefined, { timeZone: zone || undefined, month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }); } catch { return date; }
  }
  // One run: its name, when it runs, and the prompt or skill it uses. The name
  // opens its details and the time opens its timing.
  function row(task) {
    const node = element('div', undefined, 'settings-row scheduled-run'), text = element('div', undefined, 'settings-text');
    node.dataset.taskId = task.id;
    const name = button(task.title, () => act('inspect', task)); name.className = 'run-name'; name.title = 'Details';
    const slot = task.next_due || task.offline_slot, timing = task.timing || 'Recurring · ' + task.timezone;
    const time = task.editable && task.kind !== 'event' ? button(timing, () => act('edit', task)) : element('small', timing);
    time.className = 'run-time'; time.title = [slot && task.enabled ? 'Next ' + when(slot, task.timezone) : '', task.state === 'offline' && task.missed ? task.missed === 'run_once' ? 'Catches up once if a run is missed' : 'Skips runs missed while offline' : '', time.type ? 'Edit timing' : ''].filter(Boolean).join(' · ');
    text.append(name, time);
    if (task.skill) {
      const uses = element('small', 'Skill: ');
      uses.append(skill ? Object.assign(button(task.skill, () => { dismiss(); return skill(task); }), { className: 'settings-link' }) : task.skill); text.append(uses);
    } else if (task.watch_url) text.append(element('small', 'Watches: ' + task.watch_url));
    else if (task.prompt) text.append(element('small', 'Prompt: “' + task.prompt + '”', 'run-prompt'));
    if (slot && task.enabled && (task.catch_up || task.late)) text.append(element('small', 'Overdue since ' + when(slot, task.timezone) + '. ' + (task.catch_up ? 'One catch-up run is due when background checks resume.' : 'The scheduler has yet to start it.')));
    if (task.issue) text.append(element('small', task.issue, 'issue'));
    if (task.next_action && (task.issue || ['daily limit', 'shared limit'].includes(task.state))) text.append(element('small', task.next_action));
    if (task.kind === 'event' && events) text.append(Object.assign(button('Event endpoint', () => { dismiss(); return events(task); }), { className: 'settings-link' }));
    node.append(text);
    if (task.state === 'ended' || task.state === 'completed' && task.kind === 'once') node.append(element('small', task.state === 'completed' ? 'Done' : 'Ended', 'hint'));
    else {
      const flip = element('input', undefined, 'switch'); flip.type = 'checkbox'; flip.setAttribute('role', 'switch'); flip.checked = !!task.enabled;
      flip.setAttribute('aria-label', 'Run ' + task.title + ' on schedule');
      flip.addEventListener('change', () => void act(flip.checked ? 'resume' : 'pause', task)); node.append(flip);
    }
    return node;
  }
  root.addEventListener('toggle', event => { if (event.newState === 'open') void perform({ action: 'refresh' }); });
  function open() { root.showPopover(); }
  update();
  animateSurfaceHeight(root);
  return { element: root, trigger, update, open };
}
