import { element } from './text.mjs';
import { icon } from './icons.mjs';

const kinds = { goal: 'Ongoing responsibility', schedule: 'Scheduled run', plan: 'Plan update', note: 'Saved note', skill: 'Skill', conflict: 'Conflict review' };
const names = { body: 'Proposed content', goal_outcome: 'Intended outcome', goal_steps: 'Steps', goal_source_path: 'Workspace', goal_id: 'Goal', timing: 'Schedule', timezone: 'Time zone', task: 'Scheduled instruction', change_only: 'Notify only on changes', plan_change: 'Plan changes', source_refs: 'Source references', dependencies: 'Source dependencies', routine: 'Routine settings', conflict_sources: 'Conflicting sources', skill_id: 'Skill', description: 'Description', note_id: 'Existing note', expected_note_revision: 'Expected note revision', ends_at: 'Stops after', source_path: 'Workspace', work_id: 'Originating task' };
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
  const root = element('details', undefined, 'review-queue'); root.hidden = true;
  const summary = element('summary');
  const marker = icon('list-checks'); marker.classList.add('task-check');
  const label = element('span', undefined, 'progress-label');
  const disclosure = icon('chevron-right'); disclosure.classList.add('disclosure-icon');
  summary.append(marker, label, disclosure);
  const issue = element('p', '', 'issue'); issue.hidden = true; issue.setAttribute('role', 'alert');
  const notice = element('p', '', 'hint'); notice.hidden = true; notice.setAttribute('role', 'status');
  let entries = [], review, busy = false, generation = 0, context, signature, timer, refreshPending = false;
  const content = element('div'), tools = element('div', undefined, 'task-links');
  tools.append(button('Refresh', () => { review = undefined; return perform({ action: 'list' }); }));
  const body = element('div', undefined, 'progress-body');
  body.append(issue, notice, content, tools);
  root.append(summary, body);
  function visibility() {
    root.hidden = !entries.length && (!root.open || notice.hidden && issue.hidden);
    label.textContent = entries.length === 1 ? '1 proposal to review'
      : entries.length ? entries.length + ' proposals to review' : issue.hidden ? 'Proposal reviewed' : 'Proposal review';
    changed();
  }
  function button(label, run) { const node = element('button', label, 'quiet'); node.type = 'button'; node.disabled = busy; node.addEventListener('click', () => void run()); return node; }
  function render() {
    content.replaceChildren();
    if (review) {
      content.append(button('Back to queue', () => { review = undefined; render(); }), element('h3', review.title || kinds[review.kind] || 'Proposal'), element('p', kinds[review.kind] || review.kind, 'hint'));
      const fields = {};
      for (const key of Object.keys(names)) if (review[key] !== undefined && (key !== 'plan_change' || review.kind === 'plan')) fields[key] = review[key];
      content.append(structured(fields));
      if (review.current_note) content.append(element('h3', 'Current note'), structured(review.current_note));
      if (review.conflict_check) content.append(element('p', review.conflict_check, 'hint'));
      if (review.reference_integrity) {
        const check = review.reference_integrity;
        const labels = { no_references: 'No source references supplied', work_unavailable: 'Original task evidence unavailable', verified: 'References matched retained evidence', unverified: 'Some references could not be verified' };
        content.append(element('h3', 'Source checks'), structured({ ...check, status: labels[check.status] || check.status }));
      }
      content.append(element('p', review.kind === 'conflict' ? 'Accept acknowledges this conflict. It does not correct the sources.' : (review.cron || review.run_at) ? 'Accept creates this responsibility or schedule and enables its scheduled checks. Inspect the timing and instructions above.' : 'Accept applies this exact proposal to your saved knowledge or plan.', 'hint'));
      if (review.status === 'pending') {
        const controls = element('div', undefined, 'review-actions');
        for (const [label, action] of [['Reject proposal', 'reject'], ['Accept proposal', 'accept']]) { const choice=button(label, () => perform({ action, id: review.id, revision: review.revision }));if(action==='accept'){choice.classList.remove('quiet');choice.classList.add('send','approval-primary');}controls.append(choice); };
        content.append(controls);
      } else content.append(element('p', 'This proposal is already ' + review.status + '.', 'hint'));
    } else {
      for (const entry of entries || []) {
        const row = element('div', undefined, 'task-item');
        row.append(button(entry.title || kinds[entry.kind] || 'Proposal', () => perform({ action: 'inspect', id: entry.id })), element('p', kinds[entry.kind] || entry.kind, 'task-status'));
        content.append(row);
      }
    }
  }
  async function perform(action, background = false) {
    if (busy) { if (background) refreshPending = true; return; }
    const owned = generation;
    let redraw = !background;
    busy = true;
    if (!background) { issue.hidden = true; notice.hidden = true; root.setAttribute('aria-busy', 'true'); }
    for (const node of body.querySelectorAll('button')) node.disabled = true;
    try {
      const value = await request(action);
      if (owned !== generation) return;
      const next = (value.entries || []).filter(entry => entry.kind !== 'note');
      redraw ||= JSON.stringify(entries) !== JSON.stringify(next);
      entries = next;
      if (!background) {
        review = value.review;
        notice.textContent = value.notice || ''; notice.hidden = !notice.textContent;
      } else if (review && !entries.some(entry => entry.id === review.id)) {
        review = undefined;
      }
    } catch (error) {
      if (owned !== generation || background) return;
      issue.textContent = error.message + (['accept', 'reject'].includes(action.action) ? ' Refresh to confirm the saved status before deciding again.' : ''); issue.hidden = false;
    } finally {
      busy = false; root.removeAttribute('aria-busy');
      for (const node of body.querySelectorAll('button')) node.disabled = false;
      if (owned === generation && redraw) { render(); visibility(); }
      if (refreshPending) { refreshPending = false; if (context) void perform({ action: 'list' }, true); }
    }
  }
  root.addEventListener('toggle', event => {
    if (event.target !== root || root.open) return;
    issue.hidden = true; notice.hidden = true; review = undefined; render(); visibility();
  });
  function observe(owner, value) {
    if (owner !== context) {
      context = owner; signature = undefined; generation++; entries = []; review = undefined;
      root.open = false; issue.hidden = true; notice.hidden = true; render(); visibility();
    }
    if (value === signature) return;
    signature = value;
    clearTimeout(timer);
    if (context) timer = setTimeout(() => void perform({ action: 'list' }, true), 180);
  }
  return { element: root, observe, refresh: () => perform({ action: 'list' }) };
}
