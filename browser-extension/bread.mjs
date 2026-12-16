// The bread in the side panel's header: the same 3D bread as in Hot Cross
// Buns, acting out what the shared chat is doing. Its look comes from the
// laptop; clicking it changes the look there. The 3D code is the
// extension's own copy (vendor/bread.js, written by `make build`); without
// it, or without WebGL, the bread is an emoji.
export function sidePanelBread({ slot, send }) {
  const button = document.createElement('button');
  button.type = 'button'; button.className = 'bread-avatar';
  const fallback = document.createElement('span');
  fallback.className = 'bread'; fallback.textContent = '🍞'; fallback.setAttribute('aria-hidden', 'true');
  button.append(fallback);
  slot.replaceWith(button);
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  let module, bread, look, mood = 'idle', paired = false, busy = false, finishedAt = 0, settle, lastView;
  // The toolbar icon follows the bread (worker.mjs shows what is stored).
  async function keepToolbarIcon(current) {
    const key = JSON.stringify(current);
    const { breadIcon } = await chrome.storage.local.get('breadIcon');
    if (breadIcon?.key === key) return;
    const blobs = await module.breadIcons(current, [32, 16]);
    const encoded = { key };
    for (const size of [16, 32]) {
      const bytes = new Uint8Array(await blobs[size].arrayBuffer());
      encoded[size] = btoa(String.fromCharCode(...bytes));
    }
    if (JSON.stringify(look) === key) await chrome.storage.local.set({ breadIcon: encoded });
  }

  const label = () => {
    const words = module?.MOOD_LABELS?.[mood] || '';
    button.title = button.ariaLabel = 'Hot Cross Buns' + (words ? ': ' + words : '') + '. Change your bread';
    button.dataset.mood = mood;
  };
  const ready = import('./vendor/bread.js').then(loaded => {
    module = loaded;
    const canvas = document.createElement('canvas');
    canvas.setAttribute('aria-hidden', 'true');
    button.replaceChildren(canvas);
    bread = module.mountBread(canvas, { look: look || module.DEFAULT_LOOK, mood, motion: !reduced.matches });
    if (lastView) update(lastView);
  }).catch(() => { button.replaceChildren(fallback); bread = undefined; });

  button.addEventListener('click', async () => {
    await ready;
    if (!module) return;
    await module.openCustomizer({
      mountBread: module.mountBread, look: look || module.DEFAULT_LOOK, motion: !reduced.matches,
      save: async next => {
        if (!paired) throw new Error('Connect to Hot Cross Buns to change your bread.');
        if (!await send({ op: 'avatar', look: next })) throw new Error('Your bread was not saved. Check Hot Cross Buns and try again.');
        return next;
      },
    }).catch(() => {});
  });

  function update(view) {
    lastView = view;
    paired = !!view.paired;
    if (!module) { label(); return; }
    const next = module.normalLook(view.avatar);
    if (JSON.stringify(next) !== JSON.stringify(look)) {
      look = next; bread?.setLook(look);
      if (paired && view.avatar) void keepToolbarIcon(look).catch(() => {});
    }
    const working = !!(view.chatBusy || view.running);
    if (working) busy = true;
    else if (busy) { busy = false; finishedAt = Date.now(); clearTimeout(settle); settle = setTimeout(() => update(lastView), 4100); }
    mood = module.moodFor({
      connected: paired, running: working, finishedAt,
      waiting: !!(view.review || view.otherReview || view.skillQuestion),
      // A command on a shared tab: the bread is looking around the web.
      activity: view.activity ? { entries: [{ kind: 'tool', tool: 'browser', state: 'running' }] } : undefined,
    });
    bread?.setMood(mood);
    label();
  }
  label();
  return { update };
}
