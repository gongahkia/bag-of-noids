import test from 'node:test';
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { readFile } from 'node:fs/promises';
import { browserVoice, VOICE_PROVIDERS } from '../voice-service.mjs';

function setup(run, options = {}) {
  const host = new EventEmitter();
  Object.assign(host, { context: 'chat-a', backend: { state: {}, refreshPreferences: async () => {} }, sessions: {}, mutable() { if (this.backend.closed) throw new Error('Disconnected'); } });
  const calls = [];
  let clock = 0;
  const voice = browserVoice(host, { ...options, now: () => clock, run: async (_binary, _workspace, _env, request, signal) => {
    calls.push(request);
    if (request.action === 'status') return options.status?.() ?? { ready: true, route: 'local-route' };
    if (run) return run(request, signal);
    return { text: 'A spoken request' };
  } });
  return { host, voice, calls, advance: n => { clock += n; }, grant: () => voice.action({ context: host.context, action: 'authorize', route: 'local-route' }) };
}

test('voice grants bind the exact chat, route and one recording; audio never submits a message', async () => {
  const { voice, calls, grant } = setup();
  await assert.rejects(voice.action({ context: 'chat-b', action: 'authorize' }), /original chat/);
  await assert.rejects(voice.action({ context: 'chat-a', action: 'authorize', route: 'another-route' }), /destination changed/);
  const { grant: id } = await grant();
  assert.deepEqual(await voice.transcribe(id, Buffer.from('wav'), 'audio/wav'), { context: 'chat-a', text: 'A spoken request' });
  assert.equal(calls.at(-1).recording.data, Buffer.from('wav').toString('base64'));
  assert.equal(calls.at(-1).route, 'local-route');
  await assert.rejects(voice.transcribe(id, Buffer.from('wav'), 'audio/wav'), /new recording/);
  voice.close();
});

test('only local grants allow a preview, and final transcription waits for its helper', async () => {
  const audio = Buffer.from('wav');
  const cloud = setup(undefined, { status: () => ({ ready: true, route: 'local-route', provider: 'openai' }) });
  const cloudGrant = await cloud.grant();
  await assert.rejects(cloud.voice.transcribe(cloudGrant.grant, audio, 'audio/wav', undefined, true), /preview is unavailable/);
  assert.deepEqual(cloud.calls.map(call => call.action), ['status']);
  cloud.voice.close();

  let finishPreview;
  const local = setup(request => request.action === 'preview'
    ? new Promise(resolve => { finishPreview = resolve; })
    : { text: 'Finished recording' }, { status: () => ({ ready: true, route: 'local-route', provider: 'whisper-local' }) });
  const { grant } = await local.grant();
  const preview = local.voice.transcribe(grant, audio, 'audio/wav', undefined, true);
  const discardedPreview = assert.rejects(preview, /preview ended/);
  const final = local.voice.transcribe(grant, audio, 'audio/wav');
  assert.deepEqual(local.calls.map(call => call.action), ['status', 'preview']);
  finishPreview({ text: 'Interim recording' });
  await discardedPreview;
  assert.equal((await final).text, 'Finished recording');
  await assert.rejects(local.voice.transcribe(grant, audio, 'audio/wav', undefined, true), /new recording/);
  local.voice.close();
});

test('expired, cancelled, oversized and replayed grants cannot transcribe', async () => {
  const { voice, advance, grant } = setup();
  const first = await grant(); advance(150001);
  await assert.rejects(voice.transcribe(first.grant, Buffer.from('wav'), 'audio/wav'), /new recording/);
  const second = await grant();
  await assert.rejects(voice.transcribe(second.grant, Buffer.alloc(8 * 1024 * 1024 + 1), 'audio/wav'), /two minutes/);
  await voice.action({ context: 'chat-a', action: 'cancel', grant: second.grant });
  await assert.rejects(voice.transcribe(second.grant, Buffer.from('wav'), 'audio/wav'), /new recording/);
  voice.close();
});

test('switching away aborts transcription even when its helper ignores cancellation', async () => {
  let finish, signal;
  const { host, voice, grant } = setup((_request, s) => { signal = s; return new Promise(resolve => { finish = resolve; }); });
  const { grant: id } = await grant();
  const result = voice.transcribe(id, Buffer.from('wav'), 'audio/wav');
  host.context = 'chat-b'; host.emit('change');
  assert.equal(signal.aborted, true);
  host.context = 'chat-a'; host.emit('change'); finish({ text: 'Stale' });
  await assert.rejects(result, /cancelled or chat changed/);
  voice.close();
});

test('reconfiguration revokes consent, validates fields and does not expose credentials', async () => {
  const { voice, grant } = setup(); const { grant: id } = await grant();
  await assert.rejects(voice.action({ context: 'chat-a', action: 'configure', preferences: { provider: 'openai', model: '', api_key: 'private' } }), /valid voice settings/);
  await assert.rejects(voice.action({ context: 'chat-a', action: 'configure', preferences: { enabled: 'yes', provider: 'openai', model: '' } }), /valid voice settings/);
  await voice.action({ context: 'chat-a', action: 'configure', preferences: { enabled: false, provider: 'whisper-local', model: 'base' } });
  await assert.rejects(voice.transcribe(id, Buffer.from('wav'), 'audio/wav'), /new recording/);
  voice.close();
});

test('disconnecting the audio request cancels its owned helper', async () => {
  let finish, signal;
  const { voice, grant } = setup((_request, s) => { signal = s; return new Promise(resolve => { finish = resolve; }); });
  const controller = new AbortController(), { grant: id } = await grant();
  const result = voice.transcribe(id, Buffer.from('wav'), 'audio/wav', controller.signal);
  controller.abort(); assert.equal(signal.aborted, true); finish({ text: 'Stale' });
  await assert.rejects(result, /cancelled/); voice.close();
});

test('a model download can be cancelled without blocking normal voice controls', async () => {
  let signal;
  const { voice } = setup((request, s) => { if (request.action === 'download') { signal = s; return new Promise((_resolve, reject) => s.addEventListener('abort', () => reject(new Error('Download cancelled')))); } });
  const operation = voice.action({ context: 'chat-a', action: 'download', model: 'tiny' });
  await voice.action({ context: 'chat-a', action: 'cancel-download' });
  assert.equal(signal.aborted, true); await assert.rejects(operation, /Download cancelled/);
  assert.ok(await voice.action({ context: 'chat-a', action: 'status' })); voice.close();
});

test('live speech is scoped to the completed Noids reply and aborted when review starts', async () => {
  const spoken = [];
  const { host, voice, grant } = setup(undefined, {
    status: () => ({ route: 'local-route', preferences: { enabled: true, realtime: true } }),
    eleven: {
      status: { ready: true },
      start: async () => ({ token: 'single-use' }),
      synthesize: async (text, signal) => { spoken.push({ text, signal }); return 'stream'; },
    },
  });
  try {
    const context = host.context;
    await assert.rejects(voice.action({ context, action: 'realtime-start', route: 'different' }), /start the conversation again/);
    const { session } = await voice.action({ context, action: 'realtime-start', route: 'local-route' });
    await assert.rejects(grant(), /Finish the current recordings/);
    const request = { context, session, dialogueId: 'turn-one', text: 'Arbitrary content' };
    const state = { dialogue: [{ id: 'turn-one', response: 'Open [the chat](https://example.test).' }] };
    await assert.rejects(voice.speak(request, state, new AbortController().signal), /completed voice reply/);
    voice.noteLiveTurn(context, session, { dialogueId: 'turn-one', text: 'Read my reply', messageOffset: 0 });
    await assert.rejects(voice.speak(request, { ...state, running: true }, new AbortController().signal), /completed voice reply/);
    assert.equal(await voice.speak(request, state, new AbortController().signal), 'stream');
    assert.deepEqual(spoken.map(item => item.text), ['Open the chat.']);
    await assert.rejects(voice.speak(request, state, new AbortController().signal), /completed voice reply/);
    host.backend.state.approval = { id: 'approval' };
    host.emit('change');
    assert.equal(spoken[0].signal.aborted, true);
    assert.throws(() => voice.checkLive(context, session), /Open a live voice session/);
  } finally { voice.close(); }
});

test('every voice provider Go accepts can be chosen, and on-device ones show live text', async () => {
  const source = await readFile(new URL('../../internal/config/desktop.go', import.meta.url), 'utf8');
  const go = JSON.parse('[' + source.match(/var VoiceProviders = \[\]string\{([^}]*)\}/)[1] + ']');
  assert.deepEqual([...VOICE_PROVIDERS].sort(), [...go].sort());
  const { voice } = setup();
  for (const provider of VOICE_PROVIDERS) await voice.action({ context: 'chat-a', action: 'configure', preferences: { enabled: false, provider, model: '' } });
  await assert.rejects(voice.action({ context: 'chat-a', action: 'configure', preferences: { enabled: false, provider: 'elsewhere', model: '' } }), /valid voice settings/);
  voice.close();
  for (const provider of ['apple-speech', 'parakeet']) {
    const local = setup(undefined, { status: () => ({ ready: true, route: 'local-route', provider }) });
    assert.equal((await local.grant()).preview, true, provider);
    local.voice.close();
  }
});

test('saved speech-only keys reach the Go helper as environment variables and never come back', async () => {
  const store = new Map();
  const secrets = { get: async name => store.get(name) ?? null, set: async (name, value) => { store.set(name, value); }, remove: async name => { store.delete(name); } };
  const envs = [];
  const host = new EventEmitter();
  Object.assign(host, { context: 'chat-a', env: { PATH: '/bin' }, backend: { state: {}, refreshPreferences: async () => {} }, sessions: {}, mutable() {} });
  const voice = browserVoice(host, { secrets, eleven: { status: { ready: false } }, run: async (_binary, _workspace, env) => { envs.push(env); return { ready: true, route: 'r' }; } });
  await voice.saveSpeechKey('deepgram', 'dg-secret');
  await voice.action({ context: 'chat-a', action: 'status' });
  assert.equal(envs.at(-1).DEEPGRAM_API_KEY, 'dg-secret');
  assert.equal(store.get('speech-deepgram'), 'dg-secret');
  const status = await voice.keyStatus();
  assert.equal(status.speech_keys.deepgram, 'saved');
  assert.equal(JSON.stringify(status).includes('dg-secret'), false);
  await assert.rejects(voice.saveSpeechKey('openai', 'x'), /listed transcription service/);
  await voice.removeSpeechKey('deepgram');
  await voice.action({ context: 'chat-a', action: 'status' });
  assert.equal(envs.at(-1).DEEPGRAM_API_KEY, undefined);
  voice.close();
});
