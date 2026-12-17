import { element, prose } from './text.mjs';

// One card for every follow-up kind (setup steps, things that need you, due
// and blocked items, late checks). Kinds differ only through data:
//   eyebrow  short label above the title (SETUP, NEEDS YOU…)
//   title    one line, plain text
//   body     Markdown, sanitized by the app's renderer (text.mjs `prose`);
//            long bodies fold to two lines behind "More"
//   image    optional same-origin picture (a logo); dropped if it fails
//   actions  up to three buttons: { label, ariaLabel, tone, onClick, expanded }
//            tone is 'primary' (first, at most one) or 'quiet'
//   extra    optional node shown under the actions (a small form)
// The card never loads anything from another site: Markdown pictures become
// their alt text, and `image` must be a path on this server.
export const FOLD_AT = 160;
export const MAX_ACTIONS = 3;

export function cardBody(markdown) {
  const body = element('div', undefined, 'info-card-body');
  body.append(prose(markdown, { previews: false }));
  for (const image of body.querySelectorAll('img')) image.replaceWith(element('span', image.alt || '', 'hint'));
  return body;
}

export function card({ eyebrow, title, body, image, actions = [], extra, kind = '' }, { tag = 'article', disabled = false } = {}) {
  const node = element(tag, undefined, 'info-card');
  if (kind) node.dataset.kind = kind;
  if (typeof image === 'string' && /^\/(?!\/)[\w./-]+$/.test(image)) {
    const picture = element('img', undefined, 'info-card-image');
    picture.src = image; picture.alt = ''; picture.width = 40; picture.height = 40;
    picture.loading = 'lazy'; picture.decoding = 'async'; picture.referrerPolicy = 'no-referrer';
    picture.setAttribute('aria-hidden', 'true');
    picture.addEventListener('error', () => { picture.remove(); node.classList.remove('has-image'); }, { once: true });
    node.classList.add('has-image');
    node.append(picture);
  }
  const main = element('div', undefined, 'info-card-main');
  if (eyebrow) main.append(element('span', eyebrow, 'info-card-eyebrow'));
  main.append(element('strong', title, 'info-card-title'));
  if (body) {
    const text = cardBody(body);
    main.append(text);
    if (String(body).length > FOLD_AT || /\n\s*\n|\n\s*[-*\d]/.test(String(body))) {
      text.classList.add('folded');
      text.id = 'info-card-body-' + Math.random().toString(36).slice(2, 10);
      const more = element('button', 'More', 'quiet info-card-more');
      more.type = 'button';
      more.setAttribute('aria-controls', text.id);
      more.setAttribute('aria-expanded', 'false');
      more.addEventListener('click', () => {
        const open = text.classList.toggle('folded') === false;
        more.textContent = open ? 'Less' : 'More';
        more.setAttribute('aria-expanded', String(open));
      });
      main.append(more);
    }
  }
  const row = element('div', undefined, 'info-card-actions');
  for (const [index, action] of actions.slice(0, MAX_ACTIONS).entries()) {
    const button = element('button', action.label, index === 0 && action.tone !== 'quiet' ? 'secondary' : 'quiet');
    button.type = 'button'; button.disabled = disabled;
    if (action.ariaLabel) button.setAttribute('aria-label', action.ariaLabel);
    if (typeof action.expanded === 'boolean') button.setAttribute('aria-expanded', String(action.expanded));
    button.addEventListener('click', () => action.onClick?.(button));
    row.append(button);
  }
  if (row.childElementCount) main.append(row);
  if (extra) main.append(extra);
  node.append(main);
  return node;
}
