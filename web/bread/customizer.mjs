// The window for changing the bread: its kind, crust colour, texture, what
// it wears and holds, its face and the colour of its arms and legs, with a
// large live preview that can act out each mood. It can also be described
// in words or started from a preset. Used by the web app and the browser
// extension's side panel, so it brings its own small stylesheet (based on
// the host page's colours where they exist).
import { KINDS, TEXTURES, COLORS, EXTRAS, EXTRA_SLOTS, LIMB_COLORS, MOODS, MOOD_LABELS, DEFAULT_LOOK, NAME_LENGTH, normalLook, lookFromWords, rankPresets } from '../public/bread-look.mjs';

const STYLE = `
.bread-customizer { border: 0; border-radius: 1rem; padding: 0; width: min(34rem, calc(100vw - 1.5rem)); max-height: calc(100dvh - 1.5rem);
  color: inherit; background: var(--paper, #fff); box-shadow: 0 24px 60px rgba(40, 30, 20, .25); overflow: auto; }
.bread-customizer::backdrop { background: rgba(40, 32, 24, .32); }
.bread-customizer form { display: grid; gap: .9rem; padding: 1.1rem 1.2rem 1.2rem; margin: 0; }
.bread-customizer header { display: flex; align-items: center; justify-content: space-between; gap: .5rem; }
.bread-customizer h2 { margin: 0; font-size: 1.05rem; }
.bread-customizer .bread-stage { position: sticky; top: 0; z-index: 1; display: grid; place-items: center; height: 11.5rem; border-radius: .9rem;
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
.bread-customizer .bread-describe { display: flex; gap: .4rem; }
.bread-customizer .bread-describe input { flex: 1; min-width: 0; font: inherit; font-size: .92rem; padding: .45rem .7rem; border-radius: .6rem;
  border: 1px solid var(--line, #ddd); background: var(--paper, #fff); color: inherit; }
.bread-customizer .bread-describe button, .bread-customizer .bread-surprise { font: inherit; font-size: .88rem; border-radius: .6rem; padding: .4rem .8rem; cursor: pointer;
  border: 1px solid var(--line, #ddd); background: var(--wash, #f7f7f5); color: inherit; }
.bread-customizer .bread-understood { margin: 0; font-size: .8rem; color: var(--muted, #706f6b); }
.bread-customizer .bread-understood:empty { display: none; }
.bread-customizer .bread-presets button { font-size: .82rem; }
.bread-customizer .bread-presets button.bread-match { border-color: var(--accent, #5f6b58); }
.bread-customizer .bread-extras { display: grid; grid-template-columns: 1fr; gap: .9rem; }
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
  const choiceGroup = (title, key, options, { swatches = false, custom: customLabel = 'Any colour' } = {}) => {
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
      custom = make(doc, 'input', { type: 'color', value: chosen[key] });
      custom.setAttribute('aria-label', customLabel);
      custom.addEventListener('input', () => update({ [key]: custom.value }));
      row.append(make(doc, 'label', {}, custom, customLabel));
    }
    groups.push(() => {
      for (const button of buttons) button.setAttribute('aria-pressed', String(button.dataset.value === chosen[key]));
      if (custom && custom.value !== chosen[key]) custom.value = chosen[key];
    });
    fieldset.append(row);
    return fieldset;
  };

  // What it is called, shown under the bread at the top of the chat.
  const nameField = make(doc, 'input', { type: 'text', value: chosen.name, maxLength: NAME_LENGTH, placeholder: DEFAULT_LOOK.name, autocomplete: 'off' });
  nameField.setAttribute('aria-label', 'Name');
  nameField.addEventListener('input', () => { chosen = normalLook({ ...chosen, name: nameField.value }); });
  groups.push(() => { if (doc.activeElement !== nameField && nameField.value !== chosen.name) nameField.value = chosen.name; });

  // Describe it in words, or start from a preset (sorted by those words).
  const describe = make(doc, 'input', { type: 'text', placeholder: 'e.g. sleepy croissant in a beret, holding coffee' });
  describe.setAttribute('aria-label', 'Describe your bread');
  const apply = make(doc, 'button', { type: 'button', textContent: 'Apply' });
  const understood = make(doc, 'p', { className: 'bread-understood' });
  understood.setAttribute('aria-live', 'polite');
  const presets = make(doc, 'div', { className: 'bread-choices bread-presets' });
  const showPresets = () => {
    const ranked = rankPresets(describe.value);
    presets.replaceChildren(...ranked.map(({ id, label, look: presetLook, score }) => {
      const button = make(doc, 'button', { type: 'button', textContent: label, className: score > 0 ? 'bread-match' : '' });
      button.dataset.value = id;
      button.addEventListener('click', () => { update(presetLook, true); understood.textContent = 'Preset: ' + label; });
      return button;
    }));
  };
  const applyWords = () => {
    const { look: next, understood: parts } = lookFromWords(describe.value, chosen);
    update(next);
    understood.textContent = parts.length ? 'Changed ' + parts.join(', ') + '.' : describe.value.trim() ? 'Nothing in that matched. Try a preset, or words like “croissant”, “beret”, “pink” or “holding coffee”.' : '';
  };
  apply.addEventListener('click', applyWords);
  describe.addEventListener('input', showPresets);
  describe.addEventListener('keydown', event => { if (event.key === 'Enter') { event.preventDefault(); applyWords(); } });
  const surprise = make(doc, 'button', { type: 'button', className: 'bread-surprise', textContent: 'Surprise me' });
  surprise.addEventListener('click', () => {
    const any = list => list[Math.floor(Math.random() * list.length)][0];
    const next = { kind: any(KINDS), color: any(COLORS), texture: any(TEXTURES), limbs: Math.random() < 0.7 ? DEFAULT_LOOK.limbs : any(LIMB_COLORS) };
    // A few extras, not all of them at once.
    for (const [slot] of EXTRA_SLOTS) next[slot] = ['eyes', 'mouth'].includes(slot) || Math.random() < 0.4 ? any(EXTRAS[slot]) : EXTRAS[slot][0][0];
    update(next, true);
    understood.textContent = '';
  });

  const moods = make(doc, 'div', { className: 'bread-choices bread-moods' });
  const moodButtons = MOODS.map(id => {
    const button = make(doc, 'button', { type: 'button', textContent: { idle: 'Resting', thinking: 'Thinking', working: 'Laptop', browsing: 'Browsing', waiting: 'Waiting', happy: 'Happy', sleeping: 'Asleep', upset: 'Upset' }[id] });
    button.dataset.value = id;
    button.addEventListener('click', () => { mood = id; preview?.setMood(id); refresh(); });
    moods.append(button);
    return button;
  });
  // `whole` replaces the look (a preset) but keeps the name; otherwise the
  // change is merged in.
  const update = (change, whole = false) => { chosen = normalLook(whole ? { ...change, name: chosen.name } : { ...chosen, ...change }); preview?.setLook(chosen); refresh(); };
  const refresh = () => {
    for (const applyGroup of groups) applyGroup();
    for (const button of moodButtons) button.setAttribute('aria-pressed', String(button.dataset.value === mood));
    moodLine.textContent = MOOD_LABELS[mood];
  };
  const cancel = make(doc, 'button', { type: 'button', textContent: 'Cancel' });
  const saveButton = make(doc, 'button', { type: 'submit', className: 'bread-save', textContent: 'Save' });
  showPresets();
  form.append(
    make(doc, 'header', {}, make(doc, 'h2', { id: 'bread-customizer-title', textContent: 'Your bread' }), surprise),
    stage,
    make(doc, 'fieldset', {}, make(doc, 'legend', { textContent: 'Name' }), make(doc, 'div', { className: 'bread-describe' }, nameField)),
    make(doc, 'fieldset', {}, make(doc, 'legend', { textContent: 'Describe it' }), make(doc, 'div', { className: 'bread-describe' }, describe, apply), understood),
    make(doc, 'fieldset', {}, make(doc, 'legend', { textContent: 'Presets' }), presets),
    choiceGroup('Bread', 'kind', KINDS),
    choiceGroup('Crust colour', 'color', COLORS, { swatches: true }),
    choiceGroup('Texture', 'texture', TEXTURES),
    make(doc, 'div', { className: 'bread-extras' }, ...EXTRA_SLOTS.map(([slot, title]) => choiceGroup(title, slot, EXTRAS[slot]))),
    choiceGroup('Arms and legs', 'limbs', LIMB_COLORS, { swatches: true, custom: 'Any arm and leg colour' }),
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
    dialog.querySelector('.bread-choices:not(.bread-presets) button[aria-pressed="true"]')?.focus();
  });
}
