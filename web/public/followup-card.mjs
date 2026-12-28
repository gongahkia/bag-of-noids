import { element } from './text.mjs';
import { card } from './card.mjs';

// Follow-ups Bag of Noids raises itself at the end of the main chat, as
// one of its own messages: things that need you, are due, are blocked, or
// are checks running late (web/followups.mjs picks them). Each has two
// buttons: one that takes it up, and "Dismiss", which drops it while it stays
// the same. Anything else ("later", "that's wrong") is said in the chat.
export function askText(item) {
  return `Let’s follow up on “${item.title}”${item.detail ? ` (${item.detail})` : ''}. What should I do next?`;
}

// What one follow-up looks like as a card (card.mjs). Every kind goes
// through here; only the data differs. A setup step (setup-checklist.mjs)
// has a button that does the step; any other item can be asked about.
export function followupView(item, { ask, act, drop, basket } = {}) {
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
  return { kind: item.kind, eyebrow: item.section, title: item.title, body: item.body || item.detail, image: item.image,
    actions: [
      { label: 'Ask about this', ariaLabel: 'Ask about ' + item.title, onClick: () => ask?.(item) },
      { label: 'Dismiss', tone: 'quiet', ariaLabel: 'Dismiss ' + item.title, onClick: () => drop?.(item) },
    ] };
}

export function followupCard(followups, { ask, act, drop, basket, disabled = false } = {}) {
  const items = (followups?.items || []).filter(item => item.kind !== 'setup'), steps = (followups?.items || []).filter(item => item.kind === 'setup');
  if (!items.length && !steps.length) return;
  const wrapper = element('article', undefined, 'turn assistant followup-card');
  wrapper.setAttribute('aria-label', 'Follow-ups from Bag of Noids');
  wrapper.dataset.followups = [...steps, ...items].map(item => item.id).join(' ');
  // Setup is talked through in plain messages; only signing in, which comes
  // before there is anyone to answer, is raised here, with its button.
  for (const item of steps) {
    const actions = element('div', undefined, 'info-card-actions');
    for (const action of followupView(item, { act, drop }).actions) {
      const control = element('button', action.label, action.tone || 'secondary');
      control.type = 'button'; control.disabled = disabled; control.setAttribute('aria-label', action.ariaLabel); control.addEventListener('click', action.onClick);
      actions.append(control);
    }
    wrapper.append(element('p', item.detail, 'followup-lead'), actions);
  }
  if (!items.length) return wrapper;
  wrapper.append(element('p', items.length === 1 ? 'One thing to follow up on while you’re here:' : `${items.length} things to follow up on while you’re here:`, 'followup-lead'));
  const list = element('ul', undefined, 'followup-list');
  for (const item of items) {
    const node = card(followupView(item, { ask, act, drop, basket }), { tag: 'li', disabled });
    node.classList.add('followup-item');
    node.dataset.followup = item.id;
    list.append(node);
  }
  wrapper.append(list);
  return wrapper;
}
