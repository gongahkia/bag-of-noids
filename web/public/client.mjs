import { taskBread } from './task-identity.mjs';
import { offlineStore, laptopState, savedAt } from './offline.mjs';
import { technicalActivity } from './technical-activity.mjs';
import { taskHandoff } from './task-handoff.mjs';
import { voiceInput } from './voice.mjs';
import { responseInteractions, parseQuotedRequest } from "./response-actions.mjs";
import { chatControl } from './chat-controls.mjs';
import { brandIcon, setBrandIcon, providerBrand, providerLabel } from './brands.mjs';
import { animateSurfaceHeight, viewTransition } from './surface-motion.mjs';
import { displayCanvasRevision, element, prose, turn } from "./text.mjs";
import { answerContextRun, answerContextView, sourceChip } from './answer-context.mjs';
import { activityView } from "./activity.mjs";
import { memoryPane } from "./memory.mjs";
import { memorySyncView } from "./memory-sync.mjs";
import { taskConversations, composerProgress, composerTask } from "./task-inspector.mjs";
import { scheduledPane } from './scheduled.mjs';
import { reviewQueue } from './review-queue.mjs';
import { introduction } from './introduction.mjs';
import { transcriptItems } from './transcript.mjs';
import { updateCard, quietCard } from './update-card.mjs';
import { fileReferences } from './file-references.mjs';
import { browserSharing } from './browser-sharing.mjs';
import { skillAnswer, skillQuestion } from './browser-activity.mjs';
import { localBrowser } from './local-browser.mjs';
import { agentEditFollower } from './agent-activity.mjs';
import {contextMeter} from './context-meter.mjs';
import { modelPicker } from './model-picker.mjs';
import { isLocalModel, modelsView } from './models-view.mjs';
let modelDashboard;
import { settingsView } from './views.mjs';
import { liveEvents } from './live-events.mjs';
import { localModelsView } from './local-models.mjs';
import { eventEndpoint } from './event-hooks.mjs';
import { panelField } from './fields.mjs';
import { transcriptFind } from './find.mjs';
import { readingPosition } from './reading.mjs';
import { reactionFor, reactionChip, reactionPreference } from './reactions.mjs';
import { usageView, usageLimits } from './usage.mjs';
import { taskDetailView } from './task-details.mjs';
import { workspaceView } from './workspace.mjs';
import { streamingResponse } from './streaming.mjs';
import { inlineApproval, describeResult, currentPlan, planReview, planQuestions, correctionText } from './reviews.mjs';
import { icon, setIcon } from "./icons.mjs";
import { richComposer } from '/vendor/composer-entry.mjs';
import { composerAction } from './composer-action.mjs';
import { fileMentions } from './file-mentions.mjs';
import { pastPrompts, promptHistory } from './prompt-history.mjs';
import { attachmentCard, downloadBlob, pastedFiles } from "./attachments.mjs";
import { attachmentEditor } from './attachment-editor.mjs';

const $ = id => document.getElementById(id);
const input = $("message"), dialog = $("detail"), detail = $("detail-body");
const composer = richComposer(input);
export const composerCaret = () => composer.caret();
animateSurfaceHeight($('history'));
animateSurfaceHeight(dialog);
const detailMotion = viewTransition(detail);
const chatMotion = viewTransition(document.querySelector('.paper'));
dialog.addEventListener('beforetoggle', event => {
  if (event.target === dialog && event.newState === 'closed') detailMotion.cancel();
});
const storage = "hot-cross-buns.web.v1";
let snapshot = {}, draft, pending, revision = 0, saveTimer, busy = false, online = false, issue = "";
let transcriptKey = "", streamingText = "", panelKey = "", workKey = "", panelMode = false;
let draftLoad = 0, saveTail = Promise.resolve(), detailGeneration = 0;
const history = promptHistory(input, {
  prompts: () => pastPrompts(snapshot.state || {}).map(text => parseQuotedRequest(text)?.text ?? text),
  enabled: () => !!draft && draft.context === snapshot.context && !pending && !busy && !draft.correction,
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
function quotedTurn(text,name){const parsed=parseQuotedRequest(text);const oldReaction=parsed?.text.match(/^Reacted with (👍|❤️|😂|😮|😢|🎉)\. Respond naturally to my reaction in this context\./);if(oldReaction)return turn(oldReaction[1],true,name);const article=turn(parsed?.text??text,true,name);if(parsed){const quote=element('blockquote',parsed.quote.text,'message-quote');quote.prepend(element('small',parsed.quote.role === 'user' ? 'In reply to you' : 'In reply to Hot Cross Buns'));article.prepend(quote);}return article;}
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
}, local: () => void execute(showLocalModels), providers: () => void execute(showProviderSetup)});
document.body.append(models.element);
$("attach").replaceChildren(icon("plus"));
$("send").replaceChildren(icon("send"));
$("model-picker").append(icon("chevron"));
const approvalReview = inlineApproval({
  choose: (review, context, approved, permissionChoice) => void execute(async () => {
    await call({ op: 'approve', context, id: review.id, approved, ...(permissionChoice ? {permission_choice:permissionChoice} : {}) });
    if (approved && review.scheduling) scheduled.open();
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
  changed: () => updateComposerProgress(),
});
const progress = composerProgress({ approval: approvalReview.element, proposals: reviews.element, openFailure: task => {
  if (!task.dialogue_id) { void execute(() => showTaskDetails(task.id)); return; }
  const issue = $('dialogue-issue-' + task.dialogue_id);
  issue?.scrollIntoView({ block: 'center' });
  issue?.focus({ preventScroll: true });
} });
document.querySelector('.composer-wrap').prepend(progress.element);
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
const scheduled = scheduledPane({ request: body => call({ op: 'scheduled', ...body }),
  description: 'Things I’ll check or remind you about later.',
  background: () => execute(() => backendRoute('/recovery')),
  events: task => void execute(async () => {const context=snapshot.context;const pane=eventEndpoint({id:task.id,request:body=>call({op:'event-hooks',context,...body})});openDetail('Event endpoint',pane.element);await pane.load();}) });
document.querySelector('.top-actions').prepend(scheduled.trigger);
document.body.append(scheduled.element);
const intro=introduction({request:body=>call({op:'introduction',...body})});
document.querySelector('.paper').insertBefore(intro.element,$('transcript'));
const voice = voiceInput({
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
input.before(voice.bar);

function updateComposerProgress() {
  const state = snapshot.state || {};
  const connected = online && snapshot.connection === 'connected' && !snapshot.switching;
  progress.update(state.approval?.skill ? undefined : composerTask(snapshot.tasks || [], state), { connected, context: connected ? snapshot.context : undefined });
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
  $("status").textContent = issue || (!online && offlineAt ? `Your laptop is asleep or offline. Showing what was saved at ${savedAt(offlineAt)}; you can read but not send.` :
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
  const writing = enabled && draft?.context === snapshot.context && !state?.panel && !state?.external;
  const waiting = pending?.context === snapshot.context;
  voice.update({ ...state, tasks: snapshot.tasks, context: snapshot.context, connected: online && snapshot.connection === 'connected' && !snapshot.switching }, writing && !waiting);
  input.disabled = !writing;
  input.readOnly = waiting;
  composer.update();
  $("attach").disabled = !writing || waiting || !!draft?.correction;
  const correction = snapshot.correction?.id === draft?.correction?.id ? snapshot.correction : draft?.correction;
  const action = composerAction(snapshot, { text: input.value, files: draft?.uploads || [], pending: waiting, correction: !!correction });
  $("send").dataset.action = action.action;
  setIcon($("send"), action.icon);
  $("send").disabled = !writing || action.disabled || action.action === 'send' && !waiting && (!!correction?.issue || !input.value.trim() && !draft?.uploads.length);
  $("send").setAttribute("aria-label", action.label);
  $("send").title = action.label;
  const model = state?.composer?.models?.find(row => row.provider === state.provider && row.model === state.model);
  const modelLabel = model?.label || state?.model || "Choose model";
  $("model-label").textContent = modelLabel;
  setBrandIcon($("model-brand"), providerBrand(state?.provider), "cpu");
  $("model-picker").setAttribute("aria-label", "Model · " + modelLabel);
  $("model-picker").title = state?.composer?.disabled || state?.composer?.readiness?.issue || modelLabel;
  $("model-picker").disabled = !enabled || !state?.composer || !!state.composer.disabled || !!state?.external;
  const effort = state?.composer?.effort || 'standard';
  $("effort").textContent = effort[0].toUpperCase() + effort.slice(1);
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
  input.value = value?.text || "";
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

function save(value = draft) {
  if (!value) return Promise.resolve();
  if (value.correction?.recovered) return Promise.resolve();
  const record = { context: value.context, text: value.text, ...(value.correction ? { correction: value.correction.id } : {}),
    ...(value.response_quote?.position !== undefined ? { quotePosition: value.response_quote.position } : {}) };
  const operation = saveTail.then(() => call({ op: "save", ...record }));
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
  if (!draft) return;
  revision++;
  draft.text = input.value;
  if (draft.response_quote) draft.response_quote.position = composer.citationPosition() ?? 0;
  remember(draftTextKey(draft), draft.text);
  if (draft.correction) remember(':correction:' + draft.context, { ...draft.correction, text: draft.text });
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => {
    saveTimer = undefined;
    void save().catch(error => { issue = error.message; status(); });
  }, 220);
  controls();
});

async function loadDraft() {
  const context = snapshot.context, version = revision, request = ++draftLoad;
  showDraft(undefined);
  if (snapshot.connection !== "connected" || !context) return;
  try {
    const value = await call({ op: "draft", context });
    if (request !== draftLoad || snapshot.context !== context || version !== revision) return;
    const savedCorrection = restore(':correction:' + context);
    if (!value.correction && savedCorrection?.id) {
      value.correction = { ...savedCorrection, recovered: true, issue: 'This host no longer owns the saved correction target. Your text is kept; cancel this draft and inspect the current proposal before requesting a fresh correction.' };
      value.text = savedCorrection.text || ''; value.uploads = [];
    }
    const unsaved = restore(draftTextKey(value));
    if (typeof unsaved === "string") value.text = unsaved;
    showDraft(value);
  } catch (error) { if (request === draftLoad) { issue = error.message; status(); } }
}
function acceptMessage(id) {
  if (pending?.id !== id) return;
  const context = pending.context;
  const correction = pending.correction;
  pending = undefined;
  remember(":pending", null);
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
async function submitMessage() {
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
    const control = !pending && state?.conversation_id && !state.running && !state.working && !state.approval &&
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
    try {
      await call({ op: "send", ...next });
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
      if (snapshot.state?.uploadResult?.request_id === next.id && snapshot.state.uploadResult.error) {
        pending = undefined; remember(":pending", null);
      }
      throw error;
    }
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
        const available = prefs.models.filter(row => !row.unavailable);
        let choice;
        if (control.local) {
          const choices = available.filter(isLocalModel);
          choice = choices[0];
          if (choices.length !== 1 || choice.processing !== 'local') {
            await showModels('orchestrator', 'local');
            return choices.length ? 'I opened Models → On this computer so you can choose a local model.'
              : 'No local chat model is ready to select. I opened Models → On this computer to help you set one up.';
          }
          const { local } = await call({ op: 'local-models', context, action: 'local_status', app_owned: false });
          if (snapshot.context !== context) throw new Error('The conversation changed before the model could be selected.');
          if (!local?.reachable || !local.installed_known || local.selection_block ||
              !local.installed?.some(model => model.tag === choice.model && model.matches_saved_digest)) {
            await showModels('orchestrator', 'local');
            return 'I couldn’t verify the installed local model. I opened Models → On this computer to check its runtime.';
          }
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
input.addEventListener("keydown", event => {
  if (event.key === "Enter" && !event.shiftKey && !event.isComposing && !$("send").disabled && $('send').dataset.action !== 'stop') {
    event.preventDefault();
    if (event.repeat) return;
    $("composer").requestSubmit();
  }
});

$("attach").addEventListener("click", () => $("files").click());
async function attachFiles(files) {
  if (!files.length || !draft || input.readOnly) return;
  await flush();
  const context = draft.context;
  for (const file of files) {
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
  if (open === history.matches(':popover-open')) return;
  if (open) history.showPopover(); else history.hidePopover();
}
$('history').addEventListener('toggle', event => {
  if (event.target !== $('history')) return;
  const open = event.newState === 'open';
  $('history-toggle').setAttribute('aria-expanded', String(open));
});
async function navigate(route, memoryOptions) {
  await flush();
  showHistory(false);
  if (route === '/folders') {
    const context=snapshot.context,nav=await call({op:'file-navigation',context,action:'status'});
    const view=workspaceView({source:nav.working,navigation:nav,request:body=>body.op==='workspace-select'?call({op:'file-navigation',context,action:'focus',path:body.path}):call({context,...body}),selected:()=>{dialog.close();input.focus()}});
    openDetail('Working folder',view.element);await view.load();return;
  }
  if (route === '/workspace') {
    const context = snapshot.context;
    const view = workspaceView({ source: snapshot.state?.source, request: body => call({ context, ...body }), selected: () => dialog.close() });
    openDetail('Workspace', view.element); await view.load(); return;
  }
  if (['/settings', '/voice', '/memory', '/model', '/scheduled'].includes(route) && snapshot.state?.panel) await call({ op: 'navigate', route: '/chat' });
  if (route === '/settings') {
    openDetail('Settings', settingsView({ state: snapshot.state, scheduled: snapshot.scheduled,
      // Laptop-only settings are hidden on a paired phone, which reaches the app
      // through its private HTTPS address rather than the loopback one.
      reactionMode, setReactionMode, ...(location.hostname === '127.0.0.1' ? {
        backgroundService: body => call({ op: 'background-service', ...body }), desktopNotifications: body => call({ op: 'desktop-notifications', ...body }),
        phoneAccess: body => call({ op: 'phone-access', ...body }) } : { phoneNotifications: true }),
      navigate: route => void execute(() => navigate(route)), backend: route => void execute(() => route === '/recovery' ? showTaskDetails(undefined, 'Recovery') : backendRoute(route)) }));
    return;
  }
  if (route === '/voice') { await showModels('voice'); return; }
  if (route === '/introduction') { dialog.close(); intro.open(); return; }
  if (route === '/scheduled') { dialog.close(); scheduled.open(); return; }
  if (route === "/model") { await showModels(); return; }
  if (route === '/memory') {
    const context = snapshot.context;
    const pane = memoryPane({
      ...memoryOptions,
      request: body => call({ op: "memory", context, ...body }),
      manage: route => void execute(() => backendRoute(route)),
      useSkill(text) {
        if (context !== snapshot.context || draft?.context !== context || !dialog.open || !pane.element.isConnected ||
            input.disabled || input.readOnly || pending || draft.correction) throw Error('Reopen Memory in a chat with an editable draft.');
        const addition = (input.value ? '\n\n' : '') + text;
        if (new TextEncoder().encode(input.value + addition).length > input.maxLength) throw Error('Shorten your draft before adding this skill.');
        input.setRangeText(addition, input.value.length, input.value.length, 'end');
        input.dispatchEvent(new Event('input', { bubbles: true }));
        dialog.close(); input.focus();
      },
    });
    openDetail('Memory', pane.element);
    await pane.load();
    return;
  }
  if (route === '/hot-cross-buns' || route === '/new') dialog.close();
  await call({ op: "navigate", route });
}
async function backendRoute(route) { await flush(); showHistory(false); await call({ op: 'navigate', route }); }
for (const node of document.querySelectorAll("[data-route]")) node.addEventListener("click", () => void execute(() => navigate(node.dataset.route)));
$('back-to-chat').addEventListener('click', () => void execute(() => navigate('/hot-cross-buns')));


function showDetail(title, ...nodes) {
  const changingView = dialog.open;
  const previousTitle = $('detail-title').textContent;
  detailGeneration++;
  $('back-detail').hidden = true; $('back-detail').onclick = null;
  dialog.classList.toggle("memory-pane", nodes.some(node => node.classList?.contains("memory-pane-content")));
  dialog.classList.toggle('wide-pane', nodes.some(node => node.classList?.contains('settings-view') || node.classList?.contains('usage-dashboard') || node.classList?.contains('models-dashboard')));
  $("detail-title").textContent = title;
  delete detail.dataset.fileRun;
  detail.replaceChildren(...nodes);
  if (previousTitle !== title) dialog.scrollTop = 0;
  if (!dialog.open) { dialog.showModal(); pushDetailHistory(); }
  else if (changingView) detailMotion.reveal();
}
// A screen opened over the chat owns one browser history entry (`history`
// here is the prompt history, so this uses window.history), so the browser's or
// phone's back gesture closes it instead of leaving Hot Cross Buns.
let detailBackPending = false;
function pushDetailHistory() {
  if (!window.history.state?.hcbDetail) window.history.pushState({ ...(window.history.state || {}), hcbDetail: true }, '');
}
dialog.addEventListener('close', () => {
  if (window.history.state?.hcbDetail) { detailBackPending = true; window.history.back(); }
});
window.addEventListener('popstate', () => {
  if (detailBackPending) {
    detailBackPending = false;
    // Another screen opened while that step back was in flight.
    if (dialog.open) pushDetailHistory();
    return;
  }
  if (dialog.open) dialog.close();
});
function openDetail(title, ...nodes) {
  panelMode = false;
  showDetail(title, ...nodes);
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
  const kind = values.get('hcb-notice');
  if (!['update', 'review'].includes(kind) || hash === openedNotice || busy || pending || !online || snapshot.connection !== 'connected' || snapshot.switching) return;
  openedNotice = hash;
  const target = { kind, id: values.get('id'), profile: values.get('profile'), conversation: values.get('chat') };
  window.history.replaceState(window.history.state, '', location.pathname + location.search);
  void execute(async () => {
    await flush();
    const result = await call({ op: 'notification-open', ...target });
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
  if (panelMode) void execute(() => navigate("/hot-cross-buns"));
  else dialog.close();
});
function frame(value, context = snapshot.context) { return call({ op: "frame", frame: value, context }); }

$("effort").addEventListener('click', () => models.open($('effort'), true));
$('plan-mode').addEventListener('click', () => {
  const target = currentPlan(snapshot.state); if (!target) return;
  if (target.plan?.digest) showPlan(target.plan, snapshot.context, snapshot.state.conversation_id);
  else if (target.conversation) void execute(async () => { await flush(); await call({op:'open-work',context:snapshot.context,id:target.conversation}); });
});

async function showModels(initialTab, initialSource) {
  const context = snapshot.context;
  const view = modelsView({voice,initialTab,initialSource,state:()=>snapshot.state || {}, request:()=>call({op:'providers',action:'inventory',context}),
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
    local:()=>void execute(showLocalModels),providers:(provider,model)=>void execute(()=>showProviderSetup(provider,model)),
    localRequest:body=>call({op:'local-models',context,...body}),assign:body=>call({op:'providers',context,...body})});
  modelDashboard=view;openDetail('Models',view.element);await view.load();
}
async function showLocalModels() {
  const context = snapshot.context;
  const pane = localModelsView({ request: body => call({ op: 'local-models', context, ...body }) });
  openDetail('Local models', pane.element); await pane.load();
}
async function showProviderSetup(provider, model) {
    const context = snapshot.context;
    const { rows } = await call({ op: "providers", action: "status", context });
    if (provider) {
      const row = rows?.find(item => item.id === provider);
      if (!row) throw Error('This provider is no longer available. Refresh Models and try again.');
      editProvider({...row, model: model || row.model}, context); return;
    }
    const select = element("select"), label = element("label", "API provider");
    for (const row of rows || []) {
      const item = element("option", providerLabel(row.id) + ' · ' + row.id);
      item.value = row.id; select.append(item);
    }
    const mark = brandIcon(providerBrand(select.value));
    select.addEventListener("change", () => setBrandIcon(mark, providerBrand(select.value)));
    const field = element("div", undefined, "brand-select"); field.append(mark, select); label.append(field);
    openDetail("Provider setup", label, button("Continue", () => {
      const row = rows?.find(item => item.id === select.value);
      if (row) editProvider(row, context);
    }));
}

function labeledInput(label, value = "", type = "text") {
  const wrapper = element("label", label), field = element("input");
  field.type = type;
  field.value = value;
  wrapper.append(field);
  return { wrapper, field };
}
function editProvider(row, context) {
  const model = labeledInput("Model", row.model || "");
  const endpoint = labeledInput("Endpoint override");
  endpoint.field.placeholder = "Keep current endpoint";
  const replace = labeledInput("Enter a new API key after review", "", "checkbox");
  replace.field.checked = !row.stored && !row.ambient;
  const options = new Map((row.fields || []).map(name => [name, labeledInput(name.replaceAll("_", " "), row.options?.[name] || (name === "api_version" ? row.api_version : ""))]));
  const extra = element("details");
  extra.append(element("summary", "Endpoint and provider options"), endpoint.wrapper, ...[...options.values()].map(item => item.wrapper));
  openDetail(providerLabel(row.id), model.wrapper, extra, replace.wrapper, button("Review settings", () => void execute(async () => {
    const { review } = await call({
      op: "providers", action: "review", provider: row.id, replaceKey: replace.field.checked, context,
      input: {
        model: model.field.value, endpoint_mode: endpoint.field.value ? "override" : "retain", endpoint: endpoint.field.value,
        api_version: options.get("api_version")?.field.value || "",
        options: Object.fromEntries([...options].filter(([name]) => name !== "api_version").map(([name, item]) => [name, item.field.value])),
      },
    });
    if (!review) throw new Error("The provider review is unavailable.");
    const key = labeledInput("API key", "", "password");
    key.field.autocomplete = "off";
    const needsKey = replace.field.checked;
    openDetail("Review provider setup",
      element("p", review.provider + " · " + review.model), element("p", "Processing destination · " + review.destination),
      element("p", "Credential · " + review.credential_action),
      ...Object.entries(review.options || {}).map(([name, value]) => element("p", name.replaceAll("_", " ") + " · " + value)),
      ...(needsKey ? [key.wrapper] : []),
      button("Save and select", () => void execute(async () => {
        const secret = key.field.value;
        key.field.value = "";
        const saved = await call({ op: "providers", action: "save", provider: row.id, reviewId: review.id, key: secret, context });
        if (!saved.confirmed) throw new Error("Provider setup was not confirmed. Review the current settings.");
        dialog.close();
      }), "send"));
    $("detail-title").prepend(brandIcon(providerBrand(review.provider)));
  }), "send"));
  $("detail-title").prepend(brandIcon(providerBrand(row.id)));
}

// Settings pages drawn from the backend panel use the same grouped lists as
// Settings: rows gather into rounded groups under their headings, with the
// row's state or next step on the right.
const settingsPanels = new Set(['connections', 'permissions', 'browser', 'computer', 'data', 'search', 'extensions', 'recovery']);
const rowAction = { Connected: 'View', Available: 'Connect' };
function settingsPanel(nodes, panel) {
  const root = element('div', undefined, 'settings-view settings-panel');
  const rows = panel.rows || [];
  let group, heading, tools;
  const sections = new Map();
  for (const node of nodes) {
    const isRow = node.matches?.('button.option');
    if (node.tagName === 'H3') {
      heading = node.textContent; root.append(node); group = undefined;
      // A section that explains this group becomes its first row: the current
      // setting, then what it means.
      const section = sections.get(heading);
      if (section) {
        sections.delete(heading);
        section.remove();
        const lines = [...section.querySelectorAll(':scope > p')].map(line => line.textContent);
        group = element('div', undefined, 'settings-group');
        const intro = element('div', undefined, 'settings-intro settings-text');
        if (lines.length) intro.append(element('strong', lines[0]));
        // The current setting leads; longer explanations fold away.
        if (lines.slice(1).join(' ').length > 90) {
          const more = element('details', undefined, 'settings-more');
          more.append(element('summary', 'How this works'));
          for (const line of lines.slice(1)) more.append(element('small', line, 'hint'));
          intro.append(more);
        } else for (const line of lines.slice(1)) intro.append(element('small', line, 'hint'));
        for (const extra of section.querySelectorAll(':scope > dl')) intro.append(extra);
        group.append(intro);
        root.append(group);
      }
      continue;
    }
    if (!isRow) {
      const title = node.matches?.('.view-section') && node.querySelector(':scope > h3, :scope > summary')?.textContent;
      if (title) sections.set(title, node);
      root.append(node); group = undefined; continue;
    }
    const item = rows.find(row => row.label === node.dataset.label);
    // A bare command such as Refresh is not a setting; keep it as a quiet action.
    if (item && !item.group && !item.detail && !item.icon && !item.brand && !item.state && !item.state_label) {
      if (!tools) { tools = element('div', undefined, 'settings-tools'); root.prepend(tools); }
      node.className = 'settings-action'; tools.append(node); continue;
    }
    if (!group) { group = element('div', undefined, 'settings-group'); root.append(group); }
    const mark = node.querySelector('.brand-mark, .app-icon');
    const text = element('span', undefined, 'settings-text');
    text.append(element('strong', item?.label || node.dataset.label || ''));
    for (const small of node.querySelectorAll('small:not(.view-state)')) text.append(small);
    const state = node.querySelector('small.view-state');
    const trail = state ? element('span', state.textContent, 'settings-value') :
      rowAction[heading] ? element('span', rowAction[heading], 'settings-link') : icon('chevron-right');
    node.replaceChildren(...[mark, text, trail].filter(Boolean));
    node.className = 'view-link settings-row';
    group.append(node);
  }
  // The page's one-line description leads, under any quiet actions.
  const lead = [...root.children].find(node => node.matches('p.hint') && node.textContent === panel.subtitle);
  if (lead) root.querySelector('.settings-tools') ? root.querySelector('.settings-tools').after(lead) : root.prepend(lead);
  // Long lists, such as every service that can be connected, get a filter.
  const all = [...root.querySelectorAll('.settings-row')];
  if (all.length > 8) {
    const label = element('label', undefined, 'settings-search');
    const search = element('input');
    search.type = 'search'; search.placeholder = 'Search'; search.setAttribute('aria-label', 'Search ' + (panel.title || 'settings'));
    search.addEventListener('input', () => {
      const query = search.value.trim().toLowerCase();
      for (const row of all) row.hidden = !!query && !row.textContent.toLowerCase().includes(query);
      for (const box of root.querySelectorAll('.settings-group')) {
        box.hidden = ![...box.children].some(row => !row.hidden);
        if (box.previousElementSibling?.tagName === 'H3') box.previousElementSibling.hidden = box.hidden;
      }
    });
    label.append(search);
    root.querySelector('.settings-tools') ? root.querySelector('.settings-tools').after(label) : root.prepend(label);
  }
  return root;
}
function renderPanel(panel) {
  const key = JSON.stringify([snapshot.context, panel]);
  if (!panel) {
    panelKey = "";
    if (panelMode && dialog.open) dialog.close();
    panelMode = false;
    return;
  }
  if (key === panelKey) return;
  panelKey = key;
  panelMode = true;
  const context = snapshot.context, id = panel.id, nodes = [], fields = new Map();
  const customUsage = panel.kind === 'usage' && panel.usage;
  if (customUsage) nodes.push(usageView(panel.usage));
  if (panel.kind === 'browser' && sharing) {
    const link = element('button', undefined, 'quiet option');
    link.type = 'button';
    link.dataset.label = 'Share tabs with the browser extension';
    link.append(icon('globe'), 'Share tabs with the browser extension', element('small', 'Use tabs from your own Chromium through the Hot Cross Buns side panel.'));
    link.addEventListener('click', sharing.enter);
    nodes.push(element('h3', 'Your browser'), link);
  }
  const controlStart = nodes.length;
  const act = (action, rest = {}, key) => frame({ type: "panel", ...(key ? { key } : {}), panel: { id, action, ...rest } }, context);
  if (panel.subtitle) nodes.push(element("p", panel.subtitle, "hint"));
  if (panel.notice) nodes.push(element("p", panel.notice, "hint"));
  if (panel.summary?.length) {
    const summary = element('dl', undefined, 'view-facts');
    for (const field of panel.summary) {
      if (panel.kind === 'memory' && ['Learn from chats', 'Refer to earlier chats'].includes(field.label)) continue;
      summary.append(element('dt', field.label), element('dd', field.value));
    }
    nodes.push(summary);
  }
  const afterSummary = nodes.length;
  for (const block of customUsage ? [] : panel.blocks || []) {
    const section = element(block.collapsible ? 'details' : 'section', undefined, 'view-section');
    if (block.title) section.append(element(block.collapsible ? 'summary' : 'h3', block.title));
    for (const line of block.lines || []) section.append(element('p', panel.kind === 'followup' ? line.replace('Press N to choose sources', 'Choose New check to select sources') : line));
    if (block.fields?.length) {
      const fields = element('dl', undefined, 'view-facts');
      for (const field of block.fields) fields.append(element('dt', field.label), element('dd', field.value));
      section.append(fields);
    }
    nodes.push(section);
  }
  if (panel.filter?.options) {
    const label = element('label', 'Show'), select = element('select');
    for (const value of panel.filter.options) { const option = element('option', value.label); option.value = value.value; select.append(option); }
    select.value = panel.filter.value; select.addEventListener('change', () => void execute(() => act('filter', { text: select.value })));
    label.append(select); nodes.push(label);
  }
  let group;
  if (panel.catalog) {
    const label = element("label", "Search conversations");
    const search = element("input");
    search.value = panel.query || "";
    search.addEventListener("keydown", event => {
      if (event.key === "Enter") void execute(() => act("query", { text: search.value }));
    });
    label.append(search);
    nodes.push(label, button("Search", () => void execute(() => act("query", { text: search.value }))));
    if (panel.catalog.has_previous) nodes.push(button("Previous", () => void execute(() => act("previous"))));
    if (panel.catalog.has_next) nodes.push(button("Next", () => void execute(() => act("next"))));
  }
  for (const [row, item] of (panel.rows || []).entries()) {
    if (item.group && item.group !== group) { group = item.group; nodes.push(element('h3', group)); }
    if (!item.input) {
      if (item.label === 'Local tracking' && panel.kind === 'followup-form') { nodes.push(element('p', item.detail, 'hint')); continue; }
      const option = button(item.label, () => void execute(() => act("activate", { row })), "quiet option");
      option.dataset.label = item.label;
      if (!['remote_mcp', 'http_json'].includes(item.icon) && !['JSON API', 'Connect JSON API', 'Custom MCP server'].includes(item.label)) {
        if (item.brand) option.prepend(brandIcon(item.brand, item.icon || "link"));
        else if (item.icon) option.prepend(icon(item.icon));
      }
      if (item.detail) option.append(element("small", item.detail));
      if (item.state_label || item.state) option.append(element('small', item.state_label || item.state, 'view-state'));
      for (const field of item.metadata || []) option.append(element('small', field.label + ' · ' + field.value));
      nodes.push(option);
      continue;
    }
    const control = panelField(item.input, item.label);
    if (!item.input.read_only) fields.set(row, control);
    nodes.push(control.element);
  }
  if (fields.size) {
    const hint = panel.hints?.find(item => /ctrl\s*\+\s*(r|enter)/i.test(item.shortcut));
    nodes.push(button(hint?.action || "Review", () => {
      if (![...fields.values()].every(field => field.valid())) return;
      void execute(() => act('key', {
        fields: Object.fromEntries([...fields].filter(([, field]) => field.type !== 'password' || field.value).map(([index, field]) => [index, field.value])),
      }, hint ? 'ctrl+r' : 'enter'));
    }, 'send'));
  } else if (panel.kind === "confirmation") {
    nodes.push(button(panel.hints?.find(hint => /^(enter|y)$/i.test(hint.shortcut))?.action || "Confirm", () => void execute(() => act("key", {}, "enter")), "send approval-primary"));
  }
  if (["connector", "login"].includes(snapshot.state.external)) nodes.push(button("Continue sign-in", () => void execute(() => call({ op: "continue-setup", context }))));
  const controlsFrom = nodes.length;
  if (!fields.size && panel.kind !== 'confirmation') {
    const actions = element("div", undefined, "memory-controls");
    const advanced = element('details', undefined, 'view-advanced'); advanced.append(element('summary', 'Advanced controls'));
    const shown = new Set((panel.rows || []).map(row => row.label.toLowerCase()));
    for (const hint of panel.hints || []) if (/^(ctrl\+[a-z]|[a-z])$/i.test(hint.shortcut)) {
      if (panel.kind === 'memory' && hint.shortcut.toLowerCase() === 'k') continue;
      if (shown.has(hint.action.toLowerCase())) continue;
      if (panel.kind === 'memory' && ['a', 'h'].includes(hint.shortcut.toLowerCase())) {
        const name = hint.shortcut.toLowerCase() === 'a' ? 'Learn from chats' : 'Refer to earlier chats';
        const value = panel.summary?.find(field => field.label === name)?.value;
        const toggle = button(name, () => void execute(() => act('key', {}, hint.shortcut.toLowerCase())), 'setting-switch');
        toggle.setAttribute('role', 'switch'); toggle.setAttribute('aria-checked', String(value === 'On'));
        toggle.disabled = !['On', 'Off'].includes(value);
        const status = element('span', value || 'Checking…'); status.append(icon(value === 'On' ? 'check' : 'x')); toggle.append(status); nodes.push(toggle);
        continue;
      }
      const control = button(hint.action.charAt(0).toUpperCase() + hint.action.slice(1), () => void execute(() =>
        panel.kind === 'memory' && hint.shortcut.toLowerCase() === 'c' ? navigate('/model') :
        act('key', {}, hint.shortcut.toLowerCase())));
      (hint.group === 'more' ? advanced : actions).append(control);
    }
    if (actions.childNodes.length) nodes.push(actions);
    if (advanced.childNodes.length > 1) nodes.push(advanced);
  }
  if (panel.kind === 'memory') {
    // Memory switches sit under the summary rather than below every
    // explanation; device sync is a separate, rarer setup and goes last.
    nodes.splice(afterSummary, 0, ...nodes.splice(controlsFrom));
    nodes.push(memorySyncView({request:body=>call({op:'memory-sync',context,...body})}).element);
  }
  for (const link of panel.links || []) if (/^https?:\/\//.test(link.url)) {
    const node = element('a', link.label); node.href = link.url; node.target = '_blank'; node.rel = 'noopener noreferrer'; nodes.push(node);
  }
  if (customUsage) {
    const controls = element('details', undefined, 'usage-controls');
    controls.append(element('summary', 'Limits & controls'), usageLimits(panel.usage), ...nodes.splice(controlStart));
    controls.append(element('p', 'Limits are shared across this computer and reset at midnight UTC (' + new Date(Date.UTC(new Date().getUTCFullYear(), new Date().getUTCMonth(), new Date().getUTCDate() + 1)).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' }) + ' your time). Token counts include estimates until reported. They are admission limits, not a billing ceiling.', 'hint'));
    nodes.push(controls);
  }
  if (!nodes.length) nodes.push(element('p', 'This view has no items yet.', 'hint'));
  if (settingsPanels.has(panel.kind)) nodes.splice(0, nodes.length, settingsPanel(nodes, panel));
  const title = customUsage ? 'Usage' : panel.title === 'Follow-up checks' ? 'Scheduled tasks' : panel.title === 'Set up a follow-up check' ? 'Set up a scheduled task' : panel.title === 'Following' ? 'Ongoing responsibilities' : panel.title;
  showDetail(title, ...nodes);
  if (panel.brand) $("detail-title").prepend(brandIcon(panel.brand, "link"));
  $('back-detail').hidden = false; $('back-detail').title = panel.back_label || 'Back';
  $('back-detail').onclick = () => void execute(() => act('key', {}, 'esc'));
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
let sourceChipContext = '';
const sourceChips = new Map();
function resetSourceChips(context) {
  if (sourceChipContext === context) return;
  for (const chip of sourceChips.values()) chip.dispose();
  sourceChips.clear(); sourceChipContext = context;
}
function contextSources(run, context) {
  if (!sourceChips.has(run)) {
    const chip = sourceChip({ request: () => call({ op: 'answer-context', context, run, previews: false }),
      current: () => snapshot.context === context,
      open: () => {
        const view = answerContextView({ request: () => call({ op: 'answer-context', context, run }),
          openFile: reference => browser.openFile({ key: JSON.stringify([context, run, 'evidence', reference.id]), name: reference.label,
            load: async () => {
              if (!reference.preview) throw new Error(reference.error || 'A retained preview is unavailable for this source.');
              return { kind: 'text', text: reference.preview.text, truncated: reference.preview.truncated, note: 'Retained source excerpt' };
            },
          }),
          current: () => snapshot.context === context && dialog.open && detail.contains(view.element) });
        openDetail('Sources', view.element); detail.dataset.fileRun = run; void view.load();
      },
    });
    chip.element.dataset.contextRun = run; sourceChips.set(run, chip);
    if (sourceChips.size > 128) { const oldest = sourceChips.keys().next().value; sourceChips.get(oldest).dispose(); sourceChips.delete(oldest); }
  }
  return sourceChips.get(run).element;
}

function focusPath(node, root) {
  const message = node.closest('[data-message-id]');
  if (!message || !root.contains(message)) return;
  const controls = [...message.querySelectorAll('button, a[href], [tabindex], input, textarea, select, summary')];
  return { id: message.dataset.messageId, index: controls.indexOf(node), label: node.getAttribute('aria-label') || node.textContent };
}
function restoreFocus(root, { id, index, label }) {
  const message = [...root.querySelectorAll('[data-message-id]')].find(node => node.dataset.messageId === id);
  if (!message) return;
  const controls = [...message.querySelectorAll('button, a[href], [tabindex], input, textarea, select, summary')];
  const same = controls[index];
  const target = same && (same.getAttribute('aria-label') || same.textContent) === label ? same
    : controls.find(node => (node.getAttribute('aria-label') || node.textContent) === label);
  target?.focus({ preventScroll: true });
}
function renderTranscript(state) {
  const context = snapshot.context;
  resetSourceChips(context);
  filePreviews.reset(context);
  const messages = state.messages || [], talks = state.dialogue || [], updates = state.updates || [], quiet = state.quiet || [];
  const key = JSON.stringify([context, messages, talks, updates, quiet, state.peers, state.dialogueMore]);
  if (key === transcriptKey) return;
  transcriptKey = key;
  interaction.reset();
  const references=new Map((snapshot.responses||[]).map(ref=>[ref.message_id||ref.id,{...ref,context,conversation:state.conversation_id}]));
  const decorate=(article)=>{const ref=references.get(article.dataset.messageId);if(ref)interaction.decorate(article,ref);};
  reading.before(state.conversation_id || context);
  const items = transcriptItems(messages, talks, updates, quiet);
  // Positions by object: a lookup per message instead of a scan.
  const messageIndex = new Map(messages.map((message, index) => [message, index]));
  const nodes = [], completions = [];
  if (state.dialogueMore && talks[0]) nodes.push(button("Earlier messages", () => void execute(() => frame({ type: "dialogue_page", dialogue_before: talks[0].sequence }, context))));
  let response;
  for (const { type, value } of items) {
    if (type === "talk") {
      response = undefined;
      const correction = correctionText(value.text);
      const request = quotedTurn(correction?.text ?? displayCanvasRevision(value.text), "You");
      if (correction) request.prepend(element('small', correction.label, 'hint'));
      request.dataset.messageId = 'dialogue:' + value.id + ':user';
      const reaction = reactionFor(value, state.conversation_id, reactionMode);
      if (reaction && !reaction.silent) request.append(reactionChip(reaction));
      decorate(request);
      if (value.input_ids?.length) {
        const files = element("div", undefined, "meta");
        for (const id of value.input_ids) files.append(fileButton(id.split("/").at(-1), { kind: "upload", id }, context));
        request.append(files);
      }
      nodes.push(request);
      if (value.response && !reaction && !(value.task_chat && value.response === "I’m following up in that task.") && !(value.task_chat && value.response.startsWith("I’ve started that as independent work")) && !(value.task_chat && value.response.startsWith("I've started that as independent work"))) { const answer = turn(value.response, false, "Hot Cross Buns"); answer.dataset.messageId = 'dialogue:' + value.id + ':response'; decorate(answer); nodes.push(answer); }
      if (value.issue) {
        const issue = element('p', value.issue, 'hint');
        issue.id = 'dialogue-issue-' + value.id; issue.tabIndex = -1;
        nodes.push(issue);
      }
      if (value.task_chat) {
        const peer = (state.peers || []).find(item => item.conversation_id === value.task_chat && item.turn_id === value.id);
        const card=element('article',undefined,'turn assistant-task');card.setAttribute('aria-label','Task update');
        const title = value.task_title || (snapshot.tasks || []).find(task => task.id === value.task_chat)?.title || value.text;
        card.append(taskHandoff({ id: value.task_chat, title, emoji: value.task_emoji, state: peer?.state || (value.task_result ? 'completed' : ''), continuing: !!value.task_continued, request: value.text,
          open: () => void execute(() => openTaskConversation(value.task_chat)) }));
        if (value.task_result || peer?.summary) { const result = element('div', undefined, 'response-content'); result.append(prose(value.task_result || peer.summary)); filePreviews.decorate(result, peer?.run_id); card.append(result); }
        // The task's answer takes Reply and React, as a direct reply would.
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
    if (value.result && value.result.title !== 'Context and sources') meta.append(button(value.result.title || "Details", () => openDetail(value.result.title || "Details", describeResult(value.result))));
    for (const file of value.bundle?.Artifacts || []) if (file.Valid) meta.append(fileButton(file.Path, { kind: "output", bundle: value.bundle.Path, path: file.Path }, context));
    for (const id of value.input_ids || []) meta.append(fileButton(id.split("/").at(-1), { kind: "upload", id }, context));
    const contextRun = answerContextRun(value);
    if (contextRun && value.role !== 'You') meta.append(contextSources(contextRun, context));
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
      response = value.role === "Hot Cross Buns" && value.text ? article : undefined;
    }
  }
  for (const node of nodes) filePreviews.decorate(node, node.dataset.fileRun);
  // Redrawing replaces every message, so keep keyboard focus on the same
  // control of the same message when it still exists.
  const transcript = $("transcript"), active = document.activeElement;
  const focusAt = transcript.contains(active) && active !== transcript && focusPath(active, transcript);
  transcript.replaceChildren(...nodes);
  if (focusAt) restoreFocus(transcript, focusAt);
  find.refresh(state.conversation_id || context);
  for (const complete of completions) requestAnimationFrame(complete);
  reading.after();
}
function renderWork(state) {
  const context = snapshot.context;
  const recovery = state.showRecovery && !state.running && !state.working && snapshot.connection === 'connected';
  const key = JSON.stringify([context, state.running, state.cancelling, state.working, state.approval?.id, state.needsApproval, state.plans, recovery, state.queue?.map(item => [item.id, item.can_resume, item.interrupted]), state.requests_recovered, state.composer?.readiness, state.external, snapshot.connection]);
  if (key === workKey) return;
  workKey = key;
  const nodes = [];
  if (snapshot.connection === "disconnected") nodes.push(button("Reconnect", () => void execute(() => call({ op: "reconnect" }))));
  else if (state.needsApproval && !state.approval) nodes.push(element("span", "Waiting for exact review details…", "hint"));
  if (!state.running && !state.working && state.composer?.readiness?.state && state.composer.readiness.state !== "configured" && !state.panel) {
    nodes.push(element("span", state.composer.readiness.issue || "Choose a model to start.", "hint"));
  }
  for (const plan of state.plans || []) if (plan.digest) nodes.push(button(plan.questions?.length ? 'Answer plan questions' : "Review plan", () => showPlan(plan, context, state.conversation_id)));
  if (recovery) nodes.push(button("Review recovery", () => void execute(() => showTaskDetails())));
  if (state.queue?.length) nodes.push(button(state.queue.length + " queued", () => {
    const queueAction = (item, action) => () => void execute(async () => {
      await frame({ type: 'queue', queue: { id: item.id, request_id: crypto.randomUUID(), action } }, context);
      dialog.close();
    });
    const idle = !state.running && !state.working;
    const intro = state.requests_recovered
      ? element('p', 'Hot Cross Buns restarted. These messages wait for you: send, resume or remove each one, and the queue continues on its own.', 'hint')
      : undefined;
    openDetail("Queued messages", ...(intro ? [intro] : []), ...state.queue.map(item => {
      const row = element('section');
      row.append(element("p", item.text));
      if (item.interrupted) row.append(element('p', item.can_resume ? 'Interrupted · can resume from its checkpoint' : 'Interrupted · no safe checkpoint, so sending starts it again', 'hint'));
      const actions = element('div', undefined, 'work-actions');
      if (item.can_resume && idle) actions.append(button('Resume from checkpoint', queueAction(item, 'resume'), 'send approval-primary'));
      if (idle) actions.append(button(item.interrupted ? 'Send again' : 'Send now', queueAction(item, 'run'), item.can_resume ? undefined : 'send approval-primary'));
      actions.append(button('Remove', queueAction(item, 'remove')));
      row.append(actions);
      return row;
    }));
  }));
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
const events = liveEvents("/api/events", ['capture', 'browser-link']);
// Tells an open page that the app was updated underneath it.
let build;
function updateNotice() {
  if (document.querySelector('.update-notice')) return;
  const box = element('div', undefined, 'update-notice'); box.setAttribute('role', 'status');
  const reload = element('button', 'Reload'); reload.type = 'button'; reload.addEventListener('click', () => location.reload());
  box.append(element('span', 'Hot Cross Buns was updated. Reload to use the new version.'), reload);
  document.body.append(box);
}
const sharing = browserSharing({ context: () => snapshot.context, events, dialog,
  open: root => { showHistory(false); openDetail('Browser sharing', root); },
});
events.addEventListener('capture', async ({ data }) => {
  const context = JSON.parse(data);
  if (draft?.context !== context || draft.correction || pending) return;
  const current = draft;
  try {
    const saved = await call({ op: 'draft', context });
    if (draft === current && snapshot.context === context && !saved.correction && !pending) {
      showDraft({ ...current, uploads: saved.uploads });
    }
  } catch (error) { issue = error.message; status(); }
});
events.onopen = () => { online = true; renderLiveActivity(snapshot.state || {}); renderStreaming(snapshot.state || {}); renderProgress(); controls(); status(); };
events.onerror = () => { online = false; renderLiveActivity(snapshot.state || {}); renderStreaming(snapshot.state || {}); renderProgress(); controls(); status(); };
// A paired phone keeps the last state it saw and shows it, read-only, while
// the laptop sleeps. The laptop's own page reaches it over loopback and keeps
// nothing.
const onPhone = !['127.0.0.1', 'localhost', '[::1]'].includes(location.hostname);
const saved = onPhone ? offlineStore() : undefined;
let offlineAt;
if (onPhone && navigator.serviceWorker) {
  navigator.serviceWorker.register('/sw.js').then(() => navigator.serviceWorker.ready).then(worker => worker.active?.postMessage({
    type: 'keep', urls: ['/', ...performance.getEntriesByType('resource').map(entry => entry.name)],
  })).catch(() => {});
  setTimeout(async () => {
    if (online) return;
    const reach = await laptopState();
    if (reach === 'unpaired') { await saved.forget(); navigator.serviceWorker.controller?.postMessage({ type: 'forget' }); return; }
    if (reach !== 'unreachable' || online) return;
    const last = await saved.load();
    if (!last || online) return;
    offlineAt = last.at;
    // Never connected: nothing here may look live or send.
    events.onmessage({ data: JSON.stringify({ ...last.snapshot, connection: 'saved', switching: false }) }, true);
  }, 4000);
}
events.onmessage = ({ data }, fromSaved = false) => {
  const previous = snapshot;
  snapshot = JSON.parse(data);
  if (!fromSaved) { offlineAt = undefined; saved?.remember(snapshot); }
  if (snapshot.build) { if (build && build !== snapshot.build) updateNotice(); build ||= snapshot.build; }
  const state = snapshot.state || {};
  if(snapshot.connection==='connected'&&!snapshot.switching)intro.observe(snapshot.context);
  const receipt = state.uploadResult;
  if (receipt?.request_id === pending?.id && pending) {
    if (!receipt.error) acceptMessage(receipt.request_id);
    else { pending = undefined; remember(":pending", null); issue = receipt.error; }
  }
  $("title").textContent = state.primary ? "Hot Cross Buns" : state.title && !["Hot Cross Buns","New chat"].includes(state.title) ? state.title : "Task details";
  if (!state.primary && state.task_thread && state.conversation_id) { const bread = element('span', taskBread(state.conversation_id, state.task_emoji), 'task-bread'); bread.setAttribute('aria-hidden', 'true'); $('title').prepend(bread, document.createTextNode(' ')); }
  input.placeholder = state.primary ? "Message Hot Cross Buns…" : "Reply about this task…";
  $('title').classList.toggle('sr-only',!!state.primary);
  document.title = !state.primary && state.conversation_id ? $("title").textContent + " · Hot Cross Buns" : "Hot Cross Buns";
  reviews.observe(snapshot.connection === 'connected' && !snapshot.switching ? snapshot.context : undefined,
    JSON.stringify([state.running, state.working, state.dialogue?.length, state.messages?.length, (snapshot.tasks || []).map(task => [task.id, task.state])]));
  renderProgress();
  renderTranscript(state);
  renderLiveActivity(state);
  renderStreaming(state);
  renderWork(state);
  renderPanel(state.panel);
  if (online && previous.state?.conversation_id && state.conversation_id && previous.state.conversation_id !== state.conversation_id) chatMotion.reveal();
  controls();
  status();
  if (previous.context !== snapshot.context || previous.connection !== "connected" && snapshot.connection === "connected" || previous.switching && !snapshot.switching && draft?.context !== snapshot.context) void loadDraft();
  openNotice();
};

export function paletteCommands() {
  const commands = [
    { label: 'Past work', action: () => document.dispatchEvent(new Event('open-past-work')) },
    { label: 'Find in this chat', action: find.open },
    { label: 'Jump to latest', action: reading.latest },
    { label: 'Task details', action: () => void execute(() => showTaskDetails()) },
    { label: 'Tasks', action: agents.open },
    ...(!inspector.trigger.hidden ? [{ label: 'Terminals and servers', action: inspector.open }] : []),
    { label: 'Agent edits and commands', action: () => openAgentChanges() },
    { label: 'Scheduled tasks', action: scheduled.open },
    { label: 'What needs me', action: () => void execute(() => backendRoute('/overview')) },
    { label: 'Use a saved skill', group: 'Memory', action: () => void execute(() => navigate('/memory', { initialCategory: 'Routines' })) },
    { label: 'Skills and routines', action: () => void execute(() => backendRoute('/routines')) },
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
    items: page.items.filter(item=>item.id!==snapshot.state?.primary_conversation_id).map(item => ({ label: item.title || 'Retained work', group: 'Past work', action: () => void execute(async () => {
      await flush();
      await call({ op: 'open-chat', context, selection: item.selection });
    }) })),
    next: page.next,
    notice: page.incomplete || page.skipped ? 'Some past work could not be read. Reopen to retry.' : '',
  };
}
