import { decorateIcons } from './icons.mjs';
import { captureSpeech } from './voice-capture.mjs';
import { voiceController } from './voice-controller.mjs';
import { voicePlayback } from './voice-playback.mjs';
import { selectVoiceReply } from './voice-reply.mjs';
import { realtimeVoice, realtimeVoiceAvailable } from './voice-realtime.mjs';

const popup = document.querySelector('#voice-popup');
const phaseLabel = document.querySelector('#voice-popup-phase');
const detail = document.querySelector('#voice-popup-detail');
const meter = [...document.querySelectorAll('#voice-popup-meter i')];
const native = window.webkit?.messageHandlers?.voicePopup;
let session, state = {}, route;
const reviewNeeded = () => state.approval || state.plans?.some(plan => plan.state === 'queued' && plan.phase === 'review') || state.peers?.some(peer => peer.state === 'review');
const cannotRecord = () => !!reviewNeeded() || state.working || (state.running && !state.voiceControl);

decorateIcons();

async function request(path, body, signal) {
  const response = await fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal });
  const value = await response.json();
  if (!response.ok) throw new Error(value.error || 'The local assistant could not complete this request.');
  return value;
}

function render(phase, message = '') {
  popup.dataset.phase = phase;
  phaseLabel.textContent = ({ connecting: 'Connecting…', starting: 'Opening microphone…', recording: 'Listening',
    transcribing: 'Transcribing…', sending: 'Sending…', waiting: 'Working…', speaking: 'Speaking', idle: 'Voice ended',
    review: 'Review in Bag of Noids', issue: 'Voice paused' })[phase];
  detail.textContent = message;
  detail.hidden = !message;
  native?.postMessage(message ? 'expand' : 'compact');
  if (phase !== 'recording') meter.forEach(bar => bar.style.removeProperty('--level'));
}

const voice = voiceController({
  authorize: (route, context) => request('/api/voice', { action: 'authorize', route, context }),
  cancelGrant: (grant, context) => request('/api/voice', { action: 'cancel', grant, context }),
  async transcribe(grant, audio, signal) {
    const response = await fetch('/api/voice/audio?grant=' + encodeURIComponent(grant), {
      method: 'POST', headers: { 'Content-Type': 'audio/wav' }, body: audio, signal,
    });
    const value = await response.json();
    if (!response.ok) throw new Error(value.error || 'Transcription failed.');
    return value;
  },
  async capture(options) {
    try {
      return await captureSpeech({ ...options, onLevel(level) {
        if (!session || voice.state.phase !== 'recording') return;
        meter.forEach((bar, i) => bar.style.setProperty('--level', Math.min(1, level * (1 - Math.abs(i - 3) * 0.17))));
      } });
    } catch (error) {
      if (error.name === 'NotAllowedError') throw new Error('Allow microphone access for Bag of Noids Voice in macOS System Settings.');
      throw error;
    }
  },
  draft: () => ({ context: state.context, allowed: session?.context === state.context && state.connected && !state.panel && !state.external,
    running: cannotRecord(), control: state.voiceControl, messages: state.messages, text: '', files: 0 }),
  async submit(context, text, control) {
    const result = await request('/api/action', { op: 'voice-popup-turn', context, text, id: crypto.randomUUID(), voice_control: control });
    return { ...result, text: text.trim() };
  },
  ...voicePlayback(),
  selectReply: selectVoiceReply,
  changed({ phase, issue }) {
    if (!session) return;
    render(issue ? (issue.includes('needs review') ? 'review' : 'issue') : phase, issue);
    if (phase === 'waiting') queueMicrotask(() => void voice.update(state, route));
  },
});

const realtime = realtimeVoice({
  action: body => request('/api/voice', body),
  draft: () => ({ context: state.context, allowed: session?.context === state.context && state.connected && !state.panel && !state.external,
    running: cannotRecord(), control: state.voiceControl, text: '', files: 0 }),
  submit: (context, text, session, control) => request('/api/action', { op: 'voice-popup-turn', context, text, voice_session: session, voice_control: control, id: crypto.randomUUID() }),
  onLevel(level) {
    if (!session || realtime.state.phase !== 'recording') return;
    meter.forEach((bar, i) => bar.style.setProperty('--level', Math.min(1, level * (1 - Math.abs(i - 3) * 0.17))));
  },
  changed({ phase, issue }) {
    if (session) render(issue ? (issue.includes('needs review') ? 'review' : 'issue') : phase, issue);
  },
});

function cancelVoice(message) {
  if (realtime.state.live) realtime.cancel(message);
  else voice.cancel(message);
}

function hide() {
  session?.events.close();
  session = undefined;
  cancelVoice();
  state = {};
  route = undefined;
  popup.inert = true;
  popup.classList.remove('is-visible');
}

async function start(current) {
  try {
    if (cannotRecord()) throw new Error('This conversation is preparing a step. Open Bag of Noids to see its progress.');
    const status = await request('/api/voice', { action: 'status', context: current.context });
    if (session !== current || current.context !== state.context || !state.connected) return;
    if (status.preferences?.realtime) {
      if (!status.preferences.enabled || !status.realtime?.ready) throw new Error(status.realtime?.issue || 'Enable live voice in Models → Voice.');
      if (!realtimeVoiceAvailable()) throw new Error('Live voice capture or playback is unavailable in this window.');
      void realtime.update(state);
      await realtime.listen(status.route);
      return;
    }
    if (!status.ready) throw new Error(status.issue || 'Set up transcription in Bag of Noids → Settings → Voice.');
    if (!navigator.mediaDevices?.getUserMedia || !window.MediaRecorder || !window.speechSynthesis) {
      throw new Error('Voice capture or playback is unavailable in this window.');
    }
    route = status.route;
    await voice.listen(route, true);
  } catch (error) {
    if (session === current) cancelVoice(error.message);
  }
}

function show() {
  if (session) return;
  render('connecting');
  popup.inert = false;
  popup.classList.add('is-visible');
  const events = new EventSource('/api/events');
  const current = { events };
  session = current;
  events.onmessage = event => {
    if (session !== current) return;
    const snapshot = JSON.parse(event.data);
    state = { ...snapshot.state, context: snapshot.context, tasks: snapshot.tasks,
      voiceControl: snapshot.voiceControl,
      approval: snapshot.state?.approval || snapshot.state?.needsApproval,
      connected: snapshot.connection === 'connected' && !snapshot.switching };
    if (current.context && (current.context !== state.context || !state.connected)) {
      events.close();
      cancelVoice('The active chat changed or disconnected. Open voice again to continue.');
      return;
    }
    if (!current.context && state.connected && state.context) {
      current.context = state.context;
      if (!reviewNeeded()) { void start(current); return; }
    }
    if (reviewNeeded()) {
      if (!current.reviewPaused) cancelVoice('Your reply needs review in the chat.');
      current.reviewPaused = true;
    } else if (current.reviewPaused && !cannotRecord()) {
      current.reviewPaused = false;
      void start(current);
    } else if (realtime.state.live) void realtime.update(state);
    else void voice.update(state, route);
  };
  events.onerror = () => {
    if (session !== current) return;
    events.close();
    cancelVoice('The local assistant disconnected. Open voice again to reconnect.');
  };
}

function end(action) {
  hide();
  native?.postMessage(action);
}

document.querySelector('#voice-popup-stop').onclick = () => end('close');
document.querySelector('#voice-popup-open').onclick = () => end('open-chat');
document.addEventListener('keydown', event => { if (event.key === 'Escape') end('close'); });
window.addEventListener('pagehide', hide);
window.noidsVoicePopup = { show, hide };
native?.postMessage('ready');
