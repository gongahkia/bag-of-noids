// Voice on a paired phone: the phone's microphone recording goes to the
// laptop's own transcription (Whisper, stubbed here) through the phone
// listener, like the laptop page. Synthetic profile and phone only.
import assert from 'node:assert/strict';
import test from 'node:test';
import { fixture } from './fixture.mjs';

test('a paired phone records into the laptop transcription, and an unpaired one cannot', { timeout: 90000 }, async () => {
  let transcribed = 0;
  const app = await fixture({ chatCount: 1, voiceOptions: { run: async (_binary, _workspace, _env, request) => {
    if (request.action === 'transcribe') { transcribed++; return { text: 'Spoken on the phone' }; }
    return { ready: true, route: 'fixture-route', preferences: { enabled: true } };
  } } });
  const abort = new AbortController();
  try {
    const local = body => fetch(app.url + '/api/action', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: app.url }, body: JSON.stringify({ op: 'phone-access', ...body }) }).then(r => r.json());
    await local({ action: 'on' });
    const phoneUrl = app.phoneUrl;
    const { pairing } = await local({ action: 'pair' });
    const paired = await fetch(phoneUrl + '/api/pair', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: phoneUrl }, body: JSON.stringify({ code: pairing.code, name: 'Test phone' }) });
    const cookie = paired.headers.get('set-cookie').split(';')[0];
    const stream = await fetch(phoneUrl + '/api/events', { headers: { Cookie: cookie }, signal: abort.signal });
    const reader = stream.body.pipeThrough(new TextDecoderStream()).getReader();
    let buffer = '';
    while (!buffer.includes('\n\n')) buffer += (await reader.read()).value;
    const { context } = JSON.parse(buffer.slice(buffer.indexOf('data: ') + 6, buffer.indexOf('\n\n')));
    const post = (path, body, type = 'application/json', withCookie = true) => fetch(phoneUrl + path, { method: 'POST',
      headers: { Origin: phoneUrl, 'Content-Type': type, ...(withCookie ? { Cookie: cookie } : {}) }, body: type === 'application/json' ? JSON.stringify(body) : body });

    assert.equal((await post('/api/voice', { action: 'status', context }, 'application/json', false)).status, 401, 'unpaired');
    const status = await post('/api/voice', { action: 'status', context });
    assert.equal(status.status, 200);
    const { grant } = await (await post('/api/voice', { action: 'authorize', context, route: 'fixture-route' })).json();
    assert.ok(grant);
    const audio = await post('/api/voice/audio?grant=' + grant, 'wav', 'audio/wav');
    assert.equal(audio.status, 200);
    assert.deepEqual(await audio.json(), { context, text: 'Spoken on the phone' });
    assert.equal(transcribed, 1);
  } finally { abort.abort(); await app.close(); }
});
