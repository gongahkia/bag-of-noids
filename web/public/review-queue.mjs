import { cardNoid } from './card-noids.mjs';
import { element } from './text.mjs';
import { icon } from './icons.mjs';

// Things a noid offers to keep: each is one question on the card every other
// approval uses, one at a time. What exactly is kept is one tap away.
const kinds = {
  goal: { ask: title => `Keep an eye on “${title}”?`, yes: 'Start', card: 'search' },
  schedule: { ask: title => `Schedule “${title}”?`, yes: 'Schedule', card: 'calendar' },
  plan: { ask: title => `Update the plan for “${title}”?`, yes: 'Update', card: 'web' },
  skill: { ask: title => `Save “${title}” as a skill?`, yes: 'Save', card: 'book' },
  conflict: { ask: title => `“${title}” doesn’t match something saved`, yes: 'Got it', card: 'memory' },
};
const names = { description: 'What it’s for', body: 'What it says', goal_outcome: 'What for', goal_steps: 'Steps', timing: 'When', timezone: 'Time zone', task: 'What to do', change_only: 'Only when something changes', ends_at: 'Stops after', plan_change: 'Changes', routine: 'Runs with', conflict_sources: 'What doesn’t match', source_refs: 'Based on', dependencies: 'Needs', source_path: 'Folder', goal_source_path: 'Folder' };
function structured(value) {
  if (Array.isArray(value)) { const list = element('ul'); for (const item of value) { const row = element('li'); row.append(structured(item)); list.append(row); } return list; }
  if (value && typeof value === 'object') {
    const fields = element('dl', undefined, 'view-facts');
    for (const [key, item] of Object.entries(value)) {
      if (item === null || item === '' || Array.isArray(item) && !item.length) continue;
      const body = element('dd'); body.append(structured(item)); fields.append(element('dt', names[key] || key.replaceAll('_', ' ')), body);
    }
    return fields;
  }
  return element('span', typeof value === 'boolean' ? (value ? 'Yes' : 'No') : String(value ?? ''));
}

export function reviewQueue({ request, changed = () => {} }) {
  const root = element('section', undefined, 'review-queue inline-approval info-card'); root.hidden = true;
  const arrow = element('button', undefined, 'approval-details quiet'); arrow.type = 'button'; arrow.append(icon('chevron-right'));
  arrow.firstElementChild.classList.add('disclosure-icon');
  const title = element('strong', '', 'info-card-title'), summary = element('p', '', 'inline-approval-scope info-card-body'), count = element('small', '', 'hint');
  const issue = element('p', '', 'issue'); issue.setAttribute('role', 'alert');
  const details = element('div', undefined, 'inline-approval-details'); details.id = 'proposal-details'; details.tabIndex = 0;
  arrow.setAttribute('aria-controls', details.id); arrow.setAttribute('aria-label', 'Show details');
  title.id = 'proposal-title'; root.setAttribute('aria-labelledby', title.id);
  const actions = element('div', undefined, 'inline-approval-actions info-card-actions');
  const main = element('div', undefined, 'info-card-main'); main.append(title, summary, issue, details, actions, count);
  let picture = element('span'), entries = [], review, busy = false, generation = 0, context, signature, timer, again = false;
  root.append(arrow, picture, main);
  const expand = open => { details.hidden = !open; arrow.setAttribute('aria-expanded', String(open)); };
  arrow.addEventListener('click', () => expand(details.hidden));
  function button(label, action, primary) {
    const node = element('button', label, primary ? 'approval-choice approval-primary' : 'approval-choice quiet'); node.type = 'button'; node.disabled = busy;
    node.addEventListener('click', () => void decide(action)); return node;
  }
  function render() {
    root.hidden = !review; issue.hidden = !issue.textContent;
    if (review) {
      const kind = kinds[review.kind] || { ask: value => `Keep “${value}”?`, yes: 'Keep', card: 'file' };
      const next = cardNoid(kind.card); picture.replaceWith(next); picture = next;
      title.textContent = kind.ask(review.title || 'this');
      const shown = [review.description || review.goal_outcome, (review.cron || review.run_at) && review.timing].filter(Boolean);
      summary.textContent = shown.join(' · ') || (review.kind === 'conflict' ? review.conflict_check || '' : ''); summary.hidden = !summary.textContent;
      const fields = {};
      for (const key of Object.keys(names)) if (review[key] !== undefined && (key !== 'plan_change' || review.kind === 'plan') && !shown.includes(review[key]) && !(key === 'routine' && !review.routine?.sources?.length && !review.routine?.effects?.length)) fields[key] = review[key];
      details.replaceChildren(structured(fields));
      if (review.current_note) details.append(element('h3', 'Saved now'), structured(review.current_note));
      if (review.reference_integrity?.status === 'unverified') details.append(element('p', 'Some of its sources couldn’t be checked.', 'issue'));
      actions.replaceChildren(...(review.kind === 'conflict' ? [] : [button('Decline', 'reject')]), button(kind.yes, 'accept', true));
      count.textContent = entries.length > 1 ? `${entries.length - 1} more after this` : ''; count.hidden = !count.textContent;
    }
    changed();
  }
  async function ask(action) {
    const value = await request(action);
    entries = (value.entries || []).filter(entry => entry.kind !== 'note');
    return value;
  }
  // The list first, then the full text and revision of the one being asked about.
  async function load() {
    if (busy) { again = true; return; }
    const owned = generation, before = JSON.stringify(review); busy = true;
    try {
      await ask({ action: 'list' });
      if (owned !== generation) return;
      const next = entries.find(entry => entry.id === review?.id) || entries[0];
      const found = next ? (await ask({ action: 'inspect', id: next.id })).review : undefined;
      if (owned !== generation) return;
      if (found?.id !== review?.id) expand(false);
      review = found?.status === 'pending' ? found : undefined;
    } catch { return; } finally {
      busy = false;
      if (owned === generation && JSON.stringify(review) !== before) render();
      if (again) { again = false; if (context) void load(); }
    }
  }
  async function decide(action) {
    if (busy || !review) return;
    const owned = generation; busy = true; issue.textContent = '';
    for (const node of actions.children) node.disabled = true;
    try {
      await ask({ action, id: review.id, revision: review.revision });
      if (owned === generation) review = undefined;
    } catch (error) { if (owned === generation) issue.textContent = error.message; }
    finally { busy = false; if (owned === generation) { render(); await load(); } }
  }
  function observe(owner, value) {
    if (owner !== context) { context = owner; signature = undefined; generation++; entries = []; review = undefined; issue.textContent = ''; expand(false); render(); }
    if (value === signature) return;
    signature = value;
    clearTimeout(timer);
    if (context) timer = setTimeout(() => void load(), 180);
  }
  expand(false);
  return { element: root, observe, refresh: load };
}
