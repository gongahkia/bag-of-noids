// The window for a noid: a large live preview, its name, what it is, and a
// button that saves the preview as a GIF. The noid turns into what it is called or
// said to be. Pressing the preview shows its next mood. Used by the app
// and the browser extension's side panel, so it brings its own small stylesheet.
import { ABOUT_LENGTH, DEFAULT_LOOK, MOODS, MOOD_LABELS, NAME_LENGTH, normalLook } from './noid-look.mjs';
import { mountNoid, noidElement, noidGif } from './noid.mjs';

const STYLE = `
.noid-dialog { border: 0; border-radius: 1rem; padding: 0; width: min(26rem, calc(100vw - 1.5rem)); max-height: calc(100dvh - 1.5rem);
  color: inherit; background: var(--paper, #fff); box-shadow: 0 24px 60px rgba(30, 28, 40, .25); overflow: auto; }
.noid-dialog::backdrop { background: rgba(30, 28, 40, .32); }
.noid-dialog form { display: grid; gap: .9rem; padding: 1.1rem 1.2rem 1.2rem; margin: 0; }
.noid-dialog header { display: flex; align-items: center; justify-content: space-between; gap: .5rem; }
.noid-dialog h2 { margin: 0; font-size: 1.05rem; }
.noid-dialog .noid-stage { display: grid; justify-items: center; gap: .2rem; width: 100%; padding: .8rem; border: 0; border-radius: .9rem; cursor: pointer; font: inherit; color: var(--muted, #706f6b); background: var(--wash, #f7f7f5); }
.noid-dialog .noid-stage svg { width: 12rem; height: 12rem; }
.noid-dialog .noid-stage span { font-size: .82rem; }
.noid-dialog .noid-name-field { display: grid; gap: .35rem; font-size: .82rem; color: var(--muted, #706f6b); }
.noid-dialog .noid-name-field input { font: inherit; font-size: .95rem; color: inherit; padding: .5rem .75rem; border-radius: .6rem; border: 1px solid var(--line, #ddd); background: var(--paper, #fff); }
.noid-dialog :is(.noid-tool, .noid-gif) { display: inline-grid; place-items: center; height: 2.2rem; padding: 0 .75rem; border-radius: .6rem; cursor: pointer; font: inherit; font-size: .85rem;
  border: 1px solid var(--line, #ddd); background: var(--wash, #f7f7f5); color: inherit; }
.noid-dialog .noid-tool { width: 2.2rem; padding: 0; }
.noid-dialog .noid-tool svg { width: 1.1rem; height: 1.1rem; }
.noid-dialog .noid-gif { justify-self: start; }
.noid-dialog :is(.noid-tool, .noid-gif):hover:not(:disabled) { background: var(--paper, #fff); }
.noid-dialog button:disabled { opacity: .5; cursor: default; }
.noid-dialog button:focus-visible { outline: 2px solid var(--accent, currentColor); outline-offset: 2px; }
.noid-dialog .noid-hint { margin: 0; font-size: .82rem; color: var(--muted, #706f6b); }
.noid-dialog .noid-issue { margin: 0; color: #a2422e; font-size: .85rem; }
.noid-dialog .noid-issue:empty { display: none; }
@media (max-width: 34rem) {
  .noid-dialog { width: 100vw; max-width: 100vw; margin: auto 0 0; border-radius: 1rem 1rem 0 0; }
  .noid-dialog .noid-stage svg { width: 10rem; height: 10rem; }
}
`;
// Lucide's "x", drawn here so the extension needs no icon set.
const CLOSE = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>';

const make = (doc, tag, props = {}, ...children) => { const node = Object.assign(doc.createElement(tag), props); node.append(...children); return node; };

// Every change is saved as it is made: the name shortly after typing stops,
// and anything still unsaved when the window closes.
// `save(look, draw)` stores the words, and with `draw` starts turning the noid into
// them; it may throw a readable error. `watch(show)` is given a function to call
// with each new look and whether one is being drawn. Resolves with the
// last saved look, or undefined if nothing was saved.
export function openNoidDialog({ look, save, watch, title = 'Your noid', doc = globalThis.document, motion = true }) {
  if (!doc.getElementById('noid-dialog-style')) doc.head.append(make(doc, 'style', { id: 'noid-dialog-style', textContent: STYLE }));
  let chosen = normalLook(look), mood = 'idle';
  const dialog = make(doc, 'dialog', { className: 'noid-dialog' });
  dialog.setAttribute('aria-labelledby', 'noid-dialog-title');
  const svg = noidElement(doc), caption = make(doc, 'span', { textContent: MOOD_LABELS[mood] });
  const stage = make(doc, 'button', { type: 'button', className: 'noid-stage', title: 'Show the next mood' }, svg, caption);
  const preview = mountNoid(svg, { look: chosen, motion, weight: 3.4 });
  const issue = make(doc, 'p', { className: 'noid-issue' });
  issue.setAttribute('role', 'alert');
  const nameField = make(doc, 'input', { type: 'text', value: chosen.name, maxLength: NAME_LENGTH, placeholder: DEFAULT_LOOK.name, autocomplete: 'off' });
  const aboutField = make(doc, 'input', { type: 'text', value: chosen.about || '', maxLength: ABOUT_LENGTH, placeholder: 'Whatever its name suggests', autocomplete: 'off' });
  const hint = make(doc, 'p', { className: 'noid-hint' });
  hint.setAttribute('aria-live', 'polite');
  const explain = status => { hint.textContent = status === 'drawing' ? 'Turning into it…' : status === 'failed' ? 'It could not be drawn just now, so it stays as it was. Change a word to try again.' :
    chosen.reason ? chosen.reason[0].toUpperCase() + chosen.reason.slice(1) + '.' : 'Every noid is one line.'; };
  explain();
  const tool = (label, innerHTML) => { const node = make(doc, 'button', { type: 'button', className: 'noid-tool', title: label, innerHTML }); node.setAttribute('aria-label', label); return node; };
  const closeButton = tool('Close', CLOSE);
  const gif = make(doc, 'button', { type: 'button', className: 'noid-gif', textContent: 'Save as GIF' });
  const form = make(doc, 'form', { method: 'dialog' },
    make(doc, 'header', {}, make(doc, 'h2', { id: 'noid-dialog-title', textContent: title }), closeButton),
    stage,
    make(doc, 'label', { className: 'noid-name-field' }, 'Name', nameField),
    make(doc, 'label', { className: 'noid-name-field' }, 'What it is', aboutField),
    hint, gif, issue);
  dialog.append(form);
  doc.body.append(dialog);

  return new Promise(resolve => {
    let result, stored = JSON.stringify(chosen), saving = Promise.resolve(), timer;
    // Saves run one at a time, and only when the words differ from the last ones
    // stored, or the noid is to be drawn from them.
    const persist = draw => {
      clearTimeout(timer);
      saving = saving.then(async () => {
        const next = chosen, key = JSON.stringify(next);
        if (key === stored && draw !== true) return;
        try { result = normalLook(await save(next, draw === true) ?? next); stored = key; issue.textContent = ''; }
        catch (error) { issue.textContent = error?.message || 'Your noid was not saved. Try again.'; }
      });
      return saving;
    };
    const words = () => [nameField.value, aboutField.value].join('\n');
    let drawn = words();
    // Drawing waits until the person has finished with a field.
    const settle = () => { if (drawn === words()) return persist(); drawn = words(); return persist(true); };
    for (const field of [nameField, aboutField]) {
      field.addEventListener('input', () => {
        chosen = normalLook({ ...chosen, name: nameField.value, about: aboutField.value });
        clearTimeout(timer); timer = setTimeout(persist, 600);
      });
      field.addEventListener('change', () => void settle());
    }
    watch?.((next, status) => {
      chosen = normalLook({ ...next, name: nameField.value, about: aboutField.value });
      preview.setLook(chosen); explain(status);
    });
    stage.addEventListener('click', () => { mood = MOODS[(MOODS.indexOf(mood) + 1) % MOODS.length]; caption.textContent = MOOD_LABELS[mood]; preview.setMood(mood); preview.nudge(.5); });
    gif.addEventListener('click', async () => {
      gif.disabled = true; gif.textContent = 'Drawing…';
      try {
        const link = make(doc, 'a', { href: URL.createObjectURL(await noidGif(chosen, { mood })), download: `${chosen.name.replace(/[^\p{L}\p{N}]+/gu, '-') || 'noid'}-${mood}.gif` });
        link.click(); setTimeout(() => URL.revokeObjectURL(link.href), 60000); issue.textContent = '';
      } catch { issue.textContent = 'The GIF could not be drawn. Try again.'; }
      gif.disabled = false; gif.textContent = 'Save as GIF';
    });
    // Enter in a field is done with it rather than closing the window.
    form.addEventListener('submit', event => { event.preventDefault(); void settle(); });
    let closing = false;
    const finish = async () => { if (closing) return; closing = true; watch?.(undefined); await settle(); preview.dispose(); dialog.remove(); resolve(result); };
    closeButton.addEventListener('click', () => dialog.close());
    dialog.addEventListener('close', () => void finish());
    dialog.addEventListener('click', event => { if (event.target === dialog) dialog.close(); });
    dialog.showModal();
  });
}
