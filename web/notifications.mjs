import { dataFolder } from '../app-host/src/names.mjs';
import { spawn } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { realpath, rename, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { readBoundedFile } from '../app-host/src/files.mjs';

const updateID = /^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$/;
const conversationID = /^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$/;
const reviewID = /^[a-f0-9]{64}$/;

export async function notificationProfile(stateRoot) {
  const canonical = await realpath(stateRoot).catch(() => stateRoot);
  return createHash('sha256').update(canonical).digest('hex');
}

export async function registerNotificationHost(host, address, profile, launch) {
  const path = join(host.backendStateRoot, dataFolder(host.backendStateRoot), 'notification-web.json');
  const temporary = path + '.' + randomUUID();
  try {
    await writeFile(temporary, JSON.stringify({ profile, port: address.port, ...launch }), { flag: 'wx', mode: 0o600 });
    await rename(temporary, path);
  } finally { await rm(temporary, { force: true }); }
  return path;
}

export function announceReview(executable, registration, owner, id) {
  const child = spawn(executable, ['--deliver'], { stdio: ['pipe', 'ignore', 'ignore'] });
  const timeout = setTimeout(() => child.kill(), 5000);
  timeout.unref();
  child.on('error', () => {});
  child.once('close', () => clearTimeout(timeout));
  child.stdin.on('error', () => {});
  child.stdin.end(JSON.stringify({
    title: 'Action needs review', body: 'Open Bag of Noids to review the proposed action.',
    path: registration, kind: 'review', id, conversation: owner,
  }));
}

export async function retainedUpdate(host, id) {
  if (typeof id !== 'string' || !updateID.test(id)) throw new Error('Invalid Bag of Noids update.');
  const directory = join(host.backendStateRoot, dataFolder(host.backendStateRoot), 'inbox');
  try {
    const update = JSON.parse(await readBoundedFile(directory, id + '.json', 16384));
    if (update.version === 1 && update.id === id && typeof update.title === 'string' && typeof update.summary === 'string') return update;
  } catch {}
  throw new Error('This notification’s update is no longer available in this profile.');
}

// Notification activation is navigation. The ordinary review and message
// endpoints still bind a decision or request to its owning chat and content.
export async function openNotification(host, body, profile, reviewFor) {
  if (body.profile !== profile) throw new Error('This notification belongs to a different Bag of Noids profile.');
  if (body.kind === 'review' && typeof body.id === 'string' && reviewID.test(body.id) && typeof body.conversation === 'string' && conversationID.test(body.conversation)) {
    const owner = [...host.sessions.workers].find(worker => !worker.closed && worker.state?.conversation_id === body.conversation);
    const review = reviewFor(owner?.state, 'conversation:' + body.conversation);
    if (review?.id !== body.id) throw new Error('This exact action review is no longer pending.');
    if (host.backend !== owner) await host.sessions.open({ conversation_id: body.conversation });
    const current = reviewFor(host.backend.state, host.context);
    if (current?.id !== body.id) throw new Error('This exact action review is no longer pending.');
    return { context: host.context, review: current };
  }
  // A finished task: its chat, which may have left the open-chat list.
  if (body.kind === 'chat' && typeof body.conversation === 'string' && conversationID.test(body.conversation)) {
    if (host.backend.state?.conversation_id !== body.conversation) {
      try { await host.sessions.open({ conversation_id: body.conversation }); }
      catch { throw new Error('This notification’s chat is no longer available.'); }
    }
    return { context: host.context, chat: body.conversation };
  }
  if (body.kind !== 'update' || typeof body.id !== 'string' || !updateID.test(body.id)) throw new Error('Invalid Bag of Noids notification.');
  const update = await retainedUpdate(host, body.id);
  const origin = body.view === 'run' ? update.conversation_id : update.origin_conversation_id || update.conversation_id;
  let opened = false;
  if (typeof origin === 'string' && conversationID.test(origin)) {
    try {
      if (host.backend.state?.conversation_id !== origin) await host.sessions.open({ conversation_id: origin });
      opened = host.backend.state?.conversation_id === origin;
    } catch {
      // Retained Inbox entries can outlive their conversations.
    }
  }
  if (body.view === 'run' && !opened) throw new Error('This update’s original run is no longer available.');
  const evidence = Array.isArray(update.evidence) ? update.evidence.filter(item => typeof item === 'string').slice(0, 8) : [];
  return { context: host.context, update: { id: update.id, title: update.title, summary: update.summary,
    next_step: typeof update.next_step === 'string' ? update.next_step : undefined, evidence,
    run: typeof update.conversation_id === 'string' && update.conversation_id !== origin,
    reply: opened && origin === update.origin_conversation_id } };
}

// Generic native notification for systems without the macOS helper app.
// Untrusted text is passed as arguments (macOS, Linux) or as base64 literals
// (Windows), never spliced into a script.
export function desktopNotificationCommand(platform, title, body) {
  title = 'Bag of Noids: ' + String(title).slice(0, 200);
  body = String(body).slice(0, 500);
  if (platform === 'darwin') return ['osascript', ['-e', 'on run argv\ndisplay notification (item 1 of argv) with title (item 2 of argv)\nend run', '--', body, title]];
  if (platform === 'linux') return ['notify-send', ['--', title, body]];
  if (platform === 'win32') {
    const b64 = value => Buffer.from(value, 'utf8').toString('base64');
    const script = "$d={param($v)[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($v))};" +
      "$t=& $d '" + b64(title) + "';$b=& $d '" + b64(body) + "';" +
      "[Windows.UI.Notifications.ToastNotificationManager,Windows.UI.Notifications,ContentType=WindowsRuntime]|Out-Null;" +
      "$x=[Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02);" +
      "$n=$x.GetElementsByTagName('text');$n.Item(0).AppendChild($x.CreateTextNode($t))|Out-Null;$n.Item(1).AppendChild($x.CreateTextNode($b))|Out-Null;" +
      "[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\\WindowsPowerShell\\v1.0\\powershell.exe').Show([Windows.UI.Notifications.ToastNotification]::new($x))";
    return ['powershell.exe', ['-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-EncodedCommand', Buffer.from(script, 'utf16le').toString('base64')]];
  }
  return undefined;
}

export function desktopNotify(title, body, platform = process.platform) {
  const command = desktopNotificationCommand(platform, title, body);
  if (!command) return;
  const child = spawn(command[0], command[1], { stdio: 'ignore', windowsHide: true });
  const timeout = setTimeout(() => child.kill(), 5000);
  timeout.unref();
  child.on('error', () => {});
  child.once('close', () => clearTimeout(timeout));
}
