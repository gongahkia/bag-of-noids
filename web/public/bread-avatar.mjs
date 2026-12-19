// The bread floating at the top centre of the conversation: a round button
// with its name under it, showing a small 3D bread that acts out what the
// app is doing. Clicking it opens the
// customizer. The 3D code (/vendor/bread-entry.mjs, three.js) loads after the
// page is up; until then, or without WebGL, the bread is an emoji.
import { DEFAULT_LOOK, MOOD_LABELS, moodFor, normalLook } from './bread-look.mjs';

// Icons show the bread too. When the laptop has none for the current look,
// this page draws them and sends them (once per look per page).
async function sendIcons(module, want, look) {
  const blobs = await module.breadIcons(look);
  const icons = {};
  for (const [size, blob] of Object.entries(blobs)) {
    const bytes = new Uint8Array(await blob.arrayBuffer());
    let text = '';
    for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
    icons[size] = btoa(text);
  }
  const response = await fetch('/api/avatar-icon', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ for: want, icons }) });
  if (!response.ok && response.status !== 409) throw new Error((await response.json().catch(() => ({}))).error || 'The bread icon was not saved.');
}
function showIconVersion(version) {
  const suffix = version ? '?v=' + version : '';
  for (const [selector, path] of [['link[rel="icon"]', '/favicon.png'], ['link[rel="apple-touch-icon"]', '/icon-192.png']]) {
    const link = document.querySelector(selector);
    if (link && link.getAttribute('href') !== path + suffix) link.setAttribute('href', path + suffix);
  }
}

export function breadAvatar({ button, nameTag, save, onError }) {
  const fallback = document.createElement('span');
  fallback.className = 'bread-avatar-fallback'; fallback.textContent = '🍞'; fallback.setAttribute('aria-hidden', 'true');
  button.replaceChildren(fallback);
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  let look = { ...DEFAULT_LOOK }, mood = 'idle', bread, module, loading, busySince = 0, finishedAt = 0, settle, iconTried = '';

  const label = () => {
    if (nameTag && nameTag.textContent !== look.name) nameTag.textContent = look.name;
    const text = look.name + ': ' + MOOD_LABELS[mood] + '. Change your bread';
    button.setAttribute('aria-label', text); button.title = text;
    button.dataset.mood = mood;
  };
  async function load() {
    if (loading) return loading;
    loading = (async () => {
      try {
        module = await import('/vendor/bread-entry.mjs');
        const canvas = document.createElement('canvas');
        canvas.setAttribute('aria-hidden', 'true');
        button.replaceChildren(canvas);
        bread = module.mountBread(canvas, { look, mood, motion: !reduced.matches });
        button.classList.add('bread-avatar-ready');
      } catch {
        button.replaceChildren(fallback); bread = undefined;
      }
    })();
    return loading;
  }
  const idle = globalThis.requestIdleCallback ?? (callback => setTimeout(callback, 300));
  idle(() => void load());
  label();

  button.addEventListener('click', async () => {
    await load();
    if (!module) return;
    try {
      // Each change shows on the bread as soon as it is saved.
      const show = saved => { look = normalLook(saved); bread?.setLook(look); label(); };
      const saveAndShow = async next => { const saved = await save(next) ?? next; show(saved); return saved; };
      await module.openCustomizer({ mountBread: module.mountBread, look, save: saveAndShow, motion: !reduced.matches });
    } catch (error) { onError?.(error); }
  });

  return {
    // Called with each app state the page receives.
    update(snapshot, { online = true } = {}) {
      const next = normalLook(snapshot?.avatar);
      if (JSON.stringify(next) !== JSON.stringify(look)) { look = next; bread?.setLook(look); }
      const icon = snapshot?.avatarIcon;
      if (icon) showIconVersion(icon.version);
      if (icon && !icon.current && icon.want !== iconTried && online && snapshot.connection === 'connected') {
        iconTried = icon.want;
        const drawn = look;
        void load().then(() => module && sendIcons(module, icon.want, drawn)).catch(() => {});
      }
      const state = snapshot?.state || {}, busy = !!(state.running || state.working);
      if (busy) busySince ||= Date.now();
      else if (busySince) { busySince = 0; finishedAt = Date.now(); clearTimeout(settle); settle = setTimeout(() => this.update(snapshot, { online }), 4100); }
      const issue = String(snapshot?.issue || '');
      mood = moodFor({
        connected: online && snapshot?.connection === 'connected',
        running: !!state.running, working: !!state.working, activity: state.activity,
        waiting: !!(state.needsApproval || state.approval),
        failed: /\b(failed|could not|couldn’t|error)\b/i.test(issue),
        finishedAt,
      });
      bread?.setMood(mood);
      label();
    },
  };
}
