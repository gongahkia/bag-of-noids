import { dataFolder } from '../app-host/src/names.mjs';
import { createHash } from 'node:crypto';
import { open, readdir } from 'node:fs/promises';
import { constants } from 'node:fs';
import { extname, join } from 'node:path';
import { inspectContent } from '../app-host/src/file-content.mjs';
import { inspectOffice } from '../app-host/src/office.mjs';
import { attachmentPreview } from './attachment-preview.mjs';
import { workbookChanges } from './workbook-changes.mjs';

const fingerprint = bytes => createHash('sha256').update(bytes).digest('hex');
const operationID = /^[0-9]{20}-[a-f0-9]{16}$/;
const indexName = /^[0-9]{20}-[a-f0-9]{16}\.index\.json$/;
const conversationID = /^[a-zA-Z0-9_-]{1,96}$/;
const unavailable = message => Object.assign(new Error(message), { status: 409 });

async function readRecord(path) {
  const file = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    const info = await file.stat();
    if (!info.isFile() || info.size > 1024 * 1024) throw unavailable('This operation exceeds the preview limit.');
    const data = await file.readFile();
    if (data.length !== info.size) throw unavailable('This operation changed while it was being read.');
    return JSON.parse(data.toString('utf8'));
  } finally { await file.close(); }
}

export async function artifactReplaySelection(host, view, ref) {
  const state = host.backend.state;
  const bundle = [...(state.messages || []).map(message => message.bundle), state.work_details?.latest_bundle]
    .find(value => value?.Path === ref.bundle);
  const revision = view.versions?.find(version => version.id === view.revision)?.hash;
  if (!bundle?.RunID || !revision) return;
  const { operations } = await agentChanges(host);
  for (const operation of operations.toReversed()) {
    if (operation.run !== bundle.RunID || operation.scope !== 'Staged output' || operation.state !== 'committed') continue;
    const change = operation.resources?.find(item => item.path === ref.path && item.after === revision);
    if (change) return { id: operation.id, ...change };
  }
}

export async function agentChanges(host, { id, path, format, page, children, source, since } = {}) {
  const owner = host.backend, conversation = owner.state?.conversation_id;
  if (!conversation) return { operations: [] };
  const sameOwner = () => owner === host.backend && conversation === owner.state?.conversation_id && !host.sessions.switching;
  const directory = thread => join(host.backendStateRoot, dataFolder(host.backendStateRoot), 'agent-changes', fingerprint(thread));
  const current = () => {
    if (!sameOwner()) throw unavailable('The conversation changed.');
  };
  function sources() {
    const threads = new Set([conversation]);
    for (const worker of host.sessions.workers) {
      if (worker.state?.dialogue_task?.parent_id === conversation && worker.state.conversation_id) threads.add(worker.state.conversation_id);
    }
    for (const turn of (owner.state.dialogue || []).slice(-16)) {
      if (turn.task_chat && conversationID.test(turn.task_chat)) threads.add(turn.task_chat);
    }
    return threads;
  }
  if (id === undefined && path === undefined) {
    if (since !== undefined && !/^[0-9]{20}$/.test(since)) throw unavailable('Choose a valid activity cursor.');
    const operations = [];
    for (const thread of children ? sources() : [conversation]) {
      const folder = directory(thread);
      const files = await readdir(folder).catch(error => { if (error.code === 'ENOENT') return []; throw error; });
      for (const name of files.filter(name => indexName.test(name) && (!since || name >= since)).sort().slice(-64)) {
        try {
          const operation = await readRecord(join(folder, name));
          if (name === operation.id + '.index.json') operations.push(children ? { ...operation, source: thread } : operation);
        } catch (error) { if (error.code !== 'ENOENT') throw error; }
      }
    }
    current();
    return { operations: children ? operations.sort((a, b) => a.id.localeCompare(b.id)).slice(-64) : operations };
  }
  if (typeof id !== 'string' || !operationID.test(id) || path !== undefined && (typeof path !== 'string' || Buffer.byteLength(path) > 4096)) throw unavailable('Choose a recorded operation.');
  const thread = source === undefined ? conversation : source;
  if (thread !== conversation && (typeof thread !== 'string' || !sources().has(thread))) throw unavailable('This operation belongs to another conversation.');
  const operation = await readRecord(join(directory(thread), id + '.json')).catch(error => {
    if (error.code === 'ENOENT') throw unavailable('This operation has left the activity history.');
    throw error;
  });
  current();
  if (operation.id !== id) throw unavailable('This operation could not be verified.');
  if (path === undefined) {
    return { ...operation, changes: undefined };
  }
  const change = operation.state === 'committed' && operation.changes?.find(item => item.path === path);
  if (!change) throw unavailable('There is no committed revision for that file.');
  const start = revision(change.before), end = revision(change.after);
  const extension = extname(path).toLowerCase();
  const hashes = {
    before: change.before?.file_sha256 || change.before?.sha256,
    after: change.after?.file_sha256 || change.after?.sha256,
  };
  if (format === 'file') {
    const views = fileEditViews(path, start, end, page);
    if (change.start_line) {
      for (const view of [views.original, views.result]) {
        view.note = 'Recorded excerpt starting at line ' + change.start_line;
      }
    }
    return { ...views, ...hashes };
  }
  if (extension === '.xlsx') {
    const sheets = bytes => bytes ? inspectOffice("xlsx", bytes, { changeMetadata: true }).sheets : [];
    return { kind: 'workbook', ...workbookChanges(sheets(start), sheets(end)), ...hashes };
  }
  const decoder = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });
  const text = bytes => {
    if (!bytes) return '';
    if (extension === '.docx') {
      const view = attachmentPreview(inspectContent(path, bytes));
      if (view.kind !== 'text' || view.truncated) throw unavailable('The document exceeds the replay limit.');
      return view.text;
    }
    return decoder.decode(bytes);
  };
  return { kind: 'text', oldText: text(start), newText: text(end), extracted: extension === '.docx',
    ...hashes };
}

function fileEditViews(path, start, end, page = 1) {
  const inspect = bytes => bytes && inspectContent(path, bytes, { retainedOutput: true });
  const original = inspect(start), result = inspect(end);
  if (result?.kind === 'workbook' || original?.kind === 'workbook') {
    const active = result || original;
    const preview = attachmentPreview(active, page);
    const sheet = active.sheets[page - 1]?.name;
    const workbookView = view => {
      const index = view?.sheets.findIndex(value => value.name === sheet) ?? -1;
      return { ...preview, rows: index === -1 ? [] : attachmentPreview(view, index + 1).rows };
    };
    const metadata = bytes => bytes ? inspectOffice('xlsx', bytes, { changeMetadata: true }).sheets : [];
    const changes = workbookChanges(metadata(start), metadata(end)).sheets.find(value => value.name === sheet)?.changes || [];
    return { original: workbookView(original), result: workbookView(result), cells: changes.map(change => ({
      row: change.row - 1, col: change.col - 1,
      label: change.cache ? change.address + ' recalculated · ' + change.before.value + ' → ' + change.after.value
        : change.formula ? change.address + ' formula changed' : change.style ? change.address + ' formatting changed' : change.address,
    })) };
  }
  const first = original && attachmentPreview(original);
  const last = result && attachmentPreview(result);
  const empty = { ...(last || first), text: '', rows: [], truncated: false };
  return { original: first || empty, result: last || empty };
}

function revision(value) {
  if (!value) return null;
  if (typeof value.data !== 'string' || !/^[a-f0-9]{64}$/.test(value.sha256)) throw unavailable('This revision could not be verified.');
  const data = Buffer.from(value.data, 'base64');
  if (fingerprint(data) !== value.sha256 || value.file_sha256 && !/^[a-f0-9]{64}$/.test(value.file_sha256)) throw unavailable('This revision could not be verified.');
  return data;
}
