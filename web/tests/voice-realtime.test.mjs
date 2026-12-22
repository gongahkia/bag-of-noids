import assert from 'node:assert/strict';
import test from 'node:test';
import { elevenLabs } from '../elevenlabs.mjs';
import { realtimeVoice } from '../public/voice-realtime.mjs';

test('one microphone session sends successive committed turns, interrupts speech, and stops for review', async () => {
  const context = 'chat';
  const lease = { session: 'live-id', token: 'single-use' };
  const state = { context, connected: true };
  const actions = [], sent = [], playback = [], heard = [];
  let callbacks, opens = 0, closes = 0;
  const voice = realtimeVoice({
    action: async request => { actions.push(request); return lease; },
    submit: async (chat, text, session) => {
      sent.push({ chat, text, session });
      return { dialogueId: String(sent.length), messageOffset: 0 };
    },
    draft: () => ({ allowed: true, context }),
    changed() {}, heard: text => heard.push(text),
    openAudio: async (_environment, _lease, handlers) => {
      opens++;
      callbacks = handlers;
      callbacks.ready();
      return { context: 'audio', close() { closes++; } };
    },
    renderSpeech: async (_environment, audio, body, signal) => {
      assert.equal(audio, 'audio');
      return new Promise(resolve => {
        signal.addEventListener('abort', resolve, { once: true });
        playback.push({ body, signal, resolve });
      });
    },
  });
  try {
    await voice.update(state);
    await voice.listen('route');
    callbacks.partial('First question');
    assert.equal(sent.length, 0);
    callbacks.committed('First question');
    await Promise.resolve();
    await voice.update({ ...state, working: true, dialogue: [{ id: '1', response: 'First answer' }] });
    assert.equal(playback.length, 0);
    const first = voice.update({ ...state, dialogue: [{ id: '1', response: 'First answer' }] });
    assert.equal(voice.state.phase, 'speaking');
    callbacks.partial('Second');
    await first;
    assert.equal(playback[0].signal.aborted, true);
    callbacks.committed('Second question');
    await Promise.resolve();
    const second = voice.update({ ...state, dialogue: [{ id: '2', response: 'Second answer' }] });
    assert.deepEqual(sent, [
      { chat: context, text: 'First question', session: lease.session },
      { chat: context, text: 'Second question', session: lease.session },
    ]);
    assert.deepEqual(heard, ['First question', 'Second'], 'live words are shown, including one that interrupts a reply');
    assert.deepEqual(playback.map(item => item.body.dialogueId), ['1', '2']);
    await voice.update({ ...state, approval: { id: 'approval' } });
    await second;
    assert.equal(playback[1].signal.aborted, true);
    assert.deepEqual({ opens, closes, phase: voice.state.phase }, { opens: 1, closes: 1, phase: 'idle' });
    assert.match(voice.state.issue, /needs review/);
    assert.deepEqual(actions.at(-1), { action: 'realtime-stop', session: lease.session, context });
  } finally { voice.cancel(); }
});

test('ElevenLabs requests short-lived Scribe access and raw speech without exposing the key', async () => {
  const calls = [];
  const vendor = elevenLabs({ ELEVENLABS_API_KEY: 'private-key', ELEVENLABS_VOICE_ID: 'ExampleVoice' }, async (url, options) => {
    calls.push({ url, options });
    return calls.length === 1 ? Response.json({ token: 'temporary', api_key: 'private-key' }) : new Response(Uint8Array.of(0, 0));
  });
  const { signal } = new AbortController();
  assert.deepEqual(await vendor.start(signal), { token: 'temporary', max_seconds: 300 });
  assert.deepEqual(new Uint8Array(await new Response(await vendor.synthesize('Answer', signal)).arrayBuffer()), Uint8Array.of(0, 0));
  assert.deepEqual(calls.map(({ url }) => url), [
    'https://api.elevenlabs.io/v1/single-use-token/realtime_scribe?max_session_duration_seconds=300',
    'https://api.elevenlabs.io/v1/text-to-speech/ExampleVoice/stream?output_format=pcm_24000',
  ]);
  assert.ok(calls.every(({ options }) => options.headers['xi-api-key'] === 'private-key' && options.redirect === 'error'));
  assert.deepEqual(JSON.parse(calls[1].options.body), { text: 'Answer', model_id: 'eleven_flash_v2_5' });
});
