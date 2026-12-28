import { dataFolder } from '../app-host/src/names.mjs';
import { responseReferences, selectedResponse, quoteResponse, checkQuote } from "./responses.mjs";
import { chatControl } from './public/chat-controls.mjs';
import { validResponseQuote, quotedRequest } from "../app-host/src/response-reference.mjs";
import { createHash, randomUUID } from "node:crypto";
import { appendFile, readFile, stat } from "node:fs/promises";
import { statSync, watch } from "node:fs";
import { dirname, join, isAbsolute, resolve, basename } from 'node:path';
import { createServer } from "node:http";
import { homedir } from 'node:os';
import { Readable } from "node:stream";
import { pipeline } from "node:stream/promises";
import { attachmentPreview } from "./attachment-preview.mjs";
import { editAttachment } from '../app-host/src/attachment-edit.mjs';
import { taskSummaries, delegatedSummaries, agentSummaries } from "./task-summaries.mjs";
import { decompose, diff } from "./frame-diff.mjs";
import { followups, readOverview } from "./followups.mjs";
import { heedCardAnswers, showCards } from './card-answers.mjs';
import { lastExchange } from "./public/transcript.mjs";
import { answerNoids } from "./answer-noids.mjs";
import { drawAnswers, drawNoid, drawOldNoids, pluginScreens, suggestReply, aboutYou, dailyLimit } from "./plugin-screens.mjs";
import { followupImages } from "./followup-images.mjs";
import { avatarSettings } from "./avatar-settings.mjs";
import { activeRunControl, activeVoiceControl } from './run-control.mjs';
import { localServers } from './local-servers.mjs';
import { listLocalApps, localAppStatus } from './local-app-status.mjs';
import { agentChanges, artifactReplaySelection } from './agent-changes.mjs';
import { taskDetails } from './task-details.mjs';
import { fileIconNames } from "./public/file-types.mjs";
import { workspaceMentions } from "./workspace-mentions.mjs";
import { localFilePreview } from './local-file-preview.mjs';
import { correctionDrafts } from './corrections.mjs';
import { Application } from "../app-host/src/application.mjs";
import { attachmentLimit, uploadLimits } from "../app-host/src/attachment-limits.mjs";

import { memorySync } from "../app-host/src/memory-sync.mjs";
import { browserVoice } from "./voice-service.mjs";
import { browserLink, extensionOrigin } from './browser-link.mjs';
import { eventHooks } from './event-hooks.mjs';
import * as backgroundService from './service.mjs';
import { helper } from '../app-host/src/native.mjs';
import { MAX_AUDIO_BYTES } from "../app-host/src/voice.mjs";
import { phoneAccess, pairableOrigin } from './phone.mjs';
import { noticeURL, sendPush, validSubscription, vapidKeys } from './push.mjs';
import { watchPhoneOutbox } from './phone-outbox.mjs';
import { draftVersions } from './public/draft-merge.mjs';
import { secretStore } from './secrets.mjs';
import { restoredCopy } from './restored-copy.mjs';
import { credentialStore } from './credentials.mjs';
import { codingClis } from './coding-clis.mjs';
import { whisperInstaller } from './whisper-install.mjs';
import { folderPicker } from './folder-picker.mjs';
import { runSetup, setupChecklist } from './setup-checklist.mjs';
import { announceReview, desktopNotify, notificationProfile, openNotification, registerNotificationHost, retainedUpdate } from './notifications.mjs';

import brandCatalog from "../internal/branding/catalog.json" with { type: "json" };

const assets = new Map([
  ['/browser-sharing.mjs', ['browser-sharing.mjs', 'text/javascript; charset=utf-8']],
  ['/live-events.mjs', ['live-events.mjs', 'text/javascript; charset=utf-8']],
  ['/offline.mjs', ['offline.mjs', 'text/javascript; charset=utf-8']],
  ['/panel-view.mjs', ['panel-view.mjs', 'text/javascript; charset=utf-8']],
  ['/provider-setup.mjs', ['provider-setup.mjs', 'text/javascript; charset=utf-8']],
  ['/source-chips.mjs', ['source-chips.mjs', 'text/javascript; charset=utf-8']],
  ['/transcript-focus.mjs', ['transcript-focus.mjs', 'text/javascript; charset=utf-8']],
  ['/frame-patch.mjs', ['frame-patch.mjs', 'text/javascript; charset=utf-8']],
  ['/photo-resize.mjs', ['photo-resize.mjs', 'text/javascript; charset=utf-8']],
  ['/share-inbox.mjs', ['share-inbox.mjs', 'text/javascript; charset=utf-8']],
  ['/followup-card.mjs', ['followup-card.mjs', 'text/javascript; charset=utf-8']],
  ['/card.mjs', ['card.mjs', 'text/javascript; charset=utf-8']],
  ['/draft-merge.mjs', ['draft-merge.mjs', 'text/javascript; charset=utf-8']],
  ['/noid.mjs', ['noid.mjs', 'text/javascript; charset=utf-8']],
  ['/noid-look.mjs', ['noid-look.mjs', 'text/javascript; charset=utf-8']],
  ['/noid-shapes.mjs', ['noid-shapes.mjs', 'text/javascript; charset=utf-8']],
  ['/page-noids.mjs', ['page-noids.mjs', 'text/javascript; charset=utf-8']],
  ['/noid-avatar.mjs', ['noid-avatar.mjs', 'text/javascript; charset=utf-8']],
  ['/noid-dialog.mjs', ['noid-dialog.mjs', 'text/javascript; charset=utf-8']],
  ['/browser-card.mjs', ['browser-card.mjs', 'text/javascript; charset=utf-8']],
  ['/browser-activity.mjs', ['../../browser-extension/activity.mjs', 'text/javascript; charset=utf-8']],
  ['/browser-activity.css', ['../../browser-extension/activity.css', 'text/css; charset=utf-8']],
 ["/file-types.mjs",["file-types.mjs","text/javascript; charset=utf-8"]],
 ...fileIconNames.map(name=>["/file-icons/"+name+".png",["file-icons/"+name+".png","image/png"]]),
  ["/saved-words.mjs", ["saved-words.mjs", "text/javascript; charset=utf-8"]],
  ["/ask.mjs", ["ask.mjs", "text/javascript; charset=utf-8"]],
  ["/choices.mjs", ["choices.mjs", "text/javascript; charset=utf-8"]],
  ["/next-message.mjs", ["next-message.mjs", "text/javascript; charset=utf-8"]],
  ["/composer-action.mjs", ["composer-action.mjs", "text/javascript; charset=utf-8"]],
  ["/file-mentions.mjs", ["file-mentions.mjs", "text/javascript; charset=utf-8"]],
  ["/prompt-history.mjs", ["prompt-history.mjs", "text/javascript; charset=utf-8"]],
["/context-meter.mjs",["context-meter.mjs","text/javascript; charset=utf-8"]],
  ["/event-hooks.mjs", ["event-hooks.mjs", "text/javascript; charset=utf-8"]],
  ["/answer-context.mjs", ["answer-context.mjs", "text/javascript; charset=utf-8"]],
  ["/voice.mjs", ["voice.mjs", "text/javascript; charset=utf-8"]],
  ["/voice-capture.mjs", ["voice-capture.mjs", "text/javascript; charset=utf-8"]],
  ["/voice-controller.mjs", ["voice-controller.mjs", "text/javascript; charset=utf-8"]],
  ["/voice-playback.mjs", ["voice-playback.mjs", "text/javascript; charset=utf-8"]],
  ["/voice-reply.mjs", ["voice-reply.mjs", "text/javascript; charset=utf-8"]],
  ["/voice-realtime.mjs", ["voice-realtime.mjs", "text/javascript; charset=utf-8"]],
  ["/voice-pcm-worklet.js", ["voice-pcm-worklet.js", "text/javascript; charset=utf-8"]],
  ["/voice-popup", ["voice-popup.html", "text/html; charset=utf-8"]],
  ["/voice-popup.mjs", ["voice-popup.mjs", "text/javascript; charset=utf-8"]],
  ["/file-references.mjs", ["file-references.mjs", "text/javascript; charset=utf-8"]],
  ["/brands.mjs", ["brands.mjs", "text/javascript; charset=utf-8"]],
  ...brandCatalog.map(brand => ["/brands/" + brand.file, ["brands/" + brand.file, "image/png"]]),
  ["/", ["index.html", "text/html; charset=utf-8"]],
  ["/pair", ["pair.html", "text/html; charset=utf-8"]],
  ["/pair.mjs", ["pair.mjs", "text/javascript; charset=utf-8"]],
  ["/send-later.mjs", ["send-later.mjs", "text/javascript; charset=utf-8"]],
  ["/sw.js", ["sw.js", "text/javascript; charset=utf-8"]],
  ["/manifest.webmanifest", ["manifest.webmanifest", "application/manifest+json"]],
  ["/icon-192.png", ["icon-192.png", "image/png"]],
  ["/icon-512.png", ["icon-512.png", "image/png"]],
  ["/style.css", ["style.css", "text/css; charset=utf-8"]],
  ["/client.mjs", ["client.mjs", "text/javascript; charset=utf-8"]],
  ["/chats.mjs", ["chats.mjs", "text/javascript; charset=utf-8"]],
 ["/task-identity.mjs", ["task-identity.mjs", "text/javascript; charset=utf-8"]],
 ["/task-handoff.mjs", ["task-handoff.mjs", "text/javascript; charset=utf-8"]],
  ["/find.mjs", ["find.mjs", "text/javascript; charset=utf-8"]],
  ["/usage.mjs", ["usage.mjs", "text/javascript; charset=utf-8"]],
  ["/reading.mjs", ["reading.mjs", "text/javascript; charset=utf-8"]],
  ["/response-actions.mjs", ["response-actions.mjs", "text/javascript; charset=utf-8"]],
  ["/reactions.mjs", ["reactions.mjs", "text/javascript; charset=utf-8"]],
  ["/task-details.mjs", ["task-details.mjs", "text/javascript; charset=utf-8"]],
  ["/workspace.mjs", ["workspace.mjs", "text/javascript; charset=utf-8"]],
  ["/streaming.mjs", ["streaming.mjs", "text/javascript; charset=utf-8"]],
  ["/reviews.mjs", ["reviews.mjs", "text/javascript; charset=utf-8"]],
  ["/views.mjs", ["views.mjs", "text/javascript; charset=utf-8"]],
  ["/secure-store.mjs", ["secure-store.mjs", "text/javascript; charset=utf-8"]],
  ["/reset-view.mjs", ["reset-view.mjs", "text/javascript; charset=utf-8"]],
  ["/settings-pages.mjs", ["settings-pages.mjs", "text/javascript; charset=utf-8"]],
  ["/plugin-screens.mjs", ["plugin-screens.mjs", "text/javascript; charset=utf-8"]],
  ["/settings-list.mjs", ["settings-list.mjs", "text/javascript; charset=utf-8"]],
  ["/model-picker.mjs", ["model-picker.mjs", "text/javascript; charset=utf-8"]],
  ["/models-view.mjs", ["models-view.mjs", "text/javascript; charset=utf-8"]],
  ["/agent-activity.mjs", ["agent-activity.mjs", "text/javascript; charset=utf-8"]],
  ["/edit-replay.mjs", ["edit-replay.mjs", "text/javascript; charset=utf-8"]],
  ["/local-browser.mjs", ["local-browser.mjs", "text/javascript; charset=utf-8"]],
  ["/local-url.mjs", ["local-url.mjs", "text/javascript; charset=utf-8"]],
  ["/fields.mjs", ["fields.mjs", "text/javascript; charset=utf-8"]],
  ["/text.mjs", ["text.mjs", "text/javascript; charset=utf-8"]],
  ["/boot.mjs", ["boot.mjs", "text/javascript; charset=utf-8"]],
  ["/memory.mjs", ["memory.mjs", "text/javascript; charset=utf-8"]],
 ["/memory-sync.mjs",["memory-sync.mjs","text/javascript; charset=utf-8"]],
  ["/icons.mjs", ["icons.mjs", "text/javascript; charset=utf-8"]],
  ["/attachments.mjs", ["attachments.mjs", "text/javascript; charset=utf-8"]],
  ["/diff-review.mjs", ["diff-review.mjs", "text/javascript; charset=utf-8"]],
  ["/unified-diff.mjs", ["unified-diff.mjs", "text/javascript; charset=utf-8"]],
  ["/attachment-editor.mjs", ["attachment-editor.mjs", "text/javascript; charset=utf-8"]],
  ["/caret.mjs", ["caret.mjs", "text/javascript; charset=utf-8"]],
  ["/activity.mjs", ["activity.mjs", "text/javascript; charset=utf-8"]],
  ["/technical-activity.mjs", ["technical-activity.mjs", "text/javascript; charset=utf-8"]],
  ["/task-inspector.mjs", ["task-inspector.mjs", "text/javascript; charset=utf-8"]],
  ["/surface-motion.mjs", ["surface-motion.mjs", "text/javascript; charset=utf-8"]],
  ["/send-flight.mjs", ["send-flight.mjs", "text/javascript; charset=utf-8"]],
  ["/copy-shine.mjs", ["copy-shine.mjs", "text/javascript; charset=utf-8"]],
  ["/window-look.mjs", ["window-look.mjs", "text/javascript; charset=utf-8"]],
  ["/scheduled.mjs", ["scheduled.mjs", "text/javascript; charset=utf-8"]],
  ["/card-noids.mjs", ["card-noids.mjs", "text/javascript; charset=utf-8"]],
  ["/sidebar.mjs", ["sidebar.mjs", "text/javascript; charset=utf-8"]],
  ["/review-queue.mjs", ["review-queue.mjs", "text/javascript; charset=utf-8"]],
  ["/queue-panel.mjs", ["queue-panel.mjs", "text/javascript; charset=utf-8"]],
  ["/introduction.mjs", ["introduction.mjs", "text/javascript; charset=utf-8"]],
  ["/transcript.mjs", ["transcript.mjs", "text/javascript; charset=utf-8"]],
  ["/update-card.mjs", ["update-card.mjs", "text/javascript; charset=utf-8"]],
  ["/palette.mjs", ["palette.mjs", "text/javascript; charset=utf-8"]],
  ["/chat-controls.mjs", ["chat-controls.mjs", "text/javascript; charset=utf-8"]],
]);
const headers = {
  "Cache-Control": "no-store",
  "Content-Security-Policy": "default-src 'self'; connect-src 'self' wss://api.elevenlabs.io http://127.0.0.1:* https://127.0.0.1:* http://localhost:* https://localhost:*; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https: http:; frame-src 'self' about: http://localhost:* https://localhost:* http://127.0.0.1:* https://127.0.0.1:* https://www.youtube-nocookie.com https://player.vimeo.com; media-src 'self' https: http:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'",
  "Referrer-Policy": "no-referrer",
  "X-Content-Type-Options": "nosniff",
};
const routes = new Set(["/routines", "/extensions", "/basket", "/laptops", "/noids", "/bag-of-noids", "/chat", "/new", "/conversations", "/settings", "/browser", "/computer", "/permissions", "/connections", "/followup", "/goals", "/inbox", "/overview", "/usage", "/recovery", "/memory", "/learnings", "/model", "/data", "/data plan chats", "/search"]);
const frames = new Set(["conversation", "composer", "panel", "task_plan", "sources", "dialogue_page", "queue", "update", "check"]);
// Inline update and quiet-check feedback only; other check controls stay in their panels.
const browserCheckActions = new Set(["quiet_review"]);
const digest = value => createHash("sha256").update(JSON.stringify(value)).digest("hex");

class RequestError extends Error {
  constructor(status, message) { super(message); this.status = status; }
}

function json(res, status, value) {
  res.writeHead(status, { ...headers, "Content-Type": "application/json; charset=utf-8" });
  res.end(JSON.stringify(value));
}

async function readBody(req, limit) {
  if (Number(req.headers["content-length"]) > limit) throw new RequestError(413, "The request is too large.");
  const chunks = [];
  let bytes = 0;
  for await (const chunk of req.iterator({ destroyOnReturn: false })) {
    bytes += chunk.length;
    if (bytes > limit) throw new RequestError(413, "The request is too large.");
    chunks.push(chunk);
  }
  return Buffer.concat(chunks);
}

function reviewFor(state, context) {
  const action = state?.pending_approval;
  const message = state?.messages?.[action?.message_index];
  // Go binds this message index to its pending interaction. Some typed reviews
  // replace the generic request-ID field with their own fields.
  if (!action?.token || message?.result?.kind !== "approval") return null;
  const preview = message.result.preview;
  const skill = action.kind === "app_change" && !action.remember && preview?.setting === 'memory' &&
    preview.action === 'save_skill' && typeof preview.name === 'string' && typeof preview.instructions === 'string';
  return { id: digest([context, action, message]), result: message.result, kind: action.kind, permission: action.kind === "file_access", scheduling: action.kind === "schedule_change", mcp: action.kind === "mcp_call", extension: action.kind === "extension_call",
    ...(skill ? { skill: { name: preview.name, text: preview.instructions } } : {}),
    remember: typeof action.remember === "string" ? action.remember : "", repeats: Number.isSafeInteger(action.repeats) ? action.repeats : 0, page: action.page === true, ...Object.fromEntries(["never", "target", "reason", "picture"].map(key => [key, typeof action[key] === "string" ? action[key] : ""])), canCorrect: action.kind === "action" && state.can_correct_action === true };
}

// Identifies the page files this server serves, so an open page can tell
// that the app was updated and offer a reload.
let buildID;
function build() {
  if (buildID) return buildID;
  const hash = createHash("sha256");
  for (const [name] of assets.values()) {
    try { const info = statSync(new URL("./public/" + name, import.meta.url)); hash.update(name + ":" + info.size + ":" + info.mtimeMs + "\n"); } catch {}
  }
  return buildID = hash.digest("hex").slice(0, 16);
}

// One phone notification for the new follow-ups a check found. Tapping it
// opens the main chat at the follow-ups card (client.mjs, #noids-followups).
export function followupNotice(items) {
  const [first] = items;
  return items.length === 1
    ? { title: first.section, body: first.title, tag: 'followups', url: '/#noids-followups' }
    : { title: `${items.length} new follow-ups`, body: items.slice(0, 3).map(item => item.title).join(' · ') + (items.length > 3 ? ' …' : ''), tag: 'followups', url: '/#noids-followups' };
}

function projection(host, corrections, raised, avatar) {
  const snapshot = host.snapshot();
  const state = snapshot.state;
  const control = activeRunControl(host);
  const voiceControl = activeVoiceControl(host);
  const showRecovery = !!state?.request_recoveries?.some(item => item.current && item.recovery?.retry_safe);
  return {
    context: host.context, connection: snapshot.connection, switching: snapshot.sessionSwitching, build: build(),
    correction: corrections?.overlay({})?.correction,
    issue: snapshot.error || snapshot.sessionIssue || state?.requests_issue || state?.notice || snapshot.scheduler?.notice,
    activity: snapshot.chatActivity,
    tasks: taskSummaries(host),
    helpers: delegatedSummaries(host),
    control: control && { stop: control.id },
    voiceControl: voiceControl?.id,
    voiceCanGuide: !!voiceControl?.guidance,
    agents: agentSummaries(host),
    scheduled: { entries: state?.checks || [], running: !!state?.supervisor_running, issue: state?.checks_issue },
    responses: responseReferences(state),
    avatar: avatar?.current(),
    avatarIcon: avatar?.icon(),
    avatarStatus: avatar?.status(),
    // Follow-ups Bag of Noids raises itself, shown in the main chat only.
    followups: state?.primary ? raised?.current() : undefined,
    state: state && {
      conversation_id: state.conversation_id, title: state.title, recent: state.recent_conversations,
      primary: state.primary, primary_conversation_id: state.primary_conversation_id, task_thread: !!state.dialogue_task?.parent_id, noid: state.dialogue_task?.noid,
      source: state.source,
      recentId: state.recent_id, recentIssue: state.recent_issue, provider: state.provider, model: state.model,
      messages: state.messages, dialogue: state.dialogue, peers: state.dialogue_peers,
      dialogueMore: state.dialogue_more, dialogueActive: state.dialogue_active,
      running: state.running, cancelling: state.cancelling, working: state.dialogue_busy || state.pending_operation,
      status: state.status, queue: state.queue, panel: state.panel, composer: state.composer,
      activity: state.activity, approval: reviewFor(state, host.context), needsApproval: !!state.pending_approval,
      external: state.external?.kind, plans: state.task_plans?.map(plan => ({ ...plan, canRevise: !!state.can_revise_plans?.includes(plan.id) })), showRecovery,
      updates: state.chat_updates, quiet: (state.chat_checks || []).flatMap(check => (check.quiet || []).map(quiet => ({ ...quiet, job_id: check.id, title: check.title }))), uploadResult: state.upload_result, latestBundle: state.work_details?.latest_bundle,
    },
  };
}

// Settings → Run in the background. Tests inject options.backgroundService so
// they never touch the real login items of the machine running them.
function backgroundServiceManager(options) {
  return options.backgroundService ?? {
    spec: () => backgroundService.serviceSpec({ env: options.env ?? process.env }),
    status: spec => backgroundService.status(spec),
    install: spec => backgroundService.install(spec),
    remove: spec => backgroundService.remove(spec),
  };
}

export async function startWeb(options, port = 4317, voiceOptions = {}) {
  const service = backgroundServiceManager(options);
  const runningAsService = (options.env ?? process.env).BAG_OF_NOIDS_WEB_SERVICE === "1";
  async function manageBackgroundService(body) {
    if (!["status", "install", "remove"].includes(body.action)) throw new RequestError(400, "Choose whether to run in the background.");
    const spec = service.spec();
    if (body.action === "install") await service.install(spec);
    if (body.action === "remove") {
      // Removing the service stops this very process when it is the service:
      // answer first, then stop it.
      if (runningAsService) {
        setTimeout(() => { try { service.remove(spec); } catch (error) { console.error(error.message); } }, 500);
        return { installed: false, running: true, service: true, stopping: true };
      }
      await service.remove(spec);
    }
    const value = await service.status(spec);
    return { installed: value.installed, current: value.current, service: runningAsService, supported: ["darwin", "linux", "win32"].includes(spec.platform) };
  }
  const phone = phoneAccess(options.userData);
  // The noid's look, shared by every screen (avatar-settings.mjs).
  const avatar = avatarSettings(options.userData ? join(options.userData, 'avatar.json') : undefined, {
    draw: words => (options.drawNoid ?? drawNoid)(host, words), changed() { if (!closing) { link.avatarChanged(); broadcast(); } } });
  // Follow-ups raised in the main chat (followups.mjs): read when a page
  // connects and every few minutes on their own, so a new one shows in an
  // open page at once and a paired phone hears about it (one notification
  // per check that finds something new).
  const secrets = options.secrets || secretStore(options.env ?? process.env);
  // Saved sign-ins for browser use, in the Keychain (credentials.mjs).
  const credentials = options.credentials || credentialStore(options.env ?? process.env);
  void credentials.load().catch(() => {});
  const clis = options.codingClis || codingClis({ env: options.env ?? process.env });
  const picker = options.folderPicker || folderPicker();
  const whisper = options.whisperInstaller || whisperInstaller({ env: options.env ?? process.env });
  // The setup checklist raises the next missing setup step as a follow-up.
  // Tests that supply their own overview get it only by passing `setup`.
  const desktopNotifications = async action => JSON.parse((await helper(host.binary, ["desktop-notifications", action], { maxBytes: 4096,
    env: { ...host.env, BAG_OF_NOIDS_INTERNAL_COMMANDS: "1", BAG_OF_NOIDS_STATE_DIR: host.backendStateRoot } })).toString("utf8"));
  // The introduction is asked in the chat first, one question at a time. It
  // starts by itself in an empty main chat once there is a model to answer.
  const introducing = () => {
    const state = host.snapshot().state, status = state?.desktop?.introduction;
    if (!state) return true;
    if (!state.provider) return false;
    return status === 'started' || !status && !!state.primary && !state.messages?.length && !state.dialogue?.length;
  };
  const checklist = options.setup ?? (options.readOverview ? undefined : setupChecklist({ clis, read: args => runSetup(host, args), introducing,
    // The open chat reads its model again, so its box works without a reload.
    gotModel: async () => { await host.backend.refreshPreferences(); broadcast(); },
    notifications: async () => ({ desktop: !!(await desktopNotifications('status')).enabled, phones: (await phone.pushTargets()).length }) }));
  // Follow-up outcomes go to the state folder's scorecard.jsonl, which the
  // Go scorecard topic reads ("how have you been doing this week?").
  const recordScore = event => {
    let root; try { root = host.backendStateRoot; } catch { return; }
    if (!root) return;
    void appendFile(join(root, 'scorecard.jsonl'), JSON.stringify(event) + '\n', { mode: 0o600 }).catch(() => {});
  };
  // Follow-up pictures: catalog logos, or https pictures this server fetched
  // and checked once (followup-images.mjs); the page loads only our copy.
  const images = options.followupImages ?? followupImages({ dir: options.userData ? join(options.userData, 'followup-images') : undefined, brands: brandCatalog });
  const raised = followups({ read: options.readOverview ?? (() => readOverview(host)), setup: checklist && (() => checklist.items()), record: recordScore, images,
    file: options.userData ? join(options.userData, 'followups.json') : undefined, changed: () => broadcast(),
    announce: items => notifyPhones(followupNotice(items)),
    show: items => showCards(host.backendStateRoot, items, { phone: askedOnPhone }),
    ask: async text => { await runSetup(host, ['ask', text]); await host.backend.refreshPreferences(); broadcast(); },
    act: step => setupStep(step.kind) });
  // Whether the last message came from a paired phone, which cannot change setup.
  let askedOnPhone = false;
  async function setupStep(kind) {
    if (kind === 'use-subscription-google') { if (checklist?.connect) await checklist.connect(); else await runSetup(host, ['use-subscription-google']); }
    else if (kind === 'notifications-on') await desktopNotifications('on');
    else if (kind !== 'recheck-google') throw new Error('This setup step is unavailable.');
    checklist?.changed?.();
  }
  // A reply such as "nah" can put a card away: the noid says which (card-answers.mjs).
  let answersTimer;
  const heedAnswers = () => { answersTimer ||= setTimeout(async () => { answersTimer = undefined; if (!closing) await heedCardAnswers(host.backendStateRoot, raised).catch(() => {}); }, 150); answersTimer.unref?.(); };
  // Once the introduction ends, the next setup step may be asked about.
  let introducedLast = true;
  const heedIntroduction = () => {
    const now = introducing(), ended = introducedLast && !now;
    introducedLast = now;
    if (ended && !closing && followupsReadable()) void raised.refresh().then(() => raised.refresh(true));
  };
  // Looks every few seconds whether a sign-in that was started is finished, so
  // the page moves on by itself.
  let signInTimer;
  function followSignIn(kind, until = Date.now() + 10 * 60 * 1000) {
    clearTimeout(signInTimer);
    signInTimer = setTimeout(async () => {
      if (closing || Date.now() > until) return;
      const tools = await clis.list().catch(() => []);
      if (!tools.find(tool => tool.kind === kind)?.signed_in) return followSignIn(kind, until);
      checklist?.changed?.(); await raised.refresh(true); broadcast();
    }, 3000);
    signInTimer.unref?.();
  }
  const followupsReadable = () => !!(host.backendStateRoot || options.readOverview);
  let phoneServer, phoneOutbox;
  async function syncPhoneListener({ fromNow = false } = {}) {
    const value = await phone.status();
    if (value.enabled && !phoneServer && !closing) {
      const listener = createServer(handler(true));
      listener.requestTimeout = 30000;
      listener.headersTimeout = 10000;
      await new Promise((resolve, reject) => {
        listener.once('error', reject);
        listener.listen(options.phonePort ?? value.port, '127.0.0.1', resolve);
      });
      phoneServer = listener;
      // only the host that owns the phone listener dispatches scheduled updates.
      if (options.userData && host.backendStateRoot) {
        phoneOutbox = watchPhoneOutbox({
          stateRoot: host.backendStateRoot, userData: options.userData, notify: notifyPhones,
          interval: options.phoneOutboxInterval, fromNow,
        });
        if (fromNow) await phoneOutbox.tick();
      }
    } else if (!value.enabled && phoneServer) {
      const listener = phoneServer;
      phoneServer = undefined;
      await phoneOutbox?.stop();
      phoneOutbox = undefined;
      listener.closeAllConnections?.();
      await new Promise(resolve => listener.close(resolve));
    }
    return { ...value, listening: phoneServer ? phoneServer.address().port : undefined };
  }
  async function managePhoneAccess(body) {
    // skip updates from the disabled period when re-enabling phone access.
    const fromNow = body.action === 'on' && !(await phone.status()).enabled;
    if (body.action === 'on' || body.action === 'off') await phone.setEnabled(body.action === 'on');
    else if (body.action === 'pair') await phone.startPairing();
    else if (body.action === 'share-key' || body.action === 'stop-sharing') {
      if (typeof body.id !== 'string') throw new RequestError(400, 'Choose a device.');
      try {
        if (body.action === 'stop-sharing') await phone.stopSharing(body.id);
        // The new key is returned this once, to show on the laptop.
        else { const key = await phone.newShareKey(body.id); return { ...await syncPhoneListener(), share_key: key, share_device: body.id }; }
      } catch (error) { throw new RequestError(409, error.message); }
    }
    else if (body.action === 'remove') {
      if (typeof body.id !== 'string') throw new RequestError(400, 'Choose a device to remove.');
      await phone.remove(body.id);
    } else if (body.action !== 'status') throw new RequestError(400, 'Choose a phone access action.');
    try { return await syncPhoneListener({ fromNow }); }
    catch (error) {
      if (error.code === 'EADDRINUSE') throw new RequestError(409, `Port ${(await phone.status()).port} is in use, so phone access could not start.`);
      throw error;
    }
  }
  // The Mac app carries these files already built, and no builder.
  const prebuilt = process.env.BAG_OF_NOIDS_PREBUILT === "1" ? undefined : import("./build.mjs").then(({ buildBrowserDependencies }) => buildBrowserDependencies());
  await Promise.all([prebuilt, avatar.ready()]);
  const host = new Application({ ...options, env: { ...(options.env ?? process.env), BAG_OF_NOIDS_UI_FRONTEND: 'web',
    // The model changes the noid through the in-chat settings tool, which
    // writes this file (work_app_look.go); the watcher below redraws it.
    ...(avatar.file ? { BAG_OF_NOIDS_LOOK_FILE: resolve(avatar.file) } : {}) } });
  const screens = options.pluginScreens ?? pluginScreens(host);
  let profile, notificationRegistration;
  const announcedReviews = new WeakMap();
  const runningOwners = new WeakSet();
  const voice = browserVoice(host, { secrets, ...voiceOptions });
  const hooks = eventHooks(host);
  const inspection = taskDetails(host);
  const discoverServers = localServers({ roots: () => [host.scheduler?.pid, ...[...host.sessions.workers].filter(owner => !owner.closed).map(owner => owner.processId)] });
  let checkingLocalApps;
  const corrections = correctionDrafts(host, reviewFor);
  const streams = new Set();
  // Live draft sync (public/draft-merge.mjs): every change to a chat's draft
  // gets a version and goes to every open page, laptop and phone; a save
  // typed from an older version is merged, so typing on both is kept.
  const versions = draftVersions();
  function sendDraft(value, origin, extra = {}) {
    const frame = 'event: draft\ndata: ' + JSON.stringify({ context: value.context, version: value.version, text: value.text,
      uploads: value.uploads || [], response_quote: value.response_quote || null, reply_to_task_id: value.reply_to_task_id || null,
      reply_to_update_id: value.reply_to_update_id || null, origin: typeof origin === 'string' ? origin.slice(0, 64) : null, ...extra }) + '\n\n';
    // Only pages that take named frames (the ?changes=1 stream) get drafts.
    for (const stream of streams) if (stream.changes && stream.writableLength < 1024 * 1024) stream.write(frame);
  }
  let tail = Promise.resolve(), closing = false;
  // The model saved a new look (work_app_look.go): show it everywhere.
  let lookWatch, lookTimer;
  if (avatar.file) {
    try {
      lookWatch = watch(dirname(avatar.file), (event, name) => {
        if (name && name !== basename(avatar.file)) return;
        clearTimeout(lookTimer);
        lookTimer = setTimeout(() => void avatar.reload().then(changed => { if (changed && !closing) { link.avatarChanged(); broadcast(); void avatar.redraw(); } }, () => {}), 80);
      });
      lookWatch.on('error', () => {});
      // Never the reason the process stays up.
      lookWatch.unref();
    } catch {}
  }
  // One named or described while no model could draw it is drawn now.
  if (avatar.file) setTimeout(() => { if (closing) return; void avatar.redraw(); if (!options.drawNoid) void drawOldNoids(host).catch(() => {}); }, options.drawNoidAfter ?? 3000).unref();
  const followupTimer = setInterval(() => { if (!closing && followupsReadable()) void raised.refresh(true); }, options.followupEvery ?? 10 * 60 * 1000);
  followupTimer.unref?.();
  // Friends' bags and plugins write their news in the background, and a cancelled
  // task takes its cards with it: all show within seconds, not at the next check.
  let basketNews;
  const basketTimer = setInterval(async () => {
    if (closing || !host.backendStateRoot) return;
    const times = await Promise.all(['basket/basket.json', 'basket-questions/questions.json', 'laptops/laptops.json', 'laptop-tasks/tasks.json', 'plugin-cards/cards.json', 'jobs/definitions'].map(name =>
      stat(join(host.backendStateRoot, dataFolder(host.backendStateRoot), name)).then(file => file.mtimeMs, () => 0)));
    const news = times.join();
    if (basketNews !== undefined && news !== basketNews) void raised.refresh(true);
    basketNews = news;
  }, 5000);
  basketTimer.unref?.();
  const admissions = new Map();
  const chatSelections = new Map();
  const transientDraftRefs = new WeakMap();
  const serialized = operation => {
    const result = tail.then(operation);
    tail = result.catch(() => {});
    return result;
  };
  const localStreams = new WeakSet();
  const link = browserLink({ host, reviewFor, serialized, credentials, avatar: () => avatar.current(), avatarStatus: () => avatar.status(), setAvatar: async (look, draw) => { await avatar.set(look); link.avatarChanged(); broadcast(); if (draw) void avatar.redraw(); }, onChange() {
    for (const stream of streams) {
      if (localStreams.has(stream) && stream.writableLength < 1024 * 1024) stream.write('event: browser-link\ndata: {}\n\n');
    }
  } });
  async function linkRequest(req, res, extension) {
    if (req.method !== 'POST' || req.headers['content-type'] !== 'application/json') throw new RequestError(415, 'Use a JSON browser request.');
    let body;
    try { body = JSON.parse(await readBody(req, 4 * 1024 * 1024)); }
    catch { throw new RequestError(400, 'Invalid browser request.'); }
    if (!body || typeof body.op !== 'string' || Array.isArray(body)) throw new RequestError(400, 'Choose a browser operation.');
    const port = server.address()?.port;
    if (!port || closing) throw new RequestError(409, 'This browser connection has closed.');
    try {
      const result = extension
        ? await link.extension(req.headers.origin, req.headers.authorization, body, port)
        : await link.desktop(body, port);
      return json(res, 200, result);
    } catch (error) {
      if (error.status) throw error;
      throw new RequestError(409, 'Browser operation interrupted. Check the current page before continuing.');
    }
  }
  // POST /api/share from an Apple Shortcut on a paired phone: text, a link
  // or a file goes into the draft of the chat open on the laptop. JSON
  // {text, url}, plain text, or a file's bytes with its own content type
  // (name from ?name=). Nothing is sent; the draft waits to be reviewed.
  async function shareRequest(req, res) {
    const type = String(req.headers['content-type'] || '').split(';')[0].trim().toLowerCase();
    let text = '', file;
    if (type === 'application/json' || type === 'text/plain') {
      const raw = (await readBody(req, 64 * 1024)).toString('utf8');
      if (type === 'text/plain') text = raw;
      else {
        let body;
        try { body = JSON.parse(raw); } catch { throw new RequestError(400, 'Send text, a link, or a file.'); }
        const value = typeof body?.text === 'string' ? body.text : '';
        const link = typeof body?.url === 'string' ? body.url.trim() : '';
        if (link && !/^https?:\/\/[^\s]+$/i.test(link)) throw new RequestError(400, 'Only web links can be shared.');
        text = [value.trim(), link].filter(Boolean).join('\n');
      }
      text = text.replace(/\r\n?/g, '\n').replace(/[\u0000-\u0008\u000b-\u001f\u007f]/g, '').trim();
      if (!text) throw new RequestError(400, 'There was nothing to add.');
    } else if (/^(image|audio|video|application|text)\/[a-z0-9.+-]+$/.test(type)) {
      const extension = { 'image/jpeg': '.jpg', 'image/png': '.png', 'image/heic': '.heic', 'image/gif': '.gif', 'image/webp': '.webp', 'application/pdf': '.pdf' }[type] || '';
      const given = new URL(req.url, 'http://phone.invalid').searchParams.get('name') || '';
      const name = given.replace(/[\u0000-\u001f/\\]/g, '').trim().slice(0, 120) || 'Shared from phone ' + new Date().toISOString().slice(0, 10) + extension;
      file = { name, bytes: await readBody(req, attachmentLimit(name)) };
      if (!file.bytes.length) throw new RequestError(400, 'There was nothing to add.');
    } else throw new RequestError(415, 'Send text, a link, or a file.');
    const result = await serialized(async () => {
      if (!(await host.drafts.request({ action: 'list' })).enabled) throw new RequestError(409, 'Turn on Keep unsent drafts on your laptop to share into it.');
      const context = host.context;
      requireContext(context);
      const saved = await draft();
      if (saved.correction) throw new RequestError(409, 'The laptop is correcting a message. Nothing was added.');
      if (file) {
        if (saved.uploads.length >= uploadLimits.count || saved.uploads.reduce((total, item) => total + item.size, file.bytes.length) > uploadLimits.total) {
          throw new RequestError(413, 'The draft holds up to 12 files and 16 MiB in total.');
        }
        const imported = await host.importFileBytes(file.name, file.bytes, context);
        await saveDraft({ ...saved, uploads: [...saved.uploads, imported] }, true);
      } else {
        const combined = saved.text.trim() ? saved.text.replace(/\s+$/, '') + '\n\n' + text : text;
        if (Buffer.byteLength(combined) > 128 * 1024) throw new RequestError(413, 'The draft is full. Send or clear it first.');
        // Pages add shared text to what they hold, as the capture event does.
        await saveDraft({ ...saved, text: combined }, true, undefined, { shared: text });
      }
      return { context, title: saved.title };
    });
    // An open page keeps its own unsaved text, so shared text travels with
    // the event and the page adds it to what it has.
    const frame = 'event: capture\ndata: ' + JSON.stringify(file ? result.context : { context: result.context, text }) + '\n\n';
    for (const stream of streams) if (stream.writableLength < 1024 * 1024) stream.write(frame);
    return json(res, 200, { added: file ? 'file' : 'text', chat: result.title || 'Main chat' });
  }
  const suggestions = new Map();
  const answerLooks = answerNoids(options.userData ? join(options.userData, "answer-noids.json") : undefined, words => drawAnswers(host, [], words));
  let about;
  function requireContext(context) {
    if (!context || context !== host.context || host.sessions.switching) {
      throw new RequestError(409, "The conversation changed. Return to it before trying again.");
    }
  }
  async function draft() {
    const context = host.context;
    const { drafts, enabled } = await host.drafts.request({ action: "list" });
    const saved = drafts.find(item => item.context === context);
    const transient = transientDraftRefs.get(host.backend);
    const quote = enabled ? saved?.response_quote : transient?.context === context ? transient.quote : undefined;
    const replyToTask = enabled ? saved?.reply_to_task_id : transient?.context === context ? transient.task : undefined;
    const replyToUpdate = enabled ? saved?.reply_to_update_id : transient?.context === context ? transient.update : undefined;
    const { title = "", source = "" } = host.backend.state;
    return corrections.overlay({ context, title, source, version: versions.current(context, saved?.text ?? ""), text: saved?.text ?? "", uploads: saved?.uploads ?? [], ...(quote ? { response_quote: quote } : {}), ...(replyToTask ? {reply_to_task_id:replyToTask}:{}), ...(replyToUpdate ? { reply_to_update_id: replyToUpdate } : {}) });
  }
  async function saveDraft(value, requireRetention = false, origin, extra) {
    const owner = host.backend;
    const { version: _version, ...stored } = value;
    const { enabled } = await host.drafts.request({ action: "save", draft: stored });
    if (!enabled && requireRetention) throw new RequestError(409, 'Enable unsent draft retention before capturing from another app.');
    // Keep selected reply context usable when unsent drafts are not retained.
    if (!enabled && (value.response_quote || value.reply_to_task_id || value.reply_to_update_id)) transientDraftRefs.set(owner, {context:value.context,quote:value.response_quote,task:value.reply_to_task_id,update:value.reply_to_update_id});
    else transientDraftRefs.delete(owner);
    value = { ...value, version: versions.stored(value.context, value.text ?? '') };
    if (!value.correction) sendDraft(value, origin, extra);
    return value;
  }
  async function providers(body) {
    host.mutable();
    const owner = host.backend;
    const action = { action: body.action, request_id: randomUUID() };
    if (body.action === "fallbacks") {
      const list = body.fallbacks;
      const id = value => typeof value === "string" && /^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,255}$/.test(value);
      if (!Array.isArray(list) || list.length > 3 || !list.every(item => item && id(item.provider) && id(item.model))) throw new RequestError(400, "Choose up to three backup models.");
      action.fallbacks = list.map(({ provider, model }) => ({ provider, model }));
    } else if (body.action === "agent_models") {
      // Approved and rejected models found on this computer (Pi, agent CLIs).
      const id = value => typeof value === "string" && /^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,255}$/.test(value);
      const valid = list => Array.isArray(list) && list.length <= 256 && list.every(item => item && ["pi", "acp"].includes(item.provider) && id(item.model));
      if (!valid(body.approved) || !valid(body.rejected)) throw new RequestError(400, "Choose models found on this computer from the list.");
      action.agent_models = body.approved.map(({ provider, model }) => ({ provider, model }));
      action.rejected_agent_models = body.rejected.map(({ provider, model }) => ({ provider, model }));
    } else if (["specialist_review","specialist_save"].includes(body.action)) {
      if(body.action==="specialist_review"){if(typeof body.role!=="string"||body.role.length>64||typeof body.provider!=="string"||body.provider.length>128||typeof body.model!=="string"||body.model.length>512||!Number.isInteger(body.max_steps)||body.max_steps<1||body.max_steps>32||typeof body.inherit!=="boolean")throw new RequestError(400,"Choose a specialist, model and step limit.");Object.assign(action,{role:body.role,provider:body.provider,model_id:body.model,max_steps:body.max_steps,inherit:body.inherit});}
      else {if(typeof body.reviewId!=="string"||!/^[a-f0-9]{48}$/.test(body.reviewId))throw new RequestError(400,"Review the exact specialist assignment first.");action.review_id=body.reviewId;}
    } else if (["review", "save"].includes(body.action)) {
      if (typeof body.provider !== "string" || !/^[a-z0-9-]{1,128}$/.test(body.provider)) throw new RequestError(400, "Choose a provider.");
      action.provider = body.provider;
      if (body.action === "review") {
        const fields = body.input;
        if (!fields || typeof fields.model !== "string" || fields.model.length > 512 ||
          !["default", "retain", "override"].includes(fields.endpoint_mode) ||
          typeof fields.endpoint !== "string" || fields.endpoint.length > 2048 ||
          typeof fields.api_version !== "string" || fields.api_version.length > 128 ||
          !fields.options || typeof fields.options !== "object" || Array.isArray(fields.options) ||
          Object.values(fields.options).some(value => typeof value !== "string" || value.length > 512)) {
          throw new RequestError(400, "Check the provider settings.");
        }
        action.input = { model: fields.model, endpoint_mode: fields.endpoint_mode, endpoint: fields.endpoint, api_version: fields.api_version, options: fields.options };
        action.replace_key = body.replaceKey === true;
      } else {
        if (typeof body.reviewId !== "string" || !/^[a-f0-9]{48}$/.test(body.reviewId) ||
          typeof body.key !== "string" || body.key.length > 8192) throw new RequestError(400, "Open the exact provider review before saving.");
        action.review_id = body.reviewId;
        action.api_key = body.key;
      }
    } else if (!['status','inventory'].includes(body.action)) throw new RequestError(400, "This provider action is unavailable.");
    const result = await owner.nativeProvider(action);
    if (owner !== host.backend) throw new RequestError(409, "The conversation changed. Review the current provider settings.");
    if (result.error) throw new RequestError(409, result.error);
    return { rows: result.rows, inventory: result.inventory, review: result.review, confirmed: result.confirmed };
  }
  const mentions = workspaceMentions(host);
  const voiceControls = new Map();
  async function manageCredentials(body) {
    // Settings › Secure Store, laptop only. Replies carry sites and
    // usernames, never a password.
    const id = body.id === undefined ? undefined : typeof body.id === 'string' && /^[a-f0-9-]{36}$/.test(body.id) ? body.id : null;
    if (id === null) throw new RequestError(400, 'Unknown sign-in.');
    if (body.action === 'add') await credentials.add(body);
    else if (body.action === 'update' && id) await credentials.update(id, body);
    else if (body.action === 'remove' && id) await credentials.remove(id);
    else if (body.action === 'details' && id) return credentials.details(id);
    else if (body.action !== undefined && body.action !== 'list') throw new RequestError(400, 'Unknown Secure Store action.');
    return credentials.list();
  }
  let resetting = false;
  async function action(body) {
    if (!body || typeof body !== "object" || Array.isArray(body)) throw new RequestError(400, "Choose a browser action.");
    const { context, op } = body;
    if (op === "send") {
      if (body.preferSteering !== undefined && typeof body.preferSteering !== 'boolean') throw new RequestError(400, 'Invalid steering preference.');
      if (typeof body.id !== "string" || !/^[a-f0-9-]{36}$/.test(body.id) || typeof body.text !== "string" || Buffer.byteLength(body.text) > 128 * 1024 || !Array.isArray(body.files)) throw new RequestError(400, "Invalid message.");
      if (body.canvas !== undefined) throw new RequestError(400, 'This request uses a removed editor. Open the workspace file to make changes.');
      const signature = digest([context, body.text, body.files, body.response_quote, !!body.queueOnly, body.correction || '', body.reply_to_task_id, !!body.preferSteering, body.localReply]);
      const accepted = admissions.get(body.id);
      if (accepted) {
        if (accepted !== signature) throw new RequestError(409, "This message identity has already been used.");
        return {};
      }
      requireContext(context);
      const saved = await draft();
      if ((saved.correction?.id || '') !== (body.correction || '')) throw new RequestError(409, 'The selected correction draft changed. Review the composer before sending.');
      if ((saved.reply_to_task_id || '') !== (body.reply_to_task_id || '')) throw new RequestError(409, 'The selected task changed. Review the composer before sending.');
      const files = saved.uploads.map(file => file.id);
      if (JSON.stringify(files) !== JSON.stringify(body.files)) throw new RequestError(409, "The attachments changed. Review the draft before sending.");
      if (!validResponseQuote(body.response_quote) || ['id','digest','text'].some(key=>saved.response_quote?.[key]!==body.response_quote?.[key])) throw new RequestError(409, "The quoted response changed. Review the composer before sending.");
      if (saved.response_quote) {try {checkQuote(host.backend.state, saved.response_quote);} catch(error){throw new RequestError(409,error.message);}}
      if (body.localReply !== undefined &&
          (files.length || saved.response_quote || saved.correction || saved.reply_to_task_id || saved.reply_to_update_id || body.queueOnly || !chatControl(body.text))) {
        throw new RequestError(409, 'Finish the selected reply or remove attachments before using this chat control.');
      }
      if (body.localReply !== undefined && (typeof body.localReply !== 'string' || !body.localReply.trim() ||
          Buffer.byteLength(body.localReply) > 4096 || Buffer.byteLength(body.text) > 8192 || body.preferSteering)) {
        throw new RequestError(400, 'Invalid browser action result.');
      }
      let text = quotedRequest(saved.response_quote, body.text);
      if (Buffer.byteLength(text)>128*1024) throw new RequestError(400, "Shorten the message or quoted text before sending.");
      if (saved.correction) {
        if (body.queueOnly || body.files.length) throw new RequestError(409, 'A correction is a text request for this exact proposal.');
        text = corrections.prepare(body.correction, body.text);
        if (Buffer.byteLength(text) > 128 * 1024) throw new RequestError(400, 'Shorten the correction before sending.');
        corrections.edit(body.correction, body.text);
      } else await saveDraft({ ...saved, text: body.text });
      const upload = {
        request_id: body.id, context, text, files,
        ...(body.queueOnly === true ? { queue_only: true } : {}),
        ...(!saved.correction && body.preferSteering === true && !body.queueOnly ? { prefer_steering: true } : {}),
        ...(!saved.correction && saved.reply_to_task_id ? {reply_to_task_id:saved.reply_to_task_id}:{}),
        ...(!saved.correction && saved.reply_to_update_id ? { reply_to_update_id: saved.reply_to_update_id } : {}),
      };
      if (body.localReply !== undefined) {
        host.mutable();
        requireContext(context);
        // A browser view is owned by the initiating page. Only this internal
        // submission records its result, with no tool or model dispatch.
        await host.backend.recordInterfaceReply({ type: 'upload_submit', upload }, body.localReply);
      } else {
        await host.send({ type: 'upload_submit', upload });
      }
      admissions.set(body.id, signature);
      transientDraftRefs.delete(host.backend);
      if (saved.correction) { corrections.complete(body.correction); broadcast(); return {}; }
      if (admissions.size > 64) admissions.delete(admissions.keys().next().value);
      // Work was admitted even if draft cleanup fails. Keep the receipt.
      try {
        await host.drafts.request({ action: "remove", context });
        // Other pages clear what was sent and keep only what they typed since.
        sendDraft({ context, version: versions.stored(context, ''), text: '' }, body.origin, { sent: body.text });
      }
      catch (error) { console.error("Could not clear an admitted draft:", error.message); }
      return {};
    }
    // Factory reset (factory-reset.mjs): answer first, then main.mjs stops
    // this server, deletes everything and starts a fresh one.
    if (op === "factory-reset") {
      if (typeof options.factoryReset !== "function") throw new RequestError(409, "Factory reset isn’t available here.");
      if (body.confirm !== "RESET") throw new RequestError(400, "Type RESET to confirm.");
      const now = host.snapshot();
      if (now.allChatsBusy || now.terminalBusy || resetting) throw new RequestError(409, "Bag of Noids is still working on something. Stop it, then reset.");
      resetting = true;
      setTimeout(() => void options.factoryReset(), 200);
      return { resetting: true };
    }
    // Restored copies (restored-copy.mjs): main.mjs restarts on the chosen one.
    if (op === "restored-copy") {
      const copies = options.restoredCopy;
      if (body.action === "status") return { available: !!copies, open: copies?.current(), error: copies?.error?.() };
      if (!copies || !["open", "leave"].includes(body.action)) throw new RequestError(409, "Restored copies can’t be opened here.");
      const now = host.snapshot();
      if (now.allChatsBusy || now.terminalBusy || resetting) throw new RequestError(409, "Bag of Noids is still working on something. Stop it, then try again.");
      let path;
      if (body.action === "open") try { path = await restoredCopy(body.path); } catch (error) { throw new RequestError(409, error.message); }
      resetting = true;
      setTimeout(() => copies.change(path), 200);
      return { restarting: true };
    }
    if (op === "factory-reset-result") return { result: options.resetResult?.() };
    if (op === "reconnect") {
      if (!host.backend?.closed) throw new RequestError(409, "The host is already connected.");
      await host.sessions.restart();
      return {};
    }
    if (op === "suggest-replies") {
      if (!["status", "on", "off"].includes(body.action)) throw new RequestError(400, "Choose whether to suggest the next message.");
      return suggestReply(host, [body.action]);
    }
    if (op === "draw-answers") {
      if (!["status", "on", "off"].includes(body.action)) throw new RequestError(400, "Choose whether to draw noids for answers.");
      return drawAnswers(host, [body.action]);
    }
    if (op === "daily-limit") {
      if (body.requests !== undefined && !(Number.isInteger(body.requests) && body.requests >= 0 && body.requests <= 1000000)) throw new RequestError(400, "Choose a daily limit.");
      return dailyLimit(host, body.requests);
    }
    if (op === "avatar") {
      await avatar.set(body.look);
      link.avatarChanged();
      broadcast();
      if (body.draw === true) void avatar.redraw(); // not waited for: it asks the model
      return { look: avatar.current() };
    }
    if (op === 'credentials') return manageCredentials(body);
    if (op === 'plugins') {
      if (!host.backendStateRoot) return { entries: [] };
      if (body.action === 'list') return screens.list();
      if (body.action !== 'press') throw new RequestError(400, 'Choose something on the plugin.');
      try {
        const answer = await screens.press(body);
        void raised.refresh(true); // it may have shown or cleared cards
        return answer;
      } catch (error) { throw new RequestError(422, error.message); }
    }
    if (op === "background-service") return manageBackgroundService(body);
    if (op === "phone-access") return managePhoneAccess(body);
    if (op === "desktop-notifications") {
      if (!["status", "on", "off"].includes(body.action)) throw new RequestError(400, "Choose whether to show notifications.");
      const status = await desktopNotifications(body.action);
      if (body.action !== 'status') { checklist?.changed?.(); void raised.refresh(true); }
      return { ...status, supported: ["darwin", "linux", "win32"].includes(process.platform) };
    }
    requireContext(context);
    switch (op) {
      case 'followups-drop':
        if (typeof body.id !== 'string' || body.id.length > 300) throw new RequestError(400, 'Choose a follow-up to dismiss.');
        await raised.drop(body.id);
        return {};
      case 'followups-acted':
        if (typeof body.id === 'string' && body.id.length <= 300) raised.acted(body.id);
        return {};
      case 'about-you': {
        host.mutable();
        // Kept only while this server runs, and written again once the memories change.
        about = await aboutYou(host, about || { key: '', text: '' });
        return { text: about.text };
      }
      case 'answer-noids':
        if (typeof body.source !== 'string' || body.source.length > 4000) throw new RequestError(400, 'That question could not be read.');
        return { noids: await answerLooks(body.source, body.fresh === true) };
      case 'suggest-next': {
        const { key, turns } = lastExchange(host.snapshot().state);
        if (!key || body.reply !== key) return { text: '' };
        const id = context + ' ' + key;
        // Every open window asks about the same reply; the model answers once.
        if (!suggestions.has(id)) { suggestions.set(id, suggestReply(host, [], turns).catch(() => ({ text: '' }))); if (suggestions.size > 20) suggestions.delete(suggestions.keys().next().value); }
        return suggestions.get(id);
      }
      case 'notification-open':
        host.mutable();
        return openNotification(host, body, profile, reviewFor);
      case 'notification-reply': {
        const saved = await draft();
        if (saved.correction) throw new RequestError(409, 'Finish the correction before replying to an update.');
        if (!body.clear) {
          const entry = await retainedUpdate(host, body.id);
          requireContext(context);
          if (entry.origin_conversation_id !== host.backend.state?.conversation_id) throw new RequestError(409, 'Open this update’s chat before replying.');
        }
        requireContext(context);
        return saveDraft({ ...saved, reply_to_update_id: body.clear ? undefined : body.id });
      }
      case 'voice-popup-turn': {
        const { id, text } = body;
        if (typeof id !== 'string' || !/^[a-f0-9-]{36}$/.test(id) || typeof text !== 'string' || !text.trim() || Buffer.byteLength(text) > 128 * 1024) {
          throw new RequestError(400, 'Record a spoken message before sending.');
        }
        if (body.voice_session !== undefined) voice.checkLive(context, body.voice_session);
        const control = activeVoiceControl(host);
        const state = host.backend.state;
        if (state.dialogue_busy || state.pending_operation || state.pending_approval || state.panel || state.external) {
          throw new RequestError(409, 'Finish the current chat step before sending another voice turn.');
        }
        if (body.voice_control !== undefined) {
          const signature = digest([context, body.voice_control, text, body.voice_session]);
          const prior = voiceControls.get(id);
          if (prior) {
            if (prior.signature !== signature) throw new RequestError(409, 'This voice turn identity has already been used.');
            return prior.receipt;
          }
          if (!control || control.id !== body.voice_control) throw new RequestError(409, 'The task changed. Open the current task before steering it.');
          const stop = /^(?:please )?(?:stop|cancel)(?: this task| this work| working)?[.!]?$/i.test(text.trim());
          if (!stop && !control.guidance) throw new RequestError(409, 'This task is preparing. Wait for it to start accepting guidance, or say “stop this task”.');
          const result = await control.owner.controlRun({ request_id: id, id: stop ? control.id : control.guidance, action: stop ? 'stop' : 'guide', ...(stop ? {} : { text: text.trim() }) });
          if (result?.error) throw new RequestError(409, result.error);
          const receipt = { dialogueId: createHash('sha256').update(id).digest('hex'), controlReply: stop ? 'Stopping this task.' : 'I passed your guidance to the running task.' };
          voiceControls.set(id, { signature, receipt });
          if (voiceControls.size > 64) voiceControls.delete(voiceControls.keys().next().value);
          if (body.voice_session !== undefined) voice.noteLiveTurn(context, body.voice_session, receipt);
          return receipt;
        }
        if (state.running || control) throw new RequestError(409, 'The chat started working. Try the voice turn again to steer the current task.');
        const saved = await draft();
        requireContext(context);
        if (host.backend.state !== state && (host.backend.state.running || host.backend.state.dialogue_busy || host.backend.state.pending_operation || host.backend.state.pending_approval || host.backend.state.panel || host.backend.state.external || activeVoiceControl(host))) {
          throw new RequestError(409, 'Finish the current step in Bag of Noids before sending another voice turn.');
        }
        // A popup turn keeps the typed draft and its attachments intact.
        // An explicitly selected notification update gives the spoken reply its subject.
        const messageOffset = state.messages?.length ?? 0;
        await host.send({ type: 'upload_submit', upload: { request_id: id, context, text, files: [],
          ...(!saved.correction && saved.reply_to_update_id ? { reply_to_update_id: saved.reply_to_update_id } : {}) } });
        const receipt = { dialogueId: createHash('sha256').update(id).digest('hex'), messageOffset };
        if (body.voice_session !== undefined) voice.noteLiveTurn(context, body.voice_session, { ...receipt, text: text.trim() });
        return receipt;
      }
      case 'file-navigation': {
        if(!['status','focus','root'].includes(body.action))throw new RequestError(400,'Choose a folder action.');
        const result=await host.backend.workspace({request_id:randomUUID(),operation:body.action,path:body.path || ''});requireContext(context);
        if(result.error)throw new RequestError(409,result.error);return result.navigation;
      }
      case 'mention-search': return mentions.search(context, body.query);
      case 'mention-attach': {
        const saved = await draft();
        if (saved.correction) throw new RequestError(409, 'Finish the correction before attaching a file.');
        const file = await mentions.read(context, body.id);
        if (saved.uploads.length >= uploadLimits.count || saved.uploads.reduce((sum,f)=>sum+f.size,file.bytes.length)>uploadLimits.total) throw new RequestError(413,'Remove an attachment before adding another file.');
        const imported = await host.importFileBytes(file.name,file.bytes,context);
        requireContext(context);
        await mentions.remember(context,file.path);
        return { ...await saveDraft({...saved,uploads:[...saved.uploads,imported]}), mentionPath:file.path };
      }
      case 'begin-correction':
        await corrections.begin(body, context); broadcast(); return draft();
      case 'cancel-correction':
        corrections.cancel(body.correction); broadcast(); return draft();
      case 'folder-picker':
        host.mutable();
        // A form's Choose button (fields.mjs) starts in the home folder.
        if (body.home === true) return picker.choose(homedir(), body.kind === 'file');
        if (typeof body.path !== 'string' || !isAbsolute(body.path) || Buffer.byteLength(body.path) > 8192 || /[\x00-\x1f\x7f]/.test(body.path)) throw new RequestError(400, 'Choose an absolute folder path.');
        return picker.choose(body.path);
      case 'workspace-select': {
        host.mutable();
        if (typeof body.path !== 'string' || !isAbsolute(body.path) || Buffer.byteLength(body.path) > 8192 || /[\x00-\x1f\x7f]/.test(body.path)) throw new RequestError(400, 'Choose an absolute folder path.');
        const owner = host.backend;
        const result = await owner.workspace({ request_id: randomUUID(), path: body.path });
        requireContext(context);
        if (owner !== host.backend || result.conversation_id !== owner.state.conversation_id) throw new RequestError(409, 'The workspace owner changed. Choose the folder again.');
        if (result.error || !isAbsolute(result.source || '')) throw new RequestError(409, result.error || 'The folder could not be verified.');
        if (result.new) await host.sessions.open({ new: true, source: result.source });
        return { source: result.source, changed: result.new };
      }
      case 'file-preview':
        return localFilePreview(host, body);
      case 'task-reply': {
        const target=[...host.sessions.workers].find(owner=>!owner.closed&&owner.state?.conversation_id===body.id&&(owner===host.backend||host.sessions.canOpen(body.id)));
        const parent=target?.state?.dialogue_task?.parent_id;
        if(!parent||parent!==host.backend.state.primary_conversation_id)throw new RequestError(409,'Inspect this task in its original context before replying.');
        await host.sessions.open({conversation_id:parent});
        const saved=await draft();if(saved.correction)throw new RequestError(409,'Finish or cancel the current correction before replying to a task.');
        return saveDraft({...saved,reply_to_task_id:body.id});
      }
      case 'clear-task-reply': {
        const saved=await draft();delete saved.reply_to_task_id;return saveDraft(saved);
      }
      case 'agent-changes': {
        const result = await agentChanges(host, body);
        requireContext(context);
        return result;
      }
      case 'technical-activity': {
        checkingLocalApps ??= listLocalApps('http://127.0.0.1:' + server.address().port, discoverServers)
          .finally(() => { checkingLocalApps = undefined; });
        const result = await checkingLocalApps;
        requireContext(context);
        return result;
      }
      case 'memory-sync': {
        const {op:ignored,context:owner,...request}=body;
        const result=await memorySync(host,request);requireContext(context);return result;
      }
      case 'local-app-status': {
        const result = await localAppStatus(body.url, 'http://127.0.0.1:' + server.address().port, discoverServers);
        requireContext(context);
        return result;
      }
      case 'task-inspect':
        return inspection.inspect(body.id || host.backend.state.conversation_id);
      case 'task-control':
        return inspection.control(body);
      case 'chats': {
        host.mutable();
        const owner = host.backend;
        if (typeof (body.after ?? '') !== 'string' || (body.after || '').length > 1024 || typeof (body.query ?? '') !== 'string' || Buffer.byteLength(body.query || '') > 512) throw new RequestError(400, 'Check the chat search.');
        const query = body.query || '';
        const result = await owner.catalog({ request_id: randomUUID(), action: 'query', scope: 'all', tasks_only: body.tasksOnly === true, text: query, after: body.after || '' });
        requireContext(context);
        if (owner !== host.backend) throw new RequestError(409, 'The chat changed. Reopen the list.');
        if (result.error) throw new RequestError(409, result.error);
        const items = (result.page?.items || []).map(item => {
          const selection = randomUUID();
          chatSelections.set(selection, { owner, context, id: item.id, version: item.version, query, tasksOnly: body.tasksOnly === true, after: body.after || '' });
          return { id: item.id, title: item.title, snippet: item.snippet, match: item.match, pinned: item.pinned, archived: item.archived, updated_at: item.updated_at, noid: item.noid, selection };
        });
        while (chatSelections.size > 10000) chatSelections.delete(chatSelections.keys().next().value);
        return { items, next: result.page?.next || '', incomplete: !!result.page?.incomplete, skipped: result.page?.skipped || 0 };
      }
      case 'open-chat':
      case 'rename-chat': {
        host.mutable();
        const chosen = chatSelections.get(body.selection);
        if (!chosen || chosen.owner !== host.backend || chosen.context !== context) throw new RequestError(409, 'Refresh the chat list and choose this chat again.');
        if (op === 'rename-chat' && (typeof body.title !== 'string' || !body.title.trim() || Buffer.byteLength(body.title) > 256)) throw new RequestError(400, 'Enter a chat title of up to 256 bytes.');
        const result = await chosen.owner.catalog({ request_id: randomUUID(), action: 'query', scope: 'all', tasks_only: chosen.tasksOnly, text: chosen.query, after: chosen.after });
        requireContext(context);
        if (result.error) throw new RequestError(409, result.error);
        if (!result.page?.items.some(item => item.id === chosen.id && item.version === chosen.version)) throw new RequestError(409, 'This chat changed. Refresh the list.');
        const verified = await chosen.owner.catalog({ request_id: randomUUID(), action: op === 'rename-chat' ? 'rename' : 'open', page_id: result.page_id, id: chosen.id, version: chosen.version, ...(op === 'rename-chat' ? { title: body.title } : {}) });
        requireContext(context);
        if (verified.error || verified.item?.id !== chosen.id) throw new RequestError(409, verified.error || 'The chat selection could not be confirmed.');
        if (op === 'rename-chat') {
          chatSelections.delete(body.selection);
          return { item: { id: verified.item.id, title: verified.item.title } };
        }
        await host.sessions.open({ conversation_id: chosen.id, catalog_version: chosen.version });
        return {};
      }
      case 'reaction': {
        if (!['👍','❤️','😂','😮','😢','🎉'].includes(body.emoji) || typeof body.requestId !== 'string' || !/^[a-f0-9-]{36}$/.test(body.requestId)) throw new RequestError(400,'Choose a response reaction.');
        selectedResponse(host.backend.state,body.id,body.digest);
        const saved = await draft();
        if (saved.correction) throw new RequestError(409,'Finish or cancel your correction before reacting.');
        // Reactions are message metadata. They never submit a conversational turn.
        return {accepted:true};
      }
      case "response": {
        const state=host.backend.state;
        if (!['reply','quote','clear','fork','validate'].includes(body.action)) throw new RequestError(400,'Choose an available response action.');
        const saved=await draft();
        if (saved.correction) throw new RequestError(409,'Finish or cancel the correction before responding to a message.');
        if (body.action==='validate') {if(saved.response_quote){try{checkQuote(state,saved.response_quote);}catch(error){throw new RequestError(409,error.message);}}return {};}
        if (['reply','quote','clear'].includes(body.action) && body.draftText !== undefined) {
          if (typeof body.draftText !== 'string' || Buffer.byteLength(body.draftText) > 128*1024) throw new RequestError(400,'Invalid draft text.');
          saved.text=body.draftText;
        }
        if (body.action==='clear') { delete saved.response_quote; return saveDraft(saved); }
        let response;try{response=selectedResponse(state,body.id,body.digest);}catch(error){throw new RequestError(409,error.message);}
        if (body.action==='fork') {
          if (!response.boundary) throw new RequestError(409,'Only completed retained responses can be forked.');
          if (typeof body.requestId!=='string' || !/^[a-f0-9-]{36}$/.test(body.requestId)) throw new RequestError(400,'Invalid fork request.');
          return host.branch({conversation_id:state.conversation_id,...response.boundary,request_id:body.requestId});
        }
        try{saved.response_quote=quoteResponse(response,body.action==='quote'?body.text:undefined);}catch(error){throw new RequestError(400,error.message);}
        if (body.quotePosition !== undefined && (!Number.isInteger(body.quotePosition) || body.quotePosition < 0 || body.quotePosition > saved.text.length)) throw new RequestError(400,'Invalid citation position.');
        saved.response_quote.position = body.quotePosition ?? 0;
        return saveDraft(saved);
      }
      case "draft":
        return draft();
      case "scheduled": {
        host.mutable();
        if (!['refresh', 'inspect', 'edit', 'pause', 'resume'].includes(body.action) ||
            body.action !== 'refresh' && (typeof body.id !== 'string' || !/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$/.test(body.id) || typeof body.digest !== 'string' || !/^[a-f0-9]{64}$/.test(body.digest))) throw new RequestError(400, 'Refresh scheduled runs before choosing an action.');
        const owner = host.backend;
        if (body.action === 'refresh' && (owner.state.running || owner.state.dialogue_busy || owner.state.pending_operation)) {
          return { entries: owner.state.checks || [], running: !!owner.state.supervisor_running, issue: owner.state.checks_issue };
        }
        const result = await owner.check({ request_id: randomUUID(), action: body.action,
          ...(body.action === 'refresh' ? {} : { id: body.id, digest: body.digest }),
        });
        requireContext(context);
        if (owner !== host.backend) throw new RequestError(409, 'The conversation changed. Reopen scheduled runs.');
        if (result.error) throw new RequestError(409, result.error);
        return { entries: owner.state.checks || [], running: !!owner.state.supervisor_running, issue: owner.state.checks_issue };
      }
      case 'event-hooks':
        return hooks.manage(body);
      case "providers":
        return providers(body);
      case 'coding-clis':
        // Which coding subscriptions are signed in; Sign in starts the tool's own flow.
        if (body.action === 'sign-in') { const started = await clis.signIn(body.kind); void raised.refresh(true); followSignIn(body.kind); return started; }
        return { tools: await clis.list() };
      case 'setup': {
        // Doing a setup step from its follow-up (laptop only).
        if (body.action === 'use-subscription-google') {
          if (!checklist?.connect && options.readOverview) throw new RequestError(409, 'Setup is unavailable here.');
          const result = checklist?.connect ? await checklist.connect() : await runSetup(host, ['use-subscription-google']);
          checklist?.changed?.(); void raised.refresh(true);
          return result;
        }
        if (body.action === 'recheck') { checklist?.changed?.(); await raised.refresh(true); return {}; }
        if (body.action === 'notifications-on') {
          const status = await desktopNotifications('on');
          checklist?.changed?.(); await raised.refresh(true);
          return status;
        }
        throw new RequestError(400, 'This setup step is unavailable.');
      }
      case 'whisper-install':
        return body.action === 'install' ? whisper.install() : whisper.status();
      case 'voice-key':
        if (body.provider !== undefined && (typeof body.provider !== 'string' || body.provider.length > 64)) throw new RequestError(400, 'Choose a listed transcription service.');
        if (body.provider && body.action === 'save') return voice.saveSpeechKey(body.provider, body.key);
        if (body.provider && body.action === 'remove') return voice.removeSpeechKey(body.provider);
        if (body.action === 'save') return voice.saveKey(body.key, body.voice);
        if (body.action === 'remove') return voice.removeKey();
        return voice.keyStatus();
      case "save":
      case "remove-file": {
        const saved = await draft();
        if (typeof body.text !== "string" || Buffer.byteLength(body.text) > 128 * 1024) throw new RequestError(400, "Invalid draft text.");
        if (saved.correction || body.correction) {
          if (op !== 'save' || saved.correction?.id !== body.correction) throw new RequestError(409, 'This correction draft changed.');
          corrections.edit(body.correction, body.text); return draft();
        }
        saved.text = op === 'save' && Number.isInteger(body.base) ? versions.merge(saved.context, body.base, body.text, saved.text) : body.text;
        if (op === "save" && saved.response_quote && body.quotePosition !== undefined) {
          if (!Number.isInteger(body.quotePosition) || body.quotePosition < 0 || body.quotePosition > body.text.length) throw new RequestError(400,'Invalid citation position.');
          saved.response_quote.position = Math.min(body.quotePosition, saved.text.length);
        }
        if (op === "remove-file") saved.uploads = saved.uploads.filter(file => file.id !== body.id);
        return saveDraft(saved, false, body.origin);
      }
      case "navigate":
        if (!routes.has(body.route) && !/^\/routines [a-z][a-z0-9-]{0,63}$/.test(body.route)) throw new RequestError(400, "This page is unavailable.");
        await host.send({ type: "navigate", text: body.route });
        break;
      case "open-work":
        await host.openSession(body.id);
        break;
      case "stop":
        if (body.id !== undefined) {
          const control = activeRunControl(host);
          if (!control || body.id !== control.id) throw new RequestError(409, 'The running task changed. No different task was stopped.');
          const result = await control.owner.controlRun({ request_id: randomUUID(), id: control.id, action: 'stop' });
          if (result?.error) throw new RequestError(409, result.error);
          break;
        }
        if (!host.backend.state?.running) throw new RequestError(409, "This chat is no longer running.");
        await host.send({ type: "submit", text: "/cancel" });
        break;
      case "approve": {
        const state = host.backend.state, review = reviewFor(state, context);
        if (!review || body.id !== review.id || typeof body.approved !== "boolean") {
          throw new RequestError(409, "The request changed. Open the latest review.");
        }
        if (body.permission_choice !== undefined && !(!body.approved ? (review.never ? ['never'] : []) : review.permission ? ['once','always','full'] : (review.scheduling || review.mcp || review.extension || review.remember) ? ['once','always'] : []).includes(body.permission_choice)) throw new RequestError(400, 'Invalid permission choice for this review.');
        await host.send({ type: "approval", interaction_id: state.pending_approval.id, approval_token: state.pending_approval.token, approved: body.approved, ...(body.permission_choice ? {permission_choice:body.permission_choice} : {}) });
        break;
      }
      case "frame":
        if (!frames.has(body.frame?.type)) throw new RequestError(400, "This action is unavailable in the browser.");
        if (body.frame.type === "check") {
          if (!browserCheckActions.has(body.frame.check?.action)) throw new RequestError(400, "This action is unavailable in the browser.");
          host.mutable();
          const result = await host.backend.check(body.frame.check);
          if (result?.error) throw new RequestError(409, result.error);
          return result || {};
        }
        if (body.frame.type === "update" && body.frame.update?.action !== "rate") throw new RequestError(400, "This action is unavailable in the browser.");
        await host.send(body.frame);
        for (const [key, state] of [["composer"], ["task_plan"], ["sources"], ["queue"], ["update", "chat_update"]]) {
          const result = host.backend.state?.[(state || key) + "_result"];
          if (result && result.request_id === body.frame[key]?.request_id) {
            if (result.error) throw new RequestError(409, result.error);
            return result;
          }
        }
        break;
      case "continue-setup":
        if (!["connector", "login"].includes(host.backend.state?.external?.kind)) throw new RequestError(409, "This setup step needs the terminal.");
        const handoff = await host.runExternal();
        if (handoff.error) throw new RequestError(409, handoff.error);
        return {};
      case "answer-context":
        if (body.previews !== undefined && typeof body.previews !== "boolean") throw new RequestError(400, "Check the source preview request.");
        return host.answerContext({ context, run: body.run, ...(body.previews === false ? { previews: false } : {}) });
      case "sources":
        return host.sourceCatalog({ context, run: body.run });
      case "source":
        return host.sourcePreview({ context, run: body.run, path: body.path });
      case "introduction": {
        host.mutable();
        if (!['intro_status','intro_start','intro_open'].includes(body.action) || typeof body.timezone!=='string' || body.timezone.length>128) throw new RequestError(400,'Your details couldn’t be opened. Reload the page and try again.');
        const owner=host.backend;
        const result=await owner.personalMemory({request_id:randomUUID(),action:body.action,timezone:body.timezone});
        requireContext(context);
        if(owner!==host.backend)throw new RequestError(409,'The conversation changed. Reopen your introduction.');
        if(result.error)throw new RequestError(409,result.error);
        return result.introduction;
      }
      case "review-queue": {
        host.mutable();
        if (!['list', 'inspect', 'accept', 'reject'].includes(body.action) ||
            body.action !== 'list' && (typeof body.id !== 'string' || !/^suggestion-[a-f0-9]{24}$/.test(body.id)) ||
            ['accept', 'reject'].includes(body.action) && (typeof body.revision !== 'string' || !/^[a-f0-9]{64}$/.test(body.revision))) throw new RequestError(400, 'Open the proposal and review it before deciding.');
        const owner = host.backend;
        const result = await owner.reviewQueue({ request_id: randomUUID(), action: body.action, id: body.id || '', revision: body.revision || '' });
        requireContext(context);
        if (owner !== host.backend) throw new RequestError(409, 'The conversation changed. Reopen the review queue.');
        if (result.error) throw new RequestError(409, result.error);
        return result;
      }
      case "memory": {
        host.mutable();
        const owner = host.backend;
        const skill = ['skill_list', 'skill_read', 'skill_edit', 'skill_forget'].includes(body.action);
        if (!skill && !["list", "add", "correct", "forget", "accept", "reject", "pin", "unpin", "snooze", "unsnooze", "exclude", "include"].includes(body.action) ||
            skill && (typeof (body.name ?? '') !== 'string' || Buffer.byteLength(body.name || '') > 256) ||
            typeof (body.query ?? "") !== "string" || (body.query || "").length > 512 ||
            typeof (body.category ?? "") !== "string" ||
            !Number.isSafeInteger(body.page ?? 0) || (body.page ?? 0) < 0 ||
            typeof (body.id ?? "") !== "string" || typeof (body.revision ?? "") !== "string" ||
            typeof (body.text ?? "") !== "string" ||
            body.action === 'add' && !['fact', 'preference', 'note'].includes(body.memory_kind)) throw new RequestError(400, "Check the memory request.");
        const result = await owner.personalMemory({
          request_id: randomUUID(), action: body.action, query: body.query || "", category: body.category || "",
          page: body.page || 0, id: body.id || "", revision: body.revision || "", text: body.text || "",
          ...(skill ? { name: body.name || '' } : {}),
          memory_kind: body.memory_kind || '',until:typeof body.until==='string'?body.until:'',
        });
        requireContext(context);
        if (owner !== host.backend) throw new RequestError(409, "The conversation changed. Reopen Memory.");
        if (result.error) throw new RequestError(409, result.error);
        return skill ? { skills: result.skills || [] } : result.catalog;
      }
      case 'edit-attachment': {
        const saved = await draft();
        if (saved.correction) throw new RequestError(409, 'Finish the correction before editing an attachment.');
        const index = saved.uploads.findIndex(file => file.id === body.id);
        if (index < 0) throw new RequestError(409, 'This file is no longer selected in the current draft.');
        const original = await host.file({ context, action: 'export', ref: { kind: 'upload', id: body.id } });
        const edited = await editAttachment(original.name, original.bytes, body.edit);
        requireContext(context);
        const uploads = [...saved.uploads];
        if (edited) uploads[index] = await host.importFileBytes(edited.name, edited.bytes, context);
        if (uploads.length > uploadLimits.count || uploads.reduce((sum, file) => sum + file.size, 0) > uploadLimits.total) throw new RequestError(413, 'The edited attachments exceed the message limits.');
        return saveDraft({ ...saved, uploads });
      }
      case "file-view":
      case "attachment-preview": {
        const request = { context, action: "open", ref: op === 'file-view' ? body.ref : { kind: "upload", id: body.id } };
        const view = await host.file(request);
        if (view.kind !== "pdf") {
          const preview = attachmentPreview(view, body.page ?? 1);
          if (request.ref?.kind === 'output') {
            const replay = await artifactReplaySelection(host, view, request.ref).catch(() => undefined);
            requireContext(context);
            if (replay) preview.replay = replay;
          }
          return preview;
        }
        const page = await host.pdf(request, body.page ?? 1, 900);
        requireContext(context);
        return { kind: "pdf", page: page.page, pages: page.pages, data: "data:image/png;base64," + Buffer.from(page.image).toString("base64") };
      }
      case "download":
        return host.file({ context, action: "export", ref: body.ref });
      default:
        throw new RequestError(400, "This action is unavailable.");
    }
    return {};
  }

  // Native notifications. The macOS helper app opens the exact review when
  // clicked; elsewhere options.desktopNotify (web/main.mjs) shows a plain
  // system notification. Tests inject neither, so they never notify.
  let pushKeyPromise;
  const pushKeys = () => (pushKeyPromise ??= vapidKeys(options.userData));
  function notifyPhones(message) {
    const send = options.sendPush ?? sendPush;
    if (message.notice) message = { ...message, url: noticeURL(message.notice, profile) };
    return phone.pushTargets().then(async targets => {
      if (!targets.length) return;
      const keys = await pushKeys();
      // a slow phone should cost one push timeout at shutdown, even with several devices.
      await Promise.all(targets.map(async target => {
        if (await send(target.subscription, message, keys) === 'gone') await phone.setPush(target.id, null).catch(() => {});
      }));
    }).catch(error => console.error('Could not notify paired phones: ' + error.message));
  }
  let lastFrame = 0;
  function broadcast() {
    if (!closing) {
      for (const owner of host.sessions.workers) {
        const conversation = owner.state?.conversation_id;
        if (owner.closed || !conversation || !owner.state.desktop_notifications) continue;
        const wasRunning = runningOwners.has(owner), running = !!owner.state.running;
        if (running) runningOwners.add(owner); else runningOwners.delete(owner);
        // A task that ends while no window is open would otherwise go unnoticed.
        if (wasRunning && !running) {
          if (!streams.size && options.desktopNotify) options.desktopNotify(owner.state.title || 'Task finished', 'Your task finished. Open Bag of Noids to see the result.');
          notifyPhones({ title: owner.state.title || 'Task finished', body: 'Your task finished. Open Bag of Noids to see the result.', tag: 'finished:' + conversation, notice: { kind: 'chat', chat: conversation }, action: 'open' });
        }
        const review = reviewFor(owner.state, 'conversation:' + conversation);
        if (!review || announcedReviews.get(owner) === review.id) continue;
        announcedReviews.set(owner, review.id);
        notifyPhones({ title: 'Action needs review', body: (review.result?.title || 'Review the proposed action') + '.', tag: 'review:' + conversation, notice: { kind: 'review', id: review.id, chat: conversation }, action: 'review' });
        if (notificationRegistration) announceReview(options.notifications.executable, notificationRegistration, conversation, review.id);
        else if (options.desktopNotify) options.desktopNotify('Action needs review', 'Open Bag of Noids to review the proposed action.');
      }
    }
    if (!streams.size) { lastFrame = Date.now(); return; }
    // Coalesce bursts (a streaming reply changes state many times a second)
    // into at most one frame per 50 ms, always with the latest state. A
    // change of chat or of any chat's status goes out at once, so a brief
    // state such as Reconnecting or Needs review is never skipped.
    const wait = 50 - (Date.now() - lastFrame);
    if (wait > 0 && statusMarker() === lastMarker) {
      frameTimer ||= setTimeout(() => { frameTimer = undefined; sendFrame(); }, wait);
      return;
    }
    sendFrame();
  }
  let frameTimer, lastMarker = '';
  const statusMarker = () => JSON.stringify([host.context, host.backend?.closed, host.backend?.state?.pending_approval?.id,
    (host.sessions?.activity?.() || []).map(row => row.id + ':' + row.status)]);
  // Frames are numbered. A page that asked for changes gets a full frame on
  // connect and then patches against the last frame it was sent; a patch that
  // is not much smaller than the full state goes out as the full state.
  let frameVersion = 0;
  function fullFrame(value, version) { return "data: " + JSON.stringify({ ...value, frame_version: version }) + "\n\n"; }
  function sendFrame() {
    clearTimeout(frameTimer); frameTimer = undefined;
    lastFrame = Date.now();
    lastMarker = statusMarker();
    if (closing || !streams.size) return;
    const value = projection(host, corrections, raised, avatar), version = ++frameVersion;
    const frame = fullFrame(value, version), patches = new Map();
    let parts;
    for (const stream of streams) {
      // A slow client reconnects to the latest snapshot rather than building a queue.
      if (stream.writableLength > 1024 * 1024) { stream.destroy(); continue; }
      if (!stream.changes) { stream.write(frame); continue; }
      if (!parts) { parts = decompose(value); parts.version = version; }
      let text = stream.base && patches.get(stream.base);
      if (!text) {
        const patch = stream.base && JSON.stringify(diff(stream.base, parts, version));
        text = patch && patch.length * 2 < frame.length ? "event: patch\ndata: " + patch + "\n\n" : frame;
        if (stream.base) patches.set(stream.base, text);
      }
      stream.write(text);
      stream.base = parts;
    }
  }
  host.on("change", broadcast);
  host.on("change", heedAnswers);
  host.on("change", heedIntroduction);
  // An idle stream gets the current state again every 20 s. This keeps
  // connections open through sleep-prone proxies and lets a dead one be
  // noticed; a full frame, unlike an SSE comment, suits every reader.
  const ping = setInterval(() => { if (Date.now() - lastFrame >= 20000) broadcast(); }, 5000);
  ping.unref?.();

  // Requests on the phone listener need a paired device; everything that acts
  // on the laptop itself stays on the local listener.
  const laptopOnly = new Set(['background-service', 'desktop-notifications', 'phone-access', 'reconnect', 'coding-clis', 'voice-key', 'whisper-install', 'folder-picker', 'setup', 'credentials', 'factory-reset', 'restored-copy']);
  async function phoneGate(req, res) {
    const path = new URL(req.url, 'http://phone.invalid').pathname;
    // Sharing from an Apple Shortcut uses the device's share key, never its
    // cookie, and the key opens nothing else.
    if (path === '/api/share') {
      const device = req.method === 'POST' && await phone.authorizeShare(req.headers.authorization);
      if (!device) throw new RequestError(401, 'Use the share key from Settings › Phones on your laptop.');
      return { device, origin: 'http://phone.invalid', share: true };
    }
    const device = await phone.authorize(req.headers.cookie);
    if (device) return { device, origin: device.origin };
    if (req.method === 'GET' && ['/pair', '/pair.mjs', '/style.css', '/manifest.webmanifest', '/icon-192.png', '/icon-512.png', '/favicon.png', '/favicon.ico'].includes(path)) return { origin: '' };
    if (req.method === 'POST' && path === '/api/pair') {
      const from = req.headers.origin;
      if (req.headers['content-type'] !== 'application/json' || req.headers['sec-fetch-site'] && req.headers['sec-fetch-site'] !== 'same-origin' || !pairableOrigin(from)) {
        throw new RequestError(403, 'Open Bag of Noids through your private HTTPS address to pair.');
      }
      let body;
      try { body = JSON.parse(await readBody(req, 2048)); } catch { throw new RequestError(400, 'Enter the code shown on your laptop.'); }
      let token;
      try { token = await phone.pair(body?.code, body?.name, from); }
      catch (error) { throw new RequestError(403, error.message); }
      res.writeHead(200, { ...headers, 'Content-Type': 'application/json; charset=utf-8', 'Set-Cookie': phone.cookie(token, from) });
      res.end(JSON.stringify({ paired: true }));
      return;
    }
    if (req.method === 'GET' && (path === '/' || !path.startsWith('/api/'))) {
      res.writeHead(303, { ...headers, Location: '/pair' });
      res.end();
      return;
    }
    throw new RequestError(401, 'Pair this device from Settings on your laptop.');
  }
  const handler = remote => async (req, res) => {
    try {
      let origin;
      if (remote) {
        const gate = await phoneGate(req, res);
        if (!gate) return;
        if (gate.share) return await shareRequest(req, res);
        origin = gate.origin;
        if (!gate.device) {
          // Before pairing, the bundled icons only (the noid may be personal).
          const asset = assets.get(new URL(req.url, 'http://phone.invalid').pathname) ?? assets.get('/icon-192.png');
          const data = await readFile(new URL("./public/" + asset[0], import.meta.url));
          res.writeHead(200, { ...headers, "Content-Type": asset[1] });
          return res.end(data);
        }
      } else {
        const expected = "127.0.0.1:" + server.address().port;
        // "localhost" is what people type. Only the page itself forwards; every
        // other request still has to use the exact address.
        if (req.method === "GET" && req.url === "/" && req.headers.host === "localhost:" + server.address().port) {
          res.writeHead(302, { ...headers, Location: "http://" + expected + "/" }); return res.end();
        }
        if (req.headers.host !== expected) throw new RequestError(421, "Open the local address printed by the server.");
        origin = "http://" + expected;
      }
      const url = new URL(req.url, origin);
      if (remote && ['/api/browser-link', '/api/browser-panel'].includes(url.pathname)) {
        throw new RequestError(404, 'This page does not exist.');
      }
      if (!remote && req.url === '/api/browser-link') {
        if (closing || url.origin !== origin || !extensionOrigin(req.headers.origin)) throw new RequestError(403, 'Use the paired browser extension.');
        res.setHeader('Access-Control-Allow-Origin', req.headers.origin);
        res.setHeader('Vary', 'Origin');
        if (req.method === 'OPTIONS') {
          res.writeHead(204, { ...headers, 'Access-Control-Allow-Headers': 'content-type, authorization, x-hcb-link', 'Access-Control-Allow-Methods': 'POST' });
          return res.end();
        }
        if (req.headers['x-hcb-link'] !== '1') throw new RequestError(403, 'Use the paired browser extension.');
        return await linkRequest(req, res, true);
      }
      if (remote && (url.pathname === '/api/notification-profile' || url.pathname.startsWith('/events/'))) throw new RequestError(404, "This page does not exist.");
      if (remote && url.pathname === '/api/push' && (req.method === 'GET' || req.method === 'POST')) {
        if (req.method === 'GET') return json(res, 200, { key: (await pushKeys()).publicKey });
        if (req.headers.origin !== origin || req.headers['content-type'] !== 'application/json') throw new RequestError(403, "Use this app from its paired page.");
        let body;
        try { body = JSON.parse(await readBody(req, 4096)); } catch { throw new RequestError(400, "Invalid notification subscription."); }
        if (body?.subscription !== null && !validSubscription(body?.subscription)) throw new RequestError(400, "This browser's notification service is not supported.");
        const device = (await phone.authorize(req.headers.cookie)).id;
        await phone.setPush(device, body.subscription && { endpoint: body.subscription.endpoint, keys: { p256dh: body.subscription.keys.p256dh, auth: body.subscription.keys.auth } });
        return json(res, 200, { notifications: body.subscription !== null });
      }
      if (req.method === 'GET' && req.url === '/api/notification-profile') return json(res, 200, { profile });
      const eventPath = /^\/events\/([a-zA-Z0-9][a-zA-Z0-9_-]{0,95})$/.exec(url.pathname);
      if (req.method === 'POST' && eventPath) {
        if (closing || url.search || req.headers.origin || req.headers['sec-fetch-site']) throw new RequestError(403, 'Event endpoints require a signed service request.');
        try { return json(res, 202, await hooks.deliver(eventPath[1], req.headers, await readBody(req, 18000))); }
        catch { throw new RequestError(409, 'Event authentication or task agreement was rejected; nothing was confirmed queued.'); }
      }
      if (req.method === "GET" && url.pathname === "/artifact") {
        const runtime = await readFile(new URL("./artifact-runtime.js", import.meta.url), "utf8");
        res.writeHead(200, { ...headers, "Content-Type": "text/html; charset=utf-8",
          "Content-Security-Policy": "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'",
        });
        return res.end('<!doctype html><meta charset="utf-8"><script>' + runtime + '</script>');
      }
      if (req.method === "GET" && /^\/vendor\/[a-zA-Z0-9-]+\.mjs$/.test(req.url)) {
        const data = await readFile(new URL("./.build/" + req.url.slice(8), import.meta.url));
        res.writeHead(200, { ...headers, "Content-Type": "text/javascript; charset=utf-8" });
        return res.end(data);
      }
      // The noid as the app's icons once a page has drawn them
      // (avatar-settings.mjs); the bundled icons until then.
      if (req.method === "GET" && ["/icon-192.png", "/icon-512.png", "/favicon.png", "/favicon.ico"].includes(url.pathname)) {
        const size = url.pathname === "/icon-512.png" ? 512 : url.pathname === "/icon-192.png" ? 192 : 32;
        const data = await avatar.iconBytes(size) ?? await readFile(new URL("./public/" + (size === 512 ? "icon-512.png" : "icon-192.png"), import.meta.url));
        res.writeHead(200, { ...headers, "Content-Type": "image/png", "Cache-Control": "no-cache" });
        return res.end(data);
      }
      if (req.method === "GET" && url.pathname === "/manifest.webmanifest") {
        const version = avatar.icon().version;
        const manifest = JSON.parse(await readFile(new URL("./public/manifest.webmanifest", import.meta.url), "utf8"));
        if (version) for (const entry of manifest.icons) entry.src += "?v=" + version;
        res.writeHead(200, { ...headers, "Content-Type": "application/manifest+json", "Cache-Control": "no-cache" });
        return res.end(JSON.stringify(manifest));
      }
      const asset = assets.get(url.pathname);
      if (req.method === "GET" && asset) {
        const [name, type] = asset;
        const data = await readFile(new URL("./public/" + name, import.meta.url));
        res.writeHead(200, { ...headers, "Content-Type": type });
        return res.end(data);
      }
      if (closing || url.origin !== origin || req.headers["sec-fetch-site"] && req.headers["sec-fetch-site"] !== "same-origin" ||
          req.headers.origin && req.headers.origin !== origin ||
          req.method === "POST" && req.headers.origin !== origin) {
        throw new RequestError(403, "Use this app from its local browser page.");
      }
      if (!remote && req.url === '/api/browser-panel') return await linkRequest(req, res, false);
      const imagePath = /^\/api\/followup-image\/([0-9a-f]{64})$/.exec(url.pathname);
      if (req.method === 'GET' && imagePath) {
        const image = await images.read(imagePath[1]);
        if (!image) throw new RequestError(404, 'This picture is not available.');
        res.writeHead(200, { ...headers, 'Content-Type': image.type, 'Cache-Control': 'private, max-age=86400', 'Content-Security-Policy': "default-src 'none'; sandbox" });
        return res.end(image.data);
      }
      // Local only: the phone never receives this computer's logs.
      if (!remote && req.method === "GET" && url.pathname === "/api/diagnostics") {
        const text = await host.diagnostics();
        const name = "noids-diagnostics-" + new Date().toISOString().slice(0, 19).replaceAll(":", "-") + ".txt";
        res.writeHead(200, { ...headers, "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store", "Content-Disposition": "attachment; filename=" + name });
        return res.end(text);
      }
      if (req.method === "GET" && url.pathname === "/api/events" && (url.search === '' || url.search === '?changes=1')) {
        if (streams.size >= 8) throw new RequestError(429, "Too many browser tabs are connected.");
        res.writeHead(200, { ...headers, "Content-Type": "text/event-stream", "Connection": "keep-alive" });
        const value = projection(host, corrections, raised, avatar), version = ++frameVersion;
        res.write(fullFrame(value, version));
        if (url.search === '?changes=1') { res.changes = true; res.base = decompose(value); res.base.version = version; }
        // Coming back to the app is when follow-ups are worth raising.
        if (followupsReadable()) void raised.refresh();
        streams.add(res);
        if (!remote) localStreams.add(res);
        res.on("close", () => streams.delete(res));
        return;
      }
      if (req.method === "POST" && url.pathname === "/api/voice") {
        if (req.headers["content-type"] !== "application/json") throw new RequestError(415, "Use JSON for voice controls.");
        let body;
        try { body = JSON.parse(await readBody(req, 4096)); }
        catch (error) { if (error.status) throw error; throw new RequestError(400, "Invalid voice request."); }
        if (!body || typeof body !== "object" || Array.isArray(body)) throw new RequestError(400, "Choose a voice action.");
        return json(res, 200, await voice.action(body));
      }
      if (req.method === "POST" && url.pathname === "/api/voice/audio") {
        if (req.headers["content-type"] !== "audio/wav") throw new RequestError(415, "Record PCM WAV audio.");
        const bytes = await readBody(req, MAX_AUDIO_BYTES);
        const controller = new AbortController();
        const disconnected = () => { if (!res.writableEnded) controller.abort(); };
        res.on("close", disconnected);
        try { return json(res, 200, await voice.transcribe(url.searchParams.get("grant"), bytes, "audio/wav", controller.signal, url.searchParams.get("preview") === "1")); }
        finally { res.off("close", disconnected); }
      }
      if (req.method === "POST" && url.pathname === "/api/voice/speech") {
        if (req.headers["content-type"] !== "application/json") throw new RequestError(415, "Use JSON for voice playback.");
        let body;
        try { body = JSON.parse(await readBody(req, 4096)); }
        catch (error) { if (error.status) throw error; throw new RequestError(400, "Invalid voice playback request."); }
        requireContext(body?.context);
        const controller = new AbortController();
        res.on('close', () => { if (!res.writableEnded) controller.abort(); });
        const snapshot = projection(host, corrections);
        const audio = await voice.speak(body, { ...snapshot.state, tasks: snapshot.tasks }, controller.signal);
        res.writeHead(200, { ...headers, 'Content-Type': 'application/octet-stream' });
        let bytes = 0;
        const bounded = audio.pipeThrough(new TransformStream({ transform(chunk, stream) {
          bytes += chunk.byteLength;
          if (bytes > 8 * 1024 * 1024) throw new Error('The speech stream exceeded its size limit.');
          stream.enqueue(chunk);
        } }));
        try { await pipeline(Readable.fromWeb(bounded), res, { signal: controller.signal }); }
        catch { res.destroy(); }
        return;
      }
      if (req.method === "POST" && req.url === "/api/action") {
        if (req.headers["content-type"] !== "application/json") throw new RequestError(415, "Use JSON for browser actions.");
        let body;
        try { body = JSON.parse(await readBody(req, 256 * 1024)); }
        catch (error) { if (error.status) throw error; throw new RequestError(400, "Invalid JSON."); }
        if (remote && laptopOnly.has(body?.op)) throw new RequestError(403, "Change this on your laptop.");
        if (body?.op === 'send' && remote !== askedOnPhone) { askedOnPhone = remote; await raised.reshow(); }
        // Network probes are read-only and must not delay composer or task actions.
        const result = ['technical-activity', 'local-app-status', 'agent-changes'].includes(body?.op)
          ? await action(body)
          : await serialized(() => action(body));
        if (body.op === "download") {
          res.writeHead(200, { ...headers, "Content-Type": "application/octet-stream",
            "Content-Disposition": "attachment; filename*=UTF-8''" + encodeURIComponent(result.name).replaceAll("'", "%27") });
          return res.end(result.bytes);
        }
        return json(res, 200, result);
      }
      if (req.method === "POST" && url.pathname === "/api/avatar-icon") {
        let body;
        try { body = JSON.parse(await readBody(req, 2 * 1024 * 1024)); } catch { throw new RequestError(400, "The icon images were not valid."); }
        let result;
        try { result = await avatar.setIcons(body?.for, body?.icons); }
        catch (error) { if (error.status) throw new RequestError(error.status, error.message); throw error; }
        broadcast();
        return json(res, 200, result);
      }
      if (req.method === "POST" && url.pathname === "/api/attachment") {
        if (req.headers["content-type"] !== "application/octet-stream") throw new RequestError(415, "Choose a file from your device.");
        const context = url.searchParams.get("context"), name = url.searchParams.get("name") || "";
        const captured = url.searchParams.get("capture") === "1";
        requireContext(context);
        if (corrections.current()) throw new RequestError(409, 'Corrections use text only. Cancel the correction to attach files to your ordinary draft.');
        const bytes = await readBody(req, attachmentLimit(name));
        const result = await serialized(async () => {
          requireContext(context);
          if (captured && !(await host.drafts.request({ action: "list" })).enabled) {
            throw new RequestError(409, 'Enable unsent draft retention before capturing from another app.');
          }
          const saved = await draft();
          if (saved.correction) throw new RequestError(409, 'The composer changed to a correction draft. No attachment was added.');
          if (saved.uploads.length >= uploadLimits.count || saved.uploads.reduce((total, file) => total + file.size, bytes.length) > uploadLimits.total) {
            throw new RequestError(413, "The draft holds up to 12 files and 16 MiB in total.");
          }
          const imported = await host.importFileBytes(name, bytes, context);
          return saveDraft({ ...saved, uploads: [...saved.uploads, imported] }, captured);
        });
        if (captured) {
          const frame = 'event: capture\ndata: ' + JSON.stringify(context) + '\n\n';
          for (const stream of streams) if (stream.writableLength < 1024 * 1024) stream.write(frame);
        }
        return json(res, 200, result);
      }
      throw new RequestError(404, "This page does not exist.");
    } catch (error) {
      if (res.destroyed) return;
      if (res.headersSent) { res.end(); return; }
      json(res, error.status || (error.code ? 503 : 400), { error: error.code ? "The local host could not complete this action." : error.message });
    }
  };
  const server = createServer(handler(false));
  server.requestTimeout = 30000;
  server.headersTimeout = 10000;
  try {
    await host.start();
    profile = await notificationProfile(host.backendStateRoot);
    await new Promise((resolve, reject) => {
      server.once("error", reject);
      server.listen(port, "127.0.0.1", resolve);
    });
    try { await syncPhoneListener(); }
    catch (error) { console.error('Phone access could not start: ' + (error.code === 'EADDRINUSE' ? 'its port is in use.' : error.message)); }
    if (options.notifications) {
      try {
        notificationRegistration = await registerNotificationHost(host, server.address(), profile, options.notifications.launch);
        broadcast();
      } catch {
        console.error('Could not register the local web host for desktop notifications.');
      }
    }
  } catch (error) {
    await link.close();
    voice.close();
    await host.close().catch(() => {});
    throw error;
  }
  return {
    url: "http://127.0.0.1:" + server.address().port,
    get phoneUrl() { return phoneServer ? "http://127.0.0.1:" + phoneServer.address().port : undefined; },
    get backendProcessId() { return host.backend?.closed ? undefined : host.backend?.processId; },
    async close() {
      closing = true;
      host.closing();
      link.closing();
      // keep the port until the last in-flight update has a saved cursor.
      await phoneOutbox?.stop();
      voice.close();
      host.off("change", broadcast);
      clearInterval(ping); clearInterval(followupTimer); clearInterval(basketTimer); lookWatch?.close(); clearTimeout(lookTimer); clearTimeout(frameTimer);
      const finished = new Promise(resolve => server.close(resolve));
      if (phoneServer) { phoneServer.closeAllConnections?.(); await new Promise(resolve => phoneServer.close(resolve)); }
      for (const stream of streams) stream.end();
      // An open page can hold its connection for a long time.
      const grace = setTimeout(() => server.closeAllConnections?.(), 2000);
      await finished;
      clearTimeout(grace);
      await tail;
      try { await host.close(); } finally { await link.close(); }
    },
  };
}
