import { dataFolder } from '../app-host/src/names.mjs';
import { createHash } from 'node:crypto';
import { basename, join, relative, isAbsolute } from 'node:path';
import { homedir } from 'node:os';
import { readBoundedFile } from '../app-host/src/files.mjs';
import { inspectContent } from '../app-host/src/file-content.mjs';
import { attachmentPreview } from './attachment-preview.mjs';
import { renderPDF } from '../app-host/src/pdf.mjs';

export async function localFilePreview(host, { context, name, run, page = 1 }) {
  // Backslashes are separators only in a Windows absolute path; elsewhere they
  // are refused so a name cannot disguise its folder.
  const windowsPath = process.platform === 'win32' && typeof name === 'string' && isAbsolute(name);
  if (host.context !== context || typeof name !== 'string' || !name || name.length > 1024 || /[\x00-\x1f]/.test(name) || (!windowsPath && name.includes('\\'))) throw new Error('Choose a local file in the current conversation.');
  host.mutable();
  const current = host.backend;
  const originalName = name;
  if (name.startsWith('~/')) name = join(homedir(), name.slice(2));
  if (isAbsolute(name)) {
    if (!current.state?.source) throw new Error('No workspace is selected for this chat.');
    name = relative(current.state.source, name);
    // Another drive stays absolute; it is outside the workspace either way.
    if (isAbsolute(name)) name = '';
    if (process.platform === 'win32') name = name.replaceAll('\\', '/');
  }
  if (!name || name.startsWith('/') || name.split('/').some(part => !part || part.startsWith('.'))) throw new Error('This file is outside the selected workspace or unavailable for preview. Open its original task or ask Noids to read it with the required folder access.');
  const owners = [...host.sessions.workers].filter(owner => !owner.closed && (owner === current || host.sessions.canOpen(owner.state?.conversation_id)));
  const candidates = [], made = name.replace(/^output\//, ''); // a model names its own files output/…
  for (const owner of run ? owners : []) {
    const bundles = [...(owner.state.messages || []).map(message => message.bundle), owner.state.work_details?.latest_bundle].filter(Boolean);
    for (const bundle of bundles) {
      if (run && bundle.RunID !== run) continue;
      for (const file of bundle.Artifacts || []) if (file.Valid && (file.Path === name || file.Path === made || basename(file.Path).toLowerCase() === name.toLowerCase())) {
        if (!candidates.some(item => item.bundle.Path === bundle.Path && item.file.Path === file.Path)) candidates.push({ bundle, file });
      }
    }
  }
  // A main-chat task can be retired from the live session cache. Follow only
  // task identities already linked by this conversation's native owner.
  const ids = [...new Set((current.state.dialogue || []).map(turn => turn.task_chat).filter(id => typeof id === 'string' && /^[a-zA-Z0-9_-]{1,96}$/.test(id)))].slice(-16);
  if (run && host.backendStateRoot) for (const id of ids) {
    try {
      const directory = join(host.backendStateRoot, dataFolder(host.backendStateRoot), 'conversations', id);
      const metadata = JSON.parse(await readBoundedFile(directory, 'conversation.json', 128 * 1024));
      if (metadata.id !== id || !/^[a-zA-Z0-9_-]{1,96}$/.test(metadata.head_revision_id || '')) continue;
      const revision = JSON.parse(await readBoundedFile(directory, 'revisions/' + metadata.head_revision_id + '.json', 8 * 1024 * 1024));
      if (revision.conversation_id !== id || revision.id !== metadata.head_revision_id || typeof revision.bundle_path !== 'string') continue;
      const root = join(host.backendStateRoot, dataFolder(host.backendStateRoot), 'workspaces');
      const path = relative(root, revision.bundle_path);
      const manifest = JSON.parse(await readBoundedFile(root, join(path, 'manifest.json'), 2 * 1024 * 1024));
      if (manifest.run_id !== revision.id || run && manifest.run_id !== run) continue;
      for (const file of manifest.artifacts || []) if (typeof file.path === 'string' && (file.path === name || file.path === made || basename(file.path).toLowerCase() === name.toLowerCase())) {
        if (!candidates.some(item => item.bundle.Path === revision.bundle_path && item.file.Path === file.path)) candidates.push({bundle:{Path:revision.bundle_path},file:{Path:file.path,SHA256:file.sha256}});
      }
    } catch { /* an unavailable retired task grants no fallback file access */ }
  }
  if (candidates.length > 1) throw new Error('Several retained files have this name. Open its task and choose the exact file.');
  let bytes, note;
  if (candidates.length) {
    const { bundle, file } = candidates[0];
    bytes = await readBoundedFile(join(bundle.Path, 'output'), file.Path, /\.(png|jpe?g|webp|gif)$/i.test(file.Path) ? 4 * 1024 * 1024 : 512 * 1024); // a screenshot is often over 512 KB
    if (createHash('sha256').update(bytes).digest('hex') !== file.SHA256) throw new Error('The retained file changed. Reopen its original task.');
    note = 'Retained task output';
  } else {
    if (!/\.[a-z0-9]+$/i.test(name)) throw new Error('This file was not retained for the selected answer.');
    if (!current.state?.source) throw new Error('No workspace is selected for this chat.');
    try { bytes = await readBoundedFile(current.state.source, name.replace(/^source\//, ''), 512 * 1024); }
    catch (error) {
      if (error.code !== 'ENOENT') throw error;
      throw new Error(run ? 'This file was not retained for the selected answer or found in the current workspace.' : 'This file was not found in the current workspace. If Bag of Noids created it, open the file attached to its response.');
    }
    note = 'Current workspace file';
  }
  if (host.backend !== current || host.context !== context || current.closed || host.sessions.switching) throw new Error('The conversation changed. Hover the file again.');
  const view = inspectContent(name, bytes, { retainedOutput: candidates.length > 0 });
  if (view.kind === 'pdf') {
    const rendered = await renderPDF(new Uint8Array(bytes), page, 900);
    if (host.backend !== current || host.context !== context || current.closed || host.sessions.switching) throw new Error('The conversation changed. Reopen the file.');
    return { name: originalName, kind: 'pdf', page: rendered.page, pages: rendered.pages, data: 'data:image/png;base64,' + Buffer.from(rendered.image).toString('base64'), note };
  }
  return { name: originalName, ...attachmentPreview(view, page), note };
}
