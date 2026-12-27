import { plainAsk } from './public/ask.mjs';
import brands from "../internal/branding/catalog.json" with { type: "json" };

// Read only the public projections of already-owned sessions. Inspection never
// starts a replacement owner or exposes tool arguments, output, or reasoning.
function publicDetails(values) {
  const fields = ['kind', 'path', 'domain', 'evidence_id', 'candidate_id', 'status', 'exit_code', 'timed_out', 'agent', 'task_id'];
  return (values || []).filter(value => ['read_file', 'read_code', 'changed_file', 'searched', 'fetched', 'command', 'candidate', 'specialist'].includes(value.kind)).slice(0, 12)
    .map(value => Object.fromEntries(fields.filter(key => ['string', 'number', 'boolean'].includes(typeof value[key])).map(key => [key, value[key]])));
}
// The assistant's own to-do list (internal/workactivity/todo.go).
function publicTodo(todo) {
  const items = (Array.isArray(todo?.items) ? todo.items : []).slice(0, 12).filter(item => typeof item?.text === 'string' && item.text)
    .map(item => ({ text: item.text.slice(0, 160), state: ['running', 'completed'].includes(item.state) ? item.state : 'pending' }));
  return items.length ? { note: typeof todo.note === 'string' ? todo.note.slice(0, 160) : '', items } : undefined;
}
const publicSteps = (entries = []) => entries.filter(entry => entry.kind === 'tool' || entry.kind === 'status').map(entry => ({
  id: entry.id, tool: entry.tool, icon: entry.icon, brand: entry.brand, text: entry.kind === 'status' ? entry.text : undefined,
  state: entry.state, started_at: entry.started_at, finished_at: entry.finished_at, details: publicDetails(entry.details), partial: entry.partial === true,
}));
export function taskSummaries(host) {
  const visible = new Set(host.sessions.activity().map(item => item.id));
  const tasks = [];
  for (const owner of host.sessions.workers) {
    const state = owner.state;
    if (!state?.conversation_id || owner !== host.backend && !visible.has(state.conversation_id) && !(!owner.closed && state.dialogue_task?.parent_id && host.sessions.canOpen(state.conversation_id))) continue;
    const retained = state.messages?.findLast(message => message.activity);
    const plans = state.task_plans || [];
    const active = !owner.closed && !!(state.running || state.dialogue_busy || state.pending_operation || plans.some(plan => ['preparing', 'revising'].includes(plan.phase)));
    const waiting = !!state.pending_approval || plans.some(plan => ['review', 'approved'].includes(plan.phase));
    const trace = state.activity || (!active && !waiting && !state.queued ? retained?.activity : undefined);
    if (!active && !trace && !waiting && !state.queued) continue;
    const status = owner.closed ? 'disconnected' : state.cancelling ? 'stopping' : waiting ? 'waiting' : active ? 'running' : state.queued ? 'queued' : trace?.state || 'idle';
    tasks.push({
      id: state.conversation_id, title: String(state.title || 'Your request').slice(0, 180),
      context: state.composer?.context, noid: state.dialogue_task?.noid,
      open: !owner.closed, current: owner === host.backend, state: status, active: !owner.closed && (active || waiting),
      canOpen: owner === host.backend || host.sessions.canOpen(state.conversation_id),
      parent: state.dialogue_task?.parent_id && (state.dialogue_task.parent_id === host.backend?.state?.conversation_id || host.sessions.canOpen(state.dialogue_task.parent_id)) ? state.dialogue_task.parent_id : undefined,
      summary: !active && !waiting && !state.queued ? plainAsk(state.dialogue_task?.summary || retained?.text).slice(0, 700) : '',
      error: status === 'failed' && trace === retained?.activity ? String(retained.text || '').slice(0, 700) : undefined,
      started_at: trace?.started_at, finished_at: trace?.finished_at,
      steps: publicSteps(trace?.entries),
      truncated: !!trace?.truncated,
      todo: active || waiting ? publicTodo(trace?.todo) : undefined,
      plans: plans.slice(-4).map(plan => ({ id: plan.id, task: plan.task, phase: plan.phase, steps: (plan.steps || []).map(step => step.text) })),
    });
  }
  return tasks.sort((a, b) => Number(b.active) - Number(a.active) || Number(b.current) - Number(a.current) || String(b.finished_at || b.started_at || '').localeCompare(String(a.finished_at || a.started_at || ''))).slice(0, 32);
}

export function delegatedSummaries(host) {
  const names = { cli_codex: 'Codex', cli_claude: 'Claude Code', cli_pi: 'Pi', cli_opencode: 'OpenCode', cli_gemini: 'Gemini CLI', cli_copilot: 'GitHub Copilot' };
  const statuses = { queued: 'queued', running: 'running', answering: 'running', awaiting_input: 'waiting', completed: 'completed', failed: 'failed', cancelled: 'stopped', stopped: 'stopped' };
  const result = [];
  for (const owner of host.sessions.workers) {
    const state = owner.state;
    if (!state?.conversation_id || owner !== host.backend && !host.sessions.canOpen(state.conversation_id)) continue;
    for (const card of state.specialists || []) {
      const status = owner.closed ? 'disconnected' : statuses[card.status] || 'idle';
      result.push({ id: state.conversation_id + ':' + card.id, conversation: state.conversation_id,
        title: String(card.assignment || card.description || card.name).slice(0, 180),
        engine: names[card.name] || 'Bag of Noids', brand: brands.find(brand => brand.specialists.includes(card.name))?.id || '', assignment: card.assignment || card.description,
        state: status, active: !owner.closed && ['running', 'waiting', 'queued'].includes(status), current: false,
        canOpen: owner === host.backend || host.sessions.canOpen(state.conversation_id), steps: [],
      });
    }
  }
  return result.slice(0, 64);
}

function agentModelLabel(card, models = []) {
  if (card.name.startsWith('cli_')) return 'Local CLI';
  const model = models.find(model => model.provider + '/' + model.model === card.engine);
  if (['local', 'local_endpoint'].includes(model?.processing)) return 'Local model';
  return model?.processing === 'cloud' ? 'Cloud model' : 'Model';
}

// A helper's plain name: "noid_deep_audit" is Deep audit, "claim_verifier" is
// Claim verifier. Coding agents keep their own names and logos.
const helperName = name => { const words = String(name).replace(/^noid_/, '').replaceAll('_', ' '); return words.charAt(0).toUpperCase() + words.slice(1); };

export function agentSummaries(host) {
  const names = { cli_codex: 'Codex', cli_pi: 'Pi', cli_copilot: 'GitHub Copilot', cli_gemini: 'Gemini CLI', cli_claude: 'Claude Code', cli_opencode: 'OpenCode' };
  const tasks = [];
  for (const owner of host.sessions.workers) {
    const state = owner.state;
    if (!state?.conversation_id || owner !== host.backend && !host.sessions.canOpen(state.conversation_id)) continue;
    for (const card of state.agent_activity || state.specialists || []) tasks.push({
      id: state.conversation_id + ':' + card.id, conversation: state.conversation_id,
      title: names[card.name] ? card.name : card.noid?.name || helperName(card.name), noid: card.noid, engine: names[card.name], helper: names[card.name] ? undefined : card.name, model: agentModelLabel(card, state.composer?.models) + (card.engine ? ' · ' + card.engine : ''),
      state: owner.closed ? 'disconnected' : ({awaiting_input:'waiting', answering:'running', cancelled:'stopped'}[card.status] || card.status),
      active: !owner.closed && ['running','queued','answering','awaiting_input'].includes(card.status),
      assignment: card.assignment, output: card.output, error: card.error,
      started_at: card.started_at, finished_at: card.finished_at, steps: publicSteps(card.steps), canOpen: true,
    });
  }
  return tasks.slice(0, 64);
}
