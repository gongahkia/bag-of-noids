// The window for changing the bread: its kind, crust colour, texture and an
// accessory, with a large live preview that can act out each mood. Used by
// the web app and the browser extension's side panel, so it brings its own
// small stylesheet (based on the host page's colours where they exist).
import { KINDS, TEXTURES, COLORS, ACCESSORIES, MOODS, MOOD_LABELS, normalLook } from '../public/bread-look.mjs';

const STYLE = `
.bread-customizer { border: 0; border-radius: 1rem; padding: 0; width: min(30rem, calc(100vw - 1.5rem)); max-height: calc(100dvh - 1.5rem);
  color: inherit; background: var(--paper, #fff); box-shadow: 0 24px 60px rgba(40, 30, 20, .25); overflow: auto; }
.bread-customizer::backdrop { background: rgba(40, 32, 24, .32); }
.bread-customizer form { display: grid; gap: .9rem; padding: 1.1rem 1.2rem 1.2rem; margin: 0; }
.bread-customizer header { display: flex; align-items: center; justify-content: space-between; gap: .5rem; }
.bread-customizer h2 { margin: 0; font-size: 1.05rem; }
.bread-customizer .bread-stage { position: relative; display: grid; place-items: center; height: 11.5rem; border-radius: .9rem;
  background: radial-gradient(circle at 50% 38%, #fffaf0 0, #f3e6d2 70%, #ead8bf 100%); }
.bread-customizer .bread-stage canvas { width: 11.5rem; height: 11.5rem; }
.bread-customizer .bread-stage .bread-fallback { font-size: 5rem; }
.bread-customizer .bread-mood { position: absolute; left: .7rem; top: .55rem; font-size: .78rem; color: #6b5a48; }
.bread-customizer fieldset { border: 0; margin: 0; padding: 0; display: grid; gap: .4rem; }
.bread-customizer legend { font-size: .78rem; font-weight: 600; letter-spacing: .03em; text-transform: uppercase; color: var(--muted, #706f6b); padding: 0; margin-bottom: .35rem; }
.bread-customizer .bread-choices { display: flex; flex-wrap: wrap; gap: .35rem; }
.bread-customizer .bread-choices button { font: inherit; font-size: .88rem; border: 1px solid var(--line, #e6e2dc); background: var(--wash, #f7f7f5);
  color: inherit; border-radius: 999px; padding: .3rem .75rem; cursor: pointer; }
.bread-customizer .bread-choices button[aria-pressed="true"] { border-color: var(--accent, #5f6b58); box-shadow: inset 0 0 0 1px var(--accent, #5f6b58); background: var(--paper, #fff); }
.bread-customizer .bread-swatches button { width: 2rem; height: 2rem; padding: 0; border-radius: 50%; border: 2px solid #fff; box-shadow: 0 0 0 1px var(--line, #ddd); }
.bread-customizer .bread-swatches button[aria-pressed="true"] { box-shadow: 0 0 0 2px var(--accent, #5f6b58); }
.bread-customizer .bread-swatches label { display: inline-flex; align-items: center; gap: .35rem; font-size: .85rem; }
.bread-customizer .bread-swatches input[type=color] { width: 2rem; height: 2rem; padding: 0; border: 0; background: none; cursor: pointer; }
.bread-customizer .bread-moods button { font-size: .8rem; padding: .2rem .6rem; }
.bread-customizer .bread-actions { display: flex; justify-content: flex-end; gap: .5rem; }
.bread-customizer .bread-actions button { font: inherit; border-radius: .6rem; padding: .45rem 1rem; cursor: pointer; border: 1px solid var(--line, #ddd); background: var(--paper, #fff); color: inherit; }
.bread-customizer .bread-actions .bread-save { background: var(--accent, #5f6b58); border-color: var(--accent, #5f6b58); color: #fff; }
.bread-customizer .bread-issue { margin: 0; color: #a2422e; font-size: .85rem; }
.bread-customizer .bread-issue:empty { display: none; }
@media (max-width: 34rem) {
  .bread-customizer { width: 100vw; max-width: 100vw; margin: auto 0 0; border-radius: 1rem 1rem 0 0; }
  .bread-customizer .bread-stage { height: 10.5rem; }
  .bread-customizer .bread-stage canvas { width: 10.5rem; height: 10.5rem; }
}
@media (prefers-color-scheme: dark) {
  .bread-customizer .bread-stage { background: radial-gradient(circle at 50% 38%, #3a332b 0, #2a241f 75%); }
  .bread-customizer .bread-mood { color: #cdbba5; }
}
`;

function ensureStyle(doc) {
  if (doc.getElementById('bread-customizer-style')) return;
  const style = doc.createElement('style');
  style.id = 'bread-customizer-style';
  style.textContent = STYLE;
  doc.head.append(style);
}

const make = (doc, tag, props = {}, ...children) => {
  const node = Object.assign(doc.createElement(tag), props);
  node.append(...children);
  return node;
};

// Opens the customizer. `save(look)` stores the chosen look and may throw a
// readable error. Resolves with the saved look, or undefined when cancelled.
export function openCustomizer({ mountBread, look, save, doc = globalThis.document, motion = true }) {
  ensureStyle(doc);
  let chosen = normalLook(look), preview, mood = 'idle';
  const dialog = make(doc, 'dialog', { className: 'bread-customizer' });
  dialog.setAttribute('aria-labelledby', 'bread-customizer-title');
  const form = make(doc, 'form', { method: 'dialog' });
  const stage = make(doc, 'div', { className: 'bread-stage' });
  const moodLine = make(doc, 'span', { className: 'bread-mood' });
  moodLine.setAttribute('aria-live', 'polite');
  try {
    const canvas = make(doc, 'canvas');
    canvas.setAttribute('role', 'img');
    canvas.setAttribute('aria-label', 'Preview of your bread');
    stage.append(canvas, moodLine);
    preview = mountBread(canvas, { look: chosen, mood, stage: true, motion });
  } catch {
    stage.replaceChildren(make(doc, 'span', { className: 'bread-fallback', textContent: '🍞' }), moodLine);
  }
  const issue = make(doc, 'p', { className: 'bread-issue' });
  issue.setAttribute('role', 'alert');
  const groups = [];
  const choiceGroup = (title, key, options, swatches = false) => {
    const fieldset = make(doc, 'fieldset', {}, make(doc, 'legend', { textContent: title }));
    const row = make(doc, 'div', { className: 'bread-choices' + (swatches ? ' bread-swatches' : '') });
    const buttons = options.map(([id, label]) => {
      const button = make(doc, 'button', { type: 'button', textContent: swatches ? '' : label });
      button.dataset.value = id;
      if (swatches) { button.style.background = id; button.setAttribute('aria-label', label); button.title = label; }
      button.addEventListener('click', () => update({ [key]: id }));
      row.append(button);
      return button;
    });
    let custom;
    if (swatches) {
      custom = make(doc, 'input', { type: 'color', value: chosen.color });
      custom.setAttribute('aria-label', 'Any colour');
      custom.addEventListener('input', () => update({ color: custom.value }));
      row.append(make(doc, 'label', {}, custom, 'Any colour'));
    }
    groups.push(() => {
      for (const button of buttons) button.setAttribute('aria-pressed', String(button.dataset.value === chosen[key]));
      if (custom && custom.value !== chosen.color) custom.value = chosen.color;
    });
    fieldset.append(row);
    return fieldset;
  };
  const moods = make(doc, 'div', { className: 'bread-choices bread-moods' });
  const moodButtons = MOODS.map(id => {
    const button = make(doc, 'button', { type: 'button', textContent: { idle: 'Resting', thinking: 'Thinking', working: 'Laptop', browsing: 'Browsing', waiting: 'Waiting', happy: 'Happy', sleeping: 'Asleep', upset: 'Upset' }[id] });
    button.dataset.value = id;
    button.addEventListener('click', () => { mood = id; preview?.setMood(id); refresh(); });
    moods.append(button);
    return button;
  });
  const update = change => { chosen = normalLook({ ...chosen, ...change }); preview?.setLook(chosen); refresh(); };
  const refresh = () => {
    for (const apply of groups) apply();
    for (const button of moodButtons) button.setAttribute('aria-pressed', String(button.dataset.value === mood));
    moodLine.textContent = MOOD_LABELS[mood];
  };
  const cancel = make(doc, 'button', { type: 'button', textContent: 'Cancel' });
  const saveButton = make(doc, 'button', { type: 'submit', className: 'bread-save', textContent: 'Save' });
  form.append(
    make(doc, 'header', {}, make(doc, 'h2', { id: 'bread-customizer-title', textContent: 'Your bread' })),
    stage,
    choiceGroup('Bread', 'kind', KINDS),
    choiceGroup('Crust colour', 'color', COLORS, true),
    choiceGroup('Texture', 'texture', TEXTURES),
    choiceGroup('Accessory', 'accessory', ACCESSORIES),
    make(doc, 'fieldset', {}, make(doc, 'legend', { textContent: 'Try a mood' }), moods),
    issue,
    make(doc, 'div', { className: 'bread-actions' }, cancel, saveButton),
  );
  dialog.append(form);
  doc.body.append(dialog);
  refresh();

  return new Promise(resolve => {
    let result;
    const close = () => { preview?.dispose(); dialog.remove(); resolve(result); };
    dialog.addEventListener('close', close, { once: true });
    cancel.addEventListener('click', () => dialog.close());
    form.addEventListener('submit', async event => {
      event.preventDefault();
      saveButton.disabled = true; issue.textContent = '';
      try { result = await save(chosen) ?? chosen; dialog.close(); }
      catch (error) { issue.textContent = error?.message || 'Your bread was not saved. Try again.'; }
      finally { saveButton.disabled = false; }
    });
    dialog.showModal();
    dialog.querySelector('.bread-choices button[aria-pressed="true"]')?.focus();
  });
}
