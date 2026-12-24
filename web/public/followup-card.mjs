import { element } from './text.mjs';
import { card } from './card.mjs';

// Follow-ups Bag of Noids raises itself at the end of the main chat, as
// one of its own messages: things that need you, are due, are blocked, or
// are checks running late (web/followups.mjs picks them). "Ask about this"
// starts a message about one item; "Dismiss" drops one item while it stays
// the same; "That's wrong…" asks what is wrong and sends that to the chat so
// the assistant can fix what the item came from, then drops it; "Not now"
// puts them all off until the next day.
export function askText(item) {
  return `Let’s follow up on “${item.title}”${item.detail ? ` (${item.detail})` : ''}. What should I do next?`;
}

export function followupCorrection(item, correction) {
  return `The follow-up “${item.title}”${item.detail ? ` (${item.detail})` : ''} is wrong: ${correction.trim()}\nPlease fix what it is based on, and keep this in mind for next time.`;
}

// What one follow-up looks like as a card (card.mjs). Every kind goes
// through here; only the data differs. A setup step (setup-checklist.mjs)
// has a button that does the step; any other item can be asked about,
// dismissed, or corrected.
export function followupView(item, { ask, act, drop, correct, basket } = {}) {
  const step = item.action?.label;
  if (step) {
    return { kind: item.kind || 'setup', eyebrow: item.section, title: item.title, body: item.body || item.detail, image: item.image,
      actions: [
        { label: step, ariaLabel: step.replace(/…$/, '') + ': ' + item.title, onClick: () => act?.(item) },
        { label: 'Dismiss', tone: 'quiet', ariaLabel: 'Dismiss ' + item.title, onClick: () => drop?.(item) },
      ] };
  }
  // Something from a friend's bag, or one of the person's own laptops, is
  // answered on its page.
  if (item.kind === 'basket' || item.kind === 'laptops') {
    const open = item.kind === 'basket' ? 'Open basket' : 'Open laptops';
    return { kind: item.kind, eyebrow: item.section, title: item.title, body: item.body || item.detail, image: item.image,
      actions: [
        { label: open, ariaLabel: open + ': ' + item.title, onClick: () => basket?.(item) },
        { label: 'Dismiss', tone: 'quiet', ariaLabel: 'Dismiss ' + item.title, onClick: () => drop?.(item) },
      ] };
  }
  const form = element('form', undefined, 'followup-correct');
  form.hidden = true;
  const field = element('input');
  field.type = 'text'; field.maxLength = 500; field.required = true;
  field.placeholder = 'What’s wrong with it?';
  field.setAttribute('aria-label', 'What is wrong with ' + item.title);
  const sendButton = element('button', 'Send correction', 'secondary');
  sendButton.type = 'submit';
  const cancel = element('button', 'Cancel', 'quiet');
  cancel.type = 'button';
  form.append(field, sendButton, cancel);
  let wrongButton;
  const toggle = open => { form.hidden = !open; wrongButton?.setAttribute('aria-expanded', String(open)); if (open) field.focus(); };
  cancel.addEventListener('click', () => toggle(false));
  form.addEventListener('submit', event => {
    event.preventDefault();
    if (!field.value.trim()) return;
    correct?.(item, field.value);
  });
  return { kind: item.kind, eyebrow: item.section, title: item.title, body: item.body || item.detail, image: item.image, extra: form,
    actions: [
      { label: 'Ask about this', ariaLabel: 'Ask about ' + item.title, onClick: () => ask?.(item) },
      { label: 'Dismiss', tone: 'quiet', ariaLabel: 'Dismiss ' + item.title, onClick: () => drop?.(item) },
      { label: 'That’s wrong…', tone: 'quiet', ariaLabel: 'Correct ' + item.title, expanded: false, onClick: button => { wrongButton = button; toggle(form.hidden); } },
    ] };
}

export function followupCard(followups, { ask, act, dismiss, drop, correct, basket, overview, disabled = false } = {}) {
  const items = followups?.items || [];
  if (!items.length) return;
  const wrapper = element('article', undefined, 'turn assistant followup-card');
  wrapper.setAttribute('aria-label', 'Follow-ups from Bag of Noids');
  wrapper.dataset.followups = items.map(item => item.id).join(' ');
  wrapper.append(element('p', items.length === 1 ? 'One thing to follow up on while you’re here:' : `${items.length} things to follow up on while you’re here:`, 'followup-lead'));
  const list = element('ul', undefined, 'followup-list');
  for (const item of items) {
    const node = card(followupView(item, { ask, act, drop, correct, basket }), { tag: 'li', disabled });
    node.classList.add('followup-item');
    node.dataset.followup = item.id;
    list.append(node);
  }
  const controls = element('div', undefined, 'meta followup-controls');
  const later = element('button', 'Not now', 'quiet');
  later.type = 'button'; later.disabled = disabled;
  later.addEventListener('click', () => dismiss?.(items.map(item => item.id)));
  controls.append(later);
  if (overview) {
    const all = element('button', 'See everything', 'quiet');
    all.type = 'button';
    all.addEventListener('click', overview);
    controls.append(all);
  }
  wrapper.append(list, controls);
  return wrapper;
}
