import test from 'node:test';
import assert from 'node:assert/strict';
import { build } from 'esbuild';
import { JSDOM } from 'jsdom';
import { fileURLToPath } from 'node:url';
import mathjax from 'mathjax-full/package.json' with { type: 'json' };

const dom = new JSDOM('', { url: 'http://127.0.0.1:4317/', pretendToBeVisual: true });
Object.assign(globalThis, { window: dom.window, document: dom.window.document, location: dom.window.location });
dom.window.HTMLElement.prototype.showPopover = function () { this.dataset.open = 'true'; };
dom.window.HTMLElement.prototype.hidePopover = function () { delete this.dataset.open; };
const { outputFiles } = await build({ entryPoints: [fileURLToPath(new URL('../public/voice.mjs', import.meta.url))], bundle: true, write: false, format: 'esm', platform: 'browser', define: { PACKAGE_VERSION: JSON.stringify(mathjax.version) }, external: ['/vendor/mermaid-entry.mjs'], plugins: [{ name: 'browser-dependencies', setup(builder) {
  for (const name of ['icons-entry', 'math-entry', 'render-deps']) builder.onResolve({ filter: new RegExp('^/vendor/' + name + '\\.mjs$') }, () => ({ path: fileURLToPath(new URL('../' + name + '.mjs', import.meta.url)) }));
} }] });
const { voiceInput } = await import('data:text/javascript;base64,' + Buffer.from(outputFiles[0].contents).toString('base64'));
const turn = () => new Promise(resolve => setTimeout(resolve, 0));

function fixture({ enabled = false, transcribing, voiceKey, whisperInstall, runtimeReady = () => true, open = true } = {}) {
  const calls = [], appended = [], submitted = [], previews = [];
  let appleInstalled = false, parakeetInstalled = false;
  let preferences = { enabled, provider: 'whisper-local', model: 'base' }, context = 'a', finish, rejectAudio, captured = 0, pendingStatus;
  const localModels = [{ id: 'tiny', bytes: 77691713, available: false }, { id: 'base', bytes: 147951465, available: true }];
  const status = () => ({ preferences, provider: preferences.provider,
    ...(preferences.provider === 'parakeet' ? { parakeet: { available: true, installed: parakeetInstalled } } : {}),
    ...(preferences.provider === 'apple-speech' ? { apple: { available: true, supported: true, installed: appleInstalled, locale: 'en_SG' } } : {}),
    model: preferences.model || (preferences.provider === 'openai' ? 'gpt-transcribe' : 'gemini-default'),
    local: preferences.provider === 'whisper-local' ? { supported: true, runtime_ready: runtimeReady(), models: localModels } : undefined,
    ready: preferences.enabled, route: JSON.stringify(preferences) });
  const environment = { document, navigator: { mediaDevices: { getUserMedia() {} } }, MediaRecorder() {}, AudioContext() {}, OfflineAudioContext() {}, speechSynthesis: { cancel() {} },
    fetch: async (url, request) => {
      if (url.startsWith('/api/voice/audio')) {
        calls.push({ action: 'transcribe' });
        if (transcribing) await transcribing;
        return { ok: true, json: async () => ({ context, text: 'Spoken fixture text' }) };
      }
      const body = JSON.parse(request.body); calls.push(body);
      if (body.action === 'status' && pendingStatus) await pendingStatus;
      if (body.action === 'configure') preferences = body.preferences;
      if (body.action === 'download' && preferences.provider === 'parakeet') parakeetInstalled = true;
      else if (body.action === 'download' && preferences.provider === 'apple-speech') appleInstalled = true;
      else if (body.action === 'download') localModels.find(model => model.id === body.model).available = true;
      return { ok: true, json: async () => body.action === 'authorize' ? { grant: 'grant' } : status() };
    } };
  const view = voiceInput({ environment, capture: async ({ onLevel }) => {
    captured++; onLevel(.7);
    return { audio: new Promise((resolve, reject) => { finish = () => resolve(new Blob(['wav'])); rejectAudio = reject; }), stop: () => finish(), cancel: () => rejectAudio(new Error('Cancelled')) };
  }, getDraft: () => ({ context, text: '', files: 0 }), append: text => appended.push(text), submit: () => submitted.push(true), previewDraft: text => previews.push(text), voiceKey, whisperInstall });
  document.body.replaceChildren(view.trigger, view.settings, view.bar);
  if (open) view.update({ context, connected: true }, true);
  return { view, calls, appended, submitted, previews, captured: () => captured, switchChat() { context = 'b'; view.update({ context, connected: true }, true); }, changeRoute() { preferences = { ...preferences, model: 'tiny' }; },
    holdStatus() { let release; pendingStatus = new Promise(resolve => { release = resolve; }); return release; } };
}

test('transcription is off by default and enabling never opens a microphone', async () => {
  const { view, calls, captured } = fixture(); await turn();
  assert.equal(view.trigger.hidden, true);
  assert.equal(view.trigger.disabled, true);
  assert.match(view.trigger.title, /Settings → Voice/);
  assert.equal(view.settings.hasAttribute('popover'), false);
  assert.equal(view.trigger.hasAttribute('aria-haspopup'), false);
  assert.equal(view.settings.querySelector('#voice-enabled').checked, false);
  const hidden = Object.getOwnPropertyDescriptor(document, 'hidden');
  Object.defineProperty(document, 'hidden', { configurable: true, value: true });
  try {
    document.dispatchEvent(new dom.window.Event('visibilitychange'));
    assert.equal(view.bar.hidden, true);
  } finally {
    if (hidden) Object.defineProperty(document, 'hidden', hidden);
    else delete document.hidden;
  }
  view.trigger.click(); await turn(); assert.equal(captured(), 0);
  const toggle = view.settings.querySelector('#voice-enabled'); toggle.checked = true; toggle.dispatchEvent(new dom.window.Event('change')); await turn();
  assert.deepEqual(calls.find(call => call.action === 'configure').preferences, { enabled: true, provider: 'whisper-local', model: 'base' });
  assert.equal(view.trigger.hidden, false);
  assert.equal(view.trigger.disabled, false); assert.equal(captured(), 0);
  toggle.checked = false; toggle.dispatchEvent(new dom.window.Event('change')); await turn();
  assert.equal(view.trigger.hidden, true);
  assert.doesNotMatch(JSON.stringify(calls), /api_key|OPENAI_API_KEY/);
});

test('hiding the tab during voice startup silently cancels even if it becomes visible before status returns', async () => {
  const { view, holdStatus, calls, captured } = fixture({ enabled: true });
  await turn();
  const release = holdStatus();
  view.trigger.click();
  Object.defineProperty(document, 'hidden', { configurable: true, value: true });
  try { document.dispatchEvent(new dom.window.Event('visibilitychange')); }
  finally { delete document.hidden; release(); }
  await turn();
  assert.equal(view.bar.hidden, true);
  assert.equal(captured(), 0);
  assert.equal(calls.some(call => call.action === 'authorize'), false);
});

test('voice catalog manages local downloads and cloud defaults or custom models without enabling recording', async () => {
  const { view, calls, captured } = fixture(); await turn();
  const model = label => view.settings.querySelector(`button[aria-label="${label}"]`);
  const action = label => [...view.settings.querySelectorAll('button')].find(button => button.textContent === label);
  assert.match(view.settings.textContent, /Whisper Tiny.*78 MB.*Download required/);
  assert.match(view.settings.textContent, /Whisper Base.*148 MB.*Downloaded/);
  assert.ok(model('Use Whisper Small'));
  assert.ok(model('Use Google Gemini'));
  model('Use Whisper Tiny').click(); await turn();
  assert.ok(model('Selected Whisper Tiny'));
  assert.equal(calls.some(call => call.action === 'download'), false);
  action('Download selected model').click(); await turn();
  assert.deepEqual(calls.at(-1), { context: 'a', action: 'download', model: 'tiny' });
  assert.equal(action('Download selected model').hidden, true);
  model('Use OpenAI').click(); await turn();
  assert.deepEqual(calls.at(-1).preferences, { enabled: false, provider: 'openai', model: '' });
  assert.match(model('Selected OpenAI').textContent, /gpt-transcribe/);
  const input = view.settings.querySelector('#voice-cloud-model');
  input.value = 'custom-transcription-model';
  action('Save model').click(); await turn();
  assert.deepEqual(calls.at(-1).preferences, { enabled: false, provider: 'openai', model: 'custom-transcription-model' });
  assert.match(model('Selected OpenAI').textContent, /custom-transcription-model/);
  model('Use Google Gemini').click(); await turn();
  assert.deepEqual(calls.at(-1).preferences, { enabled: false, provider: 'gemini', model: '' });
  assert.match(model('Selected Google Gemini').textContent, /gemini-default/);
  assert.equal(view.trigger.hidden, true);
  assert.equal(captured(), 0);
});

test('more Whisper sizes wait behind Show more, and Groq, Mistral and a custom endpoint can be chosen', async () => {
  const { view, calls } = fixture(); await turn();
  const model = label => view.settings.querySelector(`button[aria-label="${label}"]`);
  const action = label => [...view.settings.querySelectorAll('button')].find(button => button.textContent === label);
  const row = label => model(label).closest('.orchestrator-model-row');
  assert.equal(row('Use Whisper Small English').hidden, true);
  assert.equal(row('Use Whisper Large v3 Turbo').hidden, true);
  assert.ok(action('Show 4 more'));
  action('Show 4 more').click(); await turn();
  assert.equal(row('Use Whisper Large v3 Turbo').hidden, false);
  model('Use Whisper Large v3 Turbo').click(); await turn();
  assert.deepEqual(calls.at(-1).preferences, { enabled: false, provider: 'whisper-local', model: 'large-v3-turbo-q5_0' });
  action('Show fewer').click(); await turn();
  assert.equal(row('Selected Whisper Large v3 Turbo').hidden, false, 'the selected model stays in view');
  for (const [name, provider] of [['Groq', 'groq'], ['Mistral Voxtral', 'mistral'], ['Custom endpoint', 'openai-compatible']]) {
    model('Use ' + name).click(); await turn();
    assert.equal(calls.at(-1).preferences.provider, provider);
  }
  assert.match(view.settings.textContent, /Transcription model ID/);
  assert.match(view.settings.textContent, /custom endpoint set up in Models/);
});

test('Apple on-device transcription is listed first and offers its language download only when needed', async () => {
  const { view, calls } = fixture(); await turn();
  const model = label => view.settings.querySelector(`button[aria-label="${label}"]`);
  const action = label => [...view.settings.querySelectorAll('button')].find(button => button.textContent === label);
  const first = view.settings.querySelector('.voice-model-catalog .orchestrator-model-row button');
  assert.equal(first.getAttribute('aria-label'), 'Use Apple on-device');
  model('Use Apple on-device').click(); await turn();
  assert.deepEqual(calls.at(-1).preferences, { enabled: false, provider: 'apple-speech', model: 'on-device' });
  assert.match(model('Selected Apple on-device').textContent, /Download required/);
  assert.match(view.settings.textContent, /Nothing is sent anywhere/);
  action('Download selected model').click(); await turn();
  assert.deepEqual(calls.at(-1), { context: 'a', action: 'download', model: 'on-device' });
  assert.match(model('Selected Apple on-device').textContent, /Installed/);
  assert.equal(action('Download selected model').hidden, true);
});

test('Parakeet models can be chosen and downloaded on request', async () => {
  const { view, calls } = fixture(); await turn();
  const model = label => view.settings.querySelector(`button[aria-label="${label}"]`);
  const action = label => [...view.settings.querySelectorAll('button')].find(button => button.textContent === label);
  model('Use Parakeet v2').click(); await turn();
  assert.deepEqual(calls.at(-1).preferences, { enabled: false, provider: 'parakeet', model: 'v2' });
  assert.match(model('Selected Parakeet v2').textContent, /English only.*Download required/);
  assert.match(view.settings.textContent, /Parakeet transcribes recordings on this device/);
  action('Download selected model').click(); await turn();
  assert.deepEqual(calls.at(-1), { context: 'a', action: 'download', model: 'v2' });
  assert.match(model('Selected Parakeet v2').textContent, /Downloaded/);
  assert.equal(action('Download selected model').hidden, true);
});

test('Install Whisper shows only while the program is missing, and shows the logo on every row', async () => {
  let ready = false; const asked = [];
  const { view } = fixture({ runtimeReady: () => ready, whisperInstall: async action => { asked.push(action); if (action === 'install') ready = true; return { available: true, installing: false, issue: '' }; } });
  await turn(); await turn();
  const install = [...view.settings.querySelectorAll('button')].find(button => button.textContent === 'Install Whisper');
  assert.equal(install.closest('.voice-install').hidden, false);
  assert.doesNotMatch(view.settings.textContent, /whisper-cli|Whisper processes recordings|Dictation adds text/);
  for (const row of view.settings.querySelectorAll('.model-catalog-select')) assert.ok(row.firstElementChild.classList.contains('brand-mark'));
  install.click(); await turn();
  [...view.settings.querySelectorAll('button')].find(button => button.textContent === 'Check availability').click(); await turn(); await turn();
  assert.ok(asked.includes('install'));
  assert.equal(install.closest('.voice-install').hidden, true);
});

test('more cloud services wait behind Show more, and speech-only ones take their key in the Voice tab', async () => {
  const keyCalls = [], saved = {};
  const voiceKey = async body => {
    keyCalls.push(body);
    if (body.action === 'save') saved[body.provider] = 'saved';
    if (body.action === 'remove') delete saved[body.provider];
    return { eleven_key: 'none', speech_keys: { deepgram: saved.deepgram || 'none' } };
  };
  const { view, calls } = fixture({ voiceKey }); await turn(); await turn();
  const model = label => view.settings.querySelector(`button[aria-label="${label}"]`);
  const action = label => [...view.settings.querySelectorAll('button')].find(button => button.textContent === label);
  const keyForm = view.settings.querySelector('#voice-service-key').closest('form');
  assert.equal(model('Use Soniox').closest('.orchestrator-model-row').hidden, true);
  action('Show 7 more').click(); await turn();
  assert.equal(model('Use Soniox').closest('.orchestrator-model-row').hidden, false);
  assert.equal(keyForm.hidden, true);
  model('Use xAI Grok').click(); await turn();
  assert.equal(calls.at(-1).preferences.provider, 'xai');
  assert.equal(keyForm.hidden, true, 'xAI uses its Provider setup key');
  model('Use Deepgram').click(); await turn();
  assert.equal(calls.at(-1).preferences.provider, 'deepgram');
  assert.equal(keyForm.hidden, false);
  assert.match(keyForm.textContent, /Deepgram API key/);
  assert.equal(keyForm.querySelector('[role=status]').hidden, true, 'the key line waits until a key is saved');
  assert.match(view.settings.textContent, /using the key you save here/);
  view.settings.querySelector('#voice-service-key').value = 'dg-secret';
  keyForm.requestSubmit(); await turn(); await turn();
  assert.deepEqual(keyCalls.find(call => call.action === 'save'), { provider: 'deepgram', action: 'save', key: 'dg-secret' });
  assert.equal(view.settings.querySelector('#voice-service-key').value, '');
  assert.match(keyForm.textContent, /saved in the Keychain/);
  assert.equal(view.settings.textContent.includes('dg-secret'), false);
  action('Show fewer').click(); await turn();
  assert.equal(model('Selected Deepgram').closest('.orchestrator-model-row').hidden, false, 'the selected service stays in view');
});

test('composer microphone starts directly, meters real capture levels and finishes into an unsent draft', async () => {
  let finishTranscription;
  const transcribing = new Promise(resolve => { finishTranscription = resolve; });
  const { view, calls, captured, appended, submitted } = fixture({ enabled: true, transcribing });
  const spinner = view.bar.querySelector('[data-icon="loader-circle"]');
  assert.equal(view.trigger.hidden, true);
  await turn();
  assert.equal(view.trigger.hidden, false);
  view.trigger.click(); await turn(); await turn();
  assert.equal(captured(), 1); assert.equal(view.bar.hidden, false);
  assert.equal(view.bar.dataset.phase, 'recording'); assert.equal(view.trigger.getAttribute('aria-label'), 'Finish transcription');
  assert.ok([...view.bar.querySelectorAll('.voice-waveform i')].some(node => node.style.getPropertyValue('--level') === '0.7'));
  assert.ok(spinner.hasAttribute('hidden'));
  view.bar.querySelector('[aria-label="Finish transcription"]').click(); await turn();
  assert.equal(view.bar.dataset.phase, 'transcribing');
  assert.equal(spinner.hasAttribute('hidden'), false);
  assert.equal(view.bar.querySelector('[role="status"]').textContent, 'Transcribing…');
  finishTranscription(); await turn();
  assert.deepEqual(appended, ['Spoken fixture text']); assert.deepEqual(submitted, []);
  assert.equal(calls.filter(call => call.action === 'transcribe').length, 1);
  assert.equal(view.bar.hidden, true);
  assert.ok(spinner.hasAttribute('hidden'));
});

test('the send button beside the waveform sends the dictated draft once it is ready', async () => {
  const { view, appended, submitted, previews } = fixture({ enabled: true }); await turn();
  view.trigger.click(); await turn(); await turn();
  view.bar.querySelector('[aria-label="Finish and send"]').click(); await turn(); await turn();
  assert.deepEqual(appended, ['Spoken fixture text']); assert.deepEqual(submitted, [true]);
  assert.deepEqual([previews[0], previews.at(-1)], ['', null]);
  view.trigger.click(); await turn(); await turn();
  view.bar.querySelector('[aria-label="Finish transcription"]').click(); await turn(); await turn();
  assert.equal(submitted.length, 1, 'the next recording waits for review again');
});

test('cancelling or changing chats discards recording without uploading audio', async () => {
  for (const changeChat of [false, true]) {
    const fixtureView = fixture({ enabled: true }), { view, calls, appended } = fixtureView; await turn();
    view.trigger.click(); await turn(); await turn();
    if (changeChat) fixtureView.switchChat(); else view.bar.querySelector('[aria-label="Cancel recording"]').click();
    await turn(); await turn();
    assert.deepEqual(appended, []); assert.equal(calls.some(call => call.action === 'transcribe'), false);
    assert.equal(view.bar.hidden, true);
  }
});

test('a changed destination needs Settings review before microphone capture', async () => {
  const { view, changeRoute, captured, calls } = fixture({ enabled: true }); await turn(); changeRoute();
  view.trigger.click(); await turn(); await turn();
  assert.equal(captured(), 0); assert.equal(calls.some(call => call.action === 'authorize'), false);
  assert.match(view.bar.textContent, /Voice settings changed/);
});

test('saved keys are read once a chat is open, not before', async () => {
  let open = false; const asked = [];
  const { view } = fixture({ open: false, voiceKey: async body => {
    asked.push(open);
    if (!open) throw new Error('The conversation changed.');
    return { eleven_key: 'saved', speech_keys: {} };
  } });
  await turn();
  assert.deepEqual(asked, []);
  open = true;
  view.update({ context: 'a', connected: true }, true); await turn();
  view.update({ context: 'a', connected: true }, true); await turn();
  assert.deepEqual(asked, [true]);
  assert.match(view.settings.textContent, /An ElevenLabs key is saved/);
});
