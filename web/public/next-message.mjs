// The next message, suggested in grey in the empty composer after a reply.
// Tab takes it, Escape clears it, and typing hides it. A click only places the
// cursor, as in any text box; a touch screen has no Tab, so there a tap on the
// words takes it once the box is already in use.
export function nextMessage({ input, box, ask, shown }) {
  let context, last, text = '', wanted;
  const usable = () => text && !input.value && !input.disabled && !input.readOnly;
  const clear = () => { if (!text) return; text = ''; shown(); };
  function take() {
    const value = text; text = '';
    input.focus(); input.value = value; input.dispatchEvent(new Event('input', { bubbles: true })); input.setSelectionRange(value.length, value.length); shown();
  }
  input.addEventListener('keydown', event => {
    if (event.defaultPrevented || !usable() || event.shiftKey || event.ctrlKey || event.metaKey || event.altKey) return;
    if (event.key === 'Tab') { event.preventDefault(); take(); } else if (event.key === 'Escape') { event.preventDefault(); clear(); }
  });
  let using = false;
  box.addEventListener('pointerdown', event => { using = event.pointerType === 'touch' && box.contains(document.activeElement); }, true);
  box.addEventListener('click', event => {
    if (!using) return;
    const at = usable() && box.querySelector('.cm-placeholder')?.getBoundingClientRect(); // the grey words let clicks through
    if (at && event.clientX >= at.left && event.clientX <= at.right && event.clientY >= at.top && event.clientY <= at.bottom) take();
  });
  return {
    text: () => text,
    // reply names the newest finished reply, or is empty while one is being
    // written. Replies already there when a chat opens get no suggestion, so
    // looking through old chats never asks the model.
    update(chat, reply) {
      if (chat !== context) { context = chat; last = reply; wanted = undefined; clear(); return; }
      if (!reply) { wanted = undefined; clear(); return; }
      if (reply === last) return;
      last = reply; clear();
      if (document.hidden || input.value) return;
      const mine = wanted = {};
      ask(chat, reply).then(value => { if (mine !== wanted || !value) return; text = value; shown(); }, () => {}); // no suggestion is not worth an error
    },
  };
}
