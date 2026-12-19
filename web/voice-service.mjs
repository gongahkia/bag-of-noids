import { randomUUID } from 'node:crypto';
import { MAX_AUDIO_BYTES, runSpeechRequest } from '../app-host/src/voice.mjs';
import { defaultElevenVoice, elevenLabs, elevenSpeechLimit } from './elevenlabs.mjs';
import { selectVoiceReply, voiceText } from './public/voice-reply.mjs';
import { activeVoiceControl } from './run-control.mjs';

// Must match the providers Go accepts (internal/config/desktop.go); a test
// checks the two lists agree.
export const VOICE_PROVIDERS = ['whisper-local', 'apple-speech', 'parakeet', 'openai', 'gemini', 'groq', 'mistral', 'together', 'deepgram', 'elevenlabs', 'xai', 'cartesia', 'assemblyai', 'soniox', 'openai-compatible'];
// On-device providers are free and fast enough to show live text while recording.
const ON_DEVICE_PROVIDERS = ['whisper-local', 'apple-speech', 'parakeet'];
// Speech-only services have no place in Provider setup, so their keys are
// saved here, in the Keychain, and reach the Go speech helper as these
// environment variables. ElevenLabs shares the live-voice key.
export const SPEECH_KEYS = {
  elevenlabs: { secret: 'elevenlabs', env: 'ELEVENLABS_API_KEY' },
  deepgram: { secret: 'speech-deepgram', env: 'DEEPGRAM_API_KEY' },
  cartesia: { secret: 'speech-cartesia', env: 'CARTESIA_API_KEY' },
  assemblyai: { secret: 'speech-assemblyai', env: 'ASSEMBLYAI_API_KEY' },
  soniox: { secret: 'speech-soniox', env: 'SONIOX_API_KEY' },
};

// Audio grants belong to a backend instance as well as a conversation. They
// expire and are consumed once; switching away invalidates outstanding work.
export function browserVoice(host, { run = runSpeechRequest, now = Date.now, eleven: fixed, secrets } = {}) {
  // Live voice works without any key (local Whisper and this computer's
  // voices). ElevenLabs is optional: a key saved in Settings (the Keychain)
  // or ELEVENLABS_API_KEY in the environment turns it on.
  let eleven = fixed || elevenLabs(host.env);
  const reloadEleven = async () => {
    if (fixed || !secrets) return;
    const [key, voice] = await Promise.all([secrets.get('elevenlabs'), secrets.get('elevenlabs-voice')]);
    eleven = elevenLabs({ ...host.env, ...(key ? { ELEVENLABS_API_KEY: key, ELEVENLABS_VOICE_ID: voice || host.env?.ELEVENLABS_VOICE_ID || defaultElevenVoice } : {}) });
  };
  // Saved speech keys, loaded once and refreshed when one is saved or removed.
  let speechEnv = {};
  const reloadSpeechKeys = async () => {
    if (!secrets) return;
    const next = {};
    for (const { secret, env } of Object.values(SPEECH_KEYS)) {
      const value = await secrets.get(secret).catch(() => null);
      if (value) next[env] = value;
    }
    speechEnv = next;
  };
  const ready = Promise.all([reloadEleven(), reloadSpeechKeys()]).catch(() => {});
  const grants = new Map();
  let closed = false, configuring = false, revision = 0, download, live;
  const current = grant => !closed && grant.owner === host.backend && grant.context === host.context && !host.sessions.switching && !host.backend?.closed && !host.backend?.state?.panel && !host.backend?.state?.external;
  const check = context => {
    host.mutable();
    if (closed || context !== host.context || host.sessions.switching || host.backend.state?.panel) throw new Error('Return to the original chat before using voice.');
  };
  const call = (request, signal) => run(host.binary, host.workspace, { ...host.env, ...speechEnv }, request, signal);
  const projection = ({ realtime_issue: issue, ...value }) => ({
    ...value, realtime: issue ? { ready: false, issue } : eleven.status,
  });
  const verifyLiveRoute = (status, route) => {
    if (status.realtime_issue) throw new Error(status.realtime_issue);
    if (!status.preferences?.enabled || !status.preferences?.realtime || route !== status.route) {
      throw new Error('Enable ElevenLabs in Models → Voice, then start the conversation again.');
    }
  };
  const review = state => state?.approval || state?.pending_approval || state?.needsApproval ||
    (state?.plans || state?.task_plans)?.some(plan => plan.state === 'queued' && plan.phase === 'review');
  const endLive = () => {
    if (!live) return;
    clearTimeout(live.timer);
    live.controller.abort();
    live = undefined;
  };
  const findLive = (id, context) => {
    changed();
    if (!live || live.id !== id || live.context !== context || !live.ready) throw new Error('Open a live voice session in this chat first.');
    return live;
  };
  const changed = () => {
    for (const [id, grant] of grants) if (!current(grant) || (!grant.used && grant.expires <= now())) { grant.controller.abort(); grants.delete(id); }
    if (download && !current(download)) download.controller.abort();
    if (live && (!current(live) || live.expires <= now() || review(live.owner.state))) endLive();
  };
  host.on('change', changed);
  return {
    async action(body) {
      check(body.context); changed();
      const { action } = body;
      if (action === 'cancel-download') {
        if (download?.context === body.context) download.controller.abort();
        return {};
      }
      if (action === 'cancel') {
        const grant = grants.get(body.grant);
        if (grant?.context === body.context) { grant.controller.abort(); grants.delete(body.grant); }
        return {};
      }
      const owner = host.backend, context = host.context;
      if (action === 'status') {
        await ready;
        const status = await call({ action: 'status' });
        check(context); if (owner !== host.backend) throw new Error('The voice conversation changed.');
        return projection(status);
      }
      if (action === 'realtime-stop') {
        if (live?.id === body.session && live.context === context) endLive();
        return {};
      }
      if (action === 'realtime-status') {
        findLive(body.session, context);
        return {};
      }
      if (action === 'realtime-start') {
        if (live || grants.size || configuring) throw new Error('Finish the current voice session first.');
        const settingsRevision = revision;
        const status = await call({ action: 'status' });
        check(context); changed();
        if (owner !== host.backend || live || grants.size || configuring || revision !== settingsRevision ||
            review(owner.state) || owner.state?.dialogue_busy || owner.state?.pending_operation ||
            (owner.state?.running && (!body.control || activeVoiceControl(host)?.id !== body.control)) ||
            (body.control && activeVoiceControl(host)?.id !== body.control)) throw new Error('Finish the current chat step before starting live voice.');
        verifyLiveRoute(status, body.route);
        const operation = { id: randomUUID(), owner, context, route: status.route, expires: now() + 300000, controller: new AbortController() };
        live = operation;
        operation.timer = setTimeout(endLive, 300000);
        operation.timer.unref?.();
        try {
          const token = await eleven.start(operation.controller.signal);
          if (live !== operation || !current(operation)) throw new Error('The voice conversation changed.');
          operation.ready = true;
          return { ...token, session: operation.id };
        } catch (error) {
          if (live === operation) endLive();
          throw error;
        }
      }
      if (action === 'authorize') {
        if (live || grants.size >= 8 || configuring) throw new Error('Finish the current recordings before starting another.');
        const settingsRevision = revision;
        const status = await call({ action: 'status' });
        check(context); if (owner !== host.backend) throw new Error('The voice conversation changed.');
        changed();
        if (live || grants.size >= 8 || configuring || revision !== settingsRevision) throw new Error('Voice changed. Start a new recording.');
        if (!status.ready) throw new Error(status.issue || 'Set up a voice provider first.');
        if (typeof body.route !== 'string' || body.route !== status.route) throw new Error('The voice destination changed. Review Voice settings before recording.');
        const id = randomUUID();
        const preview = ON_DEVICE_PROVIDERS.includes(status.provider);
        grants.set(id, { context, owner, route: status.route, preview, expires: now() + 150000, controller: new AbortController() });
        return { grant: id, max_seconds: 120, max_audio_bytes: MAX_AUDIO_BYTES, ...(preview ? { preview } : {}) };
      }
      if (action === 'configure') {
        const p = body.preferences;
        if (!p || typeof p !== 'object' || Array.isArray(p) || Object.keys(p).some(key => !['enabled', 'provider', 'model', 'language', 'realtime'].includes(key)) || (p.enabled !== undefined && typeof p.enabled !== 'boolean') || (p.realtime !== undefined && typeof p.realtime !== 'boolean') || !VOICE_PROVIDERS.includes(p.provider) || typeof p.model !== 'string' || p.model.length > 128 || typeof (p.language ?? '') !== 'string' || (p.language ?? '').length > 32) throw new Error('Choose valid voice settings.');
        if (configuring) throw new Error('Wait for the current voice settings change.');
        configuring = true;
        revision++;
        // Reconfiguration revokes capture consent even when the chat is unchanged.
        for (const grant of grants.values()) grant.controller.abort(); grants.clear();
        endLive();
        try {
          const status = await call({ action: 'configure', preferences: p });
          await owner.refreshPreferences();
          check(context); if (owner !== host.backend) throw new Error('The voice conversation changed.');
          return projection(status);
        } finally { configuring = false; }
      }
      if (action === 'download') {
        if (download || live || !['tiny', 'base', 'small'].includes(body.model)) throw new Error('Finish the current voice session or download and choose a listed Whisper model.');
        const operation = { context, owner, controller: new AbortController() }; download = operation;
        try {
          const result = await call({ action: 'download', model: body.model }, operation.controller.signal);
          if (!current(operation)) throw new Error('The voice conversation changed.');
          return result;
        } finally { if (download === operation) download = undefined; }
      }
      throw new Error('This voice action is unavailable.');
    },
    stopLive() { revision++; endLive(); },
    checkLive(context, id) { findLive(id, context); },
    noteLiveTurn(context, id, submission) {
      if (live?.id === id && live.context === context) {
        live.submission = submission;
        live.spoken = false;
      }
    },
    async speak(body, state, signal) {
      const operation = findLive(body?.session, body?.context);
      const submission = operation.submission;
      if (operation.spoken || !submission || submission.dialogueId !== body.dialogueId ||
          (!submission.controlReply && (state.running || state.working || state.dialogue_busy)) || review(state)) {
        throw new Error('Wait for the completed voice reply.');
      }
      const reply = selectVoiceReply(state, submission);
      const text = typeof reply === 'string' ? voiceText(reply).slice(0, elevenSpeechLimit) : '';
      if (!text) throw new Error('Open the chat to read this reply.');
      operation.spoken = true;
      const active = AbortSignal.any([signal, operation.controller.signal]);
      const status = await call({ action: 'status' }, active);
      verifyLiveRoute(status, operation.route);
      findLive(body.session, body.context);
      active.throwIfAborted();
      if (operation.submission !== submission) throw new Error('This voice reply has moved on.');
      return eleven.synthesize(text, active);
    },
    async transcribe(id, bytes, mediaType, disconnected, preview = false) {
      changed();
      const grant = grants.get(id);
      if (!grant || grant.used || !current(grant)) throw new Error('Start a new recording in this chat.');
      if (!bytes.length || bytes.length > MAX_AUDIO_BYTES || mediaType !== 'audio/wav') throw new Error('Record up to two minutes of PCM WAV audio.');
      const recording = { media_type: mediaType, data: bytes.toString('base64') };
      if (preview) {
        if (!grant.preview || grant.previewing || now() < (grant.nextPreview || 0)) throw new Error('Live preview is unavailable for this recording.');
        grant.nextPreview = now() + 1200;
        const signal = disconnected ? AbortSignal.any([grant.controller.signal, disconnected]) : grant.controller.signal;
        const pending = grant.previewing = call({ action: 'preview', route: grant.route, recording }, signal);
        try {
          const result = await pending;
          if (!current(grant) || grant.used || signal.aborted) throw new Error('Dictation preview ended.');
          return { context: grant.context, text: result.text };
        } finally { grant.previewing = undefined; }
      }
      grant.used = true;
      const abort = () => grant.controller.abort(); disconnected?.addEventListener('abort', abort, { once: true });
      if (disconnected?.aborted) abort();
      try {
        if (grant.previewing) await grant.previewing.catch(() => {});
        if (grant.controller.signal.aborted) throw new Error('Dictation cancelled or chat changed. Your draft is kept.');
        const result = await call({ action: 'transcribe', route: grant.route, recording }, grant.controller.signal);
        if (!current(grant) || grant.controller.signal.aborted) throw new Error('Dictation cancelled or chat changed. Your draft is kept.');
        if (typeof result.text !== 'string' || Buffer.byteLength(result.text) > 128 * 1024) throw new Error('The transcript is too large. Try a shorter recording.');
        return { context: grant.context, text: result.text };
      } finally { disconnected?.removeEventListener('abort', abort); grants.delete(id); }
    },
    // Saving or removing a speech-only service's key (laptop only).
    async saveSpeechKey(provider, key) {
      const entry = SPEECH_KEYS[provider];
      if (!entry || provider === 'elevenlabs') throw new Error('Choose a listed transcription service.');
      if (!secrets) throw new Error('Saving keys is unavailable here.');
      await secrets.set(entry.secret, key);
      await reloadSpeechKeys(); revision++; changed();
      return { saved: true };
    },
    async removeSpeechKey(provider) {
      const entry = SPEECH_KEYS[provider];
      if (!entry || provider === 'elevenlabs') throw new Error('Choose a listed transcription service.');
      if (!secrets) return { saved: false };
      await secrets.remove(entry.secret);
      await reloadSpeechKeys(); revision++; changed();
      return { saved: false };
    },
    // Saving or removing the optional ElevenLabs key (laptop only).
    async saveKey(key, voice) {
      if (!secrets) throw new Error('Saving keys is unavailable here.');
      if (voice !== undefined && voice !== '' && !/^[a-zA-Z0-9]{1,64}$/.test(voice)) throw new Error('Paste an ElevenLabs voice ID (letters and digits).');
      await secrets.set('elevenlabs', key);
      if (voice) await secrets.set('elevenlabs-voice', voice); else await secrets.remove('elevenlabs-voice');
      await Promise.all([reloadEleven(), reloadSpeechKeys()]); revision++; changed();
      return { saved: true };
    },
    async removeKey() {
      if (!secrets) return { saved: false };
      endLive();
      await secrets.remove('elevenlabs'); await secrets.remove('elevenlabs-voice');
      await Promise.all([reloadEleven(), reloadSpeechKeys()]); revision++; changed();
      return { saved: false };
    },
    async keyStatus() {
      const saved = secrets ? !!(await secrets.get('elevenlabs')) : false;
      const speech = {};
      for (const [provider, { env }] of Object.entries(SPEECH_KEYS)) speech[provider] = speechEnv[env] ? 'saved' : host.env?.[env] ? 'environment' : 'none';
      return { eleven_key: saved ? 'saved' : host.env?.ELEVENLABS_API_KEY ? 'environment' : 'none', speech_keys: speech };
    },
    close() { closed = true; changed(); download?.controller.abort(); host.off('change', changed); },
  };
}
