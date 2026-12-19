// The window for your bread: a large live preview, its name, and a button
// that picks a new look at random. Everything else about the look is
// changed by asking Hot Cross Buns in the chat. Used by the web app and the
// browser extension's side panel, so it brings its own small stylesheet
// (based on the host page's colours where they exist).
import { KINDS, TEXTURES, COLORS, EXTRAS, EXTRA_SLOTS, LIMB_COLORS, DEFAULT_LOOK, NAME_LENGTH, normalLook } from '../public/bread-look.mjs';

const STYLE = `
.bread-customizer { border: 0; border-radius: 1rem; padding: 0; width: min(26rem, calc(100vw - 1.5rem)); max-height: calc(100dvh - 1.5rem);
  color: inherit; background: var(--paper, #fff); box-shadow: 0 24px 60px rgba(40, 30, 20, .25); overflow: auto; }
.bread-customizer::backdrop { background: rgba(40, 32, 24, .32); }
.bread-customizer form { display: grid; gap: .9rem; padding: 1.1rem 1.2rem 1.2rem; margin: 0; }
.bread-customizer header { display: flex; align-items: center; justify-content: space-between; gap: .5rem; }
.bread-customizer h2 { margin: 0; font-size: 1.05rem; }
.bread-customizer .bread-stage { display: grid; place-items: center; height: 13rem; border-radius: .9rem;
  background: radial-gradient(circle at 50% 38%, #fffaf0 0, #f3e6d2 70%, #ead8bf 100%); }
.bread-customizer .bread-stage canvas { width: 13rem; height: 13rem; }
.bread-customizer .bread-stage .bread-fallback { font-size: 5rem; }
.bread-customizer .bread-name-field { display: grid; gap: .35rem; font-size: .78rem; font-weight: 600; letter-spacing: .03em; text-transform: uppercase; color: var(--muted, #706f6b); }
.bread-customizer .bread-name-field input { font: inherit; font-size: .95rem; font-weight: 400; letter-spacing: 0; text-transform: none; color: inherit;
  padding: .5rem .75rem; border-radius: .6rem; border: 1px solid var(--line, #ddd); background: var(--paper, #fff); }
.bread-customizer :is(.bread-surprise, .bread-close) { display: inline-grid; place-items: center; width: 2.2rem; height: 2.2rem; padding: 0; border-radius: .6rem; cursor: pointer;
  border: 1px solid var(--line, #ddd); background: var(--wash, #f7f7f5); color: inherit; }
.bread-customizer :is(.bread-surprise, .bread-close):hover { background: var(--paper, #fff); }
.bread-customizer :is(.bread-surprise, .bread-close) svg { width: 1.1rem; height: 1.1rem; }
.bread-customizer .bread-hint { margin: 0; font-size: .82rem; color: var(--muted, #706f6b); }
.bread-customizer header > span { display: flex; gap: .4rem; }
.bread-customizer .bread-undo { font: inherit; font-size: .85rem; height: 2.2rem; padding: 0 .75rem; border-radius: .6rem; cursor: pointer;
  border: 1px solid var(--line, #ddd); background: var(--wash, #f7f7f5); color: inherit; animation: bread-undo-in 160ms ease-out; }
.bread-customizer .bread-undo:hover:not(:disabled) { background: var(--paper, #fff); }
.bread-customizer .bread-undo:disabled { opacity: .5; cursor: default; }
.bread-customizer .bread-undo[hidden] { display: none; }
@keyframes bread-undo-in { from { opacity: 0; transform: translateX(.4rem); } }
@media (prefers-reduced-motion: reduce) { .bread-customizer .bread-undo { animation: none; } }
.bread-customizer .bread-issue { margin: 0; color: #a2422e; font-size: .85rem; }
.bread-customizer .bread-issue:empty { display: none; }
@media (max-width: 34rem) {
  .bread-customizer { width: 100vw; max-width: 100vw; margin: auto 0 0; border-radius: 1rem 1rem 0 0; }
  .bread-customizer .bread-stage { height: 11rem; }
  .bread-customizer .bread-stage canvas { width: 11rem; height: 11rem; }
}
@media (prefers-color-scheme: dark) {
  .bread-customizer .bread-stage { background: radial-gradient(circle at 50% 38%, #3a332b 0, #2a241f 75%); }
}
`;
// A pair of dice (Lucide's "dices"), drawn here so the extension needs no icon set.
const DICE = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="12" height="12" x="2" y="10" rx="2" ry="2"/><path d="m17.92 14 3.5-3.5a2.24 2.24 0 0 0 0-3l-5-4.92a2.24 2.24 0 0 0-3 0L10 6"/><path d="M6 18h.01"/><path d="M10 14h.01"/><path d="M15 6h.01"/><path d="M18 9h.01"/></svg>';

// A cross (Lucide's "x"), to close the window.
const CLOSE = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>';

// A look picked at random: any bread, colour and texture, a few extras.
export function randomLook(random = Math.random) {
  const any = list => list[Math.floor(random() * list.length)][0];
  const next = { kind: any(KINDS), color: any(COLORS), texture: any(TEXTURES), limbs: random() < 0.7 ? DEFAULT_LOOK.limbs : any(LIMB_COLORS) };
  for (const [slot] of EXTRA_SLOTS) next[slot] = ['eyes', 'mouth'].includes(slot) || random() < 0.4 ? any(EXTRAS[slot]) : EXTRAS[slot][0][0];
  return next;
}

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

// Opens the customizer. Every change is saved as it is made: a new look at
// once, the name shortly after typing stops, and anything still unsaved when
// the window closes. `save(look)` stores a look and may throw a readable
// error. Resolves with the last saved look, or undefined if nothing was saved.
export function openCustomizer({ mountBread, look, save, doc = globalThis.document, motion = true }) {
  ensureStyle(doc);
  let chosen = normalLook(look), preview;
  const dialog = make(doc, 'dialog', { className: 'bread-customizer' });
  dialog.setAttribute('aria-labelledby', 'bread-customizer-title');
  const form = make(doc, 'form', { method: 'dialog' });
  const stage = make(doc, 'div', { className: 'bread-stage' });
  try {
    const canvas = make(doc, 'canvas');
    canvas.setAttribute('role', 'img');
    canvas.setAttribute('aria-label', 'Preview of your bread');
    stage.append(canvas);
    preview = mountBread(canvas, { look: chosen, stage: true, motion });
  } catch {
    stage.replaceChildren(make(doc, 'span', { className: 'bread-fallback', textContent: '🍞' }));
  }
  const issue = make(doc, 'p', { className: 'bread-issue' });
  issue.setAttribute('role', 'alert');

  // What it is called, shown under the bread at the top of the chat.
  const nameField = make(doc, 'input', { type: 'text', value: chosen.name, maxLength: NAME_LENGTH, placeholder: DEFAULT_LOOK.name, autocomplete: 'off' });

  // A new look at random; the name stays.
  const surprise = make(doc, 'button', { type: 'button', className: 'bread-surprise', title: 'Surprise me', innerHTML: DICE });
  surprise.setAttribute('aria-label', 'Surprise me');
  const closeButton = make(doc, 'button', { type: 'button', className: 'bread-close', title: 'Close', innerHTML: CLOSE });
  closeButton.setAttribute('aria-label', 'Close');
  // Shown after the first new look, until the window closes: each press goes back one look.
  const undo = make(doc, 'button', { type: 'button', className: 'bread-undo', textContent: 'Undo', hidden: true });
  undo.setAttribute('aria-label', 'Undo the last new look');
  form.append(
    make(doc, 'header', {}, make(doc, 'h2', { id: 'bread-customizer-title', textContent: 'Your bread' }), make(doc, 'span', {}, undo, surprise, closeButton)),
    stage,
    make(doc, 'label', { className: 'bread-name-field' }, 'Name', nameField),
    make(doc, 'p', { className: 'bread-hint', textContent: 'To change how it looks, ask Hot Cross Buns in the chat, such as “make my bread a croissant in a beret”.' }),
    issue,
  );
  dialog.append(form);
  doc.body.append(dialog);

  return new Promise(resolve => {
    let result, stored = JSON.stringify(chosen), saving = Promise.resolve(), timer;
    // Saves run one at a time, and only when the look differs from the last one stored.
    const persist = () => {
      clearTimeout(timer);
      saving = saving.then(async () => {
        const next = chosen, key = JSON.stringify(next);
        if (key === stored) return;
        try { result = normalLook(await save(next) ?? next); stored = key; issue.textContent = ''; }
        catch (error) { issue.textContent = error?.message || 'Your bread was not saved. Try again.'; }
      });
      return saving;
    };
    nameField.addEventListener('input', () => {
      chosen = normalLook({ ...chosen, name: nameField.value });
      clearTimeout(timer); timer = setTimeout(persist, 600);
    });
    // Looks before each new one, so Undo can step back through them; the name is kept as typed.
    const earlier = [];
    const show = next => { chosen = normalLook({ ...next, name: chosen.name }); preview?.setLook(chosen); void persist(); };
    surprise.addEventListener('click', () => {
      earlier.push(chosen); show(randomLook());
      undo.hidden = false; undo.disabled = false;
    });
    undo.addEventListener('click', () => {
      if (!earlier.length) return;
      show(earlier.pop());
      undo.disabled = !earlier.length;
    });
    // Enter in the name field saves it now rather than closing the window.
    form.addEventListener('submit', event => { event.preventDefault(); void persist(); });
    let closing = false;
    const finish = async () => {
      if (closing) return; closing = true;
      await persist();
      preview?.dispose(); dialog.remove(); resolve(result);
    };
    closeButton.addEventListener('click', () => dialog.close());
    dialog.addEventListener('close', () => void finish(), { once: true });
    dialog.showModal();
    nameField.focus();
  });
}
