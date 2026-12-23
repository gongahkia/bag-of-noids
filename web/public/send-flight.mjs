// Sending a message: the typed text lifts out of the message box and settles
// into its bubble in the chat. A copy of the text is drawn over the box, the
// box's own text is hidden, and when the sent message appears in the chat the
// copy moves and reshapes into that bubble (position, width, size, colour,
// corners) before the real bubble takes its place. If the message doesn't
// appear in time the copy fades away. Nothing moves with Reduce motion on.
const squash = text => String(text || '').replace(/\s+/g, ' ').trim();

export function sendFlight({ input, transcript, root = input.ownerDocument }) {
  const view = root.defaultView;
  const reduced = view?.matchMedia?.('(prefers-reduced-motion: reduce)');
  let flight;

  // What shows the typed text: the rich editor when it is in use, else the box.
  const surface = () => {
    const editor = root.querySelector('.rich-composer .cm-content');
    return editor?.getClientRects().length ? { text: editor.querySelector('.cm-line') || editor, hide: editor.closest('.rich-composer') } : { text: input, hide: input };
  };
  const userTurns = () => [...transcript.querySelectorAll('article.turn.user')];
  // The sent message: a user message newer than the launch, with the same text.
  const target = () => {
    if (!flight) return;
    const turns = userTurns();
    for (let index = turns.length - 1; index >= Math.min(flight.before, turns.length - 1) && index >= 0; index--) {
      const content = turns[index].querySelector(':scope > .response-content');
      if (content && squash(content.textContent) === flight.text) return content;
    }
  };
  function restoreBox() { for (const node of root.querySelectorAll('.sending')) node.classList.remove('sending'); }
  function finish() {
    if (!flight) return;
    const { ghost, timer } = flight;
    flight = undefined;
    view.clearTimeout(timer);
    ghost.remove();
    for (const node of transcript.querySelectorAll('.response-content.arriving')) node.classList.remove('arriving');
    // The box is normally empty by now; if the text is still there, show it.
    view.setTimeout(restoreBox, squash(input.value) ? 1500 : 0);
  }
  function fade() {
    if (!flight || flight.flying) return;
    flight.flying = true;
    flight.ghost.animate([{ opacity: 1, transform: 'none' }, { opacity: 0, transform: 'translateY(-14px)' }], { duration: 220, easing: 'ease-in', fill: 'forwards' })
      .finished.then(finish, finish);
  }
  function fly(content) {
    if (!flight || flight.flying) return;
    flight.flying = true;
    content.classList.add('arriving');
    const { ghost, start } = flight;
    const end = content.getBoundingClientRect(), style = view.getComputedStyle(content);
    const frame = rect => ({ left: rect.left + 'px', top: rect.top + 'px', width: rect.width + 'px' });
    ghost.animate([
      { ...frame(start.rect), fontSize: start.fontSize, padding: '0px', borderRadius: '.3rem', backgroundColor: 'rgba(0,0,0,0)' },
      { offset: .35, transform: 'scale(1.015)' },
      { ...frame(end), fontSize: style.fontSize, padding: style.padding, borderRadius: style.borderRadius, backgroundColor: style.backgroundColor, transform: 'none' },
    ], { duration: 420, easing: 'cubic-bezier(.2,.8,.2,1)', fill: 'forwards' }).finished.then(finish, finish);
  }

  // Box text is cleared once the draft is sent; it shows again if typing starts.
  input.addEventListener('input', () => { if (!flight || squash(input.value) !== flight.text) restoreBox(); });

  return {
    // Called just before the message is sent.
    launch(text) {
      finish();
      const words = squash(text);
      if (!words || reduced?.matches || root.documentElement.hasAttribute('data-still-send') || typeof Element.prototype.animate !== 'function') return;
      const shown = surface();
      const box = shown.text.getBoundingClientRect(), style = view.getComputedStyle(shown.text);
      const inset = side => (parseFloat(style['padding' + side]) || 0) + (parseFloat(style['border' + side + 'Width']) || 0);
      const rect = { left: box.left + inset('Left'), top: box.top + inset('Top'), width: Math.max(0, box.width - inset('Left') - inset('Right')) };
      const ghost = root.createElement('div');
      ghost.className = 'send-flight';
      ghost.setAttribute('aria-hidden', 'true');
      ghost.textContent = String(text).trim();
      Object.assign(ghost.style, { left: rect.left + 'px', top: rect.top + 'px', width: rect.width + 'px', font: style.font, lineHeight: style.lineHeight, letterSpacing: style.letterSpacing, color: style.color });
      root.body.append(ghost);
      shown.hide.classList.add('sending');
      flight = { text: words, ghost, start: { rect, fontSize: style.fontSize }, before: userTurns().length, timer: view.setTimeout(fade, 6000) };
    },
    // The chat was drawn again: find the sent message, or keep it hidden
    // under the moving copy.
    rendered() {
      if (!flight) return;
      const content = target();
      if (!content) return;
      if (flight.flying) content.classList.add('arriving');
      else fly(content);
    },
    // The send failed: put the text back in the box.
    cancel() { if (flight) { flight.flying = true; finish(); } restoreBox(); },
  };
}
