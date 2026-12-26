import { setBrandIcon, brandLabel } from './brands.mjs';
import { element } from './text.mjs';
import { icon as libraryIcon, activityIcon } from './icons.mjs';

const toolNames = {
  read_file: 'Reading a file', code_read_file: 'Reading code', list_files: 'Browsing files',
  search_files: 'Searching files', web_search: 'Searching the web', web_fetch: 'Reading a page',
  search_evidence: 'Searching references', read_evidence: 'Reading a reference',
  code_run_command: 'Running a command', run_command: 'Running a command',
  code_apply_patch: 'Editing code', apply_patch: 'Editing files',
  write_artifact: 'Writing a file', write_table_artifact: 'Writing a table',
  work_write_document: 'Writing a document', work_write_workbook: 'Writing a workbook',
  work_write_presentation: 'Creating a presentation', artifact_status: 'Checking the files',
  start_agent: 'Asking another noid', await_agent: 'Waiting for another noid',
  delegate_agents: 'Asking other noids', code_git_diff: 'Reviewing changes',
  memory_remember: 'Saving to memory', memory_forget: 'Forgetting a memory', memory_archive: 'Checking archived memories',
  memory_propose: 'Suggesting a memory', memory_status: 'Checking memory',
  extension_calendar_clashes_card: 'Noting a calendar clash', web_access: 'Asking for web access', http_fetch: 'Fetching a page', calculate: 'Calculating',
  chat_search: 'Searching earlier chats', chat_read: 'Reading an earlier chat',
  knowledge_search: 'Searching your notes', knowledge_read: 'Reading a note',
  extract_document: 'Reading a document', inspect_table: 'Inspecting a table',
  local_agenda: 'Checking your agenda', check_availability: 'Checking availability',
  filesystem: 'Looking at your files', discover_tools: 'Finding the right tool',
  git_status: 'Checking changes', git_diff: 'Reviewing changes', list_input_files: 'Checking attachments',
  skill_list: 'Looking up skills', skill_read: 'Reading a skill', skill_prepare: 'Preparing a skill',
  browser_navigate: 'Opening a page', browser_snapshot: 'Reading the page', browser_click: 'Clicking',
  browser_fill: 'Filling in a field', browser_screenshot: 'Taking a screenshot', browser_sign_in: 'Signing in',
  bag_of_noids_app_inspect: 'Checking Bag of Noids', bag_of_noids_app_update: 'Updating Bag of Noids',
  desktop_screenshot: 'Looking at the screen', desktop_click: 'Clicking', desktop_type: 'Typing',
};
export function toolLabel(name, state) {
  if (name === 'memory_remember' && state === 'completed') return 'Saved to memory';
  const text = toolNames[name] || String(name || 'Step').replaceAll('_', ' ');
  return text[0].toUpperCase() + text.slice(1);
}
// Group exact tool/provider identities within one run. Icons and outcomes may
// change between calls; neither creates another top-level row.
export function groupActivityEntries(entries = []) {
  const grouped = [], tools = new Map();
  for (const entry of entries) {
    if (entry.kind !== 'tool' || !entry.tool) { grouped.push(entry); continue; }
    const key = JSON.stringify([entry.tool, entry.brand || '']);
    let group = tools.get(key);
    if (!group) {
      group = { ...entry, calls: [] };
      tools.set(key, group); grouped.push(group);
    }
    group.calls.push(entry);
  }
  for (const group of tools.values()) {
    group.state = ['waiting', 'running', 'failed', 'stopped', 'queued', 'completed'].find(state => group.calls.some(call => call.state === state)) || group.state;
  }
  return grouped;
}
export function activityEntryLabel(entry) {
  const name = toolLabel(entry.tool, entry.state);
  return entry.calls?.length > 1 ? `${name} (${entry.calls.length})` : name;
}
export function activityEntryStatus(entry) {
  if (!(entry.calls?.length > 1)) return entry.state;
  const counts = new Map();
  for (const call of entry.calls) counts.set(call.state, (counts.get(call.state) || 0) + 1);
  if (counts.size === 1) return entry.state;
  return [...counts].sort(([a], [b]) => ['waiting', 'running', 'failed', 'stopped', 'queued', 'completed'].indexOf(a) - ['waiting', 'running', 'failed', 'stopped', 'queued', 'completed'].indexOf(b))
    .map(([state, count]) => `${count} ${state}`).join(' · ');
}
function disclosureIcon() { const node = libraryIcon('chevron-right'); node.classList.add('disclosure-icon'); return node; }
export function elapsed(start, finish) {
  const from = Date.parse(start), to = Date.parse(finish);
  if (!Number.isFinite(from) || !Number.isFinite(to) || to < from) return '';
  const seconds = Math.floor((to - from) / 1000);
  if (seconds < 60) return seconds + 's';
  if (seconds < 3600) return Math.floor(seconds / 60) + 'm ' + seconds % 60 + 's';
  return Math.floor(seconds / 3600) + 'h ' + Math.floor(seconds % 3600 / 60) + 'm';
}
function detailLabel(value) {
  if (value.path) return value.path;
  if (value.domain) return value.domain;
  if (value.kind === 'command') return value.timed_out ? 'Command timed out' : 'Exit code ' + value.exit_code;
  if (value.candidate_id) return value.candidate_id + ' · ' + value.status;
  if (value.kind === 'specialist') return [value.agent, value.task_id, value.status].filter(Boolean).join(' · ');
  return String(value.kind || '').replaceAll('_', ' ');
}
export function activityFacts(entry) {
  const body = element('div', undefined, 'step-facts');
  const facts = element('dl');
  const duration = elapsed(entry.started_at, entry.finished_at);
  for (const [name, value] of [['Tool', entry.tool], ['Provider', brandLabel(entry.brand)], ['Status', entry.state], ['Time', duration]]) {
    if (value) facts.append(element('dt', name), element('dd', value));
  }
  body.append(facts);
  for (const detail of entry.details || []) body.append(element('div', detailLabel(detail), 'activity-fact'));
  if (entry.partial) body.append(element('p', 'Some activity details were omitted.', 'hint'));
  return body;
}
const factViews = new WeakMap();
export function updateActivityFacts(body, entry) {
  let view = factViews.get(body);
  if (!view) { view = { key: '', calls: new Map(), grouped: false }; factViews.set(body, view); }
  const key = JSON.stringify(entry);
  if (view.key === key) return;
  view.key = key;
  if (entry.kind === 'reasoning') {
    view.grouped = false; view.calls.clear();
    body.replaceChildren(element('p', entry.text || '', 'activity-reasoning'));
    return;
  }
  if (!(entry.calls?.length > 1)) {
    view.grouped = false; view.calls.clear();
    body.replaceChildren(activityFacts(entry.calls?.[0] || entry));
    return;
  }
  const keep = new Set();
  for (const [index, call] of entry.calls.entries()) {
    keep.add(call.id);
    let row = view.calls.get(call.id);
    if (!row) {
      const node = element('details', undefined, 'activity-call');
      const summary = element('summary'), facts = element('div', undefined, 'activity-call-facts');
      node.append(summary, facts);
      node.open = !view.grouped && index === 0 && !!body.closest('details')?.open;
      row = { node, summary, facts }; view.calls.set(call.id, row);
    }
    row.summary.textContent = `Call ${index + 1} · ${call.state}`;
    const callKey = JSON.stringify(call);
    if (row.key !== callKey) { row.key = callKey; row.facts.replaceChildren(activityFacts(call)); }
    if (body.children[index] !== row.node) body.insertBefore(row.node, body.children[index] || null);
  }
  const retained = new Set([...view.calls].filter(([id]) => keep.has(id)).map(([, row]) => row.node));
  for (const child of [...body.children]) if (!retained.has(child)) child.remove();
  for (const [id, row] of view.calls) if (!keep.has(id)) { row.node.remove(); view.calls.delete(id); }
  view.grouped = true;
}
const expanded = new Map();
export function activityView(key = '', { remember = true, autoExpand = true } = {}) {
  const root = element('details', undefined, 'activity-group');
  const summary = element('summary');
  const icon = element('span', undefined, 'activity-indicator');
  icon.setAttribute('aria-hidden', 'true');
  const label = element('span', 'Thinking', 'activity-label');
  label.setAttribute('aria-live', 'polite');
  label.setAttribute('aria-atomic', 'true');
  const duration = element('span', undefined, 'activity-duration');
  summary.append(icon, label, duration, disclosureIcon());
  const list = element('div', undefined, 'activity-list');
  root.append(summary, list);
  root.open = remember && expanded.get(key) || false;
  root.addEventListener('toggle', () => {
    if (!remember) return;
    expanded.set(key, root.open);
    if (expanded.size > 128) expanded.delete(expanded.keys().next().value);
  });
  const rows = new Map();
  let wasActive = false, latest, options;
  function clock() {
    if (!options) return;
    const { active, waiting, stopping, disconnected } = options;
    const current = latest.entries?.findLast(entry => entry.kind === 'tool' && ['running', 'waiting'].includes(entry.state));
    const compacting = active && latest.compacting && !disconnected && !stopping && !waiting && current?.state !== 'waiting';
    let text = 'Thinking';
    if (disconnected) text = 'Connection lost';
    else if (stopping) text = 'Stopping';
    else if (waiting || current?.state === 'waiting') text = 'Waiting for approval';
    else if (compacting) text = 'Compacting context';
    else if (current) text = activityEntryLabel(groupActivityEntries(latest.entries).find(entry => entry.calls?.some(call => call.id === current.id)) || current);
    else if (latest.entries?.at(-1)?.kind === 'text') text = 'Writing response';
    else if (latest.entries?.at(-1)?.kind === 'reasoning') text = 'Thinking';
    const paused = waiting || current?.state === "waiting";
    // A long quiet stretch says so instead of looking stuck.
    if (active && text === 'Thinking') {
      const last = Math.max(...[latest.started_at, ...(latest.entries || []).flatMap(entry => [entry.started_at, entry.finished_at])].map(at => Date.parse(at) || 0));
      const quiet = last ? Date.now() - last : 0;
      // The host accepted this as work, before the first step: say so.
      if (latest.started_at && !latest.entries?.length && !latest.todo) text = 'On it, getting started';
      if (quiet > 25000) text = 'Still on it, this one needs a bit longer';
      else if (quiet > 10000) text = 'Still thinking';
    }
    const time = elapsed(latest.started_at, active ? new Date().toISOString() : latest.finished_at);
    const outcome = latest.state === 'failed' ? 'Couldn’t finish' : latest.state === 'stopped' ? 'Stopped' : 'Worked';
    const nextLabel = active ? text : outcome + (time ? (outcome === 'Worked' ? ' for ' : ' after ') + time : '');
    if (label.textContent !== nextLabel) label.textContent = nextLabel;
    duration.textContent = active ? time : '';
    root.dataset.state = disconnected ? 'disconnected' : stopping ? 'stopping' : paused ? 'waiting' : active ? 'running' : latest.state || 'completed';
    root.dataset.compacting = String(!!compacting);
    const animate = active && !paused && !stopping && !disconnected;
    icon.dataset.active = String(animate);
    setBrandIcon(icon, animate && !compacting ? current?.brand : '', disconnected ? 'wifi-off' : stopping ? 'square' : paused ? 'pause' : compacting ? 'minimize-2' : active ? current ? activityIcon(current.tool, current.icon) : 'brain' : latest.state === 'failed' ? 'circle-alert' : latest.state === 'stopped' ? 'square' : 'check');
  }
  function update(activity = {}, state = {}) {
    latest = activity;
    options = { active: activity.state === 'running', ...state };
    if (wasActive && !options.active) root.open = false;
    if (options.active && !wasActive && autoExpand) root.open = true;
    wasActive = options.active;
    const entries = activity.entries || [];
    const shown = groupActivityEntries(entries.filter((entry, index) => !(options.active && index === entries.length - 1 && entry.kind === 'text')));
    const ids = new Set();
    for (const entry of shown) {
      ids.add(entry.id);
      let row = rows.get(entry.id);
      if (!row) {
        const folds = entry.kind === 'tool' || entry.kind === 'reasoning';
        const node = element(folds ? 'details' : 'div', undefined, 'activity-entry');
        const head = element(folds ? 'summary' : 'div', undefined, 'activity-entry-head');
        const mark = element('span', undefined, 'activity-tool-icon');
        mark.setAttribute('aria-hidden', 'true');
        const title = element('span', undefined, 'activity-entry-label');
        const status = element('span', undefined, 'activity-entry-status');
        head.append(mark, title, status);
        if (folds) head.append(disclosureIcon());
        const body = element('div', undefined, 'activity-entry-body');
        node.append(head, body);
        row = { node, title, status, mark, body, bodyKey: '' };
        rows.set(entry.id, row);
        list.append(node);
      }
      row.title.textContent = entry.kind === 'tool' ? activityEntryLabel(entry) : entry.kind === 'reasoning' ? (entry.state === 'running' && options.active ? 'Thinking…' : 'Thought') : entry.text || 'Working';
      row.status.textContent = entry.kind === 'tool' ? activityEntryStatus(entry) : '';
      row.node.dataset.state = options.active ? entry.state : entry.state === 'running' ? 'stopped' : entry.state;
      row.mark.dataset.active = String(options.active && entry.state === 'running' && !options.disconnected);
      setBrandIcon(row.mark, entry.brand, entry.kind === 'reasoning' ? 'brain' : activityIcon(entry.tool, entry.icon));
      const bodyKey = JSON.stringify(entry);
      if (bodyKey !== row.bodyKey) {
        row.bodyKey = bodyKey;
        updateActivityFacts(row.body, entry);
      }
    }
    for (const [id, row] of rows) if (!ids.has(id)) { row.node.remove(); rows.delete(id); }
    list.querySelector('.activity-empty')?.remove();
    if (!shown.length) list.append(element('p', options.active ? 'Waiting for the model to respond…' : 'No tool activity recorded.', 'activity-empty hint'));
    list.querySelector('.activity-truncated')?.remove();
    if (activity.truncated) list.append(element('p', 'Earlier activity was truncated.', 'activity-truncated hint'));
    clock();
  }
  return { element: root, update, clock, retain(nextKey) { key = nextKey; remember = true; } };
}
