import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { brandIcon, brandLabel } from './brands.mjs';
import { captureSpeech } from './voice-capture.mjs';
import { voiceController } from './voice-controller.mjs';
import { voicePlayback } from './voice-playback.mjs';
import { realtimeVoice, realtimeVoiceAvailable } from './voice-realtime.mjs';

const localProvider = 'whisper-local';
const appleProvider = 'apple-speech';
// Each voice provider's logo and company, shown like the chat model rows.
const voiceBrands = {
  'whisper-local': 'openai', 'apple-speech': 'apple', parakeet: 'nvidia', openai: 'openai', gemini: 'gemini', groq: 'groq', mistral: 'mistral',
  deepgram: 'deepgram', elevenlabs: 'elevenlabs', xai: 'xai', together: 'together', assemblyai: 'assemblyai', soniox: 'soniox', cartesia: 'cartesia',
};
const parakeetProvider = 'parakeet';
const parakeetModels = [
  ['v3', 'Parakeet v3', '25 European languages · very accurate · about 470 MB'],
  ['v2', 'Parakeet v2', 'English only · very accurate · about 470 MB'],
];
const localModels = [
  ['tiny', 'Whisper Tiny', 'Fastest, lower accuracy'],
  ['base', 'Whisper Base', 'Balanced'],
  ['base.en', 'Whisper Base English', 'Balanced, English only'],
  ['small', 'Whisper Small', 'Higher capacity, more memory'],
  ['small.en', 'Whisper Small English', 'Higher accuracy, English only'],
  ['medium-q5_0', 'Whisper Medium', 'Compressed, accurate, slower'],
  ['large-v3-turbo-q5_0', 'Whisper Large v3 Turbo', 'Compressed, best accuracy for its size'],
  ['large-v3-turbo', 'Whisper Large v3 Turbo (full)', 'Full size, most memory'],
];
// The first four local models show at once; the rest wait behind "Show more"
// unless one of them is selected.
const shownLocalModels = 4;
// [provider, name, default model, where it is set up]
const cloudProviders = [
  ['openai', 'OpenAI', 'gpt-transcribe'],
  ['gemini', 'Google Gemini', 'Configured Gemini default'],
  ['groq', 'Groq', 'whisper-large-v3-turbo'],
  ['mistral', 'Mistral Voxtral', 'voxtral-mini-latest'],
  ['deepgram', 'Deepgram', 'nova-3 · about $0.26 an hour'],
  ['elevenlabs', 'ElevenLabs Scribe', 'scribe_v2 · about $0.20 an hour'],
  ['xai', 'xAI Grok', 'grok-voice-transcribe-2.0 · about $0.10 an hour'],
  ['together', 'Together AI', 'openai/whisper-large-v3 · about $0.09 an hour'],
  ['assemblyai', 'AssemblyAI', 'universal-2 · about $0.15 an hour'],
  ['soniox', 'Soniox', 'stt-async-v6 · about $0.10 an hour'],
  ['cartesia', 'Cartesia', 'ink-whisper'],
  ['openai-compatible', 'Custom endpoint', 'Any OpenAI-compatible transcription service'],
];
const shownCloudProviders = 5;
// Speech-only services take their key here (kept in the Keychain); the rest
// use the key from Provider setup.
const keyedHere = ['deepgram', 'assemblyai', 'soniox', 'cartesia'];

export function voiceInput({ getDraft, append, previewDraft = () => {}, focusDraft, submit, closeSettings = () => {}, capture = captureSpeech, environment = globalThis, voiceKey, whisperInstall }) {
  const trigger = element('button', undefined, 'quiet icon-button'); trigger.type = 'button'; trigger.append(icon('mic'));
  const settings = element('section', undefined, 'voice-settings');
  const enabled = element('input'); enabled.type = 'checkbox'; enabled.id = 'voice-enabled';
  const enabledLabel = element('label', undefined, 'voice-toggle'); enabledLabel.append(enabled, element('span', 'Enable transcription'));
  const elevenToggle = element('input'); elevenToggle.type = 'checkbox'; elevenToggle.id = 'voice-elevenlabs';
  const elevenLabel = element('label', undefined, 'voice-toggle'); elevenLabel.append(elevenToggle, element('span', 'Use ElevenLabs for live conversations'));
  const elevenNote = element('p', undefined, 'hint');
  // Live voice needs no key. An ElevenLabs key is optional and kept in the
  // macOS Keychain (web/secrets.mjs); it is never shown again once saved.
  const keyForm = element('form', undefined, 'voice-key'); keyForm.hidden = !voiceKey;
  const keyInput = element('input'); keyInput.type = 'password'; keyInput.id = 'voice-eleven-key'; keyInput.autocomplete = 'off'; keyInput.maxLength = 512;
  const keyLabel = element('label', 'ElevenLabs key (optional)'); keyLabel.htmlFor = keyInput.id;
  const voiceIdInput = element('input'); voiceIdInput.type = 'text'; voiceIdInput.id = 'voice-eleven-voice'; voiceIdInput.maxLength = 64;
  const voiceIdLabel = element('label', 'ElevenLabs voice ID (optional)'); voiceIdLabel.htmlFor = voiceIdInput.id;
  const keyState = element('p', undefined, 'hint'); keyState.setAttribute('role', 'status');
  const saveKey = element('button', 'Save key', 'outline-button'); saveKey.type = 'submit';
  const removeKey = element('button', 'Remove key', 'outline-button'); removeKey.type = 'button';
  const keyActions = element('div', undefined, 'voice-actions'); keyActions.append(saveKey, removeKey);
  keyForm.append(keyLabel, keyInput, voiceIdLabel, voiceIdInput, keyActions, keyState);
  const showKey = value => { keyState.textContent = value?.eleven_key === 'saved' ? 'An ElevenLabs key is saved in the Keychain.' : value?.eleven_key === 'environment' ? 'Using ELEVENLABS_API_KEY from the environment.' : ''; keyState.hidden = !keyState.textContent; removeKey.hidden = value?.eleven_key !== 'saved'; };
  const keyAction = async body => { problem.textContent = ''; try { await voiceKey(body); keyInput.value = ''; showKey(await voiceKey({ action: 'status' })); void load(); } catch (error) { problem.textContent = error.message; } };
  keyForm.addEventListener('submit', event => { event.preventDefault(); if (keyInput.value.trim()) void keyAction({ action: 'save', key: keyInput.value, voice: voiceIdInput.value.trim() }); });
  removeKey.addEventListener('click', () => void keyAction({ action: 'remove' }));
  // Which keys are saved, asked once a chat is open: the server answers only
  // for the current chat. A failed read is asked again on the next update.
  let keysRead = false;
  function readKeys() {
    if (!voiceKey || keysRead) return;
    keysRead = true;
    voiceKey({ action: 'status' }).then(value => { showKey(value); speechKeys = value?.speech_keys || {}; render(); }, () => { keysRead = false; });
  }
  const catalog = element('div', undefined, 'models-catalog voice-model-catalog');
  const rows = element('div', undefined, 'models-catalog-results'); catalog.append(rows);
  rows.append(element('h4', 'On this computer'));
  const appleRow = modelRow(appleProvider, 'on-device', 'Apple on-device', 'Built into macOS 26 · fast, live text as you speak');
  const parakeetRows = parakeetModels.map(([id, name, description]) => modelRow(parakeetProvider, id, name, description));
  const localRows = localModels.map(([id, name, description]) => modelRow(localProvider, id, name, description));
  const moreLocal = element('button', undefined, 'quiet voice-more-models'); moreLocal.type = 'button';
  let showAllLocal = false;
  moreLocal.addEventListener('click', () => { showAllLocal = !showAllLocal; render(); });
  rows.append(moreLocal);
  rows.append(element('h4', 'Cloud transcription'));
  const cloudRows = cloudProviders.map(([provider, name, description]) => modelRow(provider, '', name, description));
  const moreCloud = element('button', undefined, 'quiet voice-more-models'); moreCloud.type = 'button';
  let showAllCloud = false;
  moreCloud.addEventListener('click', () => { showAllCloud = !showAllCloud; render(); });
  rows.append(moreCloud);
  // A key for the selected speech-only service.
  const serviceKeyForm = element('form', undefined, 'voice-key'); serviceKeyForm.hidden = true;
  const serviceKey = element('input'); serviceKey.type = 'password'; serviceKey.id = 'voice-service-key'; serviceKey.autocomplete = 'off'; serviceKey.maxLength = 512;
  const serviceKeyLabel = element('label'); serviceKeyLabel.htmlFor = serviceKey.id;
  const serviceKeyState = element('p', undefined, 'hint'); serviceKeyState.setAttribute('role', 'status');
  const saveServiceKey = element('button', 'Save key', 'outline-button'); saveServiceKey.type = 'submit';
  const removeServiceKey = element('button', 'Remove key', 'outline-button'); removeServiceKey.type = 'button';
  const serviceKeyActions = element('div', undefined, 'voice-actions'); serviceKeyActions.append(saveServiceKey, removeServiceKey);
  serviceKeyForm.append(serviceKeyLabel, serviceKey, serviceKeyActions, serviceKeyState);
  let speechKeys = {};
  const serviceKeyAction = async body => {
    problem.textContent = '';
    try { await voiceKey({ provider: status.provider, ...body }); serviceKey.value = ''; speechKeys = (await voiceKey({ action: 'status' }))?.speech_keys || {}; void load(); }
    catch (error) { problem.textContent = error.message; }
  };
  serviceKeyForm.addEventListener('submit', event => { event.preventDefault(); if (serviceKey.value.trim() && status) void serviceKeyAction({ action: 'save', key: serviceKey.value }); });
  removeServiceKey.addEventListener('click', () => { if (status) void serviceKeyAction({ action: 'remove' }); });
  const cloudModel = element('input'); cloudModel.type = 'text'; cloudModel.id = 'voice-cloud-model'; cloudModel.maxLength = 128;
  const cloudLabel = element('label', 'Cloud model ID (optional)'); cloudLabel.htmlFor = cloudModel.id;
  const cloudForm = element('form', undefined, 'voice-cloud-model');
  const saveCloudModel = element('button', 'Save model', 'outline-button'); saveCloudModel.type = 'submit';
  cloudForm.append(cloudLabel, cloudModel, saveCloudModel);
  const routing = element('p', undefined, 'hint');
  const note = element('p', undefined, 'hint'), problem = element('p', undefined, 'issue'); problem.setAttribute('role', 'alert');
  note.setAttribute('role', 'status');
  const download = action('Download selected model', async () => {
    if (downloading) { await request({ action: 'cancel-download' }); return; }
    const target = context, model = status.model;
    downloading = true; render();
    try { const value = await request({ action: 'download', model }); if (context === target) selectStatus(value); }
    finally { downloading = false; render(); if (allowed && !status) void load(); }
  });
  const conversation = action('Start voice conversation', () => start(true)); conversation.prepend(icon('audio-lines'));
  const refresh = action('Check availability', () => load());
  for (const node of [download, refresh, conversation]) node.className = 'outline-button';
  // Whisper models need a small free program. The laptop installs it here; the
  // button goes away once it is there.
  let installer, installTimer;
  const install = action('Install Whisper', async () => { installer = await whisperInstall('install'); watchInstall(); if (!installer.installing) void load(); }); install.className = 'outline-button';
  const installNote = element('p', undefined, 'hint'); installNote.setAttribute('role', 'status');
  const installBox = element('div', undefined, 'voice-install'); installBox.append(install, installNote); installBox.hidden = true;
  async function readInstaller() { try { installer = await whisperInstall('status'); } catch { installer = undefined; } } // a paired phone may not install
  function watchInstall() {
    render(); clearTimeout(installTimer);
    if (installer?.installing) installTimer = setTimeout(async () => { await readInstaller(); if (installer?.installing) watchInstall(); else void load(); }, 3000);
  }
  const actions = element('div', undefined, 'voice-actions'); actions.append(download, refresh, conversation);
  settings.append(element('h3', 'Voice', 'sr-only'), enabledLabel, catalog, installBox, routing, serviceKeyForm, cloudForm, note, elevenLabel, keyForm, elevenNote, problem, actions);
  const bar = element('div', undefined, 'voice-bar'); bar.hidden = true;
  const spinner = icon('loader-circle'); spinner.classList.add('voice-spinner'); spinner.toggleAttribute('hidden', true);
  const phaseLabel = element('span', undefined, 'voice-phase'); phaseLabel.setAttribute('role', 'status'); phaseLabel.setAttribute('aria-live', 'polite');
  const waveform = element('div', undefined, 'voice-waveform'); waveform.setAttribute('aria-hidden', 'true');
  const track = element('div', undefined, 'voice-waveform-track');
  const bars = Array.from({ length: 192 }, () => element('i')); track.append(...bars); waveform.append(track);
  const reducedMotion = environment.matchMedia?.('(prefers-reduced-motion: reduce)');
  const finish = action('Finish transcription', () => controller.state.live || realtime.state.live ? cancelVoice() : controller.stop(), true, 'square');
  finish.classList.add('voice-stop');
  // Sends as soon as the words are ready: a dictated draft once it lands in
  // the box, or the current turn of a conversation.
  const sendNow = action('Finish and send', () => { sendAfter = !controller.state.live; controller.stop(); }, true, 'arrow-up');
  sendNow.className = 'send icon-button';
  const end = action('Cancel recording', () => cancelVoice(), true, 'x');
  bar.append(end, waveform, phaseLabel, spinner, finish, sendNow);
  let latest, context, status, allowed = false, loading = false, downloading = false, revision = 0, starting = false;
  let voiceGeneration = 0, scroll, composing = false, sendAfter = false;
  function meter(level) {
    if (!['starting', 'recording'].includes(bar.dataset.phase)) return;
    const sample = track.firstElementChild;
    sample.style.setProperty('--level', String(Math.min(1, Math.max(0, level))));
    track.append(sample);
    scroll?.cancel();
    if (bar.dataset.phase === 'recording' && !reducedMotion?.matches) {
      scroll = track.animate?.([{ translate: '4px 0' }, { translate: '0 0' }], { duration: 50 });
    }
  }
  async function request(body, signal) {
    const response = await environment.fetch('/api/voice', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ context, ...body }), signal });
    const value = await response.json(); if (!response.ok) throw new Error(value.error || 'Voice request failed.'); return value;
  }
  function action(label, run, compact = false, glyph) {
    const button = element('button', compact ? undefined : label, compact ? 'quiet icon-button' : 'quiet'); button.type = 'button';
    if (compact) { button.append(icon(glyph)); button.setAttribute('aria-label', label); button.title = label; }
    button.onclick = () => { problem.textContent = ''; void Promise.resolve().then(run).catch(error => { problem.textContent = error.message; }); }; return button;
  }
  function modelRow(provider, id, name, description) {
    const row = element('div', undefined, 'orchestrator-model-row'); rows.append(row);
    const select = action(undefined, () => configure(provider, id), false);
    select.className = 'model-catalog-select';
    const title = element('span', undefined, 'model-catalog-name');
    // One line under the name: company, then details.
    const detail = element('span', description);
    detail.id = 'voice-model-description-' + (id || provider);
    select.setAttribute('aria-describedby', detail.id);
    const brand = voiceBrands[provider] || '';
    const company = element('small', undefined, 'model-catalog-provider');
    company.append(document.createTextNode((brandLabel(brand) || 'Your endpoint') + ' · '), detail);
    title.append(element('strong', name), company);
    const indicator = element('span', undefined, 'model-catalog-action');
    select.append(brandIcon(brand), title, indicator); row.append(select);
    return { row, select, detail, indicator, provider, id, name, description };
  }
  const browserReady = () => !!(environment.navigator?.mediaDevices?.getUserMedia && environment.MediaRecorder && environment.AudioContext && environment.OfflineAudioContext);
  function render() {
    const idle = controller.state.phase === 'idle' && !realtime.state.live, local = status?.provider === localProvider, apple = status?.provider === appleProvider, parakeet = status?.provider === parakeetProvider;
    const locked = loading || downloading || !idle || starting;
    const localInventory = status?.local?.models || [];
    const cloud = cloudProviders.find(([provider]) => provider === status?.provider);
    const selectedLater = local && localRows.findIndex(entry => entry.id === status.model) >= shownLocalModels;
    localRows.forEach((entry, index) => {
      const installed = localInventory.find(model => model.id === entry.id);
      entry.row.hidden = index >= shownLocalModels && !showAllLocal && !selectedLater && !installed?.available;
    });
    const hiddenLocal = localRows.filter(entry => entry.row.hidden).length;
    moreLocal.hidden = hiddenLocal === 0 && !showAllLocal;
    moreLocal.textContent = showAllLocal ? 'Show fewer' : `Show ${hiddenLocal} more`;
    for (const entry of localRows) {
      const installed = localInventory.find(model => model.id === entry.id);
      const active = local && status.model === entry.id;
      const availability = installed ? installed.available ? 'Downloaded' : 'Download required' : 'Download status unknown';
      renderRow(entry, active, locked, [entry.description, installed?.bytes ? Math.round(installed.bytes / 1e6) + ' MB' : '', availability].filter(Boolean).join(' · '));
    }
    const appleState = status?.apple;
    renderRow(appleRow, apple, locked, [appleRow.description, apple && appleState ? appleState.installed ? 'Installed' : appleState.supported ? 'Download required' : 'Language not supported' : ''].filter(Boolean).join(' · '));
    for (const entry of parakeetRows) {
      const active = parakeet && status.model === entry.id, state = active ? status.parakeet : undefined;
      renderRow(entry, active, locked, [entry.description, state ? state.installed ? 'Downloaded' : 'Download required' : ''].filter(Boolean).join(' · '));
    }
    const cloudSelectedLater = cloudRows.findIndex(entry => entry.provider === status?.provider) >= shownCloudProviders;
    cloudRows.forEach((entry, index) => {
      const active = status?.provider === entry.provider;
      entry.row.hidden = index >= shownCloudProviders && !showAllCloud && !cloudSelectedLater;
      renderRow(entry, active, locked, active && status.model ? status.model : entry.description);
    });
    const hiddenCloud = cloudRows.filter(entry => entry.row.hidden).length;
    moreCloud.hidden = hiddenCloud === 0 && !showAllCloud;
    moreCloud.textContent = showAllCloud ? 'Show fewer' : `Show ${hiddenCloud} more`;
    const keyed = !!cloud && keyedHere.includes(cloud[0]);
    serviceKeyForm.hidden = !keyed || !voiceKey;
    if (keyed) {
      serviceKeyLabel.textContent = cloud[1] + ' API key';
      const state = speechKeys[cloud[0]];
      serviceKeyState.textContent = state === 'saved' ? 'A ' + cloud[1] + ' key is saved in the Keychain.' : state === 'environment' ? 'Using the key from the environment.' : ''; serviceKeyState.hidden = !serviceKeyState.textContent;
      removeServiceKey.hidden = state !== 'saved';
      serviceKey.disabled = saveServiceKey.disabled = removeServiceKey.disabled = locked;
    }
    cloudForm.hidden = !cloud;
    cloudModel.placeholder = cloud?.[0] === 'openai-compatible' ? 'Model ID, e.g. whisper-large-v3' : cloud?.[2] || '';
    cloudLabel.textContent = cloud?.[0] === 'openai-compatible' ? 'Transcription model ID' : 'Cloud model ID (optional)';
    cloudModel.disabled = saveCloudModel.disabled = enabled.disabled = elevenToggle.disabled = locked || !status;
    const usesEleven = !!status?.preferences?.realtime;
    elevenNote.textContent = usesEleven ? status.realtime?.issue || 'Live conversation sends microphone audio and spoken replies to ElevenLabs. Speak during playback to interrupt.' : '';
    elevenNote.hidden = !elevenNote.textContent;
    download.textContent = downloading ? 'Cancel download' : 'Download selected model';
    const appleDownload = apple && !!appleState?.supported && !appleState.installed || parakeet && !!status.parakeet?.available && !status.parakeet.installed;
    download.hidden = !downloading && !appleDownload && (!status?.local?.supported || !local || !!localInventory.find(row => row.id === status.model)?.available);
    download.disabled = !downloading && locked;
    refresh.disabled = locked;
    conversation.disabled = !allowed || locked || (usesEleven
      ? !status.preferences.enabled || !status.realtime?.ready || !realtimeVoiceAvailable(environment)
      : !status?.ready || !browserReady() || !environment.speechSynthesis);
    conversation.lastChild.textContent = usesEleven ? 'Start live conversation' : 'Start voice conversation';
    routing.textContent = apple ? 'macOS transcribes recordings on this device. Nothing is sent anywhere.' : parakeet ? 'Parakeet transcribes recordings on this device. Nothing is sent anywhere.' : cloud?.[0] === 'openai-compatible' ? 'Recordings are sent to the custom endpoint set up in Models, using its API key.' : cloud?.[0] === 'elevenlabs' ? 'Recordings are sent to ElevenLabs using the ElevenLabs key below.' : cloud && keyedHere.includes(cloud[0]) ? 'Recordings are sent to ' + cloud[1] + ' using the key you save here.' : cloud ? 'Recordings are sent to ' + cloud[1] + ' using your provider API key.' : '';
    const message = downloading ? (apple ? 'Downloading Apple’s speech model…' : parakeet ? 'Downloading Parakeet (about 470 MB)…' : 'Downloading the selected Whisper model…') : loading ? 'Checking voice settings…' : status?.issue || (status?.ready ? 'Ready for transcription.' : '');
    const missing = local && status.local?.supported && status.local.runtime_ready === false;
    installBox.hidden = !missing || !installer;
    install.hidden = !installer?.available; install.disabled = !!installer?.installing;
    install.textContent = installer?.installing ? 'Installing Whisper…' : 'Install Whisper';
    installNote.textContent = installer?.installing ? 'This can take a few minutes. You can keep using Bag of Noids.' : installer?.issue || (installer && !installer.available ? 'Whisper needs Homebrew, which is not on this computer. Apple on-device and Parakeet work without it.' : '');
    installNote.hidden = !installNote.textContent;
    if (note.textContent !== message) note.textContent = message;
    routing.hidden = !routing.textContent;
    note.hidden = !note.textContent || !installBox.hidden && !downloading;
    const recording = controller.state.phase === 'recording';
    trigger.hidden = !status?.ready;
    trigger.disabled = !recording && (!idle || !allowed || starting || loading || downloading || !status?.ready || !browserReady());
    const label = recording ? 'Finish transcription' : 'Transcribe';
    trigger.setAttribute('aria-label', label);
    trigger.title = !status?.preferences?.enabled ? 'Enable transcription in Settings → Voice' : !browserReady() ? 'Microphone capture is unavailable in this browser' : status?.issue || label;
    trigger.replaceChildren(icon(recording ? 'square' : 'mic'));
  }
  function renderRow(entry, active, locked, description) {
    entry.row.dataset.selected = String(active);
    entry.select.disabled = locked || active || !status;
    entry.select.setAttribute('aria-label', (active ? 'Selected ' : 'Use ') + entry.name);
    entry.detail.textContent = description;
    entry.indicator.replaceChildren(...(active ? [icon('check'), 'Selected'] : ['Use model']));
  }
  const { speak, stopSpeaking } = voicePlayback(environment);
  const sendAudio = async (grant, audio, signal, interim = false) => {
    const response = await environment.fetch('/api/voice/audio?grant=' + encodeURIComponent(grant) + (interim ? '&preview=1' : ''), {
      method: 'POST', headers: { 'Content-Type': 'audio/wav' }, body: audio, signal,
    });
    const result = await response.json();
    if (!response.ok) throw new Error(result.error || 'Transcription failed.');
    return result;
  };
  const controller = voiceController({
    authorize: (route, target) => request({ action: 'authorize', context: target, route }),
    cancelGrant: (grant, target) => request({ action: 'cancel', context: target, grant }),
    transcribe: sendAudio,
    preview: (grant, audio) => sendAudio(grant, audio, undefined, true),
    previewText: text => {
      if (bar.dataset.phase === 'recording') previewDraft(text);
    },
    capture: options => capture({ ...options, onLevel: meter, environment }), draft: () => ({ ...getDraft(), allowed }), append, submit, speak, stopSpeaking,
    changed: state => showPhase(state, false),
  });
  const realtime = realtimeVoice({
    environment, action: request, draft: () => ({ ...getDraft(), allowed }),
    onLevel: meter, changed: state => showPhase(state, true),
    heard: text => previewDraft(text.trim()),
    async submit(context, text, session) {
      const response = await environment.fetch('/api/action', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ op: 'voice-popup-turn', context, text, voice_session: session, id: (environment.crypto || globalThis.crypto).randomUUID() }) });
      const value = await response.json();
      if (!response.ok) throw new Error(value.error || 'The spoken turn could not be sent.');
      return value;
    },
  });
  function cancelVoice(message) {
    voiceGeneration++;
    if (realtime.state.live) realtime.cancel(message);
    else controller.cancel(message);
  }
  function showPhase({ phase, live, issue }, continuous) {
    const previous = bar.dataset.phase;
    const focused = environment.document?.activeElement;
    bar.hidden = phase === 'idle' && !issue;
    phaseLabel.textContent = issue || ({ starting: 'Opening microphone…', recording: live ? 'Listening…' : 'Recording…', transcribing: 'Transcribing…', sending: 'Sending your turn…', waiting: 'Waiting for reply…', speaking: 'Speaking…' }[phase] || '');
    const speaking = phase !== 'idle';
    finish.hidden = !(live ? speaking : phase === 'recording');
    finish.setAttribute('aria-label', live ? 'End voice conversation' : 'Finish transcription'); finish.title = finish.getAttribute('aria-label');
    sendNow.hidden = continuous || phase !== 'recording';
    end.hidden = live && speaking;
    spinner.toggleAttribute('hidden', phase !== 'transcribing');
    end.setAttribute('aria-label', phase === 'idle' ? 'Dismiss transcription message' : 'Cancel recording'); end.title = end.getAttribute('aria-label');
    bar.dataset.phase = phase;
    // The words appear in the message box while you speak, whether this is
    // dictation or a conversation; a sent turn leaves the box empty again.
    const wasComposing = composing;
    composing = speaking;
    if (speaking && (!wasComposing || phase === 'sending')) previewDraft('');
    if (!speaking && wasComposing) previewDraft(null);
    if (!speaking) {
      const send = sendAfter && !issue && previous === 'transcribing', target = context;
      sendAfter = false;
      if (send) queueMicrotask(() => void Promise.resolve().then(() => submit(target)).catch(error => cancelVoice(error.message)));
    }
    phaseLabel.classList.toggle('sr-only', phase === 'recording');
    waveform.hidden = phase !== 'recording';
    if (phase === 'starting' || phase === 'idle') {
      for (const node of bars) node.style.removeProperty('--level');
      scroll?.cancel();
    }
    if (!continuous && phase === 'waiting') queueMicrotask(() => void controller.update(latest || {}, status?.route));
    render();
    if (phase === 'recording' && focused === trigger) (finish.hidden ? end : finish).focus({ preventScroll: true });
    else if (phase === 'transcribing' && previous === 'recording' && [finish, sendNow].includes(focused)) end.focus({ preventScroll: true });
    else if (phase === 'idle' && !issue && bar.contains(focused) && !trigger.hidden) {
      if (wasComposing && focusDraft) focusDraft();
      else trigger.focus({ preventScroll: true });
    }
  }
  function selectStatus(value) {
    status = value; enabled.checked = !!status.preferences?.enabled;
    elevenToggle.checked = !!status.preferences?.realtime;
    cloudModel.value = status.provider === localProvider ? '' : status.preferences?.model || '';
  }
  async function load() {
    if (loading || downloading) return;
    const version = ++revision, target = context; loading = true; problem.textContent = ''; render();
    try { const value = await request({ action: 'status' }); if (whisperInstall && value.local?.runtime_ready === false) await readInstaller(); if (version === revision && context === target) selectStatus(value); if (installer?.installing) watchInstall(); }
    catch (error) { if (version === revision) problem.textContent = error.message; }
    finally { if (version === revision) { loading = false; render(); } }
  }
  async function configure(provider, model, active = enabled.checked, realtimePreference) {
    if (!status || loading || downloading || starting || controller.state.phase !== 'idle' || realtime.state.live) return;
    const version = ++revision, target = context; loading = true; problem.textContent = ''; render();
    try {
      const value = await request({ action: 'configure', preferences: { enabled: active, provider, model, realtime: realtimePreference } });
      if (whisperInstall && value.local?.runtime_ready === false) await readInstaller();
      if (version === revision && context === target) { selectStatus(value); return value; }
    } catch (error) { if (version === revision) { enabled.checked = !!status?.preferences?.enabled; elevenToggle.checked = !!status?.preferences?.realtime; problem.textContent = error.message; } }
    finally { if (version === revision) { loading = false; render(); } }
  }
  enabled.onchange = () => {
    if (status) void configure(status.provider, status.provider === localProvider ? status.model : status.preferences?.model || '');
  };
  elevenToggle.onchange = () => {
    if (status) void configure(status.provider, status.provider === localProvider ? status.model : status.preferences?.model || '', enabled.checked, elevenToggle.checked);
  };
  cloudForm.onsubmit = event => {
    event.preventDefault();
    if (status && status.provider !== localProvider) void configure(status.provider, cloudModel.value.trim());
  };
  async function start(live) {
    if (environment.document?.hidden || starting || controller.state.phase !== 'idle' || realtime.state.live) return;
    starting = true; render(); const generation = ++voiceGeneration;
    try {
      const reviewedRoute = status?.route;
      const fresh = await request({ action: 'status' });
      if (generation !== voiceGeneration || environment.document?.hidden) return;
      // An external settings edit must be seen before consenting to a new route.
      if (fresh.route !== reviewedRoute) throw new Error('Voice settings changed. Check Settings → Voice before recording.');
      selectStatus(fresh);
      if (live && fresh.preferences?.realtime) {
        if (!fresh.preferences.enabled || !fresh.realtime?.ready) throw new Error(fresh.realtime?.issue || 'Enable live voice in Models → Voice.');
        closeSettings(); void realtime.update(latest || {});
        await realtime.listen(fresh.route);
      } else {
        if (!fresh.ready) throw new Error(fresh.issue || 'Enable and configure transcription in Settings → Voice.');
        closeSettings(); await controller.listen(fresh.route, live);
      }
    } catch (error) { if (generation === voiceGeneration && !environment.document?.hidden) cancelVoice(error.message); }
    finally { starting = false; render(); }
  }
  trigger.onclick = () => controller.state.phase === 'recording' ? controller.stop() : void start(false);
  environment.addEventListener?.('pagehide', () => cancelVoice());
  environment.document?.addEventListener('visibilitychange', () => { if (environment.document.hidden) cancelVoice(); });
  render();
  return {
    trigger, settings, bar, load,
    async setTranscription(active) {
      if (!status) await load();
      if (!status) throw new Error(problem.textContent || 'Voice settings are unavailable.');
      const saved = await configure(status.provider, status.provider === localProvider ? status.model : status.preferences?.model || '', active);
      if (!saved) throw new Error(problem.textContent || 'Finish the current voice operation before changing transcription.');
      return !!saved.preferences?.enabled;
    },
    update(value, editable) {
      if (value.context && value.connected) readKeys();
      latest = value;
      if (context !== value.context) { cancelVoice(); status = undefined; revision++; loading = false; }
      context = value.context; allowed = editable;
      if (realtime.state.live) void realtime.update(value);
      else void controller.update(value, status?.route);
      render();
      if (allowed && !status && !loading) void load();
    },
  };
}
