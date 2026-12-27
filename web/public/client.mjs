import { titleNoid } from './page-noids.mjs';
import { taskNoid } from './task-identity.mjs';
import { panelNodes } from './panel-view.mjs';
import { sourceChips } from './source-chips.mjs';
import { focusPath, restoreFocus } from './transcript-focus.mjs';
import { providerSetup } from './provider-setup.mjs';
import { offlineStore, laptopState, savedAt } from './offline.mjs';
import { sendLater, alreadySent, readyToSend, newItem, contextConversation, OUTBOX_LIMIT } from './send-later.mjs';
import { applyPatch } from './frame-patch.mjs';
import { preparePhoto } from './photo-resize.mjs';
import { shareInbox, SHARE_HASH } from './share-inbox.mjs';
import { technicalActivity } from './technical-activity.mjs';
import { taskHandoff } from './task-handoff.mjs';
import { voiceInput } from './voice.mjs';
import { responseInteractions, parseQuotedRequest } from "./response-actions.mjs";
import { chatControl } from './chat-controls.mjs';
import { brandIcon, modelSource, setBrandIcon, providerBrand } from './brands.mjs';
import { animateSurfaceHeight, pullToClose, viewTransition } from './surface-motion.mjs';
import { sendFlight } from './send-flight.mjs';
import { displayCanvasRevision, element, prose, turn } from "./text.mjs";
import { answerContextRun } from './answer-context.mjs';
import { activityView } from "./activity.mjs";
import { memoryLook, memoryPane } from "./memory.mjs";
import { taskConversations, composerProgress, composerTask, workingNoids } from "./task-inspector.mjs";
import { scheduledPane } from './scheduled.mjs';
import { sidebar } from './sidebar.mjs';
import { pluginScreens } from './plugin-screens.mjs';
import { applyWindowLook } from './window-look.mjs';
import { shineOnCopy } from './copy-shine.mjs';
shineOnCopy();
import { reviewQueue } from './review-queue.mjs';
import { queuePanel } from './queue-panel.mjs';
import { introduction } from './introduction.mjs';
import { changedFiles, lastExchange, transcriptItems } from './transcript.mjs';
import { updateCard, quietCard } from './update-card.mjs';
import { drawQuestions } from './choices.mjs';
import { followupCard, askText, followupCorrection } from './followup-card.mjs';
import { merge3, changed } from './draft-merge.mjs';
import { noidAvatar } from './noid-avatar.mjs';
import { fileReferences } from './file-references.mjs';
import { browserSharing } from './browser-sharing.mjs';
import { skillAnswer, skillQuestion } from './browser-activity.mjs';
import { localBrowser } from './local-browser.mjs';
import { agentEditFollower } from './agent-activity.mjs';
import {contextMeter} from './context-meter.mjs';
import { modelPicker } from './model-picker.mjs';
import { modelsView } from './models-view.mjs';
import { secureStoreView } from './secure-store.mjs';
import { resetView, untilRestarted } from './reset-view.mjs';
let modelDashboard;
import { settingsView, devicesView } from './views.mjs';
import { liveEvents } from './live-events.mjs';
import { eventEndpoint } from './event-hooks.mjs';
import { transcriptFind } from './find.mjs';
import { readingPosition } from './reading.mjs';
import { reactionFor, reactionChip, reactionPreference, showReaction } from './reactions.mjs';
import { taskDetailView } from './task-details.mjs';
import { workspaceView } from './workspace.mjs';
import { streamingResponse } from './streaming.mjs';
import { inlineApproval, describeResult, currentPlan, planReview, planQuestions, correctionText } from './reviews.mjs';
import { icon, setIcon } from "./icons.mjs";
import { richComposer } from '/vendor/composer-entry.mjs';
import { composerAction } from './composer-action.mjs';
import { nextMessage } from './next-message.mjs';
import { savedWords } from './saved-words.mjs';
import { fileMentions } from './file-mentions.mjs';
import { pastPrompts, promptHistory } from './prompt-history.mjs';
import { attachmentCard, downloadBlob, pastedFiles } from "./attachments.mjs";
import { attachmentEditor } from './attachment-editor.mjs';

const $ = id => document.getElementById(id);
const input = $("message"), dialog = $("detail"), detail = $("detail-body");
const composer = richComposer(input);
const messageHint = () => { input.placeholder = nextHint.text() || (snapshot?.state?.primary !== false ? 'Message something…' : 'Reply about this task…'); composer.update(); };
const nextHint = nextMessage({ input, box: composer.view.dom, shown: () => messageHint(), ask: async (context, reply) => (await call({ op: 'suggest-next', context, reply })).text });
export const composerCaret = () => composer.caret();
const side = sidebar({ menu: $('history'), toggle: $('history-toggle') });
animateSurfaceHeight(dialog); pullToClose(dialog, dialog.querySelector('.modal-head'), () => $('close-detail').click());
const detailMotion = viewTransition(detail), titleMotion = viewTransition($('detail-title'));
const chatMotion = viewTransition(document.querySelector('.paper'));
// The typed text flies from the box into its bubble (send-flight.mjs).
const flight = sendFlight({ input: $('message'), transcript: $('transcript') });
dialog.addEventListener('beforetoggle', event => {
  if (event.target === dialog && event.newState === 'closed') { detailMotion.cancel(); titleMotion.cancel(); }
});
const storage = "hot-cross-buns.web.v1";
// A paired phone, not the laptop's own page (which uses loopback).
const onPhone = !['127.0.0.1', 'localhost', '[::1]'].includes(location.hostname);
const later = sendLater({ idb: onPhone ? globalThis.indexedDB : undefined });
let waitingItems = [], delivering = false, waitingKey, lastDeliveryKey = '';
let snapshot = {}, draft, pending, revision = 0, saveTimer, busy = false, online = false, issue = "";
let transcriptKey = "", streamingText = "", panelKey = "", workKey = "", panelMode = false;
let draftLoad = 0, saveTail = Promise.resolve(), detailGeneration = 0;
// draftLoading: the chat whose draft is loading. A second request for the
// same chat while it loads (a chat switch can arrive as two state frames)
// waits for that load instead of clearing the box under someone typing.
// draftReady settles when the draft load in progress has been shown.
let draftLoading, draftReady = Promise.resolve(), composerRefocus = false;
const history = promptHistory(input, {
  prompts: () => pastPrompts(snapshot.state || {}).map(text => parseQuotedRequest(text)?.text ?? text),
  enabled: () => !!draft && draft.context === snapshot.context && !pending && !busy && !draft.correction,
  show: place => {
    const label = $('history-place');
    label.hidden = !place;
    label.textContent = place ? `History ${place.position}/${place.total}` : '';
  },
});
const mentions = fileMentions(input, {
  browse:()=>void execute(()=>navigate('/folders')),
  parent: $('composer'), context:()=>snapshot.context,
  enabled:()=>!dialog.open && !!draft && draft.context===snapshot.context && !input.disabled && !input.readOnly && !pending && !busy && !draft.correction,
  search:query=>call({op:'mention-search',context:snapshot.context,query}),
  select:(item,query)=>execute(async()=>{
    if(query.context!==snapshot.context || input.value.slice(query.from,query.to)!=='@'+query.query || input.selectionStart!==query.to) return;
    await flush();
    const next=await call({op:'mention-attach',context:query.context,id:item.id});
    if(snapshot.context!==query.context)return;
    const text='@'+(/\s/.test(next.mentionPath)?JSON.stringify(next.mentionPath):next.mentionPath)+' ';
    showDraft(next);input.setRangeText(text,query.from,query.to,'end');input.dispatchEvent(new Event('input',{bubbles:true}));input.focus();
  }),
});
let previewContext;
const previewCache = new Map();
const correctionBar = element('div', undefined, 'correction-context'); correctionBar.hidden = true;
document.querySelector('#composer').prepend(correctionBar);
const draftTextKey = value => ':text:' + value?.context + (value?.correction ? ':correction:' + value.correction.id : '');
const taskReplyBar=element('div',undefined,'composer-quote');taskReplyBar.hidden=true;document.querySelector('#composer').prepend(taskReplyBar);
const interaction= responseInteractions({transcript:$('transcript'),
 reply:ref=>respondTo(ref,'reply'), quote:(ref,text)=>respondTo(ref,'quote',text),
 react:async(ref,emoji)=>{if(pending)throw new Error('Resolve the pending message before reacting.');await flush();await call({op:'reaction',context:ref.context,id:ref.id,digest:ref.digest,emoji,requestId:crypto.randomUUID()});},
});
async function respondTo(ref,action,text){
  let focusContext;
  const quotePosition = action === 'quote' ? input.selectionEnd : 0;
  await execute(async()=>{
    if(pending)throw new Error('Resolve the pending message before adding a quote.');
    await flush();
    const next=await call({op:'response',action,context:ref.context,id:ref.id,digest:ref.digest,draftText:input.value,quotePosition,...(text!==undefined?{text}:{})});
    if(next.context===snapshot.context){
      showDraft(next);
      window.getSelection()?.removeAllRanges();
      input.setSelectionRange(quotePosition, quotePosition);
      focusContext=next.context;
    }
  });
  if(focusContext===snapshot.context&&!input.disabled)input.focus();
}
function quotedTurn(text,name){const parsed=parseQuotedRequest(text);const oldReaction=parsed?.text.match(/^Reacted with (👍|❤️|😂|😮|😢|🎉)\. Respond naturally to my reaction in this context\./);if(oldReaction)return turn(oldReaction[1],true,name);const article=turn(parsed?.text??text,true,name);if(parsed){const quote=element('blockquote',parsed.quote.text,'message-quote');quote.prepend(element('small',parsed.quote.role === 'user' ? 'In reply to you' : 'In reply to Bag of Noids'));article.prepend(quote);}return article;}
const reading = readingPosition({ transcript: $('transcript'), streaming: $('streaming') });
// On touch screens a tap on a message shows its copy, reply and react tools.
$('transcript').addEventListener('click', event => {
  if (!window.matchMedia?.('(hover: none)').matches || event.target.closest('button, a, input, textarea, select, summary, .response-tools')) return;
  const turn = event.target.closest('.turn');
  for (const open of $('transcript').querySelectorAll('.turn.tools-open')) if (open !== turn) open.classList.remove('tools-open');
  turn?.classList.toggle('tools-open');
});
document.querySelector('.composer-wrap').prepend(reading.element);
export const find = transcriptFind({ transcript: $('transcript'), revealed: reading.moved });
let reactionMode = reactionPreference();
function setReactionMode(mode) {
  reactionMode = reactionPreference(mode);
  transcriptKey = '';
  renderTranscript(snapshot.state || {});
}
const browser = localBrowser({ inspect: url => call({ op: 'local-app-status', url }), onDismiss: () => edits.dismiss() }); document.body.append(browser.element);
const filePreviews = fileReferences({ request: body => call({ op: 'file-preview', ...body }), pane: browser });
const requestEdits = (context, body) => call({ op: 'agent-changes', context, ...body });
const edits = agentEditFollower({
  request: requestEdits,
  blocked: () => dialog.open,
  open: (context, operation) => browser.openEdits({ context, operation, automatic: true, request: body => requestEdits(context, body) }),
});
function prepareSidepane() { if (dialog.open) dialog.close(); showHistory(false); }
document.addEventListener('local-file-preview-open', prepareSidepane);
document.addEventListener('terminal-preview-open', prepareSidepane);
document.addEventListener('open-local-app', event => browser.open(event.detail.url, event.detail.trigger));
const contextUsage = contextMeter($("context-meter"));
const detailFiles = new MutationObserver(() => filePreviews.decorate(detail, detail.dataset.fileRun));
detailFiles.observe(detail, { childList: true, subtree: true });
const models = modelPicker({select: async (action, state) => {
  if (pending || snapshot.context !== state.context) throw new Error('Resolve the current message before changing models or effort.');
  await flush();
  await frame({type:'composer',composer:{id:state.composer.id,request_id:crypto.randomUUID(),...action}}, state.context);
}, providers: () => void execute(showProviderSetup), review: () => void execute(() => showModels('orchestrator'))});
document.body.append(models.element);
$("attach").replaceChildren(icon("plus"));
$("send").replaceChildren(icon("send"));
$("model-picker").append(icon("chevron"));
const approvalReview = inlineApproval({
  choose: (review, context, approved, permissionChoice) => void execute(async () => {
    await call({ op: 'approve', context, id: review.id, approved, ...(permissionChoice ? {permission_choice:permissionChoice} : {}) });
    if (approved && review.scheduling) scheduleChanged = context;
  }),
  correct: (review, context) => void execute(() => beginCorrection({ kind: 'action', review: review.id }, context)),
});
const skillOffer = skillQuestion((id, approved) => {
  const context = snapshot.context;
  return execute(() => call({ op: 'approve', id, context, approved }));
});
$('streaming').after(skillOffer.root);
let skillReplyTo;
$('composer').addEventListener('beforeinput', event => {
  if (event.isTrusted && event.target.closest('.rich-composer')) {
    skillReplyTo = snapshot.state?.approval?.skill ? snapshot.state.approval.id : undefined;
  }
}, true);
let noticeReview;
const reviews = reviewQueue({
  request: body => call({ op: 'review-queue', ...body }),
  // the end of the answer stays in view when its card appears under it.
  changed: () => { reading.before(snapshot.state?.conversation_id || snapshot.context); updateComposerProgress(); reading.after(); },
});
const progress = composerProgress({ approval: approvalReview.element, proposals: reviews.element, openChat: id => openTaskConversation(id), openFailure: task => {
  if (!task.dialogue_id) { void execute(() => showTaskDetails(task.id)); return; }
  const issue = $('dialogue-issue-' + task.dialogue_id);
  issue?.scrollIntoView({ block: 'center' });
  issue?.focus({ preventScroll: true });
} });
document.querySelector('.composer-wrap').prepend(progress.element);
// Messages waiting behind the running reply sit directly above the message box.
const queued = queuePanel({ act: (item, action, extra) => action === 'resume' && item.needs === 'browser' && sharing ? sharing.resume(item) : frame({ type: 'queue', queue: { id: item.id, request_id: crypto.randomUUID(), action, ...extra } }) });
$('composer').before(queued.element);
const inspector = technicalActivity({ request: () => call({ op: 'technical-activity' }), openChat: openTaskConversation,
  openOutput: (task, trigger) => browser.openTerminal(task, { context: snapshot.context, trigger }),
  openServer: (url, trigger) => browser.open(url, trigger),
  openChanges: openAgentChanges,
});
function openAgentChanges(trigger) {
  const context = snapshot.context;
  browser.openActivity({ context, trigger, request: body => requestEdits(context, { children: true, ...body }) });
}
document.querySelector('.top-actions').prepend(inspector.trigger);
document.body.append(inspector.element);
const agents = taskConversations({ request: body => call({ op: 'chats', ...body }), openChat: openTaskConversation,
  openSelection: async body => { await flush(); await call({ op: 'open-chat', ...body }); },
});
inspector.trigger.before(agents.trigger);
document.body.append(agents.element);
let scheduleChanged;
const scheduled = scheduledPane({ request: body => call({ op: 'scheduled', ...body }),
  background: () => execute(() => backendRoute('/recovery')),
  skill: task => void execute(() => backendRoute('/routines ' + task.skill_id)),
  events: task => void execute(async () => {const context=snapshot.context;const pane=eventEndpoint({id:task.id,request:body=>call({op:'event-hooks',context,...body})});openDetail('Event endpoint',pane.element);await pane.load();}) });
document.querySelector('.top-actions').prepend(scheduled.trigger);
document.body.append(scheduled.element);
// Pages and buttons from plugins (plugin-screens.mjs).
const plugins = pluginScreens({ request: body => call({ op: 'plugins', ...body }), openDetail,
  menu: document.querySelector('#history .history-settings'), composer: document.querySelector('#composer .compose-actions'),
  closeMenu: () => showHistory(false), look: settings => applyWindowLook(settings), readDraft: () => input.value,
  writeDraft: text => {
    if (input.disabled || input.readOnly || !draft || draft.context !== snapshot.context || pending) return false;
    input.value = text; input.dispatchEvent(new Event('input', { bubbles: true })); input.focus();
    return true;
  },
  changed: () => renderTranscript(snapshot.state || {}) });
document.querySelector('.composer-wrap').prepend(plugins.notice);
const intro=introduction({request:body=>call({op:'introduction',...body}),failed:error=>console.error('Could not start the introduction:',error.message)});
const voice = voiceInput({
  voiceKey: body => call({ op: 'voice-key', ...body, context: snapshot.context }),
  whisperInstall: action => call({ op: 'whisper-install', action, context: snapshot.context }),
  closeSettings: () => dialog.close(),
  previewDraft: text => composer.preview(text),
  focusDraft: () => input.focus(),
  getDraft: () => ({ context: snapshot.context, text: input.value, files: draft?.uploads?.length || 0,
    attachments: JSON.stringify(draft?.uploads?.map(file => file.id) || []), quoted: draft?.response_quote?.id,
    correction: draft?.correction?.id, messages: snapshot.state?.messages, running: snapshot.state?.running || snapshot.state?.working }),
  append: async (text, context) => {
    if (context !== snapshot.context || draft?.context !== context || pending || input.disabled) throw new Error('The draft changed. Return to this chat before recording again.');
    const next = [input.value.trimEnd(), text.trim()].filter(Boolean).join('\n');
    if (new TextEncoder().encode(next).length > 128 * 1024) throw new Error('The transcript exceeds the draft limit. Try a shorter recording.');
    input.value = next;
    input.setSelectionRange(next.length, next.length);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  },
  submit: async context => {
    if (context !== snapshot.context || busy || pending) throw new Error('Review the voice transcript in the composer before sending.');
    busy = true; controls();
    try { await submitMessage(); }
    finally { busy = false; controls(); status(); }
  },
});
document.querySelector('#send').before(voice.trigger);
document.querySelector('.compose-actions').before(voice.bar);

function updateComposerProgress() {
  const state = snapshot.state || {};
  const connected = online && snapshot.connection === 'connected' && !snapshot.switching;
  const lead = state.approval?.skill ? undefined : composerTask(snapshot.tasks || [], state);
  progress.update(lead, { connected, context: connected ? snapshot.context : undefined, team: workingNoids(snapshot.tasks || [], snapshot.agents || [], lead, state) });
}

function renderProgress() {
  const state = snapshot.state;
  const context = online && snapshot.connection === 'connected' && !snapshot.switching ? snapshot.context : undefined;
  const review = context ? state?.approval : undefined;
  skillOffer.update(review?.skill ? { ...review.skill, id: review.id } : undefined);
  approvalReview.update(review?.skill ? undefined : review, context);
  updateComposerProgress();
  revealNoticeReview();
  inspector.update(snapshot.agents, { connected: !!context, context });
  browser.updateTerminals(snapshot.agents, { connected: online, context: snapshot.context });
  const working = state?.running || state?.working || state?.dialogueActive ||
    snapshot.tasks?.some(task => task.active && task.parent === state?.conversation_id);
  edits.observe(context, working);
  agents.update(snapshot.tasks || [], { connected: online, context: snapshot.context, current: snapshot.state?.conversation_id, primary: snapshot.state?.primary_conversation_id, activity: snapshot.activity });
  scheduled.update(snapshot.scheduled);
  // shown once the change is made, so the list never opens on the old state.
  if (scheduleChanged && snapshot.state && !snapshot.state.running && !snapshot.state.approval) { if (scheduleChanged === snapshot.context) scheduled.open(); scheduleChanged = undefined; }
}

function restore(key) {
  try { return JSON.parse(sessionStorage.getItem(storage + key)); }
  catch { return null; }
}
function remember(key, value) {
  try { if (value) sessionStorage.setItem(storage + key, JSON.stringify(value)); else sessionStorage.removeItem(storage + key); }
  catch { issue = "This browser could not save the draft for reload."; }
}
function status() {
  $("status").textContent = issue || (!online && offlineAt ? `Your laptop is asleep or offline. Showing what was saved at ${savedAt(offlineAt)}. Messages you write wait here and send when it wakes.` :
    !online ? "Connecting to local host…" :
    snapshot.connection === "reconnecting" ? "Reconnecting to your work…" :
    snapshot.connection === "disconnected" ? "The local host disconnected." : snapshot.issue || "");
}
function button(label, action, className = "quiet") {
  const node = element("button", label, className);
  node.type = "button";
  node.addEventListener("click", action);
  return node;
}
function controls() {
 contextUsage.update(snapshot);
  const state = snapshot.state;
  const enabled = online && snapshot.connection === "connected" && !snapshot.switching && !busy;
  approvalReview.setEnabled(enabled);
  $('back-to-chat').hidden = !state?.conversation_id || !!state.primary;
  $('back-to-chat').disabled = !enabled;
  // While this chat's draft loads the box stays editable: typing then is kept
  // and saved when the draft arrives (see loadDraft).
  const loadingHere = !draft && !!snapshot.context && draftLoading === snapshot.context;
  const writing = enabled && (draft?.context === snapshot.context || loadingHere) && !state?.panel && !state?.external || queueing();
  // Before the first state arrives both are undefined: nothing is pending.
  const waiting = !!pending && pending.context === snapshot.context;
  voice.update({ ...state, tasks: snapshot.tasks, context: snapshot.context, connected: online && snapshot.connection === 'connected' && !snapshot.switching }, writing && !waiting);
  // A box disabled while it has focus drops it, so keystrokes go nowhere.
  // Focus returns when it is enabled again, unless it has moved elsewhere.
  if (!writing && !input.disabled && document.querySelector('.rich-composer')?.contains(document.activeElement)) composerRefocus = true;
  input.disabled = !writing;
  input.readOnly = waiting;
  composer.update();
  if (writing && composerRefocus) {
    composerRefocus = false;
    if (!document.activeElement || document.activeElement === document.body) input.focus();
  }
  $("attach").disabled = !writing || waiting || !!draft?.correction || queueing();
  $("camera").disabled = $("attach").disabled;
  const correction = snapshot.correction?.id === draft?.correction?.id ? snapshot.correction : draft?.correction;
  const action = composerAction(snapshot, { text: input.value, files: draft?.uploads || [], pending: waiting, correction: !!correction });
  $("send").dataset.action = action.action;
  setIcon($("send"), action.icon);
  $("send").disabled = !writing || action.disabled || action.action === 'send' && !waiting && (!!correction?.issue || !input.value.trim() && !draft?.uploads.length);
  $("send").setAttribute("aria-label", action.label);
  // Waiting phone messages go as soon as the chat is ready (for example once
  // its draft has loaded after reconnecting).
  const deliveryKey = waitingItems.length && !queueing() ? JSON.stringify([snapshot.context, draft?.context, !!draft?.text, !!pending, online, snapshot.connection, snapshot.switching, busy, waitingItems.map(item => item.state)]) : '';
  if (deliveryKey && deliveryKey !== lastDeliveryKey && !delivering) queueMicrotask(() => void deliverWaiting());
  lastDeliveryKey = deliveryKey;
  if (queueing()) {
    $("send").dataset.action = 'send';
    setIcon($("send"), 'send');
    $("send").disabled = !input.value.trim();
    $("send").setAttribute("aria-label", 'Send when your laptop wakes');
  }
  $("send").title = action.label;
  const model = state?.composer?.models?.find(row => row.provider === state.provider && row.model === state.model);
  const auto = !!state?.composer?.auto?.on, modelLabel = auto ? 'Auto' : model?.label || state?.model || "Choose model";
  $("model-label").textContent = modelLabel;
  const source = modelSource({ provider: state?.provider, model: state?.model, label: model?.label });
  setBrandIcon($("model-brand"), auto ? '' : source.brand, auto ? 'sparkles' : source.fallback);
  $("model-picker").setAttribute("aria-label", "Model · " + modelLabel);
  $("model-picker").title = state?.composer?.disabled || state?.composer?.readiness?.issue || modelLabel;
  $("model-picker").disabled = !enabled || !state?.composer || !!state.composer.disabled || !!state?.external;
  const effort = state?.composer?.effort || 'standard';
  $("effort").textContent = effort[0].toUpperCase() + effort.slice(1);
  $("effort").hidden = auto; // Auto sets it per message
  $("effort").disabled = !enabled || !state?.composer || !!state.composer.disabled || !!state?.external || waiting;
  $("effort").title = state?.composer?.disabled || "Work budget for future messages in this chat";
  $('plan-mode').hidden = !currentPlan(state);
  $('plan-mode').disabled = !enabled;
  models.update({context:snapshot.context,composer:state?.composer,provider:state?.provider,model:state?.model}, enabled && !waiting && !state?.external);
  if (modelDashboard?.element.isConnected) modelDashboard.update();
  for (const node of document.querySelectorAll(".attachment-remove")) node.disabled = !writing || waiting;
  for (const node of document.querySelectorAll(".attachment-open")) node.disabled = !enabled;
  for (const node of document.querySelectorAll("[data-route], #chat-list button")) node.disabled = !enabled;
  renderCorrection(correction);
}
function renderCorrection(value = draft?.correction) {
  correctionBar.hidden = !value;
  if (!value) { correctionBar.replaceChildren(); return; }
  const cancel = button('Cancel', () => void execute(async () => {
    if (pending?.context === draft?.context) throw new Error('Inspect the unconfirmed submission before cancelling its correction draft.');
    const context = draft.context;
    if (!value.recovered) { await flush(); await call({ op: 'cancel-correction', correction: value.id }); }
    remember(':correction:' + context, null); remember(draftTextKey(draft), null); await loadDraft();
  })); cancel.disabled = !!pending || busy;
  const inspect = button('Inspect proposal', () => void execute(() => showTaskDetails(value.owner)));
  correctionBar.replaceChildren(element('span', value.label), inspect, cancel, element('small', value.issue || 'A correction request only. Nothing is approved or executed.', 'hint'));
}
async function execute(operation) {
  if (busy) return;
  busy = true; issue = ""; controls(); status();
  try { await operation(); }
  catch (error) {
    issue = error.message;
    status();
    if (dialog.open) {
      detail.querySelector("[data-action-error]")?.remove();
      const note = element("p", issue, "issue");
      note.dataset.actionError = "";
      note.setAttribute("role", "alert");
      detail.prepend(note);
    }
  } finally { busy = false; controls(); status(); queueMicrotask(openNotice); }
}
async function call(data, binary = false) {
  let response;
  try {
    response = await fetch("/api/action", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ context: snapshot.context, ...data }),
    });
  } catch { throw new Error("The local host did not respond. Check the conversation before trying again."); }
  if (!response.ok) {
    const error = new Error((await response.json()).error);
    error.status = response.status;
    throw error;
  }
  return binary ? response.blob() : response.json();
}

function showDraft(value) {
  history.reset();
  const contextChanged = draft?.context !== value?.context;
  if(contextChanged) mentions.close();
  draft = value;
  taskReplyBar.replaceChildren();taskReplyBar.hidden=!(value?.reply_to_task_id || value?.reply_to_update_id);
  if (value?.reply_to_update_id) {
    const close = button('', () => changeUpdateReply(value.context, undefined), 'quiet icon-button');
    close.append(icon('x')); close.setAttribute('aria-label', 'Clear update reply');
    taskReplyBar.append(icon('reply'), element('span', 'Replying about this update'), close);
  } else if(value?.reply_to_task_id){const close=button('',()=>void execute(async()=>{if(pending)throw Error('Wait for this message to be confirmed.');await flush();const next=await call({op:'clear-task-reply',context:value.context});if(next.context===snapshot.context)showDraft(next)}),'quiet icon-button');close.append(icon('x'));close.setAttribute('aria-label','Clear task reply');taskReplyBar.append(icon('reply'),button('Replying about this task',()=>void execute(()=>showTaskDetails(value.reply_to_task_id))),close)}
  if (value?.correction) remember(':correction:' + value.context, { ...value.correction, text: value.text });
  // Rewriting the same text would move the caret to the start mid-typing.
  if (input.value !== (value?.text || "")) input.value = value?.text || "";
  if (contextChanged) composer.reset();
  showCitation(value);
  const files = value?.uploads || [];
  $("attachments").hidden = !files.length;
  if (previewContext !== value?.context) { previewCache.clear(); previewContext = value?.context; }
  for (const key of previewCache.keys()) if (!files.some(file => key.startsWith(file.id + ":"))) previewCache.delete(key);
  $("attachments").replaceChildren(...files.map(file => attachmentCard(file, {
    load: () => loadPreview(file, value.context),
    open: event => void execute(() => openAttachment(file, value.context, event.currentTarget)),
    remove: () => void execute(async () => {
      if (pending?.context === value.context) return;
      await flush();
      const next = await call({ op: "remove-file", context: value.context, id: file.id, text: input.value });
      if (snapshot.context === next.context) showDraft(next);
    }),
  })));
  controls();
}

function showCitation(value) {
  const quote = value?.response_quote;
  if (!quote) {
    composer.setCitation(null);
    return;
  }
  const citation = element('span', undefined, 'composer-citation');
  const source = button('', () => void execute(() => {
    const article = [...$('transcript').querySelectorAll('[data-response-id]')].find(node => node.dataset.responseId === quote.id);
    if (!article) throw new Error('Load the earlier response to view the source.');
    reading.moved();
    article.scrollIntoView({ block: 'center', behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' });
    article.classList.add('quoted-source');
    setTimeout(() => article.classList.remove('quoted-source'), 1600);
  }), 'quiet citation-source');
  source.append(icon('quote'), element('span', quote.text));
  source.title = quote.text;
  source.setAttribute('aria-label', 'Show cited message. ' + quote.text.slice(0, 180));
  const close = button('', () => void execute(async () => {
    if (pending) throw new Error('Resolve the pending message before changing the quote.');
    await flush();
    const position = composer.citationPosition() ?? 0;
    const next = await call({ op: 'response', action: 'clear', context: value.context, draftText: input.value });
    if (next.context !== snapshot.context) return;
    showDraft(next);
    input.setSelectionRange(position, position);
    input.focus();
  }), 'quiet icon-button');
  close.append(icon('x'));
  close.setAttribute('aria-label', 'Remove quote');
  close.title = 'Remove quote';
  citation.append(source, close);
  composer.setCitation(citation, quote.position ?? 0);
}

// Live draft sync with other open pages (laptop and phone). `synced` is the
// server's latest version of this chat's draft that this page has merged;
// typing since then is unsent. One save is in flight at a time; changes that
// arrive meanwhile wait for its answer (public/draft-merge.mjs).
const pageId = crypto.randomUUID();
let synced, saving = false, arrived = [];
function syncedFor(context) { return synced?.context === context ? synced : undefined; }
// Replaces the box's text with `next`, changing only what differs so the
// caret and selection keep their place, without counting as local typing.
function applyText(next) {
  if (!draft || next === input.value) return;
  const region = changed(input.value, next);
  input.setRangeText(region.insert, region.start, region.end, 'preserve');
  draft.text = input.value;
  controls();
}
function scheduleSave(delay = 120) {
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => {
    saveTimer = undefined;
    void save().catch(error => { issue = error.message; status(); });
  }, delay);
}
// The server's answer to a save of `sent`: it may hold another page's
// typing too. Merges it with anything typed here since.
function reconcile(sent, result) {
  if (!draft || draft.correction || result?.context !== draft.context || !Number.isInteger(result.version)) return;
  const known = syncedFor(result.context);
  if (known && result.version < known.version) return;
  synced = { context: result.context, version: result.version, text: result.text };
  const next = merge3(sent, input.value, result.text);
  applyText(next);
  if (next !== result.text) scheduleSave();
  else remember(draftTextKey(draft), null);
}
function remoteDraft(value) {
  if (!draft || draft.context !== value?.context || draft.correction || (value.origin && value.origin === pageId)) return;
  if (saving) { arrived.push(value); return; }
  const fields = ['uploads', 'response_quote', 'reply_to_task_id', 'reply_to_update_id'];
  const other = Object.fromEntries(fields.map(name => [name, value[name] ?? (name === 'uploads' ? [] : undefined)]));
  if (value.sent === undefined && fields.some(name => JSON.stringify(draft[name] ?? (name === 'uploads' ? [] : undefined)) !== JSON.stringify(other[name]))) {
    showDraft({ ...draft, ...other, text: input.value });
  }
  const known = syncedFor(value.context);
  if (!Number.isInteger(value.version) || (known && value.version <= known.version)) return;
  const base = known ? known.text : value.text;
  let next;
  if (value.sent !== undefined) {
    // Sent from another page: clear it here, keeping only what was typed
    // here since.
    const mine = changed(base, input.value);
    next = mine ? mine.insert : '';
    if (draft.uploads?.length || draft.response_quote || draft.reply_to_task_id || draft.reply_to_update_id) showDraft({ ...draft, uploads: [], response_quote: undefined, reply_to_task_id: undefined, reply_to_update_id: undefined, text: input.value });
  } else if (typeof value.shared === 'string') {
    // Shared from a phone: add it to what this page holds, as before sync.
    // The saved version also has it, so the next save merges only the rest.
    const before = input.value.replace(/\s+$/, '');
    next = before.endsWith(value.shared) ? input.value : before ? before + '\n\n' + value.shared : value.shared;
  } else next = merge3(base, input.value, value.text);
  synced = { context: value.context, version: value.version, text: value.text };
  applyText(next);
  if (next !== value.text) scheduleSave();
  else remember(draftTextKey(draft), null);
}
// After a reconnect (or the phone coming back online) the page catches up
// with the server's draft, merging it with what was typed meanwhile.
async function resyncDraft() {
  if (!draft || draft.correction || pending || snapshot.connection !== 'connected' || draft.context !== snapshot.context) return;
  try { remoteDraft({ ...await call({ op: 'draft', context: draft.context }), origin: null }); } catch {}
}

function save(value = draft) {
  if (!value) return Promise.resolve();
  if (value.correction?.recovered) return Promise.resolve();
  const live = !value.correction;
  const record = { context: value.context, ...(value.correction ? { correction: value.correction.id } : {}),
    ...(value.response_quote?.position !== undefined ? { quotePosition: value.response_quote.position } : {}) };
  const operation = saveTail.then(async () => {
    // The text and base are read when the save goes out, not when queued.
    record.text = value === draft ? input.value : value.text;
    const base = live ? syncedFor(record.context)?.version : undefined;
    saving = live;
    try {
      const result = await call({ op: "save", ...record, ...(live ? { origin: pageId } : {}), ...(Number.isInteger(base) ? { base } : {}) });
      if (live) reconcile(record.text, result);
      return result;
    } finally {
      saving = false;
      const waiting = arrived; arrived = [];
      for (const value of waiting) remoteDraft(value);
    }
  });
  saveTail = operation.catch(() => {});
  return operation.then(() => {
    if (!value.correction && restore(draftTextKey(value)) === record.text) remember(draftTextKey(value), null);
  });
}
function flush() {
  if (!saveTimer && (typeof restore(draftTextKey(draft)) !== "string" || !draft)) return saveTail;
  clearTimeout(saveTimer); saveTimer = undefined;
  return save();
}
input.addEventListener("input", () => {
  avatar.nudge(.12);
  // Counted even while a draft loads, so the loaded draft never replaces
  // what was typed in the meantime.
  revision++;
  // Text for a waiting message stays on the phone until it is queued.
  if (queueing()) { controls(); return; }
  if (!draft) return;
  draft.text = input.value;
  if (draft.response_quote) draft.response_quote.position = composer.citationPosition() ?? 0;
  remember(draftTextKey(draft), draft.text);
  if (draft.correction) remember(':correction:' + draft.context, { ...draft.correction, text: draft.text });
  // Short batches, so another open page sees the typing within moments.
  scheduleSave(draft.correction ? 220 : 120);
  controls();
});

async function loadDraft() {
  const context = snapshot.context;
  if (!draft && context && draftLoading === context) return;
  const version = revision, request = ++draftLoad;
  showDraft(undefined);
  // While a chat is still opening the server refuses its draft; the update
  // that says it opened loads it.
  if (snapshot.connection !== "connected" || !context || snapshot.switching) return;
  draftLoading = context;
  let loaded;
  draftReady = new Promise(resolve => { loaded = resolve; });
  try {
    const value = await call({ op: "draft", context }).finally(() => { if (request === draftLoad) draftLoading = undefined; });
    if (request !== draftLoad || snapshot.context !== context) return;
    if (Number.isInteger(value.version) && !value.correction) synced = { context, version: value.version, text: value.text };
    if (version !== revision) {
      // Typed while the draft loaded: the typing wins and is saved.
      if (draft || value.correction) return;
      value.text = input.value; showDraft(value); void save().catch(error => { issue = error.message; status(); });
      return;
    }
    const savedCorrection = restore(':correction:' + context);
    if (!value.correction && savedCorrection?.id) {
      value.correction = { ...savedCorrection, recovered: true, issue: 'This host no longer owns the saved correction target. Your text is kept; cancel this draft and inspect the current proposal before requesting a fresh correction.' };
      value.text = savedCorrection.text || ''; value.uploads = [];
    }
    const unsaved = restore(draftTextKey(value));
    if (typeof unsaved === "string") value.text = unsaved;
    showDraft(value);
  } catch (error) { if (request === draftLoad) { issue = error.message; status(); } }
  finally { loaded(); }
}
function acceptMessage(id) {
  if (pending?.id !== id) return;
  const context = pending.context;
  const correction = pending.correction;
  pending = undefined;
  remember(":pending", null);
  // The server cleared the draft; the next save starts it afresh.
  if (synced?.context === context) synced = undefined;
  remember(draftTextKey({ context, ...(correction ? { correction: { id: correction } } : {}) }), null);
  if (correction) { remember(':correction:' + context, null); void loadDraft(); }
  else if (draft?.context === context) showDraft({ ...draft, text: "", uploads: [], response_quote: undefined, reply_to_task_id: undefined, reply_to_update_id: undefined });
}
pending = restore(":pending");
if (pending?.canvas !== undefined) {
  // Keep the saved composer text when upgrading from the old Canvas sender.
  pending = undefined;
  remember(":pending", null);
}

$("composer").addEventListener("submit", event => {
  event.preventDefault();
  const control = snapshot.control?.stop, context = snapshot.context;
  if ($('send').dataset.action === 'stop') {
    if (control) void execute(() => call({ op: 'stop', context, id: control }));
  } else void execute(submitMessage);
});
async function submitMessage({ answer = false } = {}) {
    if (queueing()) return queueMessage();
    if (!draft || draft.context !== snapshot.context) return;
    const review = snapshot.state?.approval;
    if (review?.skill && !pending && !draft.correction && !draft.response_quote && !draft.uploads.length &&
        !draft.reply_to_task_id && !draft.reply_to_update_id && skillAnswer(input.value) !== undefined) {
      if (skillReplyTo !== review.id) throw Error('Answer the current skill question in this chat.');
      const context = snapshot.context, text = input.value;
      await call({ op: 'approve', id: review.id, context, approved: skillAnswer(text) });
      if (context === snapshot.context && input.value === text) {
        input.value = ''; input.dispatchEvent(new Event('input', { bubbles: true }));
      }
      return;
    }
    if (new TextEncoder().encode(input.value).length > 128 * 1024) throw new Error("Shorten the message to 128 KiB before sending.");
    await flush();
    if (pending && pending.context !== draft.context) {
      throw new Error("A message in another conversation is unconfirmed. Return there to review it.");
    }
    if (!pending && draft.response_quote) await call({op:'response',action:'validate',context:draft.context});
    const next = pending || { id: crypto.randomUUID(), context: draft.context, text: input.value, files: draft.uploads.map(file => file.id), ...(!draft.correction ? { preferSteering: true } : {}), ...(draft.correction ? { correction: draft.correction.id } : {}), ...(draft.reply_to_task_id?{reply_to_task_id:draft.reply_to_task_id}:{}), ...(draft.response_quote ? {response_quote:draft.response_quote} : {}) };
    if (!next.text.trim() && !next.files.length) return;
    const state = snapshot.state;
    const control = !pending && !answer && state?.conversation_id && !state.running && !state.working && !state.approval &&
      !next.files.length && !draft.correction && !draft.response_quote && !draft.reply_to_task_id && !draft.reply_to_update_id && chatControl(next.text);
    if (control) {
      delete next.preferSteering;
      try { next.localReply = await applyChatControl(control, next.context); }
      catch (error) { next.localReply = String(error.message || 'The browser control failed.').slice(0, 1000); }
      if (snapshot.context !== next.context) throw new Error('The conversation changed before the control result could be recorded.');
    }
    // With shared tabs ticked, the message goes to the browser task instead.
    if (!pending && !control && !next.files.length && !draft.correction && !draft.response_quote &&
        !draft.reply_to_task_id && !draft.reply_to_update_id && await sharing?.route(next.text)) {
      input.value = ''; input.dispatchEvent(new Event('input', { bubbles: true }));
      reading.latest();
      return;
    }
    pending = next;
    remember(":pending", pending);
    if (!control) flight.launch(next.text);
    try {
      await call({ op: "send", ...next, origin: pageId });
      acceptMessage(next.id);
      // Sending is a request to see the reply, even from an earlier reading position.
      reading.latest();
      if (control?.action === 'focus-composer') {
        requestAnimationFrame(() => { if (snapshot.context === next.context) input.focus(); });
      }
    }
    catch (error) {
      // An explicit backend rejection is shown by the matching admission result.
      // Transport failures retain the original message and ID for a manual retry.
      flight.cancel();
      if (snapshot.state?.uploadResult?.request_id === next.id && snapshot.state.uploadResult.error) {
        pending = undefined; remember(":pending", null);
      }
      throw error;
    }
}

// A tapped answer is sent as a message of its own. A draft already in the box is
// never sent with it: the answer joins the draft instead.
const sentAnswers = new Map(), openAnswers = new Map(), answerLooks = new Map();
// The noids drawn for a question's answers: at once if this page has them, later through show.
function looksFor(source, fresh, show) {
  const kept = answerLooks.get(source);
  if (Array.isArray(kept)) return kept;
  const asked = kept?.fresh || kept && !fresh ? kept : { fresh, noids: call({ op: 'answer-noids', context: snapshot.context, source, fresh }).then(value => value.noids) };
  answerLooks.set(source, asked);
  asked.noids.then(noids => { if (noids.length) { answerLooks.set(source, noids); show(noids); } }, () => { if (answerLooks.get(source) === asked) answerLooks.delete(source); });
}
async function answerQuestion(text, node) {
  const context = snapshot.context, task = node.dataset.taskChat; let went = false;
  if (input.disabled) return false;
  if (task) await replyToTask(task, context);
  await execute(async () => {
    if (pending) throw Error('Wait for your last message to be confirmed.');
    if (context !== snapshot.context || !draft || task && draft.reply_to_task_id !== task) return;
    const empty = !input.value.trim() && !draft.uploads.length && !draft.response_quote && !draft.correction;
    input.setRangeText((input.value.trim() ? '\n\n' : '') + text, input.value.length, input.value.length, 'end');
    input.dispatchEvent(new Event('input', { bubbles: true }));
    if (!empty) { input.focus(); return; }
    await submitMessage({ answer: true }); went = true;
  });
  return went;
}

async function applyChatControl(control, context) {
  const activeTab = browser.editorState();
  switch (control.action) {
    case 'page':
      if (control.route === '/recovery') await showTaskDetails(undefined, 'Recovery');
      else if (control.backend) await backendRoute(control.route);
      else await navigate(control.route);
      return 'Opened ' + control.title + '.';
    case 'effort':
    case 'model': {
      const prefs = snapshot.state?.composer;
      if (!prefs || prefs.disabled) throw new Error(prefs?.disabled || 'Chat model settings are unavailable.');
      const settings = { id: prefs.id, request_id: crypto.randomUUID(), action: control.action };
      let reply;
      if (control.action === 'effort') {
        settings.effort = control.value;
        reply = 'Set work effort to ' + control.value + ' for new messages in this chat.';
      } else {
        const available = prefs.models.filter(row => !row.unavailable && !row.review);
        let choice;
        if (control.local) {
          // Local chat models were removed on 17 December 2026.
          await showModels('orchestrator');
          return 'Local models were removed on 17 December 2026. Choose your coding subscription or an API key in Models.';
        } else {
          const requested = control.value.toLowerCase();
          const choices = available.filter(row => [row.model, row.label, row.provider + '/' + row.model]
            .some(name => name?.toLowerCase() === requested));
          if (choices.length !== 1) throw new Error(choices.length ? 'That model name matches more than one provider. Include the provider name.' : 'Choose an available model from Models.');
          choice = choices[0];
        }
        settings.provider = choice.provider;
        settings.model = choice.model;
        reply = 'Selected ' + (choice.label || choice.model) + ' for new requests.';
      }
      const result = await frame({ type: 'composer', composer: settings }, context);
      if (result.request_id !== settings.request_id) throw new Error('The settings change could not be confirmed.');
      return reply;
    }
    case 'reactions':
      setReactionMode(control.value);
      return 'Set quick acknowledgements to ' + control.value + ' in this browser.';
    case 'transcription':
      return await voice.setTranscription(control.enabled) ? 'Transcription is enabled.' : 'Transcription is off.';
    case 'focus-composer': return 'Focused the composer.';
    case 'open-file': {
      const valid = await filePreviews.openFromChat(control.name, $('transcript'));
      if (!valid) throw new Error('Couldn’t open that file in the editor. Check the selected workspace or retained file reference.');
      return 'Opened ' + valid.name + ' in the editor.';
    }
    case 'close-editor':
      if (!activeTab) return 'The editor is closed.';
      browser.close(true);
      return 'Closed the editor.';
    case 'focus-editor':
      if (!activeTab) throw new Error('Open an editor first.');
      browser.focusEditor();
      return 'Focused the editor.';
    case 'editor-state':
      if (!activeTab) return 'The editor is closed.';
      return [activeTab.title + ' is selected.', activeTab.mode && 'View is ' + activeTab.mode + '.', activeTab.page && 'PDF page ' + activeTab.page + '.',
        activeTab.sheet && 'Sheet ' + activeTab.sheet + '.', 'Preview width is ' + activeTab.width + '%.',
        activeTab.tabs.length > 1 && 'Open tabs: ' + activeTab.tabs.join(', ') + '.'].filter(Boolean).join(' ').slice(0, 1400);
    case 'editor-mode':
      browser.setEditorMode(control.mode);
      return 'Showing ' + (control.mode === 'source' ? 'source' : 'the preview') + '.';
    case 'editor-width':
      browser.setEditorWidth(control.percent);
      return 'Set the preview width to ' + control.percent + '%.';
    case 'select-tab': return 'Selected ' + browser.selectNamedTab(control.name) + '.';
    case 'close-tab':
      if (!activeTab) throw new Error('There’s no open tab.');
      browser.closeTab();
      return 'Closed ' + activeTab.title + '.';
    case 'reload-tab':
      if (!await browser.reloadTab()) throw new Error('There’s no file preview to reload, or the file is unavailable.');
      return 'Reloaded ' + activeTab.title + '.';
    case 'sheet': return browser.selectFilePage(undefined, control.name);
    case 'pdf-page': return browser.selectFilePage(control.page);
    default: throw new Error('That browser control is unavailable.');
  }
}
const phoneKeys = window.matchMedia('(hover: none) and (pointer: coarse)');
input.addEventListener("keydown", event => {
  // a phone keyboard has no Shift+Enter, so there Return starts a new line and the arrow sends.
  if (event.key === "Enter" && !event.metaKey && !event.ctrlKey && phoneKeys.matches) return;
  if (event.key === "Enter" && !event.shiftKey && !event.isComposing && !$("send").disabled && $('send').dataset.action !== 'stop') {
    event.preventDefault();
    if (event.repeat) return;
    $("composer").requestSubmit();
  } else if (event.key === 'Enter' && !event.shiftKey && !event.isComposing && !input.value.trim()) event.preventDefault(); // nothing to send, so no blank line either
});

$("attach").addEventListener("click", () => $("files").click());
// On a touch screen a camera button opens the camera straight away; the
// attach button's picker already offers the photo library. Photos are
// shrunk to fit before upload (photo-resize.mjs).
$("camera").hidden = !matchMedia('(pointer: coarse)').matches;
$("camera").replaceChildren(icon("camera"));
$("camera").addEventListener("click", () => $("camera-input").click());
$("camera-input").addEventListener("change", () => {
  const files = [...$("camera-input").files];
  $("camera-input").value = "";
  void execute(() => attachFiles(files));
});
async function attachFiles(files) {
  if (!files.length || !draft || input.readOnly) return;
  await flush();
  const context = draft.context;
  for (const original of files) {
    // Phone photos are redrawn to fit the image limit (photo-resize.mjs).
    const file = await preparePhoto(original);
    const query = new URLSearchParams({ context, name: file.name });
    const response = await fetch("/api/attachment?" + query, {
      method: "POST", headers: { "Content-Type": "application/octet-stream" }, body: file,
    });
    const value = await response.json();
    if (!response.ok) throw new Error(value.error);
    if (snapshot.context === context) showDraft(value);
  }
}
$("files").addEventListener("change", () => {
  const files = [...$("files").files];
  $("files").value = "";
  void execute(() => attachFiles(files));
});
input.addEventListener("paste", event => {
  if (!event.clipboardData || input.disabled || input.readOnly || busy) return;
  const { files, text } = pastedFiles(event.clipboardData);
  if (!files.length) return;
  event.preventDefault();
  if (text) {
    input.setRangeText(text, input.selectionStart, input.selectionEnd, "end");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  }
  void execute(() => attachFiles(files));
});
$("composer").addEventListener("dragover", event => {
  if (!event.dataTransfer.types.includes("Files") || input.disabled || input.readOnly || busy) return;
  event.preventDefault();
  event.dataTransfer.dropEffect = "copy";
  $("composer").classList.add("drag-over");
});
$("composer").addEventListener("dragleave", event => {
  if (!$("composer").contains(event.relatedTarget)) $("composer").classList.remove("drag-over");
});
$("composer").addEventListener("drop", event => {
  $("composer").classList.remove("drag-over");
  const files = [...event.dataTransfer.files];
  if (!files.length) return;
  event.preventDefault();
  if (!input.disabled && !input.readOnly && !busy) void execute(() => attachFiles(files));
});
function loadPreview(file, context, page = 1) {
  const key = file.id + ":" + page;
  if (!previewCache.has(key)) {
    const load = call({ op: "attachment-preview", context, id: file.id, page }).catch(error => { previewCache.delete(key); throw error; });
    previewCache.set(key, load);
    if (previewCache.size > 24) previewCache.delete(previewCache.keys().next().value);
  }
  return previewCache.get(key);
}
function openAttachment(file, context, trigger) {
  openSelectedFile(file.name, { kind: 'upload', id: file.id }, context, trigger);
}
$("model-picker").addEventListener("click", () => models.open($('model-picker')));

function showHistory(open) {
  const history = $('history');
  if (side.fixed) return; // a sidebar is always there
  if (open === history.matches(':popover-open')) return;
  if (open) history.showPopover(); else history.hidePopover();
}
$('history').addEventListener('toggle', event => {
  if (event.target !== $('history')) return;
  const open = event.newState === 'open';
  $('history-toggle').setAttribute('aria-expanded', String(open));
});
// Pages opened from Settings go back to it, where it was scrolled to.
let fromSettings = false, fromRow = false, turningBack = 0, settingsPlace = 0;
const goBack = run => { turningBack = Date.now(); void execute(run); };
const isTurningBack = () => Date.now() - turningBack < 3000;
function showBack(title, run) {
  const back = $('back-detail'); back.hidden = false; back.title = title;
  back.onclick = () => goBack(run);
}
function openSettings() {
  fromRow = false;
  const from = run => route => { fromSettings = fromRow = true; void execute(() => run(route)); };
  openDetail('Settings', settingsView({ state: snapshot.state,
    // Laptop-only settings are hidden on a paired phone, which reaches the app
    // through its private HTTPS address rather than the loopback one.
    reactionMode, setReactionMode, ...(location.hostname === '127.0.0.1' ? {
      backgroundService: body => call({ op: 'background-service', ...body }), desktopNotifications: body => call({ op: 'desktop-notifications', ...body }),
      phoneAccess: body => call({ op: 'phone-access', ...body }), secureStore: () => from(navigate)('/secure-store'),
      ...(openedCopy ? { leaveCopy: () => void execute(() => changeCopy('leave')) } : { factoryReset: () => from(navigate)('/factory-reset') }) } : { phoneNotifications: true }),
    suggestReplies: body => call({ op: 'suggest-replies', ...body }), drawAnswers: body => call({ op: 'draw-answers', ...body }), dailyLimit: body => call({ op: 'daily-limit', ...body }),
    navigate: from(navigate), backend: from(route => route === '/recovery' ? showTaskDetails(undefined, 'Recovery') : backendRoute(route)) }));
}
async function navigate(route) {
  await flush();
  showHistory(false);
  if (route === '/folders') {
    const context=snapshot.context,nav=await call({op:'file-navigation',context,action:'status'});
    const view=workspaceView({source:nav.working,navigation:nav,canChoose:!onPhone,request:body=>body.op==='workspace-select'?call({op:'file-navigation',context,action:'focus',path:body.path}):call({context,...body}),selected:()=>{dialog.close();input.focus()}});
    openDetail('Working folder',view.element);return;
  }
  if (route === '/workspace') {
    const context = snapshot.context;
    const view = workspaceView({ source: snapshot.state?.source, canChoose: !onPhone, request: body => call({ context, ...body }), selected: () => dialog.close() });
    openDetail('Workspace', view.element); return;
  }
  if (['/settings', '/devices', '/voice', '/memory', '/model', '/scheduled'].includes(route) && snapshot.state?.panel) await call({ op: 'navigate', route: '/chat' });
  if (route === '/settings') { openSettings(); return; }
  if (route === '/factory-reset') {
    openDetail('Factory reset', resetView({ request: body => call(body) }).element); return;
  }
  if (route === '/secure-store') {
    const view = secureStoreView({ request: body => call({ op: 'credentials', ...body }) });
    openDetail('Secure Store', view.element); await view.load(); return;
  }
  if (route === '/devices') {
    openDetail('Devices', devicesView(body => call({ op: 'phone-access', ...body }), sharing ? { browser: { status: sharing.status, open: sharing.enter } } : {}));
    // Devices opens from Settings, so its back button returns there.
    showBack('Back to Settings', () => navigate('/settings'));
    return;
  }
  if (route === '/voice') { await showModels('voice'); return; }
  if (route === '/introduction') { await intro.open(); dialog.close(); reading.latest(); input.focus(); return; }
  if (route === '/scheduled') { dialog.close(); scheduled.open(); return; }
  if (route === "/model") { await showModels(); return; }
  if (route === '/memory') {
    const context = snapshot.context;
    const pane = memoryPane({
      request: body => call({ op: "memory", context, ...body }),
      manage: route => void execute(() => backendRoute(route)),
      about: () => call({ op: 'about-you', context }),
    });
    openDetail('Memory', pane.element);
    // Its own noid and the way to its settings sit in the header while it is open.
    const face = taskNoid('memory', { look: memoryLook }), more = button('Memory & privacy settings', () => void execute(() => backendRoute('/memory')), 'quiet detail-extra');
    face.classList.add('detail-extra'); $('detail-title').before(face); $('detail-title').after(more);
    await pane.load();
    return;
  }
  if (route === '/bag-of-noids' || route === '/new') dialog.close();
  await call({ op: "navigate", route });
}
const words = savedWords({ panel: () => snapshot.state?.panel, busy: () => busy, run: execute });
// Starts a message in the chat, after anything already being written.
function compose(text) {
  void execute(async () => {
    await words.settle();
    if (panelMode) await navigate('/bag-of-noids'); else dialog.close();
    await flush();
  }).then(async () => { // the message box is closed while a page action runs
    for (let i = 0; i < 100 && (!draft || draft.context !== snapshot.context || input.disabled); i++) await new Promise(resolve => setTimeout(resolve, 50));
    if (input.disabled || input.readOnly || !draft || draft.context !== snapshot.context || pending) return void execute(() => { throw Error('The message box is not ready. Try again in a moment.'); });
    input.value += (input.value.trim() ? '\n\n' : '') + text;
    input.dispatchEvent(new Event('input', { bubbles: true })); input.focus(); input.setSelectionRange(input.value.length, input.value.length);
  });
}
async function backendRoute(route) { await flush(); showHistory(false); await call({ op: 'navigate', route }); }
for (const node of document.querySelectorAll("[data-route]")) node.addEventListener("click", () => void execute(() => navigate(node.dataset.route)));
$('back-to-chat').addEventListener('click', () => void execute(() => navigate('/bag-of-noids')));


function showDetail(title, ...nodes) {
  const changingView = dialog.open;
  const previousTitle = $('detail-title').textContent, back = isTurningBack(), turned = previousTitle !== title;
  turningBack = 0; clearTimeout(loadingPage); detail.classList.remove('page-waiting');
  if (changingView && turned && previousTitle === 'Settings') settingsPlace = dialog.scrollTop;
  detailGeneration++;
  $('back-detail').hidden = true; $('back-detail').onclick = null;
  dialog.classList.toggle("memory-pane", nodes.some(node => node.classList?.contains("memory-pane-content")));
  dialog.classList.toggle('wide-pane', nodes.some(node => node.classList?.contains('settings-view') || node.classList?.contains('usage-dashboard') || node.classList?.contains('models-dashboard')));
  $("detail-title").textContent = title;
  delete detail.dataset.fileRun;
  dialog.querySelectorAll('.modal-head > .detail-extra').forEach(node => node.remove());
  const face = titleNoid(title); if (face) { face.classList.add('detail-extra'); $('detail-title').before(face); }
  detail.replaceChildren(...nodes);
  if (turned) dialog.scrollTop = 0;
  if (!dialog.open) { dialog.showModal(); pushDetailHistory(); }
  else if (turned) { // the same page drawn again does not move
    if (back && title === 'Settings') { // at its full height at once, so it can be where it was left
      dialog.style.transition = 'none'; dialog.style.height = getComputedStyle(dialog).maxHeight; dialog.scrollTop = settingsPlace;
      requestAnimationFrame(() => dialog.style.removeProperty('transition'));
    }
    detailMotion.reveal(back ? 'back' : 'forward'); titleMotion.reveal();
  }
}
// A screen opened over the chat owns one browser history entry (`history`
// here is the prompt history, so this uses window.history), so the browser's or
// phone's back gesture closes it instead of leaving Bag of Noids.
let detailBackPending = false;
function pushDetailHistory() {
  window.history.scrollRestoration = 'manual'; // stepping back would undo a scroll made while closing; reading.mjs keeps the position
  if (!window.history.state?.noidsDetail) window.history.pushState({ ...(window.history.state || {}), noidsDetail: true }, '');
}
dialog.addEventListener('close', () => {
  fromSettings = fromRow = false; clearTimeout(loadingPage);
  if (window.history.state?.noidsDetail) { detailBackPending = true; window.history.back(); }
});
window.addEventListener('popstate', () => {
  if (detailBackPending) {
    detailBackPending = false;
    // Another screen opened while that step back was in flight.
    if (dialog.open) pushDetailHistory();
    return;
  }
  // The phone's back gesture goes up a page first, like the arrow.
  if (dialog.open && !$('back-detail').hidden) { pushDetailHistory(); $('back-detail').click(); return; }
  if (dialog.open) dialog.close();
});
function openDetail(title, ...nodes) {
  panelMode = false;
  showDetail(title, ...nodes);
  if (fromRow) { fromRow = false; showBack('Back to Settings', () => navigate('/settings')); }
}
function changeUpdateReply(context, id) {
  return execute(async () => {
    if (pending) throw new Error('Wait for this message to be confirmed.');
    await flush();
    const next = await call({ op: 'notification-reply', context, id, clear: id === undefined });
    dialog.close();
    if (next.context === snapshot.context) showDraft(next); else await loadDraft();
    if (!input.disabled) input.focus();
  });
}

let openedNotice;
function revealNoticeReview() {
  if (!noticeReview || snapshot.context !== noticeReview.context || snapshot.state?.approval?.id !== noticeReview.id || approvalReview.element.hidden) return;
  if (dialog.open) dialog.close();
  approvalReview.reveal(noticeReview.context, noticeReview.id);
  noticeReview = undefined;
}
function openNotice() {
  const hash = location.hash;
  const values = new URLSearchParams(hash.slice(1));
  const kind = values.get('noids-notice');
  if (!['update', 'review', 'chat'].includes(kind) || hash === openedNotice || busy || pending || !online || snapshot.connection !== 'connected' || snapshot.switching) return;
  openedNotice = hash;
  const target = { kind, id: values.get('id'), profile: values.get('profile'), conversation: values.get('chat') };
  window.history.replaceState(window.history.state, '', location.pathname + location.search);
  void execute(async () => {
    await flush();
    const result = await call({ op: 'notification-open', ...target });
    // A finished task: its chat is now open.
    if (result.chat) { showHistory(false); return; }
    if (result.review) {
      noticeReview = { context: result.context, id: result.review.id };
      revealNoticeReview();
      return;
    }
    const update = result.update;
    // The chat shows the alert inline with its next step, evidence and
    // feedback. A dialog remains only when that chat is no longer available.
    if (!values.get('view')) {
      for (let attempt = 0; attempt < 20; attempt++) {
        const card = [...document.querySelectorAll('[data-message-id]')].find(node => node.dataset.messageId === 'update:' + update.id);
        if (card) { card.tabIndex = -1; card.scrollIntoView({ block: 'center' }); card.focus({ preventScroll: true }); return; }
        await new Promise(resolve => setTimeout(resolve, 100));
      }
    }
    const content = element('div', undefined, 'response-content');
    content.append(prose(update.summary));
    if (update.next_step) content.append(element('p', update.next_step));
    const controls = element('div', undefined, 'task-links');
    if (update.reply) controls.append(button('Reply about this update', () => changeUpdateReply(result.context, update.id)));
    if (update.run) controls.append(button('Open run and sources', () => void execute(async () => {
      await flush(); await call({ op: 'notification-open', ...target, view: 'run' }); dialog.close();
    })));
    openDetail(update.title, content, controls);
  }).finally(() => { openedNotice = undefined; });
}
window.addEventListener('hashchange', openNotice);
// Restored copies (web/restored-copy.mjs): the laptop restarts on the chosen chats.
let openedCopy, copiesAvailable = false;
async function changeCopy(action, path) {
  await call({ op: 'restored-copy', action, path });
  openDetail(action === 'open' ? 'Opening your restored copy' : 'Going back to your usual chats', element('p', 'This page reopens on its own.'));
  await untilRestarted(); location.reload();
}
if (!onPhone) void call({ op: 'restored-copy', action: 'status' }).then(answer => {
  openedCopy = answer?.open; copiesAvailable = !!answer?.available;
  if (answer?.error) openDetail('Restored copy', element('p', answer.error));
}, () => {});
// Back from a factory reset (reset-view.mjs): say so if it stopped partway.
if (location.hash === '#noids-reset') {
  window.history.replaceState(window.history.state, '', location.pathname + location.search);
  void call({ op: 'factory-reset-result' }).then(answer => {
    const result = answer?.result;
    if (result && !result.ok) openDetail('Factory reset', element('p', 'The reset stopped: ' + result.error + ' Anything already deleted stays deleted; nothing more was.'));
  }, () => {});
}
// A follow-up notification: the main chat, scrolled to its follow-ups.
let followupsWanted = location.hash === '#noids-followups';
function openFollowups() {
  followupsWanted = true;
  if (location.hash === '#noids-followups') window.history.replaceState(window.history.state, '', location.pathname + location.search);
  showFollowups();
}
function showFollowups() {
  if (!followupsWanted || busy || !online || snapshot.connection !== 'connected' || snapshot.switching) return;
  if (snapshot.state && snapshot.state.primary === false) { followupsWanted = true; $('back-to-chat').click(); return; }
  if (!snapshot.state?.primary) return;
  followupsWanted = false;
  const slot = $('followups');
  slot.scrollIntoView({ block: 'center' });
  slot.querySelector('button')?.focus({ preventScroll: true });
}
window.addEventListener('hashchange', () => { if (location.hash === '#noids-followups') openFollowups(); });
// Something shared from another app on the phone waits in this browser's
// storage (share-inbox.mjs) until a chat's draft can take it: its text goes
// at the end of the draft and its files are attached.
const shares = shareInbox();
let shareWaiting = location.hash === SHARE_HASH, shareBusy = false;
async function takeShare() {
  if (!shareWaiting || shareBusy) return;
  if (location.hash === SHARE_HASH) window.history.replaceState(window.history.state, '', location.pathname + location.search);
  const ready = online && snapshot.connection === 'connected' && !snapshot.switching && draft?.context === snapshot.context &&
    !input.disabled && !input.readOnly && !pending && !busy && !draft.correction;
  if (!ready) {
    if (!online || snapshot.connection === 'saved') { issue = 'Your shared item will be added to the chat when your laptop is reachable.'; status(); }
    return;
  }
  shareBusy = true;
  try {
    const shared = await shares.peek();
    if (!shared) { shareWaiting = false; return; }
    if (shared.text) {
      const addition = (input.value.trim() ? '\n\n' : '') + shared.text;
      input.setRangeText(addition, input.value.length, input.value.length, 'end');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    }
    await shares.clear();
    shareWaiting = false;
    if (issue.startsWith('Your shared item')) issue = '';
    await execute(() => attachFiles(shared.files));
    input.focus();
  } finally { shareBusy = false; }
}
window.addEventListener('hashchange', () => { if (location.hash === SHARE_HASH) { shareWaiting = true; void takeShare(); } });
// A tapped phone notification while the app is open: the service worker
// passes its #noids-notice address, opened as if the page had loaded with it.
navigator.serviceWorker?.addEventListener('message', ({ data }) => {
  if (data?.type !== 'open' || typeof data.url !== 'string' || !(data.url.startsWith('/#noids-notice=') || data.url === '/#noids-followups')) return;
  if (data.url === '/#noids-followups') { location.hash === '#noids-followups' ? openFollowups() : (location.hash = 'noids-followups'); return; }
  if (location.hash === data.url.slice(1)) { openedNotice = undefined; openNotice(); }
  else location.hash = data.url.slice(1);
});
// Evidence for an inline update is the check's own run, where the ordinary
// Sources view lists the retained source snapshots.
async function openUpdateEvidence(id) {
  if (busy || pending) throw Error('Wait for the current action to finish.');
  await flush();
  const response = await fetch('/api/notification-profile');
  const { profile } = response.ok ? await response.json() : {};
  if (!profile) throw Error('Evidence is unavailable in this profile.');
  await call({ op: 'notification-open', kind: 'update', id, profile, view: 'run' });
}
async function replyToTask(id, context) {
  let focusContext;
  await execute(async () => {
    if (pending) throw Error('Wait for this message to be confirmed.');
    await flush();
    const next = await call({ op: 'task-reply', context, id });
    dialog.close();
    if (next.context === snapshot.context) showDraft(next); else await loadDraft();
    focusContext = next.context;
  });
  if (focusContext === snapshot.context && !input.disabled) input.focus();
}
async function openTaskConversation(id) {
  await flush();
  await call({ op: 'open-work', id });
  showHistory(false);
}

async function showTaskDetails(id = snapshot.state?.conversation_id, title = 'Task details') {
  const context = snapshot.context;
  if (snapshot.state?.panel) await call({ op: 'navigate', context, route: '/chat' });
  const view = taskDetailView({ id, request: body => call({ context, ...body }),
    openChat: owner => void execute(async () => { await flush(); await call({ op: 'open-work', context, id: owner }); dialog.close(); }),
    decorateFiles:(node,run)=>filePreviews.decorate(node,run),
    reply: owner => void replyToTask(owner, context),
    reviewPlans: () => void execute(async()=>{if(id!==snapshot.state?.conversation_id)await call({op:'open-work',context,id});dialog.close();$('active-work').scrollIntoView({block:'center'});}),
    profileRecovery: () => void execute(() => backendRoute('/recovery')),
  });
  openDetail(title, view.element); await view.load();
}
dialog.addEventListener("cancel", event => { event.preventDefault(); $("close-detail").click(); });
$("close-detail").addEventListener("click", () => {
  document.activeElement?.blur?.(); // text being edited counts as left, so it saves
  if (panelMode) void execute(async () => { await words.settle(); await navigate("/bag-of-noids"); });
  else dialog.close();
});
function frame(value, context = snapshot.context) { return call({ op: "frame", frame: value, context }); }

$("effort").addEventListener('click', () => models.open($('effort'), true));
$('plan-mode').addEventListener('click', () => {
  const target = currentPlan(snapshot.state); if (!target) return;
  if (target.plan?.digest) showPlan(target.plan, snapshot.context, snapshot.state.conversation_id);
  else if (target.conversation) void execute(async () => { await flush(); await call({op:'open-work',context:snapshot.context,id:target.conversation}); });
});

async function showModels(initialTab) {
  const context = snapshot.context;
  const view = modelsView({voice,initialTab,state:()=>snapshot.state || {}, request:()=>call({op:'providers',action:'inventory',context}),
    choose:async model=>{const state=snapshot.state;if(snapshot.context!==context||pending)throw Error('Return to the original chat before selecting a model.');await flush();await frame({type:'composer',composer:{id:state.composer.id,request_id:crypto.randomUUID(),action:'model',provider:model.provider,model:model.model}},context);},
    composeTeam:roles=>{
      if (snapshot.context !== context || pending) throw Error('Return to the original chat before choosing a team.');
      const prefix = 'Team [' + roles.join(', ') + ']: ';
      const draft = input.value.replace(/^Team \[[^\r\n]*?\]:\s*/, '');
      input.value = prefix + draft;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      dialog.close();
      input.focus();
      input.setSelectionRange(prefix.length, input.value.length);
    },
    providers:(provider,model)=>void execute(()=>showProviderSetup(provider,model)),
    subscriptions:{list:()=>call({op:'coding-clis',context}),signIn:kind=>call({op:'coding-clis',action:'sign-in',kind,context})},
    assign:body=>call({op:'providers',context,...body})});
  modelDashboard=view;openDetail('Models',view.element);await view.load();
}
const providerForms = providerSetup({ call, execute, openDetail, closeDetail: () => dialog.close(), detailTitle: () => $('detail-title') });
const showProviderSetup = (provider, model) => providerForms.show(provider, model, snapshot.context);

let loadingPage, loadingShown = false;
function renderPanel(panel) {
  const key = JSON.stringify([snapshot.context, panel]);
  if (!panel) {
    panelKey = "";
    if (panelMode && dialog.open && fromSettings && isTurningBack()) { openSettings(); return; }
    if (panelMode && dialog.open) dialog.close();
    panelMode = false;
    return;
  }
  if (key === panelKey) return;
  panelKey = key; clearTimeout(loadingPage);
  // Most pages load at once: the page before stays up instead of flashing "Loading".
  if (panel.title.startsWith('Loading ') && !loadingShown) { detail.classList.add('page-waiting'); loadingPage = setTimeout(() => { loadingShown = true; panelKey = ''; renderPanel(snapshot.state?.panel); loadingShown = false; }, 350); return; }
  fromRow = false;
  panelMode = true;
  const { nodes, title, act } = panelNodes(panel, { context: snapshot.context, external: snapshot.state.external, frame, call, execute, navigate, sharing, words, compose,
    choose: onPhone ? undefined : async kind => (await call({ op: 'folder-picker', context: snapshot.context, home: true, kind })).path,
    copies: copiesAvailable && { open: path => void execute(() => changeCopy('open', path)) } });
  const typed = words.keep(); showDetail(title, ...nodes); words.restore(); typed();
  if (panel.brand) $("detail-title").prepend(brandIcon(panel.brand, "link"));
  showBack(panel.back_label || 'Back', () => panel.kind === 'memory' && !fromSettings ? navigate('/memory') : act('key', {}, 'esc'));
}

async function beginCorrection(target, context) {
  if (pending) throw new Error('Resolve the unconfirmed message before opening a correction draft.');
  await flush(); const value = await call({ op: 'begin-correction', context, ...target });
  dialog.close(); if (value.context === snapshot.context) showDraft(value); input.focus();
}
function showPlan(plan, context, conversation) {
  void execute(async () => {
    const action = verb => frame({
      type: "task_plan",
      task_plan: { conversation_id: conversation, task_id: plan.id, revision: plan.revision, digest: plan.digest, action: verb, request_id: crypto.randomUUID() },
    }, context);
    const { review } = await action("inspect");
    if (!review) throw new Error("The current plan is unavailable.");
    const controls = element("div", undefined, "review-actions");
    const questions = review.content?.questions || [];
    const answers = questions.length && review.phase === 'review' && plan.canRevise ? planQuestions(questions, text => void execute(async () => {
      if (pending) throw new Error('Resolve the unconfirmed message before answering plan questions.');
      await flush();
      const value = await call({op:'begin-correction',context,kind:'plan',id:plan.id,revision:plan.revision,digest:plan.digest});
      if (value.context !== snapshot.context) throw new Error('The conversation changed. Reopen the current plan.');
      showDraft({...value,text}); draft.text = text; await save(); dialog.close(); await submitMessage();
    })) : null;
    if (review.phase === 'review' && plan.canRevise) controls.append(button('Request revision', () => void execute(() => beginCorrection({ kind: 'plan', id: plan.id, revision: plan.revision, digest: plan.digest }, context))));
    if (review.state === "queued" && review.phase === "review" && !questions.length) {
      controls.append(button("Approve and start", () => void execute(async () => { await action("approve"); dialog.close(); }), "send approval-primary"));
    } else if (review.state === "queued" && review.phase === "approved") {
      controls.append(button("Start reviewed work", () => void execute(async () => { await action("start"); dialog.close(); }), "send approval-primary"));
    }
    openDetail(questions.length ? 'Before we start' : 'Task plan', ...(answers ? [answers] : []), planReview(review), element('p', 'Approval starts this exact revision. External actions still need their own required reviews.', 'hint'), controls);
  });
}

function openSelectedFile(label, ref, context, trigger) {
  const editState = {};
  const selected = ref.kind === 'upload' && draft?.context === context && draft.uploads.some(file => file.id === ref.id);
  browser.openFile({ key: JSON.stringify([context, ref]), name: label, trigger, context,
    ...(selected ? { prepare: view => attachmentEditor({ view, state: editState, save: edit => execute(async () => {
      await flush();
      if (draft?.context !== context || snapshot.context !== context || pending) throw new Error('Return to this draft before saving attachment changes.');
      const index = draft.uploads.findIndex(file => file.id === ref.id);
      const next = await call({ op: 'edit-attachment', context, id: ref.id, edit });
      if (snapshot.context === context) { showDraft(next); browser.closeFiles(); const file = next.uploads[index]; if (file) openAttachment(file, context, trigger); }
    }) }) } : {}),
    load: page => ref.kind === 'upload' ? loadPreview({ id: ref.id }, context, page) : call({ op: 'file-view', context, ref, page }),
    readReplay: ref.kind === 'output' ? (replay, page) => call({ op: 'agent-changes', context, id: replay.id, path: replay.path, format: 'file', page }) : undefined,
    download: () => void execute(async () => {
      const blob = await call({ op: "download", ref, context }, true);
      downloadBlob(blob, label.split("/").at(-1));
    }),
  });
}
function fileButton(label, ref, context) {
  const node = button(label, () => openSelectedFile(label, ref, context, node));
  node.setAttribute('aria-label', 'Preview ' + label); return node;
}
const chips = sourceChips({ call, current: () => snapshot.context, browser,
  openSources: (node, run) => { openDetail('Sources', node); detail.dataset.fileRun = run; },
  detailShows: node => dialog.open && detail.contains(node) });

// The noid over the chat (noid-avatar.mjs); its look is kept on the laptop.
const avatar = noidAvatar({
  button: $('noid-avatar'),
  nameTag: $('noid-name'),
  save: async (look, draw) => (await call({ op: 'avatar', look, draw })).look,
  onError: error => { issue = error.message; status(); },
});

// Follow-ups Bag of Noids raises in the main chat (followup-card.mjs).
let followupsKey, followupsNode;
// The card sits in the conversation at the moment this set of follow-ups was
// first shown, so messages sent after it appear below it instead of above.
// A changed set counts as raised now. Kept per browser, so a reload keeps it.
function followupsShownAt() {
  const items = snapshot.followups?.items || [];
  if (!items.length) return 0;
  const set = items.map(item => item.id).join(' ');
  let saved;
  try { saved = JSON.parse(localStorage.getItem('hcb:followups-shown') || 'null'); } catch {}
  if (saved?.set === set && Number.isFinite(saved.at)) return saved.at;
  const at = Date.now();
  try { localStorage.setItem('hcb:followups-shown', JSON.stringify({ set, at })); } catch {}
  return at;
}
function placeFollowups() {
  const target = document.getElementById('followups-anchor') || $('followups');
  if (followupsNode && followupsNode.parentNode !== target) target.replaceChildren(followupsNode);
  if (!followupsNode) { $('followups').replaceChildren(); document.getElementById('followups-anchor')?.replaceChildren(); }
}
// Messages written on a phone while the laptop sleeps (send-later.mjs). They
// wait in this browser and go out in order once the laptop answers, each with
// the ID it was given when written. One that was being sent when the page
// closed is never sent again on its own: the laptop may already have it.
if (onPhone) void later.list().then(items => {
  waitingItems = items.map(item => item.state === 'sending' ? { ...item, state: 'failed', issue: 'This may have been sent before the page closed. Check the chat before sending it again.' } : item);
  renderWaiting(); controls(); void deliverWaiting();
});
function queueing() {
  return onPhone && !!snapshot.context && (!online || snapshot.connection === 'saved') && !snapshot.state?.panel && !snapshot.state?.external;
}
async function queueMessage() {
  const text = input.value;
  if (!text.trim()) return;
  if (new TextEncoder().encode(text).length > 128 * 1024) throw new Error("Shorten the message to 128 KiB before sending.");
  if (waitingItems.length >= OUTBOX_LIMIT) throw new Error(`Up to ${OUTBOX_LIMIT} messages can wait for your laptop. Remove one first.`);
  const state = snapshot.state;
  const item = newItem({ text, context: snapshot.context, title: state?.title || state?.conversation_title || (state?.primary === false ? 'Another chat' : 'Main chat'), order: waitingItems.length });
  try { await later.put(item); }
  catch { throw new Error('This browser could not keep the message. It is still in the box.'); }
  waitingItems = [...waitingItems, item];
  input.value = ''; input.dispatchEvent(new Event('input', { bubbles: true }));
  renderWaiting(); controls();
}
async function dropWaiting(id) {
  await later.remove(id).catch(() => {});
  waitingItems = waitingItems.filter(item => item.id !== id);
  renderWaiting(); controls();
}
async function setWaiting(id, change) {
  waitingItems = waitingItems.map(item => item.id === id ? { ...item, ...change } : item);
  const item = waitingItems.find(entry => entry.id === id);
  if (item) await later.put(item).catch(() => {});
  renderWaiting();
}
async function deliverWaiting() {
  if (delivering || !waitingItems.length) return;
  delivering = true;
  try {
    for (;;) {
      const state = snapshot.state || {};
      const ready = online && snapshot.connection === 'connected' && !snapshot.switching && !busy;
      const item = waitingItems.find(entry => entry.context === snapshot.context && entry.state === 'waiting');
      if (!item) return;
      if (alreadySent(item, state)) { await dropWaiting(item.id); continue; }
      if (!readyToSend(item, { connected: ready, context: snapshot.context, draft: draft?.context === snapshot.context ? draft : undefined, pending })) return;
      if (draft.text?.trim() || input.value.trim()) { await setWaiting(item.id, { state: 'failed', issue: 'The box already has text. Send or clear it, then send this.' }); return; }
      await setWaiting(item.id, { state: 'sending' });
      const next = { id: item.id, context: snapshot.context, text: item.text, files: [], preferSteering: true };
      pending = next;
      remember(':pending', pending);
      try {
        await call({ op: 'send', ...next, origin: pageId });
        acceptMessage(next.id);
        await dropWaiting(item.id);
        reading.latest();
      } catch (error) {
        if (pending?.id === next.id) { pending = undefined; remember(':pending', null); }
        await setWaiting(item.id, { state: 'failed', issue: String(error.message || 'The message was not sent.').slice(0, 300) });
        return;
      }
    }
  } finally { delivering = false; controls(); }
}
function renderWaiting() {
  const slot = $('send-later');
  const current = snapshot.context, connected = online && snapshot.connection === 'connected' && !snapshot.switching;
  const key = JSON.stringify([waitingItems, current, connected]);
  if (key === waitingKey) return;
  waitingKey = key;
  slot.hidden = !waitingItems.length;
  if (!waitingItems.length) { slot.replaceChildren(); return; }
  const list = element('ol', undefined, 'send-later-list');
  for (const item of waitingItems) {
    const row = element('li', undefined, 'send-later-item');
    row.dataset.state = item.state;
    const elsewhere = item.context !== current;
    const label = item.state === 'sending' ? 'Sending…' :
      item.state === 'failed' ? 'Not sent' :
      elsewhere ? `Waiting for ${item.title}` : connected ? 'Sending soon' : 'Waiting to send';
    row.append(element('span', label, 'send-later-state'), element('p', item.text.length > 280 ? item.text.slice(0, 280) + '…' : item.text, 'send-later-text'));
    if (item.issue) row.append(element('p', item.issue, 'send-later-issue'));
    const actions = element('div', undefined, 'send-later-actions');
    if (item.state === 'failed') actions.append(button('Send again', () => void setWaiting(item.id, { state: 'waiting', issue: undefined }).then(deliverWaiting)));
    if (elsewhere && connected && item.state !== 'sending' && contextConversation(item.context)) actions.append(button('Open that chat', () => void execute(async () => {
      await flush();
      const response = await fetch('/api/notification-profile');
      const { profile } = response.ok ? await response.json() : {};
      await call({ op: 'notification-open', kind: 'chat', conversation: contextConversation(item.context), profile });
    })));
    if (item.state !== 'sending') actions.append(button('Remove', () => void dropWaiting(item.id)));
    row.append(actions);
    list.append(row);
  }
  slot.replaceChildren(element('h2', waitingItems.length === 1 ? 'Waiting for your laptop' : `${waitingItems.length} waiting for your laptop`, 'send-later-title'), list);
}

function renderFollowups() {
  const slot = $('followups'), writable = online && snapshot.connection === 'connected' && !snapshot.switching;
  const key = JSON.stringify([snapshot.followups, writable]);
  if (key === followupsKey) return;
  followupsKey = key;
  const card = followupCard(snapshot.followups, {
    disabled: !writable,
    ask: item => {
      void call({ op: 'followups-acted', id: item.id, context: snapshot.context }).catch(() => {});
      const text = askText(item);
      if (!input.value.includes(text)) {
        input.setRangeText((input.value.trim() ? '\n\n' : '') + text, input.value.length, input.value.length, 'end');
        input.dispatchEvent(new Event('input', { bubbles: true }));
      }
      input.focus();
    },
    // Setup steps do the step: open Coding agents to sign in, connect Gmail
    // and Calendar through the subscription, check again, or put the brief
    // request in the box for you to send.
    act: item => {
      void call({ op: 'followups-acted', id: item.id, context: snapshot.context }).catch(() => {});
      const step = item.action || {};
      if (step.kind === 'sign-in') return void execute(() => call({ op: 'coding-clis', action: 'sign-in', kind: 'codex', context: snapshot.context }));
      if (step.kind === 'models-cli') return void execute(() => showModels('cli'));
      if (step.kind === 'use-subscription-google') return void execute(() => call({ op: 'setup', action: 'use-subscription-google', context: snapshot.context }));
      if (step.kind === 'recheck-google') return void execute(() => call({ op: 'setup', action: 'recheck', context: snapshot.context }));
      if (step.kind === 'notifications-on') return void execute(() => call({ op: 'setup', action: 'notifications-on', context: snapshot.context }));
      if (step.kind === 'ask' && typeof step.text === 'string' && !input.value.includes(step.text)) {
        input.setRangeText((input.value.trim() ? '\n\n' : '') + step.text, input.value.length, input.value.length, 'end');
        input.dispatchEvent(new Event('input', { bubbles: true }));
      }
      input.focus();
    },
    basket: item => {
      void call({ op: 'followups-acted', id: item.id, context: snapshot.context }).catch(() => {});
      void execute(() => backendRoute(item.kind === 'laptops' ? '/laptops' : '/basket'));
    },
    dismiss: ids => void execute(() => call({ op: 'followups-dismiss', ids, context: snapshot.context })),
    drop: item => void execute(() => call({ op: 'followups-drop', id: item.id, context: snapshot.context })),
    // A correction goes to the chat so the assistant can fix what the item
    // came from; it is sent at once unless the box already holds a draft.
    correct: (item, correction) => void execute(async () => {
      const text = followupCorrection(item, correction);
      const empty = !input.value.trim();
      input.setRangeText((empty ? '' : '\n\n') + text, input.value.length, input.value.length, 'end');
      input.dispatchEvent(new Event('input', { bubbles: true }));
      if (empty) await submitMessage(); else input.focus();
      await call({ op: 'followups-drop', id: item.id, corrected: true, context: snapshot.context });
    }),
    overview: () => void execute(() => backendRoute('/overview')),
  });
  slot.replaceChildren();
  document.getElementById('followups-anchor')?.replaceChildren();
  followupsNode = card;
  placeFollowups();
}

function renderTranscript(state) {
  const context = snapshot.context;
  chips.reset(context);
  filePreviews.reset(context);
  const messages = state.messages || [], talks = state.dialogue || [], updates = state.updates || [], quiet = state.quiet || [];
  const followupsAt = state.primary ? followupsShownAt() : 0;
  const key = JSON.stringify([context, messages, talks, updates, quiet, state.peers, state.dialogueMore, followupsAt, plugins.key()]);
  if (key === transcriptKey) return;
  transcriptKey = key;
  interaction.reset();
  const references=new Map((snapshot.responses||[]).map(ref=>[ref.message_id||ref.id,{...ref,context,conversation:state.conversation_id}]));
  const decorate=(article)=>{const ref=references.get(article.dataset.messageId);if(!ref)return;interaction.decorate(article,ref);
    // Reply buttons from plugins sit with Reply and React.
    if(!article.matches('.turn.user'))article.querySelector('.response-tools')?.append(...plugins.replyButtons(()=>(article.querySelector('.response-content')||article).innerText.trim()));};
  reading.before(state.conversation_id || context);
  const items = transcriptItems(messages, talks, updates, quiet);
  // Positions by object: a lookup per message instead of a scan.
  const messageIndex = new Map(messages.map((message, index) => [message, index]));
  const nodes = [], completions = [], seenFiles = new Map();
  if (state.dialogueMore && talks[0]) nodes.push(button("Earlier messages", () => void execute(() => frame({ type: "dialogue_page", dialogue_before: talks[0].sequence }, context))));
  let response, anchored = !followupsAt;
  for (const { type, value, at } of items) {
    // Follow-ups shown before this message stay above it.
    if (!anchored && at > followupsAt) {
      anchored = true; response = undefined;
      const anchor = element('div'); anchor.id = 'followups-anchor'; nodes.push(anchor);
    }
    if (type === "talk") {
      response = undefined;
      const correction = correctionText(value.text);
      const request = quotedTurn(correction?.text ?? displayCanvasRevision(value.text), "You");
      if (correction) request.prepend(element('small', correction.label, 'hint'));
      request.dataset.messageId = 'dialogue:' + value.id + ':user';
      const reaction = reactionFor(value, state.conversation_id, reactionMode);
      if (reaction && !reaction.silent) showReaction(request, reactionChip(reaction));
      decorate(request);
      if (value.input_ids?.length) {
        const files = element("div", undefined, "meta");
        for (const id of value.input_ids) files.append(fileButton(id.split("/").at(-1), { kind: "upload", id }, context));
        request.append(files);
      }
      nodes.push(request);
      if (value.response && !reaction && !(value.task_chat && value.response === "I’m following up in that task.") && !(value.task_chat && value.response.startsWith("I’ve started that as independent work")) && !(value.task_chat && value.response.startsWith("I've started that as independent work"))) { const answer = turn(value.response, false, "Bag of Noids"); answer.dataset.messageId = 'dialogue:' + value.id + ':response'; decorate(answer); nodes.push(answer); }
      if (value.issue) {
        const issue = element('p', value.issue, 'hint');
        issue.id = 'dialogue-issue-' + value.id; issue.tabIndex = -1;
        nodes.push(issue);
      }
      if (value.task_chat) {
        const peer = (state.peers || []).find(item => item.conversation_id === value.task_chat && item.turn_id === value.id);
        const card=element('article',undefined,'turn assistant-task');card.setAttribute('aria-label','Task update');
        const title = value.task_title || (snapshot.tasks || []).find(task => task.id === value.task_chat)?.title || value.text;
        card.append(taskHandoff({ id: value.task_chat, title, look: value.noid?.look, noid: value.noid?.name, state: peer?.state || (value.task_result ? 'completed' : ''), continuing: !!value.task_continued, request: value.text,
          open: () => void execute(() => openTaskConversation(value.task_chat)) }));
        if (value.task_result || peer?.summary) { const result = element('div', undefined, 'response-content'); result.append(prose(value.task_result || peer.summary)); filePreviews.decorate(result, peer?.run_id); card.append(result); }
        // The task's answer takes Reply and React, as a direct reply would.
        card.dataset.taskChat = value.task_chat;
        card.dataset.messageId = 'dialogue:' + value.id + ':response'; decorate(card);
        nodes.push(card);
      }
      continue;
    }
    if (type === "update") {
      response = undefined;
      const conversation = state.conversation_id;
      const article = updateCard(value, {
        rate: rating => frame({ type: 'update', update: { conversation_id: conversation, id: value.id, action: 'rate', rating, rating_version: value.rating_version, version: value.version, request_id: crypto.randomUUID() } }, context),
        openEvidence: () => openUpdateEvidence(value.id),
      });
      decorate(article);
      nodes.push(article);
      continue;
    }
    if (type === "quiet") {
      response = undefined;
      nodes.push(quietCard(value, {
        review: (verdict, note) => frame({ type: 'check', check: { request_id: crypto.randomUUID(), action: 'quiet_review', id: value.job_id, attempt: value.attempt, verdict, revision: value.revision, ...(verdict === 'missed' ? { note } : {}) } }, context),
      }));
      continue;
    }
    if (value.result?.kind === "approval" || !value.text && !value.result && !value.bundle && !value.activity) continue;
    const article = value.role === "You" ? quotedTurn(displayCanvasRevision(value.text),value.role) : turn(value.text,false,value.role), meta = element("div", undefined, "meta");
    article.dataset.fileRun = value.bundle?.RunID || value.run_id || '';
    article.dataset.messageId = 'message:' + (value.revision_id || value.run_id || value.created_at || '') + ':' + messageIndex.get(value);
    decorate(article);
    if (value.result && !['Context and sources', 'Bag of Noids app updated'].includes(value.result.title)) meta.append(button(value.result.title || "Details", () => openDetail(value.result.title || "Details", describeResult(value.result))));
    for (const file of changedFiles(value.bundle, seenFiles)) meta.append(fileButton(file.Path, { kind: "output", bundle: value.bundle.Path, path: file.Path }, context));
    for (const id of value.input_ids || []) meta.append(fileButton(id.split("/").at(-1), { kind: "upload", id }, context));
    const contextRun = answerContextRun(value);
    if (contextRun && value.role !== 'You') meta.append(chips.element(contextRun, context));
    if (value.activity) {
      const key = context + ":" + (value.run_id || value.created_at || value.activity.started_at);
      if (value.activity.started_at && liveTraceKey === context + ":" + value.activity.started_at) {
        const completed = liveActivity;
        completed.retain(key);
        article.prepend(completed.element);
        completions.push(() => completed.update(value.activity, { active: false }));
        liveActivity = activityView("live", { remember: false, autoExpand: false });
        $("live-activity").append(liveActivity.element);
        liveTraceKey = "";
      } else {
        const activity = activityView(key);
        activity.update(value.activity);
        article.prepend(activity.element);
      }
    }
    if (!value.text && response && meta.children.length) {
      let links = response.querySelector(".meta");
      if (!links) response.append(links = element("div", undefined, "meta"));
      for (const child of [...meta.children]) {
        if (!child.dataset.contextRun || ![...links.children].some(link => link.dataset.contextRun === child.dataset.contextRun)) links.append(child);
      }
    } else {
      if (meta.children.length) article.append(meta);
      if (article.childNodes.length) nodes.push(article);
      response = value.role === "Bag of Noids" && value.text ? article : undefined;
    }
  }
  drawQuestions(nodes, { sent: sentAnswers, kept: openAnswers, send: answerQuestion, looks: looksFor });
  for (const node of nodes) filePreviews.decorate(node, node.dataset.fileRun);
  // Redrawing replaces every message, so keep keyboard focus on the same
  // control of the same message when it still exists.
  const transcript = $("transcript"), active = document.activeElement;
  const focusAt = transcript.contains(active) && active !== transcript && focusPath(active, transcript);
  transcript.replaceChildren(...nodes);
  placeFollowups();
  flight.rendered();
  if (focusAt) restoreFocus(transcript, focusAt);
  find.refresh(state.conversation_id || context);
  for (const complete of completions) requestAnimationFrame(complete);
  reading.after();
}
function renderWork(state) {
  const context = snapshot.context;
  queued.render(state.panel ? [] : state.queue || [], { idle: !state.running && !state.working, recovered: !!state.requests_recovered });
  const recovery = state.showRecovery && !state.running && !state.working && snapshot.connection === 'connected';
  const key = JSON.stringify([context, state.running, state.cancelling, state.working, state.approval?.id, state.needsApproval, state.plans, recovery, state.composer?.readiness, state.external, snapshot.connection]);
  if (key === workKey) return;
  workKey = key;
  const nodes = [];
  if (snapshot.connection === "disconnected") nodes.push(button("Reconnect", () => void execute(() => call({ op: "reconnect" }))));
  else if (state.needsApproval && !state.approval) nodes.push(element("span", "Waiting for exact review details…", "hint"));
  if (!state.running && !state.working && state.composer?.readiness?.state && state.composer.readiness.state !== "configured" && !state.panel) {
    nodes.push(element("span", state.composer.readiness.issue || "Choose a model to start.", "hint"));
  }
  for (const plan of state.plans || []) if (plan.digest) nodes.push(button(plan.questions?.length ? 'Answer plan questions' : "Review plan", () => showPlan(plan, context, state.conversation_id)));
  if (recovery) nodes.push(button("See where it stopped", () => void execute(() => showTaskDetails())));
  if (["connector", "login"].includes(state.external) && !state.panel) nodes.push(button("Continue sign-in", () => void execute(() => call({ op: "continue-setup", context }))));
  if (nodes.length) {
    const region = element("div", undefined, "work-actions");
    region.append(...nodes);
    $("active-work").replaceChildren(region);
  } else $("active-work").replaceChildren();
}
let liveTraceKey = "";
let liveActivity = activityView("live", { remember: false, autoExpand: false });
$("live-activity").append(liveActivity.element);
function renderLiveActivity(state) {
  const active = !!(state.running || state.working);
  $("live-activity").hidden = !active || !!state.approval?.skill;
  if (active) {
    const traceKey = state.activity?.started_at ? snapshot.context + ":" + state.activity.started_at : "";
    if (liveTraceKey && liveTraceKey !== traceKey) {
      liveActivity = activityView("live", { remember: false, autoExpand: false });
      $("live-activity").replaceChildren(liveActivity.element);
    }
    liveTraceKey = traceKey;
    liveActivity.update(state.activity || {}, {
    active, waiting: !!(state.needsApproval || state.approval), stopping: !!state.cancelling,
    disconnected: snapshot.connection !== "connected" || !online,
    });
  }
}
setInterval(() => { if (!$("live-activity").hidden) liveActivity.clock(); progress.tick(); inspector.tick(); }, 1000);

const streamed = streamingResponse(); $('streaming').append(streamed.element);
function renderStreaming(state) {
  const live = state.running && !state.approval?.skill && state.activity?.entries?.at(-1);
  const text = live?.kind === "text" ? live.text : "";
  const identity = snapshot.context + ':' + (state.activity?.started_at || '') + ':' + (live?.id || '');
  const active = online && snapshot.connection === 'connected';
  if (text === streamingText && streamed.element.dataset.identity === identity && streamed.element.dataset.active === String(active)) return;
  reading.before(state.conversation_id || snapshot.context);
  streamingText = text;
  streamed.element.dataset.identity = identity;
  streamed.element.dataset.active = String(active);
  if (text) streamed.update(text, identity, { active }); else streamed.clear();
  reading.after();
}
// Asks for changes: a full frame on connect, then patches (frame-patch.mjs).
const events = liveEvents("/api/events?changes=1", ['capture', 'browser-link', 'patch', 'draft'], { busy: () => waitingItems.length > 0 });
events.addEventListener('draft', ({ data }) => { try { remoteDraft(JSON.parse(data)); } catch {} });
// Tells an open page that the app was updated underneath it.
let build;
function updateNotice() {
  if (document.querySelector('.update-notice')) return;
  const box = element('div', undefined, 'update-notice'); box.setAttribute('role', 'status');
  const reload = element('button', 'Reload'); reload.type = 'button'; reload.addEventListener('click', () => location.reload());
  box.append(element('span', 'Bag of Noids was updated. Reload to use the new version.'), reload);
  document.body.append(box);
}
const sharing = browserSharing({ context: () => snapshot.context, events, dialog,
  open: root => { showHistory(false); openDetail('Browser sharing', root); },
});
events.addEventListener('capture', async ({ data }) => {
  const value = JSON.parse(data), context = typeof value === 'string' ? value : value?.context;
  if (draft?.context !== context || draft.correction || pending) return;
  // Text shared from a phone (POST /api/share) is added to what is typed here.
  if (typeof value?.text === 'string') {
    const before = input.value.replace(/\s+$/, '');
    if (before.endsWith(value.text)) return;
    input.value = before ? before + '\n\n' + value.text : value.text;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    return;
  }
  const current = draft;
  try {
    const saved = await call({ op: 'draft', context });
    if (draft === current && snapshot.context === context && !saved.correction && !pending) {
      showDraft({ ...current, uploads: saved.uploads });
    }
  } catch (error) { issue = error.message; status(); }
});
events.onopen = () => { online = true; void resyncDraft(); renderLiveActivity(snapshot.state || {}); renderStreaming(snapshot.state || {}); renderProgress(); controls(); status(); renderWaiting(); };
events.onerror = () => { online = false; if (document.body.dataset.connection === 'connected') document.body.dataset.connection = 'lost'; renderLiveActivity(snapshot.state || {}); renderStreaming(snapshot.state || {}); renderProgress(); controls(); status(); renderWaiting(); };
// A paired phone keeps the last state it saw and shows it, read-only, while
// the laptop sleeps. The laptop's own page reaches it over loopback and keeps
// nothing.
const saved = onPhone ? offlineStore() : undefined;
let offlineAt;
if (onPhone && navigator.serviceWorker) {
  navigator.serviceWorker.register('/sw.js').then(() => navigator.serviceWorker.ready).then(worker => worker.active?.postMessage({
    type: 'keep', urls: ['/', ...performance.getEntriesByType('resource').map(entry => entry.name)],
  })).catch(() => {});
  setTimeout(async () => {
    if (online) return;
    const reach = await laptopState();
    if (reach === 'unpaired') { await saved.forget(); await later.forget(); waitingItems = []; renderWaiting(); navigator.serviceWorker.controller?.postMessage({ type: 'forget' }); return; }
    if (reach !== 'unreachable' || online) return;
    const last = await saved.load();
    if (!last || online) return;
    offlineAt = last.at;
    // Never connected: nothing here may look live or send.
    applyFrame({ ...last.snapshot, connection: 'saved', switching: false }, true);
  }, 4000);
}
events.onmessage = ({ data }) => applyFrame(JSON.parse(data));
events.addEventListener('patch', ({ data }) => {
  const next = applyPatch(snapshot, JSON.parse(data));
  // A patch made for another frame: start over with a full one.
  if (!next) { events.reconnect(); return; }
  applyFrame(next);
});
function applyFrame(next, fromSaved = false) {
  const previous = snapshot;
  snapshot = next;
  // For styles and tests: whether the page has the laptop's live state.
  document.body.dataset.connection = fromSaved ? 'saved' : snapshot.connection || '';
  if (!fromSaved) { offlineAt = undefined; saved?.remember(snapshot); }
  queueMicrotask(() => { renderWaiting(); void deliverWaiting(); if (followupsWanted) { if (location.hash === '#noids-followups') window.history.replaceState(window.history.state, '', location.pathname + location.search); showFollowups(); } });
  if (snapshot.build) { if (build && build !== snapshot.build) updateNotice(); build ||= snapshot.build; }
  const state = snapshot.state || {};
  if(snapshot.connection==='connected'&&!snapshot.switching)intro.observe(snapshot.context);
  const receipt = state.uploadResult;
  if (receipt?.request_id === pending?.id && pending) {
    if (!receipt.error) acceptMessage(receipt.request_id);
    else { pending = undefined; remember(":pending", null); issue = receipt.error; }
  }
  $("title").textContent = state.primary ? "Bag of Noids" : state.title && !["Bag of Noids","New chat"].includes(state.title) ? state.title : "Task details";
  if (!state.primary && state.task_thread && state.conversation_id) $('title').prepend(taskNoid(state.conversation_id, { look: state.noid?.look }), document.createTextNode(' '));
  if (snapshot.connection === 'connected' && !snapshot.switching) nextHint.update(snapshot.context, lastExchange(state).key);
  messageHint();
  $('title').classList.toggle('sr-only',!!state.primary);
  document.title = !state.primary && state.conversation_id ? $("title").textContent + " · Bag of Noids" : "Bag of Noids";
  reviews.observe(snapshot.connection === 'connected' && !snapshot.switching ? snapshot.context : undefined,
    JSON.stringify([state.running, state.working, state.dialogue?.length, state.messages?.length, (snapshot.tasks || []).map(task => [task.id, task.state])]));
  renderProgress();
  renderTranscript(state);
  renderLiveActivity(state);
  renderStreaming(state);
  renderWork(state);
  renderFollowups();
  avatar.update(snapshot, { online });
  renderPanel(state.panel);
  // What plugins add can change after a reply (one was made in chat) or on
  // Settings → Plugins.
  if (snapshot.connection === 'connected' && (previous.connection !== 'connected' || previous.state?.running && !state.running ||
    [previous.state?.panel?.kind, state.panel?.kind].includes('extensions') && JSON.stringify(previous.state?.panel) !== JSON.stringify(state.panel))) void plugins.refresh();
  if (online && previous.state?.conversation_id && state.conversation_id && previous.state.conversation_id !== state.conversation_id) chatMotion.reveal();
  controls();
  status();
  if (previous.context !== snapshot.context || previous.connection !== "connected" && snapshot.connection === "connected" || previous.switching && !snapshot.switching && draft?.context !== snapshot.context) void loadDraft();
  openNotice();
  void takeShare();
}

export function paletteCommands() {
  const commands = [
    { label: 'Past work', action: () => document.dispatchEvent(new Event('open-past-work')) },
    { label: 'Search all chats', action: () => document.dispatchEvent(new Event('open-past-work')) },
    { label: 'Find in this chat', action: find.open },
    { label: 'Jump to latest', action: reading.latest },
    { label: 'Task details', action: () => void execute(() => showTaskDetails()) },
    { label: 'Tasks', action: agents.open },
    ...(!inspector.trigger.hidden ? [{ label: 'Terminals and servers', action: inspector.open }] : []),
    { label: 'Agent edits and commands', action: () => openAgentChanges() },
    { label: 'Scheduled runs', action: scheduled.open },
    { label: 'What needs me', action: () => void execute(() => backendRoute('/overview')) },
    ...plugins.commands(),
    { label: 'Skills', action: () => void execute(() => backendRoute('/routines')) },
  ];
  for (const node of document.querySelectorAll("[data-route]")) {
    if (!node.disabled && !commands.some(command=>command.label===node.textContent.trim())) commands.push({
      label: node.textContent.trim(), group: "Command",
      action: () => node.click(),
    });
  }
  return commands;
}

export async function paletteChats(query, after = '') {
  const context = snapshot.context;
  const page = await call({ op: 'chats', context, query, after });
  if (context !== snapshot.context) throw new Error('The conversation changed. Reopen Past work to refresh.');
  return {
    // A search includes the main chat too; it is only left out of the plain list.
    items: page.items.filter(item=>query || item.id!==snapshot.state?.primary_conversation_id).map(item => ({
      label: item.title || (item.id === snapshot.state?.primary_conversation_id ? 'Main chat' : 'Retained work'),
      group: item.match === 'messages' ? 'Said in this chat' : 'Past work',
      snippet: query && item.match === 'messages' ? item.snippet : undefined,
      action: () => void execute(async () => {
        await flush();
        await call({ op: 'open-chat', context, selection: item.selection });
        // Found by what was said: open on it, with Find in this chat.
        if (query && item.match === 'messages') {
          const words = query.trim().slice(0, 200);
          setTimeout(() => document.dispatchEvent(new CustomEvent('open-chat-find', { detail: { query: words } })), 300);
        }
      }) })),
    next: page.next,
    notice: page.incomplete || page.skipped ? 'Some past work could not be read. Reopen to retry.' : '',
  };
}
