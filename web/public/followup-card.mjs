import { element } from './text.mjs';

// Follow-ups Hot Cross Buns raises itself at the end of the main chat, as
// one of its own messages: things that need you, are due, are blocked, or
// are checks running late (web/followups.mjs picks them). "Ask about this"
// starts a message about one item; "Not now" puts them all off until the
// next day.
export function askText(item) {
  return `Let’s follow up on “${item.title}”${item.detail ? ` (${item.detail})` : ''}. What should I do next?`;
}

export function followupCard(followups, { ask, dismiss, overview, disabled = false } = {}) {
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
    const askButton = element('button', 'Ask about this', 'secondary');
    askButton.type = 'button'; askButton.disabled = disabled;
    askButton.setAttribute('aria-label', 'Ask about ' + item.title);
    askButton.addEventListener('click', () => ask?.(item));
    row.append(text, askButton);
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
