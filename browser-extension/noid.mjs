// Your noid in the side panel's header: the same one as in the app, acting out
// what the shared chat is doing. Its look comes from the laptop; clicking it
// changes the look there. The drawing code is the extension's own copy
// (vendor/noid.js, written by `make build`); without it the slot stays empty.
export function sidePanelNoid({ slot, send }) {
  const button = document.createElement('button');
  button.type = 'button'; button.className = 'noid-avatar';
  slot.replaceWith(button);
  const motion = !matchMedia('(prefers-reduced-motion: reduce)').matches;
  let module, noid, look, mood = 'idle', paired = false, busy = false, finishedAt = 0, settle, lastView, watching;
  // The toolbar icon follows the noid (worker.mjs shows what is stored).
  async function keepToolbarIcon(current) {
    const key = JSON.stringify(current);
    const { noidIcon } = await chrome.storage.local.get('noidIcon');
    if (noidIcon?.key === key) return;
    const blobs = await module.noidIcons(current, [32, 16]), encoded = { key };
    for (const size of [16, 32]) encoded[size] = btoa(String.fromCharCode(...new Uint8Array(await blobs[size].arrayBuffer())));
    if (JSON.stringify(look) === key) await chrome.storage.local.set({ noidIcon: encoded });
  }
  const label = () => {
    const words = module?.MOOD_LABELS?.[mood] || '';
    button.title = button.ariaLabel = 'Bag of Noids' + (words ? ': ' + words : '') + '. Change your noid';
    button.dataset.mood = mood;
  };
  const ready = import('./vendor/noid.js').then(loaded => {
    module = loaded;
    module.shineOnCopy();
    const svg = module.noidElement();
    button.replaceChildren(svg);
    noid = module.mountNoid(svg, { look: look || module.DEFAULT_LOOK, mood, motion });
    if (lastView) update(lastView);
  }).catch(() => {});
  button.addEventListener('click', async () => {
    await ready;
    if (!module) return;
    noid.nudge();
    await module.openNoidDialog({
      look: look || module.DEFAULT_LOOK, motion,
      watch: next => { watching = next; },
      save: async (next, draw) => {
        if (!paired) throw new Error('Connect to Bag of Noids to change your noid.');
        if (!await send({ op: 'avatar', look: next, draw })) throw new Error('Your noid was not saved. Check Bag of Noids and try again.');
        return next;
      },
    }).catch(() => {});
  });
  function update(view) {
    lastView = view; paired = !!view.paired;
    if (!module) { label(); return; }
    const next = module.normalLook(view.avatar);
    if (JSON.stringify(next) !== JSON.stringify(look)) {
      look = next; noid.setLook(look);
      if (paired && view.avatar) void keepToolbarIcon(look).catch(() => {});
    }
    noid.setBecoming(view.avatarStatus === 'drawing'); watching?.(look, view.avatarStatus);
    const working = !!(view.chatBusy || view.running);
    if (working) busy = true;
    else if (busy) { busy = false; finishedAt = Date.now(); clearTimeout(settle); settle = setTimeout(() => update(lastView), 4100); }
    mood = module.moodFor({
      connected: paired, running: working, finishedAt,
      waiting: !!(view.review || view.otherReview || view.skillQuestion),
      // A command on a shared tab: the noid is looking around the web.
      activity: view.activity ? { entries: [{ kind: 'tool', tool: 'browser', state: 'running' }] } : undefined,
    });
    noid.setMood(mood);
    label();
  }
  label();
  return { update };
}
