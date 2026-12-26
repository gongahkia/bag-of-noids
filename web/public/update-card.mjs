import { element, turn } from './text.mjs';

// Check results keep raw evidence identifiers for the host. People read the
// sentence; the identifiers stay reachable through Open evidence.
const evidenceMarker = /\s*\[evidence:[^\]]*\]/gi;
export const visibleSummary = text => String(text || '').replace(evidenceMarker, '').trim();

const ratings = [['useful', 'Useful'], ['noise', 'Not needed'], ['wrong', 'Wrong']];
const unfinished = ['failed', 'interrupted', 'limited'];

function control(label, onClick) {
  const node = element('button', label, 'secondary');
  node.type = 'button';
  node.addEventListener('click', onClick);
  return node;
}

// Controls report their own outcome inline so feedback never needs a dialog.
function statusLine() {
  const status = element('p', undefined, 'hint update-status');
  status.setAttribute('role', 'status');
  status.hidden = true;
  const show = text => { status.textContent = text || ''; status.hidden = !text; };
  return { status, show };
}

async function settle(group, show, action) {
  const buttons = [...group.querySelectorAll('button, textarea')];
  for (const node of buttons) node.disabled = true;
  show('Saving…');
  try { await action(); show(''); }
  catch (error) { show(error?.message || 'Feedback was not saved. Try again.'); }
  finally { for (const node of buttons) node.disabled = false; }
}

// A reminder is only its words: nothing was checked, so there is nothing to
// open or rate, and what repeats the title is left out.
const words = text => String(text || '').toLowerCase().replace(/^remind(er:| me to|er to)/, '').replace(/[^\p{L}\p{N}]+/gu, ' ').trim();
function reminderCard(update) {
  const text = visibleSummary(update.summary), article = turn(words(text) === words(update.title) ? '' : text, false, 'Reminder');
  article.classList.add('update-card');
  article.dataset.messageId = 'update:' + update.id;
  article.prepend(element('small', 'Reminder', 'hint'), element('h3', update.title));
  return article;
}

export function updateCard(update, { rate, openEvidence } = {}) {
  if (update.reminder && update.status === 'completed') return reminderCard(update);
  const article = turn(visibleSummary(update.summary), false, 'Update');
  article.classList.add('update-card');
  article.dataset.messageId = 'update:' + update.id;
  article.prepend(element('h3', update.title));
  if (update.job_id && unfinished.includes(update.status)) article.append(element('p', 'This check did not finish. It does not confirm that nothing changed.', 'hint'));
  if (update.next_step) {
    const next = element('p', undefined, 'update-next');
    next.append(element('strong', 'Next step: '), document.createTextNode(update.next_step));
    article.append(next);
  }
  const controls = element('div', undefined, 'meta update-controls'), { status, show } = statusLine();
  if (openEvidence && update.job_id) controls.append(control('Open evidence', () => void settle(controls, show, openEvidence)));
  if (update.can_rate && rate) {
    const group = element('div', undefined, 'update-rating');
    group.setAttribute('role', 'group');
    group.setAttribute('aria-label', 'Was this alert worth sending?');
    for (const [value, label] of ratings) {
      const current = update.rating === value;
      const choice = control(label, () => void settle(group, show, () => rate(current ? 'clear' : value)));
      choice.setAttribute('aria-label', label);
      choice.setAttribute('aria-pressed', String(current));
      group.append(choice);
    }
    controls.append(group);
    article.append(controls, element('p', update.rating ? 'Select your feedback again to clear it.' : 'Your feedback guides future checks of this watch. It does not change what the watch looks for.', 'hint'));
  }
  if (controls.children.length && controls.parentNode !== article) article.append(controls);
  article.append(status);
  return article;
}

const verdictText = { correct: 'You marked this quiet check correct.', missed: 'You said this check missed a change.' };

export function quietCard(check, { review } = {}) {
  const article = turn(visibleSummary(check.summary) || 'Nothing material changed.', false, 'Quiet check');
  article.classList.add('update-card', 'quiet-card');
  article.dataset.messageId = 'quiet:' + check.attempt;
  article.prepend(element('h3', (check.title || 'Check') + ' · stayed quiet'));
  if (check.rationale) article.append(element('p', visibleSummary(check.rationale), 'hint'));
  const controls = element('div', undefined, 'meta update-controls'), { status, show } = statusLine();
  if (check.verdict) {
    const saved = element('p', verdictText[check.verdict] || '', 'update-verdict');
    if (check.note) saved.append(document.createTextNode(' “' + check.note + '”'));
    article.append(saved);
  }
  if (review) {
    const form = element('div', undefined, 'quiet-missed');
    form.hidden = true;
    const label = element('label', 'What should Bag of Noids have reported?');
    const note = element('textarea');
    note.maxLength = 512; note.rows = 2; note.value = check.verdict === 'missed' ? check.note || '' : '';
    label.append(note);
    const save = control('Save', () => {
      if (!note.value.trim()) { show('Describe the change that should have been reported.'); note.focus(); return; }
      void settle(form, show, () => review('missed', note.value.trim()));
    });
    form.append(label, save, control('Cancel', () => { form.hidden = true; show(''); }));
    if (check.verdict !== 'correct') controls.append(control('Correctly quiet', () => void settle(controls, show, () => review('correct'))));
    controls.append(control(check.verdict === 'missed' ? 'Edit what was missed' : 'Missed something', () => { form.hidden = false; note.focus(); }));
    if (check.verdict) controls.append(control('Clear feedback', () => void settle(controls, show, () => review('clear'))));
    article.append(controls, form);
  }
  article.append(status);
  return article;
}
