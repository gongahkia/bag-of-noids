// The bread in the top bar: a round button showing Hot Cross Buns as a small
// 3D bread that acts out what the app is doing. Clicking it opens the
// customizer. The 3D code (/vendor/bread-entry.mjs, three.js) loads after the
// page is up; until then, or without WebGL, the bread is an emoji.
import { DEFAULT_LOOK, MOOD_LABELS, moodFor, normalLook } from './bread-look.mjs';

export function breadAvatar({ button, save, onError }) {
  const fallback = document.createElement('span');
  fallback.className = 'bread-avatar-fallback'; fallback.textContent = '🍞'; fallback.setAttribute('aria-hidden', 'true');
  button.replaceChildren(fallback);
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  let look = { ...DEFAULT_LOOK }, mood = 'idle', bread, module, loading, busySince = 0, finishedAt = 0, settle;

  const label = () => {
    const text = 'Hot Cross Buns: ' + MOOD_LABELS[mood] + '. Change your bread';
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
      const saved = await module.openCustomizer({ mountBread: module.mountBread, look, save, motion: !reduced.matches });
      if (saved) { look = normalLook(saved); bread?.setLook(look); }
    } catch (error) { onError?.(error); }
  });

  return {
    // Called with each app state the page receives.
    update(snapshot, { online = true } = {}) {
      const next = normalLook(snapshot?.avatar);
      if (JSON.stringify(next) !== JSON.stringify(look)) { look = next; bread?.setLook(look); }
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
