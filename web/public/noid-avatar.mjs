// Your noid, floating at the top centre of the conversation with its name under
// it. It acts out what the app is doing (noid.mjs), and one small dot circles
// it for each task working in the background. Clicking it opens its window.
import { DEFAULT_LOOK, MOOD_LABELS, moodFor, normalLook } from './noid-look.mjs';
import { mountNoid, noidElement, noidIcons } from './noid.mjs';
import { openNoidDialog } from './noid-dialog.mjs';

export const base64 = async blob => {
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let text = '';
  for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(text);
};
// Icons show the noid too. When the laptop has none for the current look, this
// page draws them and sends them (once per look per page).
async function sendIcons(want, look) {
  const icons = {};
  for (const [size, blob] of Object.entries(await noidIcons(look))) icons[size] = await base64(blob);
  const response = await fetch('/api/avatar-icon', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ for: want, icons }) });
  if (!response.ok && response.status !== 409) throw new Error((await response.json().catch(() => ({}))).error || 'The icon was not saved.');
}
function showIconVersion(version) {
  const suffix = version ? '?v=' + version : '';
  for (const [selector, path] of [['link[rel="icon"]', '/favicon.png'], ['link[rel="apple-touch-icon"]', '/icon-192.png']]) {
    const link = document.querySelector(selector);
    if (link && link.getAttribute('href') !== path + suffix) link.setAttribute('href', path + suffix);
  }
}

export function noidAvatar({ button, nameTag, save, onError }) {
  const motion = !matchMedia('(prefers-reduced-motion: reduce)').matches;
  let look = { ...DEFAULT_LOOK }, mood = 'idle', busy = false, finishedAt = 0, settle, iconTried = '', watching;
  const svg = noidElement();
  button.replaceChildren(svg);
  const noid = mountNoid(svg, { look, mood, motion });
  const label = () => {
    if (nameTag && nameTag.textContent !== look.name) nameTag.textContent = look.name;
    const text = look.name + ': ' + MOOD_LABELS[mood] + '. Change your noid';
    if (button.title !== text) { button.setAttribute('aria-label', text); button.title = text; }
    button.dataset.mood = mood;
  };
  label();
  // Focus comes back here when the window closes; its ring is for the keyboard.
  button.addEventListener('blur', () => { if (!document.querySelector('.noid-dialog[open]')) button.classList.remove('by-mouse'); });
  button.addEventListener('keydown', () => button.classList.remove('by-mouse'));
  button.addEventListener('click', async event => {
    button.classList.toggle('by-mouse', event.detail > 0);
    noid.poke(['hop']);
    const show = saved => { look = normalLook(saved); noid.setLook(look); label(); };
    try { await openNoidDialog({ look, mood, motion, watch: next => { watching = next; }, save: async (next, draw) => { const saved = await save(next, draw) ?? next; show(saved); return saved; } }); }
    catch (error) { onError?.(error); }
  });
  return {
    // Something is being typed or said: a small wobble.
    nudge: amount => noid.nudge(amount),
    // Called with each app state the page receives.
    update(snapshot, { online = true } = {}) {
      const next = normalLook(snapshot?.avatar);
      if (JSON.stringify(next) !== JSON.stringify(look)) { look = next; noid.setLook(look); }
      noid.setBecoming(snapshot?.avatarStatus === 'drawing');
      watching?.(look, snapshot?.avatarStatus);
      const icon = snapshot?.avatarIcon;
      if (icon) showIconVersion(icon.version);
      if (icon && !icon.current && icon.want !== iconTried && online && snapshot.connection === 'connected') {
        iconTried = icon.want;
        void sendIcons(icon.want, look).catch(() => {});
      }
      const state = snapshot?.state || {}, working = !!(state.running || state.working);
      if (working) busy = true;
      else if (busy) { busy = false; finishedAt = Date.now(); clearTimeout(settle); settle = setTimeout(() => this.update(snapshot, { online }), 4100); }
      mood = moodFor({
        connected: online && snapshot?.connection === 'connected',
        running: !!state.running, working: !!state.working, activity: state.activity,
        waiting: !!(state.needsApproval || state.approval),
        failed: /\b(failed|could not|couldn’t|error)\b/i.test(String(snapshot?.issue || '')),
        finishedAt,
      });
      noid.setMood(mood);
      noid.setHelpers((snapshot?.tasks || []).filter(task => task.active && task.parent && ['running', 'queued'].includes(task.state)).length
        + (snapshot?.agents || []).filter(helper => helper.active).length);
      label();
    },
  };
}
