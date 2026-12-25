// The window for a noid: its name, as the title, over a large live preview. The
// noid turns into what it is called. Saying what it is instead is done in the
// chat. Used by the app and the browser extension's side panel, so it brings its own small stylesheet.
import { DEFAULT_LOOK, NAME_LENGTH, normalLook } from './noid-look.mjs';
import { mountNoid, noidElement } from './noid.mjs';

const STYLE = `
.noid-dialog { border: 0; border-radius: 1rem; padding: 0; width: min(26rem, calc(100vw - 1.5rem)); max-height: calc(100dvh - 1.5rem);
  color: inherit; background: var(--paper, #fff); box-shadow: 0 24px 60px rgba(30, 28, 40, .25); overflow: auto; }
.noid-dialog::backdrop { background: rgba(30, 28, 40, .32); }
.noid-dialog form { display: grid; gap: .9rem; padding: 1.1rem 1.2rem 1.2rem; margin: 0; }
.noid-dialog header { display: flex; align-items: center; justify-content: space-between; gap: .5rem; }
.noid-dialog .noid-title { flex: 1; min-width: 0; margin: 0; padding: .4rem .7rem; border: 1px solid var(--line, #ddd); border-radius: .6rem; font: inherit; font-size: 1.05rem; font-weight: 700; color: inherit; background: transparent; }
.noid-dialog .noid-title:focus { outline: 2px solid var(--accent, currentColor); outline-offset: 1px; }
.noid-dialog .noid-stage { display: grid; justify-items: center; gap: .2rem; padding: .8rem; border-radius: .9rem; color: var(--muted, #706f6b); background: var(--wash, #f7f7f5); }
.noid-dialog .noid-stage svg { width: 12rem; height: 12rem; }
.noid-dialog .noid-stage span { font-size: .82rem; }
.noid-dialog .noid-stage span:empty { display: none; }
.noid-dialog .noid-stage .noid-unseen { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
.noid-dialog .noid-tool { display: inline-grid; place-items: center; width: 2.2rem; height: 2.2rem; padding: 0; border-radius: .6rem; cursor: pointer; font: inherit; font-size: .85rem;
  border: 1px solid var(--line, #ddd); background: var(--wash, #f7f7f5); color: inherit; }
.noid-dialog .noid-tool svg { width: 1.1rem; height: 1.1rem; }
.noid-dialog .noid-tool:hover { background: var(--paper, #fff); }
.noid-dialog button:focus-visible { outline: 2px solid var(--accent, currentColor); outline-offset: 2px; }
.noid-dialog .noid-issue { margin: 0; color: #a2422e; font-size: .85rem; }
.noid-dialog .noid-issue:empty { display: none; }
@media (pointer: coarse) { .noid-dialog .noid-tool { width: 2.75rem; height: 2.75rem; } }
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
  let chosen = normalLook(look);
  const dialog = make(doc, 'dialog', { className: 'noid-dialog' });
  dialog.setAttribute('aria-label', title);
  const svg = noidElement(doc), caption = make(doc, 'span');
  const stage = make(doc, 'div', { className: 'noid-stage' }, svg, caption);
  const preview = mountNoid(svg, { look: chosen, motion, weight: 3.4 });
  svg.style.cursor = 'pointer'; svg.addEventListener('click', () => preview.poke());
  const issue = make(doc, 'p', { className: 'noid-issue' });
  issue.setAttribute('role', 'alert');
  const nameField = make(doc, 'input', { type: 'text', className: 'noid-title', value: chosen.name, maxLength: NAME_LENGTH, placeholder: DEFAULT_LOOK.name, autocomplete: 'off' });
  nameField.setAttribute('aria-label', 'Name');
  // Under the preview: only that it could not be drawn. While it is, the noid shows it, and a screen reader is told.
  let drawing = '';
  const explain = () => { caption.className = drawing === 'drawing' ? 'noid-unseen' : ''; caption.textContent = drawing === 'drawing' ? 'Turning into it…' : drawing === 'failed' ? 'It could not be drawn just now' : ''; };
  caption.setAttribute('aria-live', 'polite');
  const tool = (label, innerHTML) => { const node = make(doc, 'button', { type: 'button', className: 'noid-tool', title: label, innerHTML }); node.setAttribute('aria-label', label); return node; };
  const closeButton = tool('Close', CLOSE); closeButton.autofocus = true; // so a phone's keyboard waits for a tap on the name
  const form = make(doc, 'form', { method: 'dialog' },
    make(doc, 'header', {}, nameField, closeButton),
    stage,
    issue);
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
    let drawn = nameField.value, about = chosen.about;
    const words = () => ({ name: nameField.value, about: nameField.value === drawn ? about : '' });
    // Drawing waits until the person has finished with the name.
    const settle = () => { if (drawn === nameField.value) return persist(); drawn = nameField.value; about = ''; return persist(true); };
    nameField.addEventListener('input', () => {
      // A new name is what it becomes, whatever the chat was told it is.
      chosen = normalLook({ ...chosen, ...words() });
      clearTimeout(timer); timer = setTimeout(persist, 600);
    });
    nameField.addEventListener('change', () => void settle());
    watch?.((next, status) => {
      if (nameField.value === drawn) about = next.about;
      chosen = normalLook({ ...next, ...words() });
      preview.setLook(chosen); preview.setBecoming(status === 'drawing'); drawing = status; explain();
    });
    // Enter in the field is done with it rather than closing the window.
    form.addEventListener('submit', event => { event.preventDefault(); void settle(); });
    let closing = false;
    const finish = async () => { if (closing) return; closing = true; watch?.(undefined); await settle(); preview.dispose(); dialog.remove(); resolve(result); };
    closeButton.addEventListener('click', () => dialog.close());
    dialog.addEventListener('close', () => void finish());
    dialog.addEventListener('click', event => { if (event.target === dialog) dialog.close(); });
    dialog.showModal();
  });
}
