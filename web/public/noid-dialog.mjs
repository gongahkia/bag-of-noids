// The window for a noid: a large live preview, its name, a button that picks a
// new look at random, and one that saves the preview as a GIF. Pressing the
// preview shows its next mood. Everything else about the look is changed by
// asking in the chat. Used by the app and the browser extension's side panel, so
// it brings its own small stylesheet.
import { DEFAULT_LOOK, MOODS, MOOD_LABELS, NAME_LENGTH, normalLook, randomLook } from './noid-look.mjs';
import { mountNoid, noidElement, noidGif } from './noid.mjs';

const STYLE = `
.noid-dialog { border: 0; border-radius: 1rem; padding: 0; width: min(26rem, calc(100vw - 1.5rem)); max-height: calc(100dvh - 1.5rem);
  color: inherit; background: var(--paper, #fff); box-shadow: 0 24px 60px rgba(30, 28, 40, .25); overflow: auto; }
.noid-dialog::backdrop { background: rgba(30, 28, 40, .32); }
.noid-dialog form { display: grid; gap: .9rem; padding: 1.1rem 1.2rem 1.2rem; margin: 0; }
.noid-dialog header { display: flex; align-items: center; justify-content: space-between; gap: .5rem; }
.noid-dialog header > span { display: flex; gap: .4rem; }
.noid-dialog h2 { margin: 0; font-size: 1.05rem; }
.noid-dialog .noid-stage { display: grid; justify-items: center; gap: .2rem; width: 100%; padding: .8rem; border: 0; border-radius: .9rem; cursor: pointer; font: inherit; color: var(--muted, #706f6b); background: var(--wash, #f7f7f5); }
.noid-dialog .noid-stage svg { width: 12rem; height: 12rem; }
.noid-dialog .noid-stage span { font-size: .82rem; }
.noid-dialog .noid-name-field { display: grid; gap: .35rem; font-size: .82rem; color: var(--muted, #706f6b); }
.noid-dialog .noid-name-field input { font: inherit; font-size: .95rem; color: inherit; padding: .5rem .75rem; border-radius: .6rem; border: 1px solid var(--line, #ddd); background: var(--paper, #fff); }
.noid-dialog :is(.noid-tool, .noid-undo, .noid-gif) { display: inline-grid; place-items: center; height: 2.2rem; padding: 0 .75rem; border-radius: .6rem; cursor: pointer; font: inherit; font-size: .85rem;
  border: 1px solid var(--line, #ddd); background: var(--wash, #f7f7f5); color: inherit; }
.noid-dialog .noid-tool { width: 2.2rem; padding: 0; }
.noid-dialog .noid-tool svg { width: 1.1rem; height: 1.1rem; }
.noid-dialog .noid-gif { justify-self: start; }
.noid-dialog :is(.noid-tool, .noid-undo, .noid-gif):hover:not(:disabled) { background: var(--paper, #fff); }
.noid-dialog button:disabled { opacity: .5; cursor: default; }
.noid-dialog button:focus-visible { outline: 2px solid var(--accent, currentColor); outline-offset: 2px; }
.noid-dialog [hidden] { display: none; }
.noid-dialog .noid-hint { margin: 0; font-size: .82rem; color: var(--muted, #706f6b); }
.noid-dialog .noid-issue { margin: 0; color: #a2422e; font-size: .85rem; }
.noid-dialog .noid-issue:empty { display: none; }
@media (max-width: 34rem) {
  .noid-dialog { width: 100vw; max-width: 100vw; margin: auto 0 0; border-radius: 1rem 1rem 0 0; }
  .noid-dialog .noid-stage svg { width: 10rem; height: 10rem; }
}
`;
// Lucide's "dices" and "x", drawn here so the extension needs no icon set.
const DICE = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="12" height="12" x="2" y="10" rx="2" ry="2"/><path d="m17.92 14 3.5-3.5a2.24 2.24 0 0 0 0-3l-5-4.92a2.24 2.24 0 0 0-3 0L10 6"/><path d="M6 18h.01"/><path d="M10 14h.01"/><path d="M15 6h.01"/><path d="M18 9h.01"/></svg>';
const CLOSE = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>';

const make = (doc, tag, props = {}, ...children) => { const node = Object.assign(doc.createElement(tag), props); node.append(...children); return node; };

// Every change is saved as it is made: a new look at once, the name shortly
// after typing stops, and anything still unsaved when the window closes.
// `save(look)` stores a look and may throw a readable error. Resolves with the
// last saved look, or undefined if nothing was saved.
export function openNoidDialog({ look, save, title = 'Your noid', doc = globalThis.document, motion = true }) {
  if (!doc.getElementById('noid-dialog-style')) doc.head.append(make(doc, 'style', { id: 'noid-dialog-style', textContent: STYLE }));
  let chosen = normalLook(look), mood = 'idle';
  const dialog = make(doc, 'dialog', { className: 'noid-dialog' });
  dialog.setAttribute('aria-labelledby', 'noid-dialog-title');
  const svg = noidElement(doc), caption = make(doc, 'span', { textContent: MOOD_LABELS[mood] });
  const stage = make(doc, 'button', { type: 'button', className: 'noid-stage', title: 'Show the next mood' }, svg, caption);
  const preview = mountNoid(svg, { look: chosen, motion });
  const issue = make(doc, 'p', { className: 'noid-issue' });
  issue.setAttribute('role', 'alert');
  const nameField = make(doc, 'input', { type: 'text', value: chosen.name, maxLength: NAME_LENGTH, placeholder: DEFAULT_LOOK.name, autocomplete: 'off' });
  const tool = (label, innerHTML) => { const node = make(doc, 'button', { type: 'button', className: 'noid-tool', title: label, innerHTML }); node.setAttribute('aria-label', label); return node; };
  const surprise = tool('Surprise me', DICE), closeButton = tool('Close', CLOSE);
  // Shown after the first new look, until the window closes: each press goes back one look.
  const undo = make(doc, 'button', { type: 'button', className: 'noid-undo', textContent: 'Undo', hidden: true });
  undo.setAttribute('aria-label', 'Undo the last new look');
  const gif = make(doc, 'button', { type: 'button', className: 'noid-gif', textContent: 'Save as GIF' });
  const form = make(doc, 'form', { method: 'dialog' },
    make(doc, 'header', {}, make(doc, 'h2', { id: 'noid-dialog-title', textContent: title }), make(doc, 'span', {}, undo, surprise, closeButton)),
    stage,
    make(doc, 'label', { className: 'noid-name-field' }, 'Name', nameField),
    make(doc, 'p', { className: 'noid-hint', textContent: 'To change how it looks, ask in the chat, such as “make yourself a blue star that bounces”.' }),
    gif, issue);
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
        catch (error) { issue.textContent = error?.message || 'Your noid was not saved. Try again.'; }
      });
      return saving;
    };
    nameField.addEventListener('input', () => {
      chosen = normalLook({ ...chosen, name: nameField.value });
      clearTimeout(timer); timer = setTimeout(persist, 600);
    });
    const earlier = [];
    const show = next => { chosen = normalLook({ ...next, name: chosen.name }); preview.setLook(chosen); preview.nudge(); void persist(); };
    surprise.addEventListener('click', () => { earlier.push(chosen); show(randomLook()); undo.hidden = false; undo.disabled = false; });
    undo.addEventListener('click', () => { if (!earlier.length) return; show(earlier.pop()); undo.disabled = !earlier.length; });
    stage.addEventListener('click', () => { mood = MOODS[(MOODS.indexOf(mood) + 1) % MOODS.length]; caption.textContent = MOOD_LABELS[mood]; preview.setMood(mood); preview.nudge(.5); });
    gif.addEventListener('click', async () => {
      gif.disabled = true; gif.textContent = 'Drawing…';
      try {
        const link = make(doc, 'a', { href: URL.createObjectURL(await noidGif(chosen, { mood })), download: `${chosen.name.replace(/[^\p{L}\p{N}]+/gu, '-') || 'noid'}-${mood}.gif` });
        link.click(); setTimeout(() => URL.revokeObjectURL(link.href), 60000); issue.textContent = '';
      } catch { issue.textContent = 'The GIF could not be drawn. Try again.'; }
      gif.disabled = false; gif.textContent = 'Save as GIF';
    });
    // Enter in the name field saves it now rather than closing the window.
    form.addEventListener('submit', event => { event.preventDefault(); void persist(); });
    let closing = false;
    const finish = async () => { if (closing) return; closing = true; await persist(); preview.dispose(); dialog.remove(); resolve(result); };
    closeButton.addEventListener('click', () => dialog.close());
    dialog.addEventListener('close', () => void finish());
    dialog.addEventListener('click', event => { if (event.target === dialog) dialog.close(); });
    dialog.showModal();
  });
}
