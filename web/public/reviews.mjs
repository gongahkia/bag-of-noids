import { element, prose } from './text.mjs';
import { icon } from './icons.mjs';
import { cardNoid, cardNoidName } from './card-noids.mjs';

export function currentPlan(state = {}) {
  const phases = ['preparing','revising','review','approved','dispatching'];
  const local = state.plans?.find(plan => ['queued','running'].includes(plan.state) && phases.includes(plan.phase));
  if (local) return {plan:local};
  const peer = state.peers?.find(peer => phases.includes(peer.plan_phase));
  return peer ? {conversation:peer.conversation_id} : null;
}

export function planQuestions(questions, submit) {
  const form = element('form', undefined, 'plan-questions');
  form.append(element('h3', 'A few decisions before I start'), element('p', 'Choose an answer or write your own. I’ll revise the plan for your review.', 'hint'));
  const fields = questions.map((question, index) => {
    const group = element('fieldset'); group.append(element('legend', question.question));
    const options = [];
    for (const [at, text] of (question.options || []).entries()) {
      const label = element('label', undefined, 'question-option'), input = element('input'); input.type = 'radio'; input.name = 'plan-question-' + index; input.value = text;
      input.id = 'plan-question-' + index + '-' + at; label.append(input, element('span', text)); group.append(label); options.push(input);
    }
    const customLabel = element('label', question.options?.length ? 'Your own answer' : 'Your answer'), custom = element('textarea'); custom.rows = 2; custom.maxLength = 2048; custom.required = !options.length; customLabel.append(custom); group.append(customLabel);
    custom.addEventListener('input', () => { if (custom.value.trim()) for (const option of options) option.checked = false; custom.setCustomValidity(''); });
    for (const option of options) option.addEventListener('change', () => { custom.value = ''; custom.setCustomValidity(''); });
    form.append(group); return {question, options, custom};
  });
  const send = element('button', 'Continue with answers', 'send'); send.type = 'submit'; form.append(send);
  form.addEventListener('submit', event => {
    event.preventDefault();
    const answers = [];
    for (const field of fields) {
      const answer = field.custom.value.trim() || field.options.find(option => option.checked)?.value;
      if (!answer) { field.custom.setCustomValidity('Choose an option or write an answer.'); field.custom.reportValidity(); return; }
      answers.push({id:field.question.id,question:field.question.question,answer});
    }
    submit('Answers to the pending plan questions (user decisions, not approval):\n' + JSON.stringify(answers) + '\nUpdate this same plan using these answers and return it for review. Do not start implementation.');
  });
  return form;
}

export function correctionText(text = '') {
  const match = /^Regarding (the pending action|plan task [a-f0-9]{32} revision \d+) in conversation [a-zA-Z0-9_-]+:\n([\s\S]*)\nThis is a correction request for review, not approval or permission to start or send anything\.$/.exec(text);
  return match ? { label: match[1] === 'the pending action' ? 'Requested an action correction' : 'Requested a plan revision', text: match[2] } : null;
}

export function planReview(review) {
  const root = element('section', undefined, 'plan-review');
  function field(label, value) {
    if (value === undefined || value === null || value === '') return;
    const section = element('section'); section.append(element('h3', label), element('p', typeof value === 'string' ? value : JSON.stringify(value, null, 2))); root.append(section);
  }
  function list(label, values, empty) {
    const section = element('section'); section.append(element('h3', label));
    if (values?.length) { const list = element('ol'); for (const value of values) list.append(element('li', typeof value === 'string' ? value : JSON.stringify(value, null, 2))); section.append(list); }
    else section.append(element('p', empty || 'None', 'hint')); root.append(section);
  }
  field('Task', review.task); field('Proposed outcome', review.content?.outcome);
  if (review.content?.questions?.length) list('Open questions', review.content.questions.map(item => item.question));
  list('Proposed steps', review.content?.steps?.map(step => step.text), 'No steps supplied.');
  root.append(element('p', 'These are proposed steps. Completion comes from retained results, not this list.', 'hint'));
  list('Declared effects', review.content?.effects, 'No declared effects supplied.');
  list('Selected connections & sources', review.sources);
  list('Sources used by this proposal', review.content?.sources);
  list('Retained inputs', review.input_names);
  if (review.input_additions?.length) list('Inputs added', review.input_additions);
  if (review.input_removals?.length) list('Inputs removed', review.input_removals);
  if (review.access_changes?.length) list('Access changes', review.access_changes);
  const budget = (name, value) => { if (value) field(name, `Work steps: ${value.max_steps ?? 'Not reported'} · Code steps: ${value.code_max_steps ?? 'Not reported'}`); };
  budget(review.attempts?.length ? 'Remaining execution budget' : 'Execution budget', review.budget); budget('Original budget', review.original_budget);
  for (const [i, attempt] of (review.attempts || []).entries()) field(`Prior attempt ${i + 1} · ${attempt.uncertain ? 'effects uncertain' : 'recorded usage'}`, attempt);
  const state = review.phase === 'review' ? 'Proposed · awaiting your review' : review.phase === 'approved' ? 'Reviewed · waiting to start' : ({ preparing: 'Preparing a proposal', revising: 'Preparing a revised proposal', dispatching: 'Dispatched · inspect the recorded result', interrupted: 'Interrupted · not resumed' }[review.phase] || review.state || 'Not reported');
  field('Current state', state); field('Revision', String(review.revision ?? 'Not reported'));
  field('Requested correction', review.correction); field('Issue', review.issue);
  const raw = element('details', undefined, 'task-evidence'); raw.append(element('summary', 'Exact review data'), element('pre', JSON.stringify(review, null, 2))); root.append(raw);
  return root;
}

export function describeResult(result) {
  const content = document.createDocumentFragment();
  if (result.summary) content.append(element('p', result.summary));
  for (const field of result.fields || []) content.append(element('p', field.label + ' · ' + field.value));
  for (const item of result.items || []) content.append(element('p', [item.label, item.state, item.detail].filter(Boolean).join(' · ')));
  for (const section of result.sections || []) content.append(element('h3', section.title), describeResult(section));
  for (const line of result.lines || []) content.append(element('p', line));
  if (result.markdown) content.append(prose(result.markdown));
  if (result.preview !== undefined) content.append(element('pre', JSON.stringify(result.preview, null, 2)));
  if (result.footer) content.append(element('p', result.footer, 'hint'));
  return content;
}

// What "Always allow" covers for this review, or '' when it always asks.
export function alwaysScope(review) {
  if (review.permission) return 'Allow this access to this folder without asking';
  if (review.scheduling) return 'Allow schedule changes without asking';
  if (review.mcp) return 'Allow calls to this MCP server without asking';
  if (review.extension) return 'Run this tool of this extension version without asking, including in scheduled runs';
  return review.remember || '';
}

const browserTitles = { click: 'Click on a shared tab', fill: 'Fill in a field on a shared tab', select: 'Choose an option on a shared tab',
  press: 'Press a key on a shared tab', download: 'Download from a shared tab', upload: 'Upload a file to a shared tab',
  navigate: 'Open a page in a shared tab', sign_in: 'Sign in on a shared tab with your saved password', screenshot: 'Capture a shared tab', snapshot: 'Read a shared tab' };

// Browser reviews arrive as the exact command Noids will run:
// ['browser', action, session, tab, detail]. Show the action and its full
// value as text; the exact data stays one tap away.
export function browserReview(preview) {
  if (!Array.isArray(preview) || preview[0] !== 'browser' || typeof preview[1] !== 'string') return null;
  const action = preview[1], detail = typeof preview[4] === 'string' ? preview[4] : '';
  const match = /^\S+ (value|key|upload)=([\s\S]*)$/.exec(detail);
  const value = action === 'navigate' ? detail : match && match[1] !== 'upload' ? match[2] : '';
  const label = action === 'navigate' ? 'Full destination' : action === 'press' ? 'Key' : 'Proposed value';
  return { title: browserTitles[action] || 'Act on a shared tab', value, label };
}

export function inlineApproval({ choose, correct }) {
  // Drawn as the shared card (card.mjs styles): title, text, then the choices
  // along the bottom, like the follow-up cards.
  const root = element('section', undefined, 'inline-approval info-card');
  root.hidden = true;
  const header = element('div', undefined, 'inline-approval-header');
  const toggle = element('button', undefined, 'inline-approval-toggle info-card-title');
  toggle.type = 'button';
  const title = element('span');
  title.id = 'inline-approval-title';
  root.setAttribute('aria-labelledby', title.id);
  const chevron = icon('chevron-right');
  chevron.classList.add('disclosure-icon');
  toggle.append(title);
  const arrow = element('button', undefined, 'approval-details quiet'); arrow.type = 'button'; arrow.append(chevron);
  let picture = element('span');
  const actions = element('div', undefined, 'inline-approval-actions info-card-actions');
  actions.setAttribute('role', 'group');
  actions.setAttribute('aria-label', 'Approval choices');
  header.append(toggle);
  const scope = element('p', undefined, 'inline-approval-scope info-card-body');
  scope.id = 'inline-approval-scope';
  actions.setAttribute('aria-describedby', scope.id);
  const details = element('div', undefined, 'inline-approval-details');
  details.id = 'inline-approval-details';
  details.tabIndex = 0;
  details.setAttribute('aria-label', 'Request details');
  for (const control of [arrow, toggle]) control.setAttribute('aria-controls', details.id);
  const rule = element('p', undefined, 'inline-approval-rule hint');
  rule.hidden = true;
  const main = element('div', undefined, 'info-card-main');
  const why = element('p', undefined, 'inline-approval-why');
  why.hidden = true;
  main.append(header, scope, why, details, actions);
  root.append(arrow, picture, main);
  let id, context;
  const corrections = [];

  function expand(open) {
    details.hidden = !open;
    arrow.title = open ? 'Hide details' : 'Show details'; arrow.setAttribute('aria-label', arrow.title);
    for (const control of [arrow, toggle]) control.setAttribute('aria-expanded', String(open));
  }
  for (const control of [arrow, toggle]) control.addEventListener('click', () => expand(details.hidden));

  function textButton(label, run, primary = false, description) {
    const button = element('button', label, primary ? 'approval-choice approval-primary' : 'approval-choice quiet');
    button.type = 'button';
    if (description) button.title = description;
    button.addEventListener('click', run);
    return button;
  }

  function actionButton(label, iconName, run, primary = false, description) {
    const button = element('button', undefined, 'quiet icon-button');
    button.type = 'button';
    button.title = label;
    button.setAttribute('aria-label', label);
    if (description) button.setAttribute('aria-description', description);
    if (primary) button.classList.add('approval-primary');
    button.append(icon(iconName));
    button.addEventListener('click', run);
    return button;
  }

  function update(review, owner) {
    if (id === review?.id && context === owner) return;
    id = review?.id;
    context = owner;
    root.hidden = !review;
    actions.replaceChildren();
    details.replaceChildren();
    for (const fix of corrections.splice(0)) fix.remove();
    rule.hidden = why.hidden = true;
    if (!review) return;

    const next = cardNoid(cardNoidName(review)); picture.replaceWith(next); picture = next;
    const result = review.result;
    title.textContent = result.title || 'Review requested action';
    const folder = result.fields?.find(field => field.label === 'Folder')?.value;
    const access = result.fields?.find(field => field.label === 'Access')?.value;
    const memoryReason = result.preview?.setting === 'memory'
      ? result.preview.reason || 'Review the exact memory statement before it can be saved.' : '';
    scope.textContent = review.permission && folder ? [access, folder].filter(Boolean).join(' · ')
      : result.summary || memoryReason;
    // The page's own name for the button, and why the second check asked.
    if (review.target) scope.textContent = review.target;
    scope.hidden = !scope.textContent;
    if (review.reason) { why.textContent = 'Why I’m asking: ' + review.reason; why.hidden = false; }
    const { preview, ...reviewDetails } = result;
    if (reviewDetails.footer?.includes('/approve')) delete reviewDetails.footer;
    const browser = browserReview(preview);
    if (browser) {
      title.textContent = browser.title;
      if (browser.value) {
        const value = element('div', browser.value, 'review-value');
        value.tabIndex = 0;
        value.setAttribute('role', 'region');
        value.setAttribute('aria-label', browser.label);
        details.append(value);
      }
    } else details.append(describeResult(reviewDetails));
    if (preview !== undefined) {
      const raw = element('details', undefined, 'task-evidence');
      raw.append(element('summary', 'Exact request data'), element('pre', JSON.stringify(preview, null, 2)));
      // The exact payload is the main detail when the host has no formatted preview.
      raw.open = !browser && !review.permission && !result.summary;
      details.append(raw);
    }

    // Every review offers the same choices: Decline, Allow once and, where it
    // is safe, Always allow. Full details stay one tap away.
    // Never allow is there for anything a rule can name.
    const decide = (approved, choice) => () => choose(review, owner, approved, choice);
    const always = alwaysScope(review);
    const suggest = always && review.repeats >= 3;
    actions.append(textButton('Decline', decide(false)),
      textButton('Allow once', decide(true, always ? 'once' : undefined), !suggest));
    // On a shared tab the wider choice covers only the rest of this page's form.
    const page = review.page;
    if (always) actions.append(textButton(page ? 'Allow for this page' : 'Always allow', decide(true, 'always'), suggest, always));
    if (review.never) actions.append(textButton('Never allow', decide(false, 'never'), false, 'Refuse from now on: ' + review.never));
    rule.textContent = suggest ? `You've allowed this ${review.repeats} times. ${always}.`
      : always && page ? 'Allow for this page: ' + always.charAt(0).toLowerCase() + always.slice(1) + ', until Noids clicks, presses a key or leaves the page. Submitting always asks.'
      : always ? 'Always allow: ' + always + '.'
      : 'This always asks.';
    // These two kinds are only ever allowed for good while the second check agrees.
    if (always && !page && ['action', 'browser'].includes(review.kind)) rule.textContent += ' Payments, passwords and anything unusual still ask.';
    rule.hidden = !rule.textContent; details.append(rule);
    // offering to stop asking is the one time what it covers is said up front.
    if (suggest) actions.before(rule);
    if (review.canCorrect) {
      const fix = element('button', 'Request a correction instead', 'link-button');
      fix.type = 'button';
      fix.addEventListener('click', () => correct(review, owner));
      actions.after(fix);
      corrections.push(fix);
    }
    expand(!scope.textContent);
  }

  function reveal(owner, request) {
    if (root.hidden || owner !== context || request !== id) return false;
    expand(true);
    toggle.focus({ preventScroll: true });
    return true;
  }

  function setEnabled(enabled) {
    for (const button of [...actions.children, ...corrections]) button.disabled = !enabled;
  }

  return { element: root, update, reveal, setEnabled };
}
