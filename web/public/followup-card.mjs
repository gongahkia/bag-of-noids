import { element } from './text.mjs';

// Follow-ups Hot Cross Buns raises itself at the end of the main chat, as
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

export function followupCard(followups, { ask, act, dismiss, drop, correct, overview, disabled = false } = {}) {
  const items = followups?.items || [];
  if (!items.length) return;
  const card = element('article', undefined, 'turn assistant followup-card');
  card.setAttribute('aria-label', 'Follow-ups from Hot Cross Buns');
  card.dataset.followups = items.map(item => item.id).join(' ');
  card.append(element('p', items.length === 1 ? 'One thing to follow up on while you’re here:' : `${items.length} things to follow up on while you’re here:`, 'followup-lead'));
  const list = element('ul', undefined, 'followup-list');
  for (const item of items) {
    const row = element('li', undefined, 'followup-item');
    const text = element('div', undefined, 'followup-text');
    text.append(element('span', item.section, 'followup-section'), element('strong', item.title));
    if (item.detail) text.append(element('span', item.detail, 'hint'));
    // A setup step (setup-checklist.mjs) has a button that does the step.
    const step = item.action?.label;
    const askButton = element('button', step || 'Ask about this', 'secondary');
    askButton.type = 'button'; askButton.disabled = disabled;
    askButton.setAttribute('aria-label', step ? step.replace(/…$/, '') + ': ' + item.title : 'Ask about ' + item.title);
    askButton.addEventListener('click', () => step ? act?.(item) : ask?.(item));
    const actions = element('div', undefined, 'followup-actions');
    const dropButton = element('button', 'Dismiss', 'quiet');
    dropButton.type = 'button'; dropButton.disabled = disabled;
    dropButton.setAttribute('aria-label', 'Dismiss ' + item.title);
    dropButton.addEventListener('click', () => drop?.(item));
    const wrongButton = element('button', 'That’s wrong…', 'quiet');
    wrongButton.type = 'button'; wrongButton.disabled = disabled;
    wrongButton.setAttribute('aria-label', 'Correct ' + item.title);
    wrongButton.setAttribute('aria-expanded', 'false');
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
    const toggle = open => { form.hidden = !open; wrongButton.setAttribute('aria-expanded', String(open)); if (open) field.focus(); };
    wrongButton.addEventListener('click', () => toggle(form.hidden));
    cancel.addEventListener('click', () => toggle(false));
    form.addEventListener('submit', event => {
      event.preventDefault();
      if (!field.value.trim()) return;
      correct?.(item, field.value);
    });
    actions.append(askButton, dropButton);
    if (!step) actions.append(wrongButton);
    row.append(text, actions, form);
    list.append(row);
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
  card.append(list, controls);
  return card;
}
