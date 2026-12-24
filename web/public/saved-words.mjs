// Text edited on a page itself, such as a skill's steps. It saves by itself when
// the box is left. An action pressed right after typing waits for that save and
// then goes to the page as it is now, so neither is lost.
import { element } from './text.mjs';

export function wordsBox({ label, value = '', limit, readOnly = false, rows = 1, save }) {
  const box = element('textarea', undefined, 'saved-words');
  box.value = value; box.rows = rows; box.readOnly = readOnly; box.dataset.words = label; box.dataset.saved = value;
  if (limit) box.maxLength = limit;
  box.setAttribute('aria-label', label);
  box.addEventListener('change', () => { if (box.value !== box.dataset.saved) save(box.value); });
  return box;
}

export function savedWords({ panel, busy, run }) {
  let send, timer;
  const later = () => { clearTimeout(timer); timer = setTimeout(() => busy() ? later() : void run(settle), 250); };
  async function settle() {
    if (!send) return;
    const now = send, before = panel()?.id; let working = false;
    send = undefined; clearTimeout(timer);
    await now();
    for (let i = 0; i < 200; i++) {
      const next = panel(), loading = /^Working/.test(next?.notice || '');
      if (!loading && (working || next?.id !== before)) return;
      working ||= loading;
      await new Promise(resolve => setTimeout(resolve, 50));
    }
  }
  return {
    waiting: () => !!send, settle,
    hold(next) { send = next; later(); },
    // The row an action was meant for, on the page as it is after the save.
    async place(from, row) {
      await settle();
      const next = panel(), at = row === undefined ? undefined : next?.rows?.findIndex(item => item.label === from.rows[row].label);
      if (!next || next.title !== from.title || at === -1) throw Error('This view changed. Review it and try again.');
      return { id: next.id, ...(at === undefined ? {} : { row: at }) };
    },
    // A page drawn again keeps what is being typed.
    keep() {
      const box = document.activeElement?.matches?.('textarea[data-words]') ? document.activeElement : undefined;
      if (!box || box.value === box.dataset.saved) return () => {};
      const { value, selectionStart, selectionEnd } = box, label = box.dataset.words;
      return () => {
        const next = [...document.querySelectorAll('textarea[data-words]')].find(item => item.dataset.words === label);
        if (!next) return;
        next.value = value; next.focus(); next.setSelectionRange(selectionStart, selectionEnd);
      };
    },
  };
}
