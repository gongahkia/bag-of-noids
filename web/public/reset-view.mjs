// Settings › Factory reset: says exactly what goes and what stays, and runs
// only after "RESET" is typed. The laptop stops, deletes everything
// (web/factory-reset.mjs) and starts fresh; this page waits for it to come
// back, forgets what this browser kept, and opens the fresh app.
import { worriedNoid } from './page-noids.mjs';
import { element } from './text.mjs';

const removed = ['Every chat, attachment and Work result', 'Everything Bag of Noids remembered or learned', 'Scheduled runs, follow-ups and reminders', 'Connections, extensions and their saved keys',
  'Saved passwords in the Secure Store', 'Settings, chosen models, voice setup and your noid', 'Paired phones and the browser extension pairing'];
const kept = 'Codex, Claude Code and other agent tools stay signed in. Files outside Bag of Noids, such as your projects and exported backups, are not touched.';

const pause = ms => new Promise(done => setTimeout(done, ms)), answers = () => fetch('/', { cache: 'no-store' }).then(response => response.ok, () => false);
// The laptop stops first, so wait for it to go away, then come back.
export async function untilRestarted(wait = pause, reachable = answers) {
  await wait(1500);
  for (let tries = 0; tries < 240 && !(await reachable()); tries++) await wait(500);
}

export function resetView({ request, wait = pause, reachable = answers,
  forget = () => { for (const key of Object.keys(localStorage)) if (/^(hcb|hot-cross-buns|noids|bag-of-noids)/.test(key)) localStorage.removeItem(key); }, open = () => { location.hash = 'noids-reset'; location.reload(); } }) {
  const root = element('section', undefined, 'reset-view');
  root.append(worriedNoid('reset'), element('p', 'This permanently deletes everything Bag of Noids keeps on this computer, then starts it fresh, like the first time. It can’t be undone.'));
  const list = element('ul', undefined, 'reset-list');
  for (const item of removed) list.append(element('li', item));
  root.append(list, element('p', kept, 'hint'));
  const field = element('input');
  field.type = 'text'; field.autocomplete = 'off'; field.spellcheck = false; field.autocapitalize = 'characters';
  field.setAttribute('aria-describedby', 'reset-confirm-hint');
  const label = element('label', undefined, 'reset-field');
  const hint = element('span', 'Type RESET to confirm');
  hint.id = 'reset-confirm-hint';
  label.append(hint, field);
  const button = element('button', 'Delete everything and start fresh', 'reset-button');
  button.type = 'button'; button.disabled = true;
  const status = element('p', undefined, 'reset-status');
  status.setAttribute('role', 'status');
  root.append(label, button, status);
  field.addEventListener('input', () => { button.disabled = field.value.trim() !== 'RESET'; });
  button.addEventListener('click', async () => {
    button.disabled = true; field.disabled = true;
    status.textContent = '';
    try { await request({ op: 'factory-reset', confirm: field.value.trim() }); }
    catch (error) { status.textContent = error.message || 'The reset didn’t start. Try again.'; field.disabled = false; button.disabled = field.value.trim() !== 'RESET'; return; }
    status.textContent = 'Resetting Bag of Noids… This page reopens on its own.';
    root.classList.add('resetting');
    await untilRestarted(wait, reachable);
    forget();
    open();
  });
  return { element: root, field, button, status };
}
