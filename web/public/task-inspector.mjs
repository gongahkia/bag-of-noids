import { emptyPage } from './page-noids.mjs';
import { chatMenu } from './chats.mjs';
import { taskNoid } from './task-identity.mjs';
import { brandIcon } from './brands.mjs';
import { animateSurfaceHeight } from './surface-motion.mjs';
import { element } from './text.mjs';
import { elapsed, groupActivityEntries, activityEntryLabel, activityEntryStatus, updateActivityFacts } from './activity.mjs';
import { icon, setIcon, activityIcon } from './icons.mjs';

const labels = { running: 'In progress', waiting: 'Needs you', stopping: 'Stopping', completed: 'Ready', failed: 'Needs attention', stopped: 'Stopped', disconnected: 'Connection lost', queued: 'Queued', idle: 'Waiting' };
const marks = { completed: 'check', failed: 'circle-alert', waiting: 'pause', stopping: 'square', stopped: 'square', disconnected: 'wifi-off', queued: 'clock', idle: 'clock' };
function stepIcon(step, state) { return marks[state] || activityIcon(step?.tool, step?.icon); }
function groupedSteps(steps = []) { return groupActivityEntries(steps.map(step => ({ ...step, kind: step.tool ? 'tool' : 'status' }))); }

function observedStep(step, state, rows, owner) {
  const key = owner + ':' + step.id;
  let row = rows.get(key);
  if (!row) {
    const item = element('li', undefined, 'observed-step');
    const disclosure = element('details', undefined, 'step-disclosure');
    const summary = element('summary');
    const mark = element('span', undefined, 'task-check'); mark.setAttribute('aria-hidden', 'true');
    const name = element('span', undefined, 'step-name'), status = element('span', undefined, 'sr-only');
    summary.append(mark, name, status, disclosureIcon());
    const body = element('div', undefined, 'step-body'); disclosure.append(summary, body); item.append(disclosure);
    row = { item, summary, mark, name, status, body }; rows.set(key, row);
    if (rows.size > 320) rows.delete(rows.keys().next().value);
  }
  row.item.dataset.state = state;
  row.name.textContent = step.tool ? activityEntryLabel(step) : step.text || 'Working';
  row.status.textContent = step.calls?.length > 1 ? activityEntryStatus(step) : labels[state] || state;
  setIcon(row.mark, stepIcon(step, state));
  row.summary.querySelector('.brand-mark')?.remove();
  if (step.brand) row.name.before(brandIcon(step.brand, 'workflow'));
  const contentKey = JSON.stringify([step, state]);
  if (row.key !== contentKey) { row.key = contentKey; updateActivityFacts(row.body, { ...step, state }); }
  return row.item;
}

// What a noid is doing, in a few words: its current step, or how it ended.
export function doing(task) {
  const step = groupedSteps(task.steps).findLast(step => ['running', 'waiting'].includes(step.state));
  if (task.state === 'running') return step ? step.tool ? activityEntryLabel(step) : step.text || 'Working' : 'Thinking';
  return task.state === 'queued' ? 'Waiting for its turn' : task.state === 'completed' ? 'Done' : labels[task.state] || 'Waiting';
}

const clock = at => { const date = new Date(at); return Number.isNaN(date.getTime()) ? at : date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }); };

// One row for each task or helper: its noid, its name, what it is doing now and
// for how long. Opening a row shows its job and every step. The Activity and
// Tasks lists and the box above the composer all use this.
function taskRows(list, { visit, openOutput, opened = true, noids = false } = {}) {
  const rows = new Map(), stepRows = new Map();
  let tasks = [], available = true;
  function link(label, id) {
    const button = element('button', label, 'quiet'); button.type = 'button';
    button.addEventListener('click', () => void visit(id, button));
    return button;
  }
  function tick() {
    for (const task of tasks) {
      const row = rows.get(task.id);
      if (row) row.time.textContent = elapsed(task.started_at, task.active && available ? new Date().toISOString() : task.finished_at);
    }
  }
  function update(values, connected) {
    tasks = values; available = connected;
    const keep = new Set();
    for (const [index, task] of tasks.entries()) {
      keep.add(task.id);
      let row = rows.get(task.id);
      if (!row) {
        const node = element('details', undefined, 'task-item');
        const head = element('summary');
        const mark = element('span', undefined, 'task-noid');
        const heading = element('span', undefined, 'task-heading');
        const name = element('span', undefined, 'task-name');
        const status = element('span', undefined, 'task-status');
        const time = element('span', undefined, 'task-time');
        const job = element('span', undefined, 'task-job');
        heading.append(name, status, job); head.append(mark, heading, time, disclosureIcon());
        const body = element('div', undefined, 'task-body'); node.append(head, body);
        node.open = opened && !!task.active;
        row = { node, mark, job, name, status, time, body, key: '' }; rows.set(task.id, row); list.append(node);
      }
      row.name.textContent = task.engine ? task.engine + ' · ' + task.title : task.title;
      const face = noids || (task.parent || task.helper) && !task.engine ? JSON.stringify([task.id, task.noid?.look, task.state]) : '';
      // A noid under way moves, so it is only redrawn when it changes.
      if (row.face !== face) { row.face = face; row.mark.replaceChildren(...(face ? [taskNoid(task.id, { look: task.noid?.look, state: task.state })] : [])); }
      if (task.brand) row.name.prepend(brandIcon(task.brand, 'workflow'));
      // Helpers can share a name, so their job tells them apart.
      row.job.textContent = task.helper || task.engine ? task.assignment || '' : ''; row.job.hidden = !row.job.textContent;
      row.status.textContent = !connected ? 'Updates paused' : doing(task);
      row.node.dataset.state = !connected ? 'disconnected' : task.state;
      const key = JSON.stringify([task, connected]);
      if (row.key !== key) {
        row.key = key;
        const focused = row.body.contains(document.activeElement) ? document.activeElement : null;
        const nodes = [], steps = element('ol', undefined, 'task-steps');
        for (const step of groupedSteps(task.steps)) {
          const state = ['running', 'waiting'].includes(step.state) && (!connected || task.state === 'disconnected') ? 'disconnected'
            : ['running', 'waiting'].includes(step.state) && !task.active ? 'stopped' : step.state;
          steps.append(observedStep(step, state, stepRows, task.id));
        }
        if (steps.childNodes.length) nodes.push(steps);
        if (task.engine || task.helper) nodes.push(element('p', task.assignment || 'Working independently on your request.', 'hint'));
        else if (task.active && connected && task.state === 'running' && !(task.steps || []).some(step => step.state === 'running')) nodes.push(element('p', 'Thinking it through…', 'task-thinking hint'));
        else if (!steps.childNodes.length) nodes.push(element('p', 'No steps recorded yet.', 'hint'));
        if (task.model) nodes.push(element('p', task.model, 'hint'));
        if (task.output && !openOutput) {
          let output = row.body.querySelector('.agent-output');
          if (!output) { output = element('details', undefined, 'agent-output'); output.append(element('summary', 'Output'), element('pre')); }
          const log = output.querySelector('pre'); if (log.textContent !== task.output) log.textContent = task.output;
          nodes.push(output);
        }
        if (task.error) nodes.push(element('p', task.error, 'issue'));
        if (task.started_at) nodes.push(element('p', 'Started ' + clock(task.started_at) + (task.finished_at && !task.finished_at.startsWith('0001-') ? ' · Finished ' + clock(task.finished_at) : ''), 'hint'));
        if (task.truncated) nodes.push(element('p', 'Some earlier activity is no longer shown.', 'hint'));
        for (const plan of task.plans || []) if (plan.steps?.length) {
          const proposed = element('details', undefined, 'task-proposal');
          proposed.append(element('summary', 'Proposed steps'), element('p', 'These are the proposed steps. Individual completion is not reported.', 'hint'));
          const items = element('ol'); for (const step of plan.steps) items.append(element('li', step));
          proposed.append(items); nodes.push(proposed);
        }
        if (task.summary) {
          const summary = element('details', undefined, 'task-result'); summary.append(element('summary', 'Summary'), element('p', task.summary)); nodes.push(summary);
        }
        const links = element('div', undefined, 'task-links');
        if (openOutput) {
          const output = element('button', 'Open terminal output', 'quiet'); output.type = 'button';
          output.addEventListener('click', () => openOutput(task)); links.append(output);
        }
        if (task.canOpen && !task.current && !(noids && task.helper)) links.append(link('Open conversation', task.conversation || task.id));
        if (task.current && task.state === 'waiting') links.append(link('Review task', task.id));
        if (task.parent) links.append(link('Your request', task.parent));
        if (links.childNodes.length) nodes.push(links);
        row.body.replaceChildren(...nodes);
        if (focused?.isConnected) focused.focus({ preventScroll: true });
      }
      if (list.children[index] !== row.node) list.insertBefore(row.node, list.children[index] || null);
    }
    for (const [id, row] of rows) if (!keep.has(id)) { row.node.remove(); rows.delete(id); }
    tick();
  }
  return { update, tick };
}

export function taskInspector({ openChat, openOutput, description = '', title: headingText = 'Delegated work', iconName, showEmpty = false, emptyText = 'Nothing delegated right now. Work I hand off will appear here.', id = 'task-inspector', visibleWhen = () => true }) {
  const root = element('aside', undefined, 'task-inspector');
  root.id = id; root.setAttribute('popover', 'auto'); root.setAttribute('aria-labelledby', id + '-title');
  const trigger = element('button', undefined, 'quiet task-trigger'); trigger.type = 'button'; trigger.hidden = true;
  trigger.setAttribute('popovertarget', root.id); trigger.setAttribute('aria-label', 'Activity');
  const pulse = element('span', undefined, 'task-pulse'); pulse.setAttribute('aria-hidden', 'true');
  const triggerLabel = element('span', 'Activity'); trigger.append(pulse, triggerLabel);
  if (iconName) { triggerLabel.remove(); pulse.remove(); trigger.prepend(icon(iconName)); trigger.classList.add('icon-button'); }
  trigger.title = headingText;
  const header = element('div', undefined, 'section-head');
  const title = element('h2', headingText); title.id = id + '-title';
  const close = element('button', undefined, 'quiet icon-button'); close.type = 'button'; close.append(icon('close'));
  close.setAttribute('aria-label', 'Close ' + headingText.toLowerCase()); close.setAttribute('popovertarget', root.id); close.setAttribute('popovertargetaction', 'hide');
  header.append(title, close);
  const notice = element('p', description, 'hint'); notice.hidden = !description;
  const connection = element('p', undefined, 'hint'); connection.setAttribute('role', 'status'); connection.hidden = true;
  const list = element('div', undefined, 'task-list');
  root.append(header, notice, connection, list);
  const entries = taskRows(list, { openOutput: openOutput && (task => { root.hidePopover(); openOutput(task, trigger); }), visit });
  let tasks = [];
  function open() { root.showPopover(); }
  async function visit(id, button) {
    button.disabled = true;
    try { await openChat(id); root.hidePopover(); }
    catch (error) { connection.textContent = error.message; connection.hidden = false; }
    finally { button.disabled = false; }
  }
  function update(values = [], { connected = true } = {}) {
    tasks = values;
    const active = tasks.filter(task => task.active).length;
    const waiting = tasks.filter(task => task.state === 'waiting').length;
    trigger.hidden = !connected || !visibleWhen(tasks) || !showEmpty && !tasks.length;
    triggerLabel.textContent = !connected ? 'Activity' : waiting ? `Needs you · ${waiting}` : active ? `In progress · ${active}` : 'Activity';
    trigger.dataset.active = String(connected && active > 0 && !waiting);
    trigger.setAttribute('aria-label', headingText + (active ? ' · ' + active + ' active' : ''));
    connection.textContent = 'Live updates paused. Showing the last received activity.'; connection.hidden = connected;
    entries.update(tasks, connected);
    list.querySelector('.task-empty')?.remove();
    if (!tasks.length) list.append(element('p', emptyText, 'task-empty hint'));
  }
  animateSurfaceHeight(root);
  return { element: root, trigger, update, tick: entries.tick, open };
}

function disclosureIcon() { const node = icon('chevron-right'); node.classList.add('disclosure-icon'); return node; }

export function composerTask(tasks, state) {
  const candidates = tasks.filter(task => task.current || task.parent && task.parent === state.conversation_id);
  const active = candidates.find(task => task.active && task.current) || candidates.find(task => task.active);
  if (active) return active;
  const retained = candidates.find(task => task.current) || candidates[0];
  const turn = state.dialogue?.at(-1);
  const turnTime = Date.parse(turn?.created_at);
  const workTime = Date.parse(retained?.finished_at || retained?.started_at) || 0;
  if (!Number.isFinite(turnTime) || turnTime <= workTime || retained?.state === 'queued') return retained;
  if (turn.state === 'failed' && turn.issue) return {
    id: state.conversation_id, dialogue_id: turn.id, state: 'failed', error: turn.issue,
    started_at: turn.created_at, finished_at: turn.updated_at,
  };
}

const todoStates = { completed: ['check', 'Done'], running: ['loader-circle', 'Doing now'], pending: ['circle-dashed', 'To do'] };
function todoList(todo) {
  const list = element('ol', undefined, 'todo-list'); list.setAttribute('aria-label', 'To-do list');
  for (const item of todo.items) {
    const [glyph, status] = todoStates[item.state], row = element('li'); row.dataset.state = item.state;
    const mark = element('span', undefined, 'todo-mark'); mark.setAttribute('aria-hidden', 'true'); mark.append(icon(glyph));
    row.append(mark, element('span', item.text), element('span', status, 'sr-only')); list.append(row);
  }
  return list;
}

// Everyone else at work for this chat: the heading task's helpers, then each
// other task under way with its own helpers.
export function workingNoids(tasks, agents, lead, state) {
  if (!lead) return [];
  // Helpers that finished before this work began belong to an earlier request.
  const helpers = (id, since) => agents.filter(agent => agent.conversation === id && (agent.active || since && Date.parse(agent.finished_at) >= Date.parse(since)));
  const others = tasks.filter(task => task.active && task.id !== lead.id && (task.current || task.parent && task.parent === state.conversation_id));
  return [...(lead.active ? helpers(lead.id, lead.started_at) : []), ...others.flatMap(task => [task, ...helpers(task.id, task.started_at)])];
}

export function composerProgress({ openFailure, approval, proposals, openChat = async () => {} } = {}) {
  const container = element('div', undefined, 'composer-progress-card'); container.hidden = true;
  const root = element('details', undefined, 'composer-progress');
  container.append(root);
  if (approval) container.append(approval);
  if (proposals) container.append(proposals);
  const summary = element('summary');
  const mark = element('span', undefined, 'task-check'); mark.setAttribute('aria-hidden', 'true');
  const label = element('span', undefined, 'progress-label');
  const time = element('span', undefined, 'task-time'); summary.append(mark, label, time, disclosureIcon());
  const body = element('div', undefined, 'progress-body'); root.append(summary, body);
  const team = element('div', undefined, 'progress-team'); team.setAttribute('role', 'group'); team.setAttribute('aria-label', 'Noids at work'); team.hidden = true;
  const members = taskRows(team, { opened: false, noids: true, visit: (id, button) => { button.disabled = true; return openChat(id).finally(() => { button.disabled = false; }); } });
  const stepRows = new Map();
  let latest, key = '', connected = true, rendering = '', wasActive = false;
  function tick() {
    members.tick();
    if (latest) time.textContent = elapsed(latest.started_at, latest.active && connected ? new Date().toISOString() : latest.finished_at);
  }
  function update(task, options = {}) {
    const needsApproval = !!approval && !approval.hidden;
    if (needsApproval) task = { ...task, id: task?.id || options.context, state: 'waiting', active: true };
    connected = options.connected !== false; latest = task;
    // A finished task needs no strip above the composer: its activity stays in
    // the transcript. Failures, stops and pending proposals still show.
    const settled = task && !task.active && task.state === 'completed' && !needsApproval;
    // Before the first step, the transcript's own "Thinking" line is enough.
    const starting = task && task.active && task.state === 'running' && !needsApproval && !(task.steps || []).length && !(task.plans || []).length && !task.todo && !options.team?.length;
    container.hidden = (!task || settled || starting) && (!proposals || proposals.hidden);
    // a waiting approval speaks for itself: no progress block over it.
    root.hidden = !task || needsApproval;
    if (!task) { stepRows.clear(); key = ''; rendering = ''; wasActive = false; body.replaceChildren(); members.update([], connected); return; }
    const state = !connected ? 'disconnected' : task.state;
    const next = (task.dialogue_id || task.id) + ':' + (task.started_at || 'pending');
    if (next !== key) { stepRows.clear(); key = next; root.open = !!task.active || state === 'failed'; }
    if (wasActive && !task.active) root.open = state === 'failed';
    wasActive = !!task.active;
    root.dataset.state = state;
    const working = task.active ? options.team || [] : [];
    team.hidden = !working.length; members.update(working, connected);
    const current = groupedSteps(task.steps).findLast(step => step.state === 'running');
    const todo = task.active ? task.todo : undefined, done = todo?.items.filter(item => item.state === 'completed').length;
    const doing = todo && (todo.items.find(item => item.state === 'running') || todo.items.find(item => item.state !== 'completed'));
    label.textContent = state === 'running' && todo ? `${doing?.text || 'Finishing up'} · ${done} of ${todo.items.length}`
      : state === 'failed' ? task.dialogue_id ? 'Message failed' : 'Work failed'
      : state === 'running' ? current?.text || (current?.tool && activityEntryLabel(current)) || 'Working on it' : labels[state] || 'Working on it';
    setIcon(mark, stepIcon(current, state));
    summary.querySelector(".brand-mark")?.remove();
    if (current?.brand) label.before(brandIcon(current.brand, "workflow"));
    const contentKey = JSON.stringify([next, task.steps, task.plans, todo, state, task.active, task.error, needsApproval]);
    if (contentKey !== rendering) {
      rendering = contentKey;
      const focused = body.contains(document.activeElement) ? document.activeElement : null;
      const list = element('ol', undefined, 'task-steps');
      for (const step of groupedSteps(task.steps)) {
        const status = ['running', 'waiting'].includes(step.state) && (!connected || task.state === 'disconnected') ? 'disconnected' : ['running', 'waiting'].includes(step.state) && !task.active ? 'stopped' : step.state;
        list.append(observedStep(step, status, stepRows, task.id));
      }
      const proposed = (task.plans || []).filter(plan => ['review', 'approved', 'preparing', 'revising'].includes(plan.phase));
      for (const plan of proposed) for (const text of plan.steps || []) {
        const item = element('li'); item.dataset.state = 'planned';
        const dot = element('span', undefined, 'task-check'); dot.append(icon('circle-dashed')); dot.setAttribute('aria-hidden', 'true');
        item.append(dot, element('span', text), element('span', 'Proposed', 'sr-only')); list.append(item);
      }
      const contents = [];
      if (state === 'failed') {
        const failure = element('div', undefined, 'progress-failure');
        failure.append(element('p', task.error || 'Work failed before a reason was saved.', 'issue'));
        if (openFailure) {
          const inspect = element('button', task.dialogue_id ? 'Show message' : 'View task details', 'quiet');
          inspect.type = 'button'; inspect.addEventListener('click', () => openFailure(task));
          failure.append(inspect);
        }
        contents.push(failure);
      }
      if (todo) {
        // The assistant's own list says it all; the tools it used stay out of it.
        if (todo.note) contents.push(element('p', todo.note, 'todo-note'));
        contents.push(todoList(todo));
      } else if (list.childNodes.length) contents.push(list);
      // The team goes last, and keeps whichever rows are open.
      for (const node of [...body.childNodes]) if (node !== team) node.remove();
      body.prepend(...contents);
      if (!team.parentNode) body.append(team);
      if (!list.childNodes.length && state === 'waiting' && !needsApproval) body.append(element('p', 'Your review is needed in the conversation.', 'hint'));
      if (focused?.isConnected) focused.focus({ preventScroll: true });

    }
    tick();
  }
  return { element: container, update, tick };
}


export function taskConversations({ request, openChat, openSelection }) {
  const pane = taskInspector({ id: 'agent-inspector', title: 'Tasks', iconName: 'bot', openChat,
    emptyText: 'Nothing running now.', visibleWhen: () => true, showEmpty: true });
  const past = element('details', undefined, 'inactive-tasks');
  const pastSummary = element('summary', 'Past tasks');
  past.append(pastSummary);
  // With nothing running, past tasks open by themselves until the person
  // folds or unfolds them.
  let chosen = false;
  pastSummary.addEventListener('click', () => { chosen = true; });
  let tasks = [], activity = [], connected = false, context, signature = '', hasSaved = false, matched = new Set(), searching = false, previouslyOpen = false;
  function apply() {
    const query = menu.query.toLocaleLowerCase();
    pane.update(tasks.filter(task => task.parent && task.active && (!query || task.title.toLocaleLowerCase().includes(query) || matched.has(task.id))), { connected });
    const any = hasSaved || tasks.some(task => task.parent);
    pane.trigger.hidden = !connected || !any;
    // nothing yet: no search or heading, just one centred line.
    search.hidden = past.hidden = !any && !menu.query; empty.hidden = !search.hidden; pane.element.querySelector('.task-list').hidden = search.hidden;
    if (!chosen && !searching) past.open = !tasks.some(task => task.parent && task.active);
  }
  const menu = chatMenu({ tasksOnly: true, inactiveOnly: true,
    request: async body => {
      const page = await request(body);
      if (body.context === context && body.query === menu.query) {
        if (!body.query && !body.after) hasSaved = !!(page.items?.length || page.next);
        matched = new Set([...(body.after ? matched : []), ...(page.items || []).map(item => item.id)]);
        apply();
      }
      return page;
    },
    open: async body => { await openSelection(body); pane.element.hidePopover(); },
    onSearch: query => {
      if (query && !searching) { previouslyOpen = past.open; past.open = true; }
      if (!query && searching) past.open = previouslyOpen;
      searching = !!query; matched.clear(); apply();
    },
  });
  const search = element('label', undefined, 'task-search'), empty = emptyPage('task', 'No past tasks');
  search.append(icon('search'), menu.search);
  pane.element.querySelector('.task-list').before(search);
  past.append(menu.element); pane.element.querySelector('.task-list').after(past, empty);
  apply();
  pane.element.addEventListener('toggle', event => {
    if (event.target === pane.element && event.newState === 'open' && connected) void menu.load(context);
  });
  function update(values = [], options = {}) {
    tasks = values; activity = options.activity || []; connected = options.connected !== false;
    const changed = context !== options.context;
    context = options.context;
    menu.updateCurrent(options.current, options.primary);
    menu.updateActivity(activity, tasks);
    apply();
    const next = JSON.stringify(tasks.filter(task => task.parent).map(task => [task.id, task.title, task.active]));
    if (connected && context && (changed || next !== signature)) void menu.load(context);
    signature = next;
  }
  return { ...pane, update };
}
