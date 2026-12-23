import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { taskNoid } from './task-identity.mjs';

const labels = { running: 'Working on it', queued: 'Queued', review: 'Needs you', completed: 'Done', failed: 'Needs attention', interrupted: 'Interrupted', stopped: 'Stopped', unconfirmed: 'Unconfirmed' };
export function taskHandoff({ id, title, look, noid: who, state, continuing = false, open, request }) {
  const button = element('button', undefined, 'quiet task-handoff'); button.type = 'button';
  const noid = taskNoid(id, { look, state });
  const copy = element('span', undefined, 'task-handoff-copy');
  const name = String(title || 'Your request').slice(0, 180);
  const action = who ? continuing ? who + ' is following up' : 'Given to ' + who : continuing ? 'Continued task' : 'Opened task', status = labels[state] || 'Awaiting confirmation';
  // A task named after the message just above it needs only the action.
  if (request && String(request).trim() === String(title || '').trim()) copy.append(element('span', action, 'task-handoff-title'));
  else copy.append(element('small', action, 'hint'), element('span', name, 'task-handoff-title'));
  const progress = element('span', status, 'task-handoff-status hint');
  button.append(noid, copy, progress, icon('chevron-right'));
  button.setAttribute('aria-label', `${action}: ${name} · ${status} · Open task conversation`);
  button.addEventListener('click', open);
  return button;
}
