import { createHash, randomBytes, randomUUID, timingSafeEqual } from 'node:crypto';
import { spawn } from 'node:child_process';
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { safeText, shareableSkill } from '../browser-extension/private-text.mjs';
import { browserSkills } from './browser-skills.mjs';
import { transcriptItems } from './public/transcript.mjs';
import { helper } from '../app-host/src/native.mjs';

const actions = new Set(['navigate', 'click', 'select', 'fill', 'press', 'upload', 'download', 'sign_in']);
const allowed = new Set([...actions, 'access', 'snapshot', 'screenshot']);
const problems = {
  stale: 'The page changed. Check the current page before continuing.',
  scope: 'The tab or site is outside your selection. Share again to change access.',
  private: 'Private control. Pause and complete this step yourself.',
  blocked: 'This operation needs different access. Review your selection.',
  choice: 'No single available option matches. Check the choices on this page.',
  paused: 'You took over. Resume when you are ready.',
  timeout: 'The page did not settle. Check the result before continuing.',
  signin: 'No saved password for this site, or the page is not secure. Sign in yourself or add it in Settings › Secure Store.',
  uncertain: 'The action may have happened. Verify it before continuing.',
};
const disconnected = 'Browser disconnected. Verify any pending action before starting again.';
const fail = (message, status = 409) => { throw Object.assign(new Error(message), { status }); };
const denied = () => fail('Connect from the paired browser extension.', 403);
const credential = () => randomBytes(32).toString('base64url');
const equal = (a, b) => typeof a === 'string' && typeof b === 'string' && a.length > 0 &&
  a.length === b.length && Buffer.byteLength(a) === Buffer.byteLength(b) && timingSafeEqual(Buffer.from(a), Buffer.from(b));

export const extensionOrigin = value => /^chrome-extension:\/\/[a-p]{32}$/.test(value);

function chatView(binding) {
  const state = binding.owner.state;
  const messages = [], seen = new Set();
  const add = (role, text, time) => {
    if (!text || typeof text !== 'string') return;
    const value = safeText(text) + (text.length > 4000 ? '\n… Open the full reply in Bag of Noids.' : '');
    const at = time || '';
    const key = JSON.stringify([role, value, at]);
    if (seen.has(key)) return;
    seen.add(key);
    messages.push({ role, text: value, at, reusable: role === 'You' && text === value });
  };
  const recent = values => (values || []).slice(-binding.limit);
  const items = transcriptItems(recent(state.messages), recent(state.dialogue), recent(state.chat_updates));
  for (const { type, value: row } of items) {
    if (type === 'talk') {
      add('You', row.text, row.created_at);
      add('Noids', row.response, row.updated_at || row.created_at);
      add('Noids', row.task_result, row.updated_at || row.created_at);
      if (row.issue || row.state === 'failed') add('Noids', 'Message failed. See the original chat for details before retrying.', row.updated_at || row.created_at);
    } else if (type === 'update') {
      if (row.delivered) add('Update', [row.title, row.summary, row.next_step].filter(Boolean).join('\n'), row.created_at);
    } else if (row.result?.kind !== 'approval' && ['You', 'Bag of Noids', 'Assistant'].includes(row.role)) {
      add(row.role === 'You' ? 'You' : 'Noids', row.text, row.created_at);
    }
  }
  const last = state.running && state.activity?.entries?.at(-1);
  const stream = last?.kind === 'text' && last.text ? safeText(last.text, { streaming: true }) : '';
  return {
    title: safeText(state.primary ? 'Main chat' : state.title || 'Shared chat').slice(0, 110),
    messages: messages.slice(-binding.limit),
    more: binding.limit < 120 && (messages.length > binding.limit || state.dialogue_more ||
      state.messages?.length > binding.limit || state.dialogue?.length > binding.limit),
    stream,
  };
}

// One connection can see one conversation. No bearer tokens, page content,
// form values or absolute paths go into activity history or the event stream.
// A sign-in (sign_in) reaches the extension with the saved username and
// password for the tab's exact site, read from the Keychain at that moment.
// It is never kept in pending commands, history, status or the Go process.
export function browserLink({ host, reviewFor, serialized, now = Date.now, onChange, avatar, avatarStatus, setAvatar, credentials }) {
  let offer, asking, peer, controller, polling, wake, picture, issue = '', version = 0;
  const history = [];
  const children = new Set();
  const changed = () => { version++; wake?.(); onChange?.(); };
  const bound = binding => binding && binding.owner === host.backend && !binding.owner.closed &&
    binding.context === host.context && !host.sessions.switching;
  const current = () => controller?.session;
  const env = { ...host.env, BAG_OF_NOIDS_STATE_DIR: host.backendStateRoot, BAG_OF_NOIDS_INTERNAL_COMMANDS: '1' };
  const invoke = args => helper(host.binary, ['browser', ...args], {
    cwd: host.workspace, env, maxBytes: 4096, signal: AbortSignal.timeout(25000),
  });
  const owners = () => [...host.sessions.workers].filter(owner => !owner.closed && (owner === host.backend ||
    owner.state?.dialogue_task?.parent_id === host.backend?.state?.conversation_id && host.backend?.state?.conversation_id));
  const active = () => current() && owners().find(owner => owner.state?.running && owner.state.active_browser_session === current().id);
  function review() {
    const session = current();
    if (!session) return;
    for (const owner of owners()) {
      const context = owner === host.backend ? host.context : 'conversation:' + owner.state.conversation_id;
      const item = reviewFor(owner.state, context);
      const preview = item?.result?.preview;
      if (item?.kind !== 'browser' || !Array.isArray(preview) || preview.length !== 5) continue;
      const [kind, action, id, tab, detail] = preview;
      const site = session.selected_tabs.find(t => t.id === tab)?.url;
      if (kind !== 'browser' || id !== session.id || !site || !actions.has(action) && action !== 'screenshot' || typeof detail !== 'string') continue;
      const elements = controller.targets.get(tab);
      const activation = action === 'press' && ['Enter', 'Space'].includes(detail);
      const ref = activation ? elements?.find(item => item.focused)?.ref : detail.split(' ')[0];
      const target = ref && elements?.find(item => item.ref === ref)?.name;
      const needsTarget = activation || ['click', 'fill', 'select', 'upload', 'download'].includes(action);
      // A sign-in names the saved account, masked. Without one it cannot run.
      const account = action === 'sign_in' ? credentials?.accountFor(site) : undefined;
      const upload = action === 'upload' && detail.split(' upload=')[1];
      const unknownFile = action === 'upload' && !session.allowed_uploads?.some(file => file.id === upload);
      const stale = controller.stale.has(item.id) || controller.blocked || needsTarget && !target || unknownFile || action === 'sign_in' && !account;
      // A fill or option review can cover the rest of this page's form.
      return { owner, view: { id: item.id, action, tab, site, stale, focus: activation ? ref : undefined, page: !!item.remember && item.page === true && ['fill', 'select'].includes(action),
        // Whole-site choices, in the words the chat card uses.
        always: item.page ? '' : safeText(item.remember || ''), never: safeText(item.never || ''), reason: safeText(item.reason || ''),
        // Go has bounded and screened the proposed effect. Its exact text is
        // needed for this decision only. History records just the operation.
        target: account ? 'as ' + account.username : safeText(target || ''), detail } };
    }
  }
  function skillQuestion(binding) {
    if (!bound(binding) || !binding.owner.state?.pending_approval) return;
    const item = reviewFor?.(binding.owner.state, binding.context);
    if (item?.kind === 'app_change' && shareableSkill(item.skill)) return { id: item.id, ...item.skill };
  }
  function status(includeChat = false) {
    const session = current();
    const command = controller?.pending?.command;
    const userReview = review()?.view;
    const include = includeChat && bound(peer);
    const question = include ? skillQuestion(peer) : undefined;
    const busy = active();
    return {
      version, paired: !!peer, issue, pairing: !!offer, asking: !!(asking && !asking.answer && !peer), askingFrom: asking && !asking.answer && !peer ? asking.origin.slice(-6) : undefined,
      opening: !!controller && !session,
      session: session?.id, policy: controller?.policy, paused: !!controller?.blocked,
      pausing: !!(controller?.takingOver || controller?.blocked && session && !session.paused),
      resuming: !!controller?.resuming,
      tabs: session?.selected_tabs || [], uploads: session?.allowed_uploads || [],
      capture: !!session?.visual_capture, running: !!busy, review: userReview,
      preview: picture && { session: picture.session, tab: picture.tab, at: picture.at }, focus: session && controller.focus,
      activity: command && { action: command.method, tab: command.params.tab_id },
      history: history.slice(-20), canStop: !!busy?.state.stop_id,
      // The noid's look, the same on every screen (avatar-settings.mjs).
      avatar: avatar?.(), avatarStatus: avatarStatus?.() || undefined,
      ...(include ? { ...chatView(peer), ...peer.skills.panel(), shortcutScope: peer.shortcutScope, skillQuestion: question,
        chatBusy: !!(peer.owner.state?.running || peer.owner.state?.dialogue_busy || peer.owner.state?.pending_operation || busy),
        otherReview: !userReview && !question && !!(busy?.state?.pending_approval || peer.owner.state?.pending_approval) } : {}),
    };
  }
  function record(action, tab, status) {
    history.push({ action, tab, status, at: now(), site: current()?.selected_tabs.find(t => t.id === tab)?.url });
    if (history.length > 20) history.shift();
    changed();
  }
  function stop(reason = '') {
    const old = controller;
    const owner = active(), id = owner?.state.stop_id;
    if (old?.pending && actions.has(old.pending.command.method)) {
      record(old.pending.command.method, old.pending.command.params.tab_id, 'uncertain');
      reason = problems.uncertain;
    }
    controller = undefined;
    issue = reason;
    if (old) {
      clearTimeout(old.deadline);
      clearTimeout(old.pending?.timer);
      old.reject?.(new Error('Browser sharing could not start. Check tabs and sites.'));
      old.targets.clear();
      old.child.stdin.end();
      if (!old.closed) {
        old.kill = setTimeout(() => { if (!old.closed) old.child.kill(); }, 3000);
        old.kill.unref();
      }
      record('stop', undefined, 'stopped');
    }
    changed();
    if (id && !quitting) return owner.controlRun({ request_id: randomUUID(), id, action: 'stop' }).catch(() => {});
  }
  function revoke(reason = '') {
    picture = undefined;
    stop(reason);
    peer = offer = asking = undefined;
    history.length = 0;
    changed();
  }
  function expire() {
    if (offer && (!bound(offer) || offer.until <= now())) { offer = undefined; changed(); }
    if (asking && asking.until <= now()) { asking = undefined; changed(); }
    if (peer && (!bound(peer) || peer.last + 30000 <= now() || peer.until <= now())) revoke(disconnected);
  }
  let quitting = false;
  const watch = setInterval(expire, 3000);
  watch.unref();
  function hostChanged() {
    expire();
    if (peer) changed();
  }
  host.on('change', hostChanged);

  function receive(c, frame) {
    if (c !== controller) return;
    if (frame.event) {
      if ((!c.session ? frame.event !== 'ready' : frame.event !== 'state') || frame.session?.mode !== 'extension' ||
          !frame.session.selected_tabs?.length || !frame.policy || c.session && c.session.id !== frame.session.id) {
        stop(disconnected);
        return;
      }
      c.session = frame.session;
      c.policy = frame.policy;
      c.blocked = !!c.session.paused || c.takingOver;
      if (frame.event === 'ready') {
        clearTimeout(c.deadline);
        c.resolve();
        delete c.reject;
        record('share', undefined, 'paused');
      }
      changed();
      return;
    }
    if (!c.session || c.pending || !Number.isSafeInteger(frame.id) || !allowed.has(frame.method) ||
        frame.method !== 'access' && !c.session.selected_tabs.some(tab => tab.id === frame.params?.tab_id)) {
      stop(disconnected);
      return;
    }
    if (frame.method === 'access') {
      c.targets.clear();
      if (frame.params.paused) {
        c.blocked = true;
        const pending = review();
        if (pending) c.stale.add(pending.view.id);
      }
    } else if (c.blocked) {
      c.child.stdin.write(JSON.stringify({ id: frame.id, error: 'paused' }) + '\n');
      return;
    }
    c.pending = { command: frame, delivered: false, timer: setTimeout(() => {
      if (c === controller && c.pending?.command === frame) stop(disconnected);
    }, 18000) };
    changed();
  }

  function share(body, port) {
    if (controller) fail('Stop the current browser session before sharing again.');
    if (!Array.isArray(body.tabs) || !body.tabs.length || body.tabs.length > 20 || typeof body.capture !== 'boolean') {
      fail('Select up to twenty tabs.');
    }
    const tabs = body.tabs.map(({ id, url }) => {
      let site;
      try { site = new URL(url); } catch { fail('Choose a valid site.'); }
      if (site.origin !== url || !/^tab-[a-z0-9-]{8,60}$/.test(id) ||
          !['https:', 'http:'].includes(site.protocol) || Number(site.port) === port && ['127.0.0.1', '[::1]', 'localhost'].includes(site.hostname)) {
        fail('Share only site origins outside the Noids control page.');
      }
      return { id, url };
    });
    if (new Set(tabs.map(tab => tab.id)).size !== tabs.length) fail('Choose distinct tabs.');
    issue = '';
    const child = spawn(host.binary, ['browser', 'link'], { cwd: host.workspace, env, stdio: ['pipe', 'pipe', 'ignore'], windowsHide: true });
    const c = { child, blocked: true, targets: new Map(), stale: new Set(), dirs: new Set() };
    controller = c;
    changed();
    const ready = new Promise((resolve, reject) => { c.resolve = resolve; c.reject = reject; });
    c.deadline = setTimeout(() => { if (c === controller) stop(disconnected); }, 12000);
    const lost = () => { if (c === controller) stop(disconnected); };
    child.on('error', lost);
    child.stdin.on('error', lost);
    child.stdout.on('error', lost);
    let buffer = '';
    child.stdout.setEncoding('utf8');
    child.stdout.on('data', text => {
      buffer += text;
      if (buffer.length > 4 * 1024 * 1024) return lost();
      for (let end; (end = buffer.indexOf('\n')) >= 0;) {
        const line = buffer.slice(0, end);
        buffer = buffer.slice(end + 1);
        try { receive(c, JSON.parse(line)); } catch { lost(); return; }
      }
    });
    const cleanup = new Promise(resolve => child.once('close', async () => {
      c.closed = true;
      clearTimeout(c.kill);
      lost();
      await Promise.allSettled([...c.dirs].map(path => rm(path, { recursive: true, force: true })));
      children.delete(cleanup);
      resolve();
    }));
    children.add(cleanup);
    child.stdin.write(JSON.stringify({ tabs, visual_capture: body.capture }) + '\n');
    return ready;
  }
  async function next(binding, versionSeen) {
    if (polling) fail('A request is already waiting for browser activity.');
    const ticket = {};
    polling = ticket;
    try {
      if (binding === peer && (!controller?.pending || controller.pending.delivered) && versionSeen === version) {
        await new Promise(resolve => {
          const timer = setTimeout(resolve, 3500);
          wake = () => { clearTimeout(timer); resolve(); };
        });
      }
      if (binding !== peer || !bound(binding)) denied();
      const pending = controller?.pending;
      let command;
      if (pending && !pending.delivered) {
        pending.delivered = true;
        command = { ...pending.command, session: current().id };
        if (command.method === 'sign_in') command = await withSignIn(controller, pending, command);
      }
      return { view: status(true), command };
    } finally {
      if (polling === ticket) polling = wake = undefined;
    }
  }
  // The page code checks the site and HTTPS again before it types anything.
  async function withSignIn(c, pending, command) {
    const site = c.session.selected_tabs.find(tab => tab.id === command.params?.tab_id)?.url;
    const saved = site && await credentials?.signInFor(site).catch(() => null);
    if (c === controller && c.pending === pending && saved) {
      return { ...command, params: { tab_id: command.params.tab_id, credential: { site: saved.site, username: saved.username, password: saved.password } } };
    }
    if (c === controller && c.pending === pending) {
      clearTimeout(pending.timer);
      c.pending = undefined;
      issue = problems.signin;
      c.child.stdin.write(JSON.stringify({ id: command.id, error: 'signin' }) + '\n');
      record('sign_in', command.params?.tab_id, 'blocked');
    }
    return undefined;
  }
  function reply(body) {
    const c = controller, pending = c?.pending;
    if (!pending?.delivered || pending.command.id !== body.id || c.session.id !== body.session) {
      fail('This browser operation has expired.');
    }
    const { id, method, params } = pending.command;
    clearTimeout(pending.timer);
    c.pending = undefined;
    let error = body.error;
    if (c.blocked && method !== 'access') error = actions.has(method) ? 'uncertain' : 'paused';
    if (error && !Object.hasOwn(problems, error) || !error && (!body.result || typeof body.result !== 'object')) {
      stop(disconnected);
      fail(disconnected);
    }
    if (error) {
      c.targets.delete(params.tab_id);
      issue = problems[error];
    } else {
      if (method !== 'access' || !params.paused) issue = '';
      if (Array.isArray(body.result.elements)) {
        c.targets.set(params.tab_id, body.result.elements.slice(0, 128).map(e => ({
          ref: e.ref, name: e.name || e.role, focused: e.focused === true,
        })));
      } else if (method !== 'screenshot') c.targets.delete(params.tab_id);
      // The chat card may show the latest approved capture. It stays in
      // memory with this session and is never written to history.
      if (method === 'screenshot' && c.session.visual_capture && typeof body.result.png === 'string') {
        picture = { session: c.session.id, tab: params.tab_id, png: body.result.png, at: now() };
      }
    }
    c.child.stdin.write(JSON.stringify(error ? { id, error } : { id, result: body.result }) + '\n');
    record(method === 'access' ? (params.paused ? 'pause' : 'resume') : method, params.tab_id, error || 'observed');
  }

  async function upload(c, body) {
    if (typeof body.name !== 'string' || !/^[\p{L}\p{N}][\p{L}\p{N}_. -]{0,125}$/u.test(body.name) ||
        /[ .]$|^(?:con|prn|aux|nul|com[1-9¹²³]|lpt[1-9¹²³])(?:\.|$)/i.test(body.name) ||
        typeof body.data !== 'string' || !/^[A-Za-z0-9+/]+={0,2}$/.test(body.data) || c.dirs.size >= 8) {
      fail('Choose a file with a simple name, up to eight files.');
    }
    const data = Buffer.from(body.data, 'base64');
    if (!data.length || data.length > 2 * 1024 * 1024 || data.toString('base64') !== body.data) fail('Choose a file up to 2 MiB.');
    await mkdir(host.userData, { recursive: true, mode: 0o700 });
    const dir = await mkdtemp(join(host.userData, 'browser-share-'));
    if (controller !== c) { await rm(dir, { recursive: true, force: true }); fail(disconnected); }
    c.dirs.add(dir);
    const path = join(dir, body.name);
    await writeFile(path, data, { flag: 'wx', mode: 0o600 });
    if (controller !== c) fail(disconnected);
    await invoke(['allow-upload', c.session.id, path]);
  }

  async function control(body, binding) {
    if (!peer || binding !== peer || !bound(peer)) denied();
    if (body.op === 'revoke') { revoke(); return {}; }
    const c = controller;
    if (!c?.session || c.session.id !== body.session) fail('Open the current shared browser session.');
    if (body.op === 'stop') {
      // Stopping never hides that the last action may have happened.
      await stop(issue === problems.uncertain ? issue : '');
      return status();
    }
    if (body.op === 'pause') {
      c.blocked = c.takingOver = true;
      const pending = review();
      if (pending) c.stale.add(pending.view.id);
      changed();
      try { await invoke(['pause', c.session.id]); }
      catch { if (c === controller) stop(disconnected); fail(disconnected); }
      finally { c.takingOver = false; changed(); }
    } else if (body.op === 'resume') {
      if (!c.session.paused || c.takingOver || c.policy !== body.policy || c.resuming) fail('Review the current sharing scope again.');
      c.resuming = true;
      changed();
      try { await invoke(['resume', c.session.id]); }
      catch { if (c === controller) stop(disconnected); fail(disconnected); }
      finally { c.resuming = false; changed(); }
    } else if (body.op === 'review') {
      await serialized(async () => {
        const pending = review();
        if (binding !== peer || c !== controller || !pending || body.id !== pending.view.id ||
            typeof body.approved !== 'boolean' || body.approved && (pending.view.stale || c.policy !== body.policy) ||
            body.page !== undefined && (body.page !== true || !body.approved || !pending.view.page) ||
            body.choice !== undefined && (body.page !== undefined || !(body.approved ? body.choice === 'always' && pending.view.always : body.choice === 'never' && pending.view.never))) {
          fail('The proposed action changed. Check the page and current review.');
        }
        const approval = pending.owner.state.pending_approval;
        await pending.owner.apply({ type: 'approval', interaction_id: approval.id, approval_token: approval.token, approved: body.approved, ...(body.page ? { permission_choice: 'always' } : body.choice ? { permission_choice: body.choice } : {}) });
        if (!body.approved && binding === peer && controller === c) record(pending.view.action, pending.view.tab, 'declined');
      });
    } else if (body.op === 'upload') {
      if (c.policy !== body.policy || active() || c.uploading) fail('Finish the current task before selecting a file.');
      c.uploading = true;
      try { await upload(c, body); } catch { fail('The file could not be registered. Check its name and size.'); }
      finally { c.uploading = false; }
    } else fail('Unknown browser control.', 400);
    return status();
  }

  async function send(binding, body) {
    if (typeof body.text !== 'string' || !body.text.trim() || Buffer.byteLength(body.text) > 16000 ||
        typeof body.id !== 'string' || !/^[a-f0-9-]{36}$/.test(body.id) || typeof body.useTabs !== 'boolean') {
      fail('Enter a short message and review the shared sites.');
    }
    return serialized(async () => {
      if (!bound(binding) || binding !== peer) denied();
      if (binding.submitted.has(body.id)) fail('Check the chat before sending this message again.');
      if (active() || binding.owner.state?.dialogue_busy || binding.owner.state?.pending_approval) fail('Finish the current review or task in Bag of Noids.');
      if (body.useTabs && (!current() || controller.blocked || controller.uploading || current().id !== body.session || controller.policy !== body.policy)) {
        fail('Resume sharing and confirm the current tabs and sites.');
      }
      host.mutable();
      const frame = { type: 'upload_submit', upload: { context: binding.context, request_id: body.id, text: body.text.trim(), files: [] } };
      binding.submitted.add(body.id);
      try {
        await binding.owner.submitBrowserTask(frame, body.useTabs ? current().id : '', body.useTabs ? controller.policy : '');
      } catch { fail('Check the conversation in Bag of Noids before sending again.'); }
      return { accepted: true };
    });
  }

  // Sharing ends with the app. The person shares tabs again and resumes the
  // task from its chat, so it continues with exactly those tabs.
  async function resume(binding, body) {
    return serialized(async () => {
      if (!bound(binding) || binding !== peer) denied();
      if (!current() || controller.blocked || controller.uploading) fail('Resume sharing and confirm the current tabs and sites.');
      if (active() || binding.owner.state?.dialogue_busy || binding.owner.state?.pending_approval) fail('Finish the current review or task in Bag of Noids.');
      const item = binding.owner.state?.queue?.find(entry => entry.id === body.id);
      if (!item?.can_resume || item.needs !== 'browser') fail('This task has already continued or changed.');
      host.mutable();
      await binding.owner.resumeBrowserTask(item.id, current().id, controller.policy);
      return { accepted: true };
    });
  }

  // A code or a one-click answer from the chat both end here.
  function bind(grant, origin) {
    // Identify legacy drafts for a user-initiated import without revealing a path.
    const shortcutScope = host.backendStateRoot && grant.context ?
      createHash('sha256').update(JSON.stringify([host.backendStateRoot, grant.context])).digest('hex') : undefined;
    peer = { owner: grant.owner, context: grant.context, origin, shortcutScope, token: credential(), limit: 24, last: now(), until: now() + 12 * 3600000, submitted: new Set() };
    const binding = peer;
    binding.skills = browserSkills({
      owner: binding.owner, initial: grant.skills, changed, serialized, mutable: () => host.mutable(),
      connected: () => binding === peer && bound(binding) && binding.last + 30000 > now() && binding.until > now(),
    });
    changed();
    return { token: peer.token, view: status(true) };
  }

  return {
    // The noid's look changed: the side panel picks it up on its next poll.
    avatarChanged() { changed(); },
    async desktop(body, port) {
      expire();
      if (body.op === 'status') return { ...status(), ...(bound(peer) && body.context === peer.context ? peer.skills.desktop() : {}) };
      if (body.op === 'begin') {
        if (peer || !host.backend?.state || host.context !== body.context || host.sessions.switching) fail('Select the intended chat before pairing.');
        offer = { owner: host.backend, context: host.context, secret: credential(), until: now() + 120000, skills: body.skills === true };
        issue = '';
        changed();
        return { code: port + '-' + offer.secret, expires: offer.until };
      }
      // One-click pairing: a panel asked to connect and the person answers
      // here, in the chat it will join. The answer covers that request only.
      if (body.op === 'allow' || body.op === 'deny') {
        if (!asking || asking.answer || asking.until <= now() || peer) fail('No browser is waiting to connect.');
        if (body.op === 'deny') { asking.answer = 'deny'; changed(); return {}; }
        if (!host.backend?.state || host.context !== body.context || host.sessions.switching) fail('Select the intended chat before pairing.');
        asking.answer = { owner: host.backend, context: host.context, until: asking.until, skills: body.skills === true };
        changed();
        return {};
      }
      if (body.op === 'revoke') { revoke(); return {}; }
      if (body.op === 'preview' || body.op === 'focus') {
        const c = controller;
        if (!bound(peer) || body.context !== peer.context) denied();
        // The latest approved capture stays in memory for this pairing, so the
        // chat card can still show it once one-time sharing has ended.
        if (body.op === 'preview') {
          if (!picture || picture.session !== body.session) fail('No approved page picture yet.');
          return { png: picture.png, tab: picture.tab, at: picture.at };
        }
        if (!c?.session || c.session.id !== body.session) fail('Open the current shared browser session.');
        if (!c.session.selected_tabs?.some(tab => tab.id === body.tab)) fail('That tab is no longer shared.');
        c.focus = { tab: body.tab, id: randomUUID() };
        changed();
        return {};
      }
      if (body.op === 'skill-access') {
        if (!bound(peer) || body.context !== peer.context) denied();
        return peer.skills.access(body);
      }
      if (body.op === 'send') {
        if (!peer || body.context !== peer.context) denied();
        return send(peer, body);
      }
      if (body.op === 'resume-task') {
        if (!peer || body.context !== peer.context) fail('Connect the browser extension to this chat and share the tabs again, then resume.');
        return resume(peer, body);
      }
      return control(body, peer);
    },
    async extension(origin, authorization, body, port) {
      expire();
      if (!extensionOrigin(origin)) denied();
      if (body.op === 'request') {
        if (peer) fail('Bag of Noids is already connected to a browser panel.', 409);
        // Never let a second extension take over a request the person may be answering.
        if (asking && asking.origin !== origin && !asking.answer && asking.until > now()) fail('Another browser panel is waiting to connect.');
        if (!asking || asking.origin !== origin || asking.answer || asking.until <= now()) {
          asking = { id: credential(), origin, until: now() + 120000 };
          changed();
        }
        return { request: asking.id };
      }
      if (body.op === 'claim') {
        if (!asking || asking.origin !== origin || !equal(body.request, asking.id) || asking.until <= now()) denied();
        if (asking.answer === 'deny') { asking = undefined; changed(); fail('Connection declined in Bag of Noids.', 403); }
        if (!asking.answer) return { waiting: true };
        const granted = asking.answer;
        asking = undefined;
        if (!bound(granted) || peer) denied();
        return bind(granted, origin);
      }
      if (body.op === 'pair') {
        if (!bound(offer) || !equal(body.code, offer.secret) || peer) denied();
        const granted = offer;
        offer = undefined;
        return bind(granted, origin);
      }
      if (!peer || origin !== peer.origin || !equal(authorization, 'Bearer ' + peer.token)) denied();
      peer.last = now();
      const binding = peer;
      if (body.op === 'next') return next(binding, body.version);
      if (body.op === 'skills') return binding.skills.request(body);
      if (body.op === 'skill-answer') {
        return serialized(async () => {
          expire();
          if (binding !== peer || !bound(binding)) denied();
          const question = skillQuestion(binding);
          if (!question || question.id !== body.id || typeof body.approved !== 'boolean' || binding.submitted.has(question.id)) {
            fail('That question changed. Check this chat before answering.');
          }
          const approval = binding.owner.state.pending_approval;
          host.mutable();
          binding.submitted.add(question.id);
          await binding.owner.apply({ type: 'approval', interaction_id: approval.id, approval_token: approval.token, approved: body.approved });
          return { accepted: true };
        });
      }
      if (body.op === 'skill-access') denied();
      if (body.op === 'reply') { reply(body); return {}; }
      if (body.op === 'older') {
        return serialized(async () => {
          if (peer !== binding || !bound(binding) || !chatView(binding).more) denied();
          const state = binding.owner.state;
          const before = state.dialogue?.[0]?.sequence;
          if (state.dialogue_more && Number.isSafeInteger(before) && before > 1) {
            await binding.owner.apply({ type: 'dialogue_page', dialogue_before: before });
          }
          binding.limit += 24;
          changed();
          return {};
        });
      }
      if (body.op === 'share') { await share(body, port); return status(); }
      if (body.op === 'send') return send(binding, body);
      // A new look for the noid, chosen in the side panel.
      if (body.op === 'avatar') {
        if (peer !== binding || !bound(binding) || !setAvatar) denied();
        await setAvatar(body.look, body.draw === true);
        return {};
      }
      return control(body, binding);
    },
    // Quitting is not a stop: the tasks are put aside first, still holding their
    // tabs, so each can be resumed. Only then does close() end the sharing.
    closing() {
      quitting = true;
      clearInterval(watch);
      host.off('change', hostChanged);
    },
    async close() {
      this.closing();
      revoke();
      await Promise.allSettled([...children]);
    },
  };
}
