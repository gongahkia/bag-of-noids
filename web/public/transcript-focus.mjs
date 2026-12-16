// Redrawing the transcript replaces every message. These keep keyboard focus
// on the same control of the same message when it still exists.
const controlsOf = message => [...message.querySelectorAll('button, a[href], [tabindex], input, textarea, select, summary')];
const nameOf = node => node.getAttribute('aria-label') || node.textContent;

export function focusPath(node, root) {
  const message = node.closest('[data-message-id]');
  if (!message || !root.contains(message)) return;
  return { id: message.dataset.messageId, index: controlsOf(message).indexOf(node), label: nameOf(node) };
}

export function restoreFocus(root, { id, index, label }) {
  const message = [...root.querySelectorAll('[data-message-id]')].find(node => node.dataset.messageId === id);
  if (!message) return;
  const controls = controlsOf(message), same = controls[index];
  const target = same && nameOf(same) === label ? same : controls.find(node => nameOf(node) === label);
  target?.focus({ preventScroll: true });
}
