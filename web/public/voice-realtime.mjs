import { selectVoiceReply } from './voice-reply.mjs';

const sampleRates = new Set([8000, 16000, 22050, 24000, 44100, 48000]);
const speechRate = 24000;
const reviewNeeded = value => value.approval || value.needsApproval || value.plans?.some(plan => plan.state === 'queued' && plan.phase === 'review');

export function realtimeVoiceAvailable(environment = globalThis) {
  return !!(environment.navigator?.mediaDevices?.getUserMedia && environment.AudioContext && environment.AudioWorkletNode && environment.WebSocket);
}

export function realtimeVoice({ environment = globalThis, action, submit, draft, changed, onLevel, heard,
  openAudio = openRealtimeAudio, renderSpeech = streamSpeech }) {
  let active, phase = 'idle', issue = '', snapshot = {};
  const emit = (next, message = '') => {
    phase = next;
    issue = message;
    changed({ phase, issue, live: next !== 'idle' });
  };
  const stopPlayback = op => {
    op.playback?.abort();
    op.playback = undefined;
  };
  function cancel(message = '') {
    const op = active;
    active = undefined;
    if (op) {
      clearInterval(op.heartbeat);
      clearTimeout(op.connectTimer);
      stopPlayback(op);
      op.audio?.close();
      if (op.lease) void action({ action: 'realtime-stop', session: op.lease.session, context: op.context }).catch(() => {});
    }
    emit('idle', message);
  }
  async function listen(route) {
    if (active) return;
    const initial = draft();
    if (!initial.allowed || initial.running || initial.text?.trim() || initial.files || initial.quoted || initial.correction) {
      throw new Error('Open an editable chat and finish the current draft or task before starting live voice.');
    }
    const op = { context: initial.context, initial };
    active = op;
    emit('starting');
    try {
      const lease = await action({ action: 'realtime-start', route, context: op.context, ...(initial.control ? { control: initial.control } : {}) });
      if (active !== op) {
        void action({ action: 'realtime-stop', session: lease.session, context: op.context }).catch(() => {});
        return;
      }
      op.lease = lease;
      op.connectTimer = setTimeout(() => {
        if (active === op) cancel('ElevenLabs did not open the microphone stream.');
      }, 20000);
      op.heartbeat = setInterval(() => {
        void action({ action: 'realtime-status', session: lease.session, context: op.context }).catch(() => {
          if (active === op) cancel('Live voice ended. Review the chat before starting again.');
        });
      }, 3000);
      const audio = await openAudio(environment, lease, {
        current: () => active === op,
        level: onLevel,
        ready: () => {
          clearTimeout(op.connectTimer);
          if (active === op) emit('recording');
        },
        partial: text => {
          if (active !== op) return;
          if (phase === 'speaking' && text.trim().length >= 2) {
            stopPlayback(op);
            emit('recording');
          }
          if (phase === 'recording') heard?.(text);
        },
        committed: text => void accept(op, text),
        failed: message => { if (active === op) cancel(message); },
      });
      if (active !== op) { audio.close(); return; }
      op.audio = audio;
    } catch (error) {
      if (active === op) cancel(error.name === 'NotAllowedError' ? 'Allow microphone access to start live voice.' : error.message);
    }
  }
  async function accept(op, transcript) {
    const text = transcript.trim();
    if (active !== op || !text || !(['recording', 'speaking'].includes(phase) || (phase === 'waiting' && draft().control))) return;
    if (text.length > 8192) { cancel('The spoken turn is too long. Start again with a shorter turn.'); return; }
    const current = draft();
    if (!current.allowed || current.context !== op.context || current.running || current.text?.trim() || current.files || current.quoted || current.correction) {
      cancel('The chat or draft changed while listening. Your draft is kept.');
      return;
    }
    stopPlayback(op);
    emit('sending');
    try {
      op.submission = { ...(await submit(op.context, text, op.lease.session, current.control)), text };
      if (active !== op) return;
      emit('waiting');
      void update(snapshot);
    } catch (error) { if (active === op) cancel(error.message); }
  }
  async function update(value) {
    snapshot = value;
    const op = active;
    if (!op) return;
    if (value.context !== op.context || !value.connected || value.panel || value.external) {
      cancel('Live voice ended because the chat changed or disconnected.');
      return;
    }
    if (reviewNeeded(value)) { cancel('Your reply needs review in the chat.'); return; }
    if (phase !== 'waiting' || (!op.submission?.controlReply && (value.running || value.working))) return;
    const reply = selectVoiceReply(value, op.submission);
    if (reply?.issue) { cancel(reply.issue); return; }
    if (!reply) return;
    const playback = new AbortController();
    op.playback = playback;
    emit('speaking');
    try {
      await renderSpeech(environment, op.audio.context, { context: op.context, session: op.lease.session, dialogueId: op.submission.dialogueId }, playback.signal);
      if (active === op && !playback.signal.aborted) {
        op.playback = undefined;
        emit('recording');
      }
    } catch (error) {
      if (active === op && !playback.signal.aborted) cancel(error.message);
    }
  }
  return { listen, cancel, update, get state() { return { phase, issue, live: !!active }; } };
}

async function openRealtimeAudio(environment, lease, callbacks) {
  const stream = await environment.navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true }, video: false });
  let context, socket, capture;
  function close() {
    stream.getTracks().forEach(track => track.stop());
    capture?.disconnect();
    if (socket && socket.readyState < 2) socket.close();
    if (context?.state !== 'closed') void context?.close().catch(() => {});
  }
  try {
    if (!callbacks.current()) throw new Error('Live voice ended.');
    context = new environment.AudioContext({ sampleRate: 16000 });
    if (!sampleRates.has(context.sampleRate)) throw new Error('This device’s audio sample rate is unavailable for live voice.');
    await context.resume();
    await context.audioWorklet.addModule('/voice-pcm-worklet.js');
    if (!callbacks.current()) throw new Error('Live voice ended.');
    const query = new URLSearchParams({ token: lease.token, model_id: 'scribe_v2_realtime',
      audio_format: 'pcm_' + context.sampleRate, commit_strategy: 'vad', vad_silence_threshold_secs: '0.8' });
    socket = new environment.WebSocket('wss://api.elevenlabs.io/v1/speech-to-text/realtime?' + query);
    capture = new environment.AudioWorkletNode(context, 'noids-voice-pcm');
    let ready = false;
    socket.onmessage = event => {
      if (!callbacks.current()) return;
      let message;
      try { message = JSON.parse(event.data); }
      catch { callbacks.failed('ElevenLabs returned an invalid speech event.'); return; }
      if (message.message_type === 'session_started') { ready = true; callbacks.ready(); }
      else if (message.message_type === 'partial_transcript' && typeof message.text === 'string') callbacks.partial(message.text);
      else if (message.message_type === 'committed_transcript' && typeof message.text === 'string') callbacks.committed(message.text);
      else if (message.error || message.message_type === 'rate_limited') callbacks.failed('ElevenLabs could not continue the transcription stream.');
    };
    socket.onerror = () => callbacks.failed('Could not connect to ElevenLabs live transcription.');
    socket.onclose = () => callbacks.failed('The ElevenLabs voice session ended. Start another session to continue.');
    capture.port.onmessage = event => {
      if (!callbacks.current() || !ready || socket.readyState !== 1) return;
      if (socket.bufferedAmount > 1024 * 1024) { callbacks.failed('The voice connection fell behind. Start again to continue.'); return; }
      const samples = new Int16Array(event.data);
      let sum = 0;
      for (const sample of samples) sum += (sample / 32768) ** 2;
      callbacks.level?.(Math.min(1, Math.sqrt(sum / samples.length) * 8));
      const data = new Uint8Array(event.data);
      socket.send(JSON.stringify({ message_type: 'input_audio_chunk', audio_base_64: environment.btoa(String.fromCharCode(...data)), sample_rate: context.sampleRate }));
    };
    const microphone = context.createMediaStreamSource(stream);
    microphone.connect(capture);
    capture.connect(context.destination);
    return { context, close };
  } catch (error) { close(); throw error; }
}

async function streamSpeech(environment, audio, body, signal) {
  const response = await environment.fetch('/api/voice/speech', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal });
  if (!response.ok) {
    const detail = await response.json().catch(() => ({}));
    throw new Error(detail.error || 'Speech playback failed. Your reply is in the chat.');
  }
  if (!response.body) throw new Error('The speech stream is unavailable. Your reply is in the chat.');
  const reader = response.body.getReader(), sources = new Set();
  const stop = () => {
    for (const source of sources) source.stop();
    void reader.cancel().catch(() => {});
  };
  signal.addEventListener('abort', stop, { once: true });
  let at = audio.currentTime, remainder, finished;
  try {
    while (!signal.aborted) {
      const { done, value } = await reader.read();
      if (done) break;
      let bytes = value;
      if (remainder !== undefined) {
        bytes = new Uint8Array(value.length + 1);
        bytes[0] = remainder;
        bytes.set(value, 1);
      }
      const samples = bytes.length >> 1;
      remainder = bytes.length % 2 ? bytes.at(-1) : undefined;
      if (!samples) continue;
      const view = new DataView(bytes.buffer, bytes.byteOffset, samples * 2);
      const buffer = audio.createBuffer(1, samples, speechRate), channel = buffer.getChannelData(0);
      for (let i = 0; i < samples; i++) channel[i] = view.getInt16(i * 2, true) / 32768;
      const source = audio.createBufferSource();
      sources.add(source);
      source.buffer = buffer;
      source.connect(audio.destination);
      finished = new Promise(resolve => {
        source.onended = () => { sources.delete(source); source.disconnect(); resolve(); };
      });
      at = Math.max(at, audio.currentTime + 0.03);
      source.start(at);
      at += buffer.duration;
    }
    if (!finished && !signal.aborted) throw new Error('ElevenLabs returned no playable audio.');
    await finished;
  } finally {
    stop();
    signal.removeEventListener('abort', stop);
    reader.releaseLock();
  }
}
