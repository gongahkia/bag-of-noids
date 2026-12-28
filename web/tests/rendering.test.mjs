import mathjaxPackage from "mathjax-full/package.json" with { type: "json" };
import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { JSDOM } from "jsdom";
import { fileURLToPath } from "node:url";
import { createMemorySamples } from './memory-samples.mjs';
import { chatControl } from '../public/chat-controls.mjs';

const dom = new JSDOM("", { url: "http://127.0.0.1:4317/" });
globalThis.window = dom.window;
globalThis.document = dom.window.document;
globalThis.location = dom.window.location;
const { outputFiles } = await build({
  stdin: { contents: 'export * from "./public/memory-sync.mjs"; export * from "./public/technical-activity.mjs"; export * from "./public/task-identity.mjs"; export * from "./public/task-handoff.mjs"; export * from "./public/event-hooks.mjs"; export * from "./public/introduction.mjs"; export * from "./public/review-queue.mjs"; export * from "./public/answer-context.mjs"; export * from "./public/models-view.mjs"; export * from "./public/model-picker.mjs"; export * from "./public/local-browser.mjs"; export * from "./public/local-url.mjs"; export * from "./public/file-references.mjs"; export * from "./public/response-actions.mjs"; export * from "./public/usage.mjs"; export { panelNodes } from "./public/panel-view.mjs"; export * from "./public/brands.mjs"; export * from "./public/text.mjs"; export * from "./public/palette.mjs"; export * from "./public/activity.mjs"; export * from "./public/attachments.mjs"; export * from "./public/memory.mjs"; export * from "./public/task-inspector.mjs"; export * from "./public/scheduled.mjs"; export * from "./public/icons.mjs"; export * from "./public/chats.mjs"; export * from "./public/views.mjs"; export * from "./public/fields.mjs"; export * from "./public/find.mjs"; export * from "./public/reading.mjs"; export * from "./public/reactions.mjs"; export * from "./public/task-details.mjs"; export * from "./public/workspace.mjs"; export * from "./public/streaming.mjs"; export * from "./public/reviews.mjs";', resolveDir: fileURLToPath(new URL("..", import.meta.url)) },
  define: { PACKAGE_VERSION: JSON.stringify(mathjaxPackage.version) },
    bundle: true, write: false, format: "esm", platform: "browser",
  external: ["/vendor/mermaid-entry.mjs"],
  plugins: [{ name: "local-browser-dependencies", setup(builder) {
    builder.onResolve({ filter: /^\/vendor\/math-entry\.mjs$/ }, () => ({
      path: fileURLToPath(new URL("../math-entry.mjs", import.meta.url)),
    }));
    builder.onResolve({ filter: /^\/vendor\/render-deps\.mjs$/ }, () => ({
      path: fileURLToPath(new URL("../render-deps.mjs", import.meta.url)),
    }));
    builder.onResolve({ filter: /^\/vendor\/icons-entry\.mjs$/ }, () => ({
      path: fileURLToPath(new URL("../icons-entry.mjs", import.meta.url)),
    }));
  } }],
});
const { panelNodes, workingNoids, doing, memorySyncView, sourceChip, taskConversations, technicalActivity, taskNoid, taskHandoff, eventEndpoint, introduction, reviewQueue, answerContextRun, answerContextView, modelsView, currentPlan, modelPicker, localBrowser, localAppURL, planQuestions, canvasWorkspace, fileReferences, responseInteractions, parseQuotedRequest, usageView, usageLimits, brandIcon, setBrandIcon, providerBrand, prose, installPalette, activityView, elapsed, attachmentCard, previewContent, pastedFiles, memoryPane, taskInspector, composerProgress, composerTask, scheduledPane, icon, activityIconNames, decorateIcons, chatMenu, settingsView, panelField, transcriptFind, readingPosition, reactionFor, reactionPreference, reactionChip, taskDetailView, workspaceView, StreamingReveal, streamingResponse, turn, planReview, correctionText } = await import("data:text/javascript;base64," + Buffer.from(outputFiles[0].contents).toString("base64"));

test('Plan is scoped to active retained planning rather than draft preferences or ordinary chat',()=>{
  assert.equal(currentPlan(),null);assert.equal(currentPlan({plans:[],peers:[]}),null);
  assert.equal(currentPlan({plan_first:true}),null);
  assert.equal(currentPlan({plans:[{id:'old',state:'completed',phase:'finished'}]}),null);
  assert.equal(currentPlan({plans:[{id:'current',state:'queued',phase:'review'}]}).plan.id,'current');
  assert.equal(currentPlan({peers:[{conversation_id:'child',plan_phase:'preparing'}]}).conversation,'child');
  assert.equal(currentPlan({peers:[{conversation_id:'left',state:'unconfirmed',plan_phase:'review'}]}),null); // left from before a restart
});

test('answer context opens with actual saved text and source excerpts without command hints or extra clicks', async () => {
  const view = answerContextView({ request: async () => ({ context: { Outcome: 'Review the config', Usage: '2 model requests', Items: [{ Title: 'Preferences', Text: 'Use Neovim\nKeep existing keymaps', Updated: 'Supplied at run start' }] }, references: [{ label: 'init.lua', locator: 'source/init.lua', preview: { text: 'vim.opt.number = true\n<script>bad()</script>' } }] }) });
  document.body.append(view.element);
  await view.load();
  assert.match(view.element.textContent, /Use Neovim\nKeep existing keymaps/);
  assert.match(view.element.textContent, /vim.opt.number = true/);
  assert.match(view.element.textContent, /Supplied at run start/);
  assert.equal(view.element.querySelectorAll('button').length, 0);
  assert.equal(view.element.querySelector('script'), null);
  assert.doesNotMatch(view.element.textContent, /\/context|\/followup/);
  assert.equal(view.element.hasAttribute('aria-busy'), false);
  view.element.remove();
  assert.equal(answerContextRun({ result: { title: 'Context and sources', footer: '/context work-old · /followup' } }), 'work-old');
  assert.equal(answerContextRun({ result: { context_run_id: 'work-earlier' }, run_id: 'work-later' }), 'work-earlier');
  assert.equal(answerContextRun({ bundle: { RunID: 'work-bundle' } }), 'work-bundle');
});

test('answer context has honest empty, partial failure, retry and stale-view states', async () => {
  let attempts = 0;
  const view = answerContextView({ request: async () => { if (++attempts === 1) throw Error('Connection closed.'); return { references: [], context: { Items: [] } }; } });
  document.body.append(view.element); await view.load();
  assert.match(view.element.querySelector('[role=alert]').textContent, /Connection closed/);
  view.element.querySelector('button').click(); await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(attempts, 2);
  assert.match(view.element.textContent, /No saved context was recorded/);
  assert.match(view.element.textContent, /No source excerpts were retained/);
  const partial = answerContextView({ request: async () => ({ context_error: 'Historical context unavailable.', references: [{ label: 'note.md', locator: 'source/note.md', error: 'Retained bytes changed.' }] }) });
  await partial.load();
  assert.match(partial.element.textContent, /Historical context unavailable/);
  assert.match(partial.element.textContent, /Retained bytes changed/);
  const stale = answerContextView({ current: () => false, request: async () => ({ context: { Outcome: 'Do not render in another chat' } }) });
  await stale.load(); assert.doesNotMatch(stale.element.textContent, /Do not render/);
  view.element.remove();
});

test('source file buttons open the exact retained capture rather than guessing a workspace filename', async () => {
  const selected = [], reference = {id:'capture-one',kind:'attachment',label:'notes.md',locator:'attachment/notes.md',preview:{text:'Retained source bytes'}};
  const view = answerContextView({request:async()=>({references:[reference]}),openFile:file=>selected.push(file)});
  document.body.replaceChildren(view.element); await view.load();
  view.element.querySelector('[aria-label="Preview notes.md"]').click();
  assert.deepEqual(selected, [reference]);
  view.element.querySelector('button:not([aria-label])').click(); assert.equal(selected.length, 2);
});

test('the detailed Models view separates orchestrator choices from native and CLI assignments',async()=>{
  const state={provider:'openai',model:'manager',composer:{models:[{provider:'openai',model:'manager',label:'Manager'},{provider:'gemini',model:'worker',label:'Alternative'}],budget:{work_steps:24,code_steps:16},readiness:{processing:{description:'Configured provider'}}}};
  let chosen;
  const view=modelsView({state:()=>state,request:async()=>({inventory:{agents:[{name:'source_researcher',kind:'native',inherits:true,continuation:'Retained result',steering:true},{name:'codex',kind:'cli',model:'local-worker',auth:'Local Codex ChatGPT login',continuation:'Native session',steering:true,questions:true,allow_edits:false}]}}),choose:async value=>{chosen=value},local(){},providers(){}});
  document.body.append(view.element);await view.load();assert.equal(view.element.querySelector('.model-menu'),null);assert.match(view.element.textContent,/Chat models you can use/);
  [...view.element.querySelectorAll('.orchestrator-model-row button')].find(button=>!button.disabled).click();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(chosen.model,'worker');
  view.element.querySelector('#models-tab-native').click();assert.match(view.element.textContent,/source researcher/);assert.match(view.element.textContent,/Uses the orchestrator model/);
  assert.equal(view.element.querySelector('[data-agent="native:source_researcher"] .brand-logo').getAttribute('src'),'/brands/openai.png');
  view.element.querySelector('#models-tab-cli').click();assert.match(view.element.textContent,/Local Codex ChatGPT login/);assert.match(view.element.textContent,/Native session/);
  assert.equal(view.element.querySelector('[data-agent="cli:codex"] .brand-logo').getAttribute('src'),'/brands/codex.png');
  const row=view.element.querySelector('[data-agent="cli:codex"]');row.open=true;state.model='another-manager';view.update();assert.equal(view.element.querySelector('[data-agent="cli:codex"]').open,true);
  assert.equal(view.element.querySelector('script'),null);view.element.remove();
});

test('models found from existing sign-ins wait to be added or hidden in Models', async () => {
  const state={provider:'codex-cli',model:'gpt-5.5',composer:{models:[{provider:'codex-cli',model:'gpt-5.5',label:'gpt-5.5'},{provider:'acp',model:'opencode',label:'OpenCode',review:'pending'},{provider:'pi',model:'openai-codex/gpt-5.6-luna',label:'openai-codex/gpt-5.6-luna',review:'pending'},{provider:'acp',model:'gemini',label:'Gemini CLI',review:'rejected'},{provider:'acp',model:'copilot',label:'GitHub Copilot CLI'}],budget:{work_steps:24,code_steps:16},readiness:{processing:{description:'Configured provider'}}}};
  const calls=[];
  const view=modelsView({state:()=>state,request:async()=>({inventory:{agents:[],providers:[],fallbacks:[],agent_models:[{provider:'acp',model:'copilot'}],rejected_agent_models:[{provider:'acp',model:'gemini'}]}}),assign:async body=>{calls.push(body);return {confirmed:true}},choose(){},providers(){}});
  document.body.append(view.element);await view.load();
  assert.match(view.element.textContent,/Found on this computer/);
  const configured=[...view.element.querySelectorAll('.model-catalog-select')].map(node=>node.getAttribute('aria-label'));
  assert.ok(configured.some(label=>label.includes('GitHub Copilot CLI'))&&!configured.some(label=>label.includes('OpenCode')||label.includes('Gemini')),'only approved found models are configured');
  view.element.querySelector('[aria-label="Add OpenCode · Agents"]').click();await new Promise(resolve=>setTimeout(resolve,0));
  assert.deepEqual(calls.at(-1),{action:'agent_models',approved:[{provider:'acp',model:'copilot'},{provider:'acp',model:'opencode'}],rejected:[{provider:'acp',model:'gemini'}]});
  view.element.querySelector('[aria-label^="Hide openai-codex/gpt-5.6-luna"]').click();await new Promise(resolve=>setTimeout(resolve,0));
  assert.deepEqual(calls.at(-1).rejected,[{provider:'acp',model:'gemini'},{provider:'pi',model:'openai-codex/gpt-5.6-luna'}]);
  // a hidden model can still be added; an added one can be hidden.
  view.element.querySelector('[aria-label="Add Gemini CLI · Agents"]').click();await new Promise(resolve=>setTimeout(resolve,0));
  assert.deepEqual(calls.at(-1).rejected,[{provider:'pi',model:'openai-codex/gpt-5.6-luna'}]);
  view.element.querySelector('[aria-label="Hide GitHub Copilot CLI · Agents"]').click();await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(calls.at(-1).approved.some(item=>item.model==='copilot'),false);
  view.element.remove();
});

test('orchestrator catalog opens exact cloud setup without making implicit requests or offering local models', async () => {
  const state = {provider:'openai',model:'manager',composer:{models:[
    {provider:'openai',model:'manager'}, {provider:'openai',model:'saved-alternative'},
  ]}};
  let setup;
  const view = modelsView({state:()=>state, request:async()=>({inventory:{agents:[],providers:[
    {id:'openai',ready:true,models:['manager','saved-alternative']},
    {id:'gemini',ready:false,models:['gemini-fixture']}, {id:'azure-openai',ready:false,models:[]},
  ]}}), choose:async model=>{state.provider=model.provider;state.model=model.model}, providers:(...args)=>{setup=args}});
  document.body.append(view.element); await view.load();
  // Local models were removed on 17 December 2026: no source switch, no local catalog.
  assert.equal(view.element.querySelector('.models-sources'),null);
  assert.ok(![...view.element.querySelectorAll('button')].some(node=>node.textContent==='On this computer'));
  assert.equal(view.element.querySelector('[data-provider="gemini"] img').getAttribute('src'),'/brands/gemini-color.png');
  assert.ok(!view.element.querySelector('[aria-label="Use qwen3:4b · Ollama"]'));
  const search=view.element.querySelector('input[type="search"]'); search.value='gemini';search.dispatchEvent(new window.Event('input'));
  assert.equal(view.element.querySelector('[data-provider="openai"]'),null);
  view.element.querySelector('[aria-label="Set up gemini-fixture · Google Gemini"]').click();assert.deepEqual(setup,['gemini','gemini-fixture']);
  search.value='azure';search.dispatchEvent(new window.Event('input'));
  [...view.element.querySelectorAll('button')].find(node=>node.textContent==='Add a model').click();assert.deepEqual(setup,['azure-openai']);
  search.value='saved-alternative';search.dispatchEvent(new window.Event('input'));
  view.element.querySelector('[aria-label="Use saved-alternative · OpenAI"]').click(); await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(state.model,'saved-alternative'); assert.ok(view.element.querySelector('[aria-label="Selected saved-alternative · OpenAI"]').disabled);
  assert.equal(view.element.querySelector('.orchestrator-model-row[data-selected="true"] svg').dataset.icon,'check');
  view.element.remove();
});

test('chat model switching still recognizes a local-model request so it can explain the removal', async () => {
  const wording = 'change model used to a local model instead of gpt 6 luna';
  assert.deepEqual(chatControl(wording), { action: 'model', local: true });
  assert.deepEqual(chatControl('Could you switch to an on-device model?'), { action: 'model', local: true });
  assert.deepEqual(chatControl('Set the chat model to fixture/test-reader'), { action: 'model', value: 'fixture/test-reader' });
  assert.equal(chatControl('Use local only'), undefined);
  assert.equal(chatControl('How do I switch to a local model?'), undefined);
  assert.equal(chatControl('Switch to a local model instead of GPT, then edit notes.md'), undefined);
});

test('the Models voice tab supports direct entry and preserves voice settings during chat updates', async () => {
  const settings = document.createElement('section'), input = document.createElement('input'); settings.append(input);
  const state = { model: 'manager' };
  let voiceLoads = 0, inventoryLoads = 0;
  const view = modelsView({ state: () => state, voice: { settings, load: async () => { voiceLoads++; } }, initialTab: 'voice',
    request: async () => { inventoryLoads++; return { inventory: {} }; }, providers() {} });
  document.body.append(view.element); await view.load();
  assert.equal(view.element.querySelector('[role="tabpanel"]').firstElementChild, settings);
  assert.equal(view.element.querySelector('#models-tab-voice').getAttribute('aria-selected'), 'true');
  assert.equal(voiceLoads, 1);
  assert.equal(inventoryLoads, 0);
  input.value = 'custom-model'; input.focus();
  state.model = 'other-manager'; view.update();
  assert.equal(document.activeElement, input);
  assert.equal(input.value, 'custom-model');
  view.element.querySelector('#models-tab-orchestrator').click(); await Promise.resolve();
  assert.equal(inventoryLoads, 1);
  assert.equal(settings.isConnected, false);
  view.element.querySelector('#models-tab-voice').click();
  assert.equal(voiceLoads, 2);
  assert.equal(settings.isConnected, true);
  view.element.remove();
});

test('local app links open on click in retained split tabs and cannot embed the host or remote sites', () => {
  document.body.replaceChildren();
  for (const value of ['https://example.com','http://127.0.0.1:4317/','http://localhost:4317/','http://[::1]:3000/','http://localhost.evil.test:3000','http://user:password@localhost:3000','javascript:alert(1)','file:///tmp/app.html']) assert.equal(localAppURL(value),null);
  assert.equal(localAppURL('http://localhost:3000/path'),'http://localhost:3000/path');
  const pane=localBrowser();document.body.append(pane.element);
  const rendered=document.createElement('div');rendered.append(prose('App: http://localhost:3000/ and `http://127.0.0.1:4000/`.'));document.body.append(rendered);
  const onOpen=event=>pane.open(event.detail.url,event.detail.trigger);document.addEventListener('open-local-app',onOpen);
  assert.equal(pane.element.querySelector('iframe'),null);
  rendered.querySelector('a').click();assert.equal(pane.element.hidden,false);assert.equal(pane.element.querySelector('iframe').src,'http://localhost:3000/');
  const frame=pane.element.querySelector('iframe');assert.equal(frame.getAttribute('sandbox'),'allow-scripts allow-same-origin allow-forms allow-downloads');assert.ok(!frame.sandbox?.contains?.('allow-top-navigation'));
  rendered.querySelector('code a').click();assert.equal(pane.element.querySelectorAll('iframe').length,2);
  pane.open('http://localhost:3000/');assert.equal(pane.element.querySelectorAll('iframe').length,2);
  for(let port=5000;port<5004;port++)pane.open('http://localhost:'+port);assert.equal(pane.element.querySelectorAll('iframe').length,6);
  assert.equal(pane.open('https://example.com'),false);
  pane.element.querySelector('[aria-label="Close current tab"]').click();assert.equal(pane.element.querySelectorAll('iframe').length,5);assert.equal(document.body.classList.contains('local-browser-open'),true);pane.close();
  document.removeEventListener('open-local-app',onOpen);
});

test('model picker lists ready models without a search box, filters providers and sends supported effort choices with captured state',async()=>{
  const choices=[],pane=modelPicker({select:async(action,state)=>choices.push({action,id:state.composer.id}),local(){},providers(){}});document.body.append(pane.element);
  // jsdom does not implement showing a popover; expose it for keyboard checks.
  pane.element.removeAttribute('popover');
  const state={context:'conversation:one',provider:'openai',model:'one',composer:{id:'current',effort:'standard',models:[{provider:'openai',model:'one',label:'First model'},{provider:'gemini',model:'two',label:'Second model'},{provider:'openai',model:'blocked',label:'Unavailable model',unavailable:'Set up this provider'}]}};
  pane.update(state,true);
  assert.equal(pane.element.querySelector('input'),null,'no search box');
  assert.equal(pane.element.querySelector('.model-menu-footer'),null,'no footer bar');
  const providerFilter=pane.element.querySelector('[aria-label="Model providers"] button:last-child');providerFilter.focus();providerFilter.click();assert.equal(document.activeElement,pane.element.querySelector('[aria-label="Model providers"] [aria-pressed="true"]'));
  assert.deepEqual([...pane.element.querySelectorAll('.model-menu-list button')].map(node=>node.textContent.includes('Second model')),[true]);
  pane.element.querySelector('.model-menu-list button').click();await new Promise(resolve=>setTimeout(resolve,0));assert.deepEqual(choices[0],{action:{action:'model',provider:'gemini',model:'two'},id:'current'});
  pane.element.querySelector('[aria-label="All ready models"]').click();
  assert.equal([...pane.element.querySelectorAll('.model-menu-list button')].some(node=>node.textContent.includes('Unavailable')),false,'models that need setup stay out of the picker');
  const chosen=pane.element.querySelector('.model-menu-list [aria-pressed="true"]');assert.match(chosen.textContent,/First model/);assert.ok(chosen.querySelector('svg'),'the selected model is ticked');
  assert.match(pane.element.querySelector('.model-menu-effort h2').textContent,/Work effort\s*First model/);
  const high=[...pane.element.querySelectorAll('.model-menu-effort button')].find(node=>node.textContent.startsWith('High'));high.click();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(choices[1].action.effort,'high');
  pane.update({...state,composer:{...state.composer,disabled:'Work is running'}},true);assert.ok([...pane.element.querySelectorAll('.model-menu-choice')].every(node=>node.disabled));
  assert.match(pane.element.textContent,/Work is running/);pane.element.remove();
});

test('model picker stops explaining a lock once work finishes, and keeps a real error',async()=>{
  const pane=modelPicker({select:async()=>{throw new Error('That model is gone.');},providers(){}});document.body.append(pane.element);pane.element.removeAttribute('popover');
  const show=disabled=>pane.update({context:'conversation:one',provider:'codex-cli',model:'m0',composer:{id:'one',effort:'standard',disabled,models:[{provider:'codex-cli',model:'m0',label:'M'},{provider:'codex-cli',model:'m1',label:'N'}]}},true);
  const note=()=>[...pane.element.children].at(-1);
  show('Available after current and queued work finishes.');assert.equal(note().hidden,false);assert.match(note().textContent,/current and queued/);
  show('');assert.equal(note().hidden,true,'nothing is locked any more');
  pane.element.querySelector('.model-menu-list button:nth-child(2)').click();await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(note().hidden,false);assert.equal(note().textContent,'That model is gone.');pane.element.remove();
});

test('model picker shows four models with shortcuts and reveals the rest with Show more',async()=>{
  const choices=[],pane=modelPicker({select:async action=>choices.push(action),providers(){}});document.body.append(pane.element);pane.element.removeAttribute('popover');
  const models=Array.from({length:7},(_, index)=>({provider:'codex-cli',model:'m'+index,label:'Model '+index}));
  pane.update({context:'conversation:one',provider:'codex-cli',model:'m6',composer:{id:'one',effort:'standard',models}},true);
  const rows=()=>[...pane.element.querySelectorAll('.model-menu-list .model-menu-choice')];
  assert.deepEqual(rows().map(node=>node.textContent.match(/Model \d/)[0]),['Model 0','Model 1','Model 2','Model 3','Model 6'],'the current choice stays in view');
  assert.deepEqual(rows().map(node=>node.querySelector('.model-menu-key')?.textContent.slice(-1)||''),['1','2','3','4','']);
  pane.element.querySelector('.model-menu-list button:nth-child(2)').dispatchEvent(new window.KeyboardEvent('keydown',{key:'3',metaKey:true,bubbles:true}));await new Promise(resolve=>setTimeout(resolve,0));
  assert.deepEqual(choices[0],{action:'model',provider:'codex-cli',model:'m2'});
  const more=[...pane.element.querySelectorAll('.model-menu-more')];assert.equal(more.length,1);assert.equal(more[0].textContent,'Show more');more[0].click();
  assert.equal(rows().length,7);assert.equal(pane.element.querySelector('.model-menu-more').textContent,'Show less');
  pane.element.remove();
});

test('model picker sits above the composer and is never wider than it',()=>{
  const pane=modelPicker({select:async()=>{},providers(){}});document.body.append(pane.element);pane.element.showPopover=()=>{};
  const form=document.createElement('form'),trigger=document.createElement('button');form.append(trigger);document.body.append(form);
  form.getBoundingClientRect=()=>({left:40,right:440,top:600,bottom:700,width:400,height:100});
  const size=[window.innerWidth,window.innerHeight];Object.defineProperty(window,'innerWidth',{value:900,configurable:true});Object.defineProperty(window,'innerHeight',{value:800,configurable:true});
  pane.update({context:'conversation:one',provider:'codex-cli',model:'gpt-5.5',composer:{id:'one',effort:'standard',models:[{provider:'codex-cli',model:'gpt-5.5',label:'gpt-5.5'}]}},true);
  pane.open(trigger);
  const style=pane.element.style;
  assert.deepEqual(['--menu-right','--menu-bottom','--menu-room','--menu-height'].map(name=>style.getPropertyValue(name)),['460px','208px','400px','584px']);
  Object.defineProperty(window,'innerWidth',{value:size[0],configurable:true});Object.defineProperty(window,'innerHeight',{value:size[1],configurable:true});
  pane.element.remove();form.remove();
});

test('model picker leaves out models waiting for approval and points to Models to review them',()=>{
  let reviewed=0;const pane=modelPicker({select:async()=>{},providers(){},review(){reviewed++}});document.body.append(pane.element);pane.element.removeAttribute('popover');pane.element.hidePopover=()=>{};
  const models=[{provider:'codex-cli',model:'gpt-5.5',label:'gpt-5.5'},{provider:'acp',model:'opencode',label:'OpenCode',review:'pending'},{provider:'acp',model:'gemini',label:'Gemini CLI',review:'rejected'},{provider:'pi',model:'openai-codex/gpt-5.6-luna',label:'luna',review:'pending'}];
  pane.update({context:'conversation:one',provider:'codex-cli',model:'gpt-5.5',composer:{id:'one',effort:'standard',models}},true);
  assert.deepEqual([...pane.element.querySelectorAll('.model-menu-list button')].map(node=>node.textContent.includes('gpt-5.5')),[true]);
  assert.equal(pane.element.querySelectorAll('[aria-label="Model providers"] button').length,2);
  const add=pane.element.querySelector('.model-provider-add');assert.match(add.getAttribute('aria-label'),/2 models found on this computer/);assert.ok(add.querySelector('.model-provider-dot'),'a dot marks models waiting for review');
  add.click();assert.equal(reviewed,1);
  pane.update({context:'conversation:one',provider:'codex-cli',model:'gpt-5.5',composer:{id:'two',effort:'standard',models:models.slice(0,1)}},true);
  assert.equal(pane.element.querySelector('.model-provider-dot'),null);
  pane.element.remove();
});

test('model picker lists only ready models and hides providers with nothing set up',()=>{
  const pane=modelPicker({select:async()=>{},providers(){}});document.body.append(pane.element);pane.element.removeAttribute('popover');
  const models=[{provider:'codex-cli',model:'gpt-5.5',label:'gpt-5.5'},{provider:'acp',model:'gemini',label:'Gemini CLI',unavailable:'Sign in to Gemini CLI'},{provider:'pi',model:'openai-codex/gpt-5.6-luna',label:'openai-codex/gpt-5.6-luna',unavailable:'Pi has no login for this model'}];
  pane.update({context:'conversation:one',provider:'codex-cli',model:'gpt-5.5',composer:{id:'one',effort:'standard',models}},true);
  const listed=()=>[...pane.element.querySelectorAll('.model-menu-list button')].map(node=>node.textContent);
  assert.equal(listed().length,1);assert.match(listed()[0],/gpt-5\.5/);
  assert.equal(pane.element.querySelectorAll('[aria-label="Model providers"] button').length,2,'only the ready provider gets a tab');
  // The current choice stays visible, disabled, so the picker explains why.
  pane.update({context:'conversation:one',provider:'acp',model:'gemini',composer:{id:'two',effort:'standard',models}},true);
  const current=[...pane.element.querySelectorAll('.model-menu-list button')].find(node=>node.textContent.includes('Gemini CLI'));assert.equal(current.disabled,true);assert.match(current.textContent,/Sign in to Gemini CLI/);
  assert.equal(listed().some(text=>text.includes('gpt-5.6-luna')),false);
  pane.update({context:'conversation:one',provider:'',model:'',composer:{id:'three',effort:'standard',models:models.slice(1)}},true);
  assert.equal(pane.element.querySelectorAll('.model-menu-list button').length,0);assert.match(pane.element.querySelector('.model-menu-list').textContent,/Set up a provider in Models/);
  assert.equal(pane.element.querySelectorAll('[aria-label="Model providers"] button').length,1);
  pane.element.remove();
});

test('plan questions require each answer and support both choices and custom text without approving work',()=>{
  let submitted;const form=planQuestions([{id:'format',question:'Which format?',options:['JSON','YAML']},{id:'name',question:'What name?'}],text=>{submitted=text});document.body.append(form);
  form.dispatchEvent(new window.Event('submit',{cancelable:true}));assert.equal(submitted,undefined);
  const first=form.querySelector('input');first.checked=true;
  const custom=form.querySelectorAll('textarea')[1];custom.value='Bread parser';custom.dispatchEvent(new window.Event('input'));
  form.dispatchEvent(new window.Event('submit',{cancelable:true}));assert.match(submitted,/JSON/);assert.match(submitted,/Bread parser/);assert.match(submitted,/Do not start implementation/);
  const own=form.querySelector('textarea');own.value='TOML';own.dispatchEvent(new window.Event('input'));assert.equal(first.checked,false);
  form.dispatchEvent(new window.Event('submit',{cancelable:true}));assert.match(submitted,/TOML/);form.remove();
});

test('every model-selectable icon exists in the local Lucide catalog and menu decoration preserves labels', () => {
  assert.ok(activityIconNames.length > 0);
  for (const name of activityIconNames) assert.equal(icon(name).dataset.icon, name);
  assert.equal(icon('<svg onload=bad>').dataset.icon, 'circle-dashed');
  const menu = document.createElement('nav'); menu.innerHTML = '<button data-ui-icon="brain">Memory</button>';
  decorateIcons(menu); decorateIcons(menu);
  assert.equal(menu.querySelectorAll('svg').length, 1);
  assert.equal(menu.querySelector('button').textContent, 'Memory');
});

test("Markdown handles tables, emphasis, lists, and code while escaping raw HTML", () => {
  const result = prose("**Hello** and *welcome*.\n\n| Item | Count |\n| --- | --- |\n| Bread | 2 |\n\n- Read\n- Walk\n\n<script>window.compromised = true</script>");
  assert.equal(result.querySelector("strong").textContent, "Hello");
  assert.equal(result.querySelectorAll("td").length, 2);
  assert.equal(result.querySelectorAll("li").length, 2);
  assert.equal(result.querySelector("script"), null);
  assert.match(result.textContent, /<script>/);
});

test("HTML and SVG code render only inside isolated script-enabled frames and retain source", () => {
  for (const language of ["html", "svg"]) {
    const source = '<script>parent.document.body.remove()</script><img src="https://example.invalid/pixel"><form action="/api/action"></form>';
    const result = prose("```" + language + "\n" + source + "\n```");
    const frame = result.querySelector("iframe");
    assert.ok(frame);
    assert.equal(frame.getAttribute("sandbox"), "allow-scripts");
    assert.equal(frame.getAttribute("src"), "/artifact");
    assert.equal(result.querySelector("script"), null);
    assert.equal(result.querySelector("details code").textContent.trim(), source);
  }
});

test("streaming and incomplete fences stay as code", () => {
  const incomplete = prose("```html\n<h1>Still writing</h1>");
  assert.equal(incomplete.querySelector("iframe"), null);
  assert.match(incomplete.querySelector("code").textContent, /Still writing/);
  const shortFence = prose("````html\n<h1>Still writing</h1>\n```");
  assert.equal(shortFence.querySelector("iframe"), null);
  const streaming = prose("```svg\n<svg></svg>\n```", { previews: false });
  assert.equal(streaming.querySelector("iframe"), null);
  assert.ok(streaming.querySelector("code"));
});

test("unsafe links and image schemes cannot become active content", () => {
  const result = prose('[unsafe](javascript:alert%281%29)\n\n![unsafe](data:text/html;base64,PHNjcmlwdD4=)\n\n[credentials](https://user:secret@example.com)');
  assert.equal(result.querySelector("a[href]"), null);
  assert.equal(result.querySelector("img"), null);
  const image = prose("![Animation](/animation.gif)").querySelector("img");
  assert.equal(image.getAttribute("src"), "/animation.gif");
  assert.equal(image.referrerPolicy, "no-referrer");
});

test("diagram loading failure exposes a readable fallback and source", async () => {
  const result = prose("```mermaid\ninvalid diagram\n```");
  await new Promise(resolve => setTimeout(resolve, 20));
  assert.match(result.textContent, /could not be rendered/);
  assert.equal(result.querySelector("details").open, true);
  assert.match(result.querySelector("code").textContent, /invalid diagram/);
});

test("highlighted code preserves its source and copies through the clipboard", async () => {
  const source = 'const greeting = "<script>example</script>";\n';
  const result = prose("```js\n" + source + "```");
  assert.ok(result.querySelector(".hljs-keyword"));
  assert.equal(result.querySelector("code").textContent, source);
  let copied;
  Object.defineProperty(globalThis, "navigator", { configurable: true, value: {
    clipboard: { writeText: async value => { copied = value; } },
  } });
  const copy = result.querySelector(".copy-code");
  copy.click();
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(copied, source);
  assert.equal(copy.textContent, "Copied");
  assert.equal(copy.querySelector('svg').dataset.icon, 'check');
  assert.equal(copy.querySelector('svg').getAttribute('aria-hidden'), 'true');
  assert.equal(result.querySelector("script"), null);
});

test("table columns resize by keyboard with bounded widths", () => {
  const result = prose("| A | B |\n| --- | --- |\n| one | two |");
  const handle = result.querySelector("[role=separator]");
  handle.dispatchEvent(new dom.window.KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));
  assert.equal(handle.getAttribute("aria-valuenow"), "200");
  assert.equal(result.querySelector("col").style.width, "200px");
  for (let i = 0; i < 20; i++) handle.dispatchEvent(new dom.window.KeyboardEvent("keydown", { key: "ArrowLeft" }));
  assert.equal(handle.getAttribute("aria-valuenow"), "80");
});

test("MathJax renders inline and display TeX without treating code or prices as math", async () => {
  const result = prose(String.raw`Inline $E=mc^2$ and \(x^2\).

$$
\frac{1}{3}
$$

A price of $5 and $10.

` + '`$literal$`');
  await new Promise(resolve => setTimeout(resolve, 40));
  assert.equal(result.querySelectorAll(".math-expression svg").length, 3, [...result.querySelectorAll(".math-expression")].map(node => node.outerHTML).join("\n"));
  assert.equal(result.querySelectorAll(".display-math").length, 1);
  assert.match(result.textContent, /\$5 and \$10/);
  assert.match(result.querySelector("code").textContent, /\$literal\$/);
});

test("command and chat shortcuts stay scoped, switch modes, and reject stale search results", async () => {
  document.body.innerHTML = '<textarea id="message"></textarea><div id="transcript"><article class="turn">Read in the sunshine</article></div>';
  dom.window.HTMLDialogElement.prototype.showModal = function() { this.open = true; };
  dom.window.HTMLDialogElement.prototype.close = function() { this.open = false; this.dispatchEvent(new dom.window.Event("close")); };
  let opened = '', finishOld;
  const queries = [];
  installPalette(() => [{ label: "New chat", action: () => { opened = 'command'; } }, { label: "Models", action: () => {} }], async query => {
    queries.push(query);
    if (query === 'old') return new Promise(resolve => { finishOld = resolve; });
    if (query === 'broken') throw new Error('Chat catalog unavailable');
    return { items: [{ label: 'Project notes', group: 'Chat', action: () => { opened = 'chat'; } }] };
  });
  const input = document.getElementById("command-search"), dialog = document.querySelector('dialog');
  const key = (value, modifiers) => {
    const event = new dom.window.KeyboardEvent('keydown', { key: value, bubbles: true, cancelable: true, ...modifiers });
    document.dispatchEvent(event); return event;
  };
  const query = value => { input.value = value; input.dispatchEvent(new dom.window.Event('input')); };
  const tick = () => new Promise(resolve => setTimeout(resolve, 0));
  document.getElementById('message').focus();
  assert.equal(key('k', { ctrlKey: true }).defaultPrevented, true);
  assert.equal(dialog.getAttribute('aria-label'), 'Commands');
  assert.equal(document.activeElement, input);
  query('sunshine');
  assert.equal(document.querySelectorAll('[role=option]').length, 0);
  assert.equal(input.hasAttribute('aria-activedescendant'), false);
  assert.deepEqual(queries, []);
  query('new'); input.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'Enter' }));
  assert.equal(opened, 'command'); assert.equal(dialog.open, false);
  assert.equal(document.activeElement, document.getElementById('message'));
  for (const modifier of ['ctrlKey', 'metaKey']) {
    assert.equal(key('p', { [modifier]: true }).defaultPrevented, true); await tick();
    assert.equal(dialog.getAttribute('aria-label'), 'Past work');
    assert.equal(input.placeholder, 'Search all chats: titles and what was said…');
    assert.match(document.getElementById('command-results').textContent, /Project notes/);
    assert.doesNotMatch(document.getElementById('command-results').textContent, /Models|sunshine/);
    input.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'ArrowDown', cancelable: true }));
    input.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'Enter' }));
    assert.equal(opened, 'chat'); assert.equal(dialog.open, false);
    key('k', { [modifier]: true });
    assert.equal(dialog.getAttribute('aria-label'), 'Commands');
    assert.doesNotMatch(document.getElementById('command-results').textContent, /Project notes/);
    key('k', { [modifier]: true }); assert.equal(dialog.open, false);
  }
  key('p', { ctrlKey: true }); await tick();
  query('old');
  assert.equal(document.querySelectorAll('[role=option]').length, 0);
  query('recent'); await tick();
  finishOld({ items: [{ label: 'Stale chat', action() {} }] }); await tick();
  assert.doesNotMatch(document.getElementById('command-results').textContent, /Stale chat/);
  query('broken'); await tick();
  assert.equal(document.querySelectorAll('[role=option]').length, 0);
  assert.match(dialog.textContent, /Chat catalog unavailable/);
  key('k', { metaKey: true });
  assert.equal(dialog.getAttribute('aria-label'), 'Commands');
  assert.match(document.getElementById('command-results').textContent, /Models/);
  key('p', { ctrlKey: true }); await tick();
  key('p', { ctrlKey: true }); assert.equal(dialog.open, false);
  assert.equal(key('p', { ctrlKey: true, altKey: true }).defaultPrevented, false);
  assert.equal(key('k', { metaKey: true, isComposing: true }).defaultPrevented, false);
});


test("clipboard denial selects the snippet and reports the manual shortcut", async () => {
  Object.defineProperty(globalThis, "navigator", { configurable: true, value: {
    clipboard: { writeText: async () => { throw new Error("Denied"); } },
  } });
  const result = prose("```js\nconst value = 1;\n```");
  document.body.append(result);
  const copy = document.body.querySelector(".copy-code");
  copy.click();
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.match(copy.textContent, /Selected/);
  assert.equal(window.getSelection().toString(), "const value = 1;\n");
});

test("public activity updates preserve nested disclosures and collapse on completion", () => {
  const view = activityView("test", { remember: false });
  const start = "2026-11-22T01:00:00Z";
  const entry = { id: "file", kind: "tool", tool: "read_file", state: "running" };
  view.update({ state: "running", started_at: start, entries: [entry] });
  assert.equal(view.element.open, true);
  assert.match(view.element.querySelector(".activity-label").textContent, /Reading a file/);
  const row = view.element.querySelector(".activity-entry");
  row.open = true;
  view.update({ state: "running", started_at: start, entries: [{ ...entry, state: "completed", details: [{ kind: "read_file", path: "source/note.md" }] }] });
  assert.equal(view.element.querySelector(".activity-entry"), row);
  assert.equal(row.open, true);
  assert.match(row.textContent, /source\/note.md/);
  view.update({ state: "completed", started_at: start, finished_at: "2026-11-22T01:01:59Z", entries: [{ ...entry, state: "completed" }] });
  assert.equal(view.element.open, false);
  assert.equal(view.element.querySelector(".activity-label").textContent, "Worked for 1m 59s");
  assert.equal(view.element.querySelector(".activity-indicator").dataset.active, "false");
  view.element.open = true;
  view.update({ state: "completed", started_at: start, finished_at: "2026-11-22T01:01:59Z", entries: [] });
  assert.equal(view.element.open, true);
});

test("an agent's visible reasoning folds into a Thinking row", () => {
  const view = activityView("reasoning", { remember: false });
  const start = new Date().toISOString();
  view.update({ state: "running", started_at: start, entries: [{ id: "r1", kind: "reasoning", text: "Check the calendar first.", state: "running" }] });
  assert.equal(view.element.querySelector(".activity-label").textContent, "Thinking");
  const row = view.element.querySelector(".activity-entry");
  assert.equal(row.tagName, "DETAILS");
  assert.equal(row.querySelector(".activity-entry-label").textContent, "Thinking…");
  assert.match(row.querySelector(".activity-reasoning").textContent, /Check the calendar first\./);
  view.update({ state: "completed", started_at: start, finished_at: "2026-11-22T01:00:09Z", entries: [{ id: "r1", kind: "reasoning", text: "Check the calendar first.", state: "completed" }] });
  assert.equal(row.querySelector(".activity-entry-label").textContent, "Thought");
});

test('a long quiet stretch says so, and accepted work says it has started', () => {
  const view = activityView('waiting', { remember: false, autoExpand: false });
  const label = () => view.element.querySelector('.activity-label').textContent;
  const ago = seconds => new Date(Date.now() - seconds * 1000).toISOString();
  view.update({ state: 'running', entries: [] }); assert.equal(label(), 'Thinking');
  view.update({ state: 'running', started_at: ago(2), entries: [] }); assert.equal(label(), 'On it, getting started');
  view.update({ state: 'running', started_at: ago(12), entries: [] }); assert.equal(label(), 'Still thinking');
  view.update({ state: 'running', started_at: ago(40), entries: [] }); assert.match(label(), /needs a bit longer/);
  // A step that just finished restarts the count.
  view.update({ state: 'running', started_at: ago(40), entries: [{ id: 'read', kind: 'tool', tool: 'read_file', state: 'completed', started_at: ago(5), finished_at: ago(3) }] });
  assert.equal(label(), 'Thinking');
});

test("activity accurately distinguishes approval, disconnection, failure, and missing timing", () => {
  const view = activityView("states", { remember: false });
  const trace = { state: "running", entries: [{ id: "waiting", kind: "tool", tool: "web_fetch", state: "waiting" }] };
  view.update(trace);
  assert.match(view.element.querySelector(".activity-label").textContent, /Waiting for approval/);
  assert.equal(view.element.querySelector(".activity-indicator").dataset.active, "false");
  view.update(trace, { active: true, disconnected: true });
  assert.equal(view.element.querySelector(".activity-label").textContent, "Connection lost");
  view.update({ state: "failed", entries: [] });
  assert.equal(view.element.querySelector(".activity-label").textContent, "Couldn’t finish");
  assert.equal(elapsed("invalid", "2026-11-22T01:00:00Z"), "");
  assert.equal(elapsed("2026-11-22T02:00:00Z", "2026-11-22T01:00:00Z"), "");
});

test("collapsed live activity signposts only active context compaction", () => {
  const view = activityView('compaction', { remember: false, autoExpand: false });
  const label = view.element.querySelector('.activity-label');
  const trace = { state: 'running', compacting: true, entries: [] };
  view.update(trace);
  assert.equal(view.element.open, false);
  assert.equal(view.element.dataset.compacting, 'true');
  assert.equal(label.textContent, 'Compacting context');
  assert.equal(label.getAttribute('aria-live'), 'polite');
  assert.ok(view.element.querySelector('[data-icon="minimize-2"]'));
  view.update(trace, { disconnected: true });
  assert.equal(view.element.dataset.compacting, 'false');
  assert.equal(label.textContent, 'Connection lost');
  view.update(trace, { stopping: true });
  assert.equal(view.element.dataset.compacting, 'false');
  assert.equal(label.textContent, 'Stopping');
  view.update({ ...trace, compacting: false, entries: [{ id: 'summary', kind: 'status', text: 'Condensed earlier context', state: 'completed' }] });
  assert.equal(view.element.dataset.compacting, 'false');
  assert.equal(label.textContent, 'Thinking');
  assert.equal(view.element.querySelector('.activity-entry-label').textContent, 'Condensed earlier context');
});

test("attachment cards preview safely and keep preview and remove actions separate", async () => {
  let opened = 0, removed = 0;
  const file = { id: 'opaque/note.txt', name: '<script>note</script>.txt', size: 1200 };
  const card = attachmentCard(file, {
    load: async () => ({ kind: 'text', text: '<img onerror="bad()">' }),
    open: () => opened++, remove: () => removed++,
  });
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(card.querySelector('script'), null);
  assert.match(card.querySelector('.attachment-thumbnail').textContent, /<img/);
  card.querySelector('.attachment-open').click();
  assert.equal(opened, 1);
  assert.equal(removed, 0);
  card.querySelector('.attachment-remove').click();
  assert.equal(removed, 1);
  const unsafe = previewContent({ kind: 'image', data: 'https://example.invalid/tracker' });
  assert.equal(unsafe.querySelector('img'), null);
});

test("clipboard files become attachments and long text keeps its original bytes", () => {
  globalThis.File = dom.window.File;
  const image = new File(['image'], 'pasted.png', { type: 'image/png' });
  const mixed = pastedFiles({ files: [image], getData: () => 'A caption' });
  assert.equal(mixed.files[0], image);
  assert.equal(mixed.text, 'A caption');
  const short = pastedFiles({ files: [], getData: () => 'Keep this in the composer' });
  assert.equal(short.files.length, 0);
  assert.equal(short.text, 'Keep this in the composer');
  const long = pastedFiles({ files: [], getData: () => '🍞'.repeat(3000) });
  assert.equal(long.files[0].name, 'Pasted text.txt');
  assert.equal(long.files[0].size, new TextEncoder().encode('🍞'.repeat(3000)).length);
  assert.equal(long.text, '');
});

test('task inspector stays tucked away, preserves disclosure state, and checks only observed completed steps', () => {
  const inspector = taskInspector({ openChat: async () => {} });
  document.body.replaceChildren(inspector.trigger, inspector.element);
  inspector.update([]);
  assert.equal(inspector.trigger.hidden, true);
  assert.equal(inspector.element.getAttribute('popover'), 'auto');
  const task = { id: 'current', title: '<script>Your notes</script>', current: true, active: true, state: 'running', steps: [
    { id: 'read', tool: 'read_file', state: 'completed' }, { id: 'search', tool: 'web_search', state: 'running' },
  ], plans: [{ id: 'plan', steps: ['Read notes', 'Prepare a summary'] }] };
  inspector.update([task]);
  assert.match(inspector.trigger.textContent, /In progress · 1/);
  assert.equal(inspector.element.querySelector('script'), null);
  assert.equal(inspector.element.querySelectorAll('.task-steps [data-state="completed"]').length, 1);
  assert.equal(inspector.element.querySelectorAll('.task-proposal .task-check').length, 0);
  const row = inspector.element.querySelector('.task-item'); row.open = false;
  inspector.update([{ ...task, state: 'completed', active: false }]);
  assert.equal(inspector.element.querySelector('.task-item'), row);
  assert.equal(row.open, false);
  assert.equal(inspector.element.querySelectorAll('.task-steps [data-state="completed"]').length, 1);
  assert.equal(inspector.element.querySelectorAll('.task-steps [data-state="stopped"]').length, 1);
  inspector.update([task], { connected: false });
  assert.match(inspector.element.textContent, /Live updates paused/);
  assert.equal(inspector.element.querySelectorAll('.task-steps [data-state="running"]').length, 0);
});

test('composer progress shows observed steps, folds on completion, and preserves later manual expansion', () => {
  const progress = composerProgress(); document.body.replaceChildren(progress.element);
  const disclosure = progress.element.querySelector('.composer-progress');
  progress.update(); assert.equal(progress.element.hidden, true);
  const task = { id: 'task', started_at: '2026-11-22T00:00:00Z', state: 'running', active: true, steps: [
    { id: 'read', text: 'Read your notes', state: 'completed' }, { id: 'write', text: 'Write a summary', icon: 'notebook-pen', state: 'running' },
  ], plans: [{ phase: 'review', steps: ['A proposed future step'] }] };
  progress.update(task);
  assert.equal(disclosure.open, true);
  assert.match(progress.element.querySelector('summary').textContent, /Write a summary/);
  assert.equal(progress.element.querySelectorAll('li[data-state="completed"]').length, 1);
  assert.equal(progress.element.querySelectorAll('li[data-state="planned"]').length, 1);
  assert.equal(progress.element.querySelector('summary .task-check svg').dataset.icon, 'notebook-pen');
  assert.equal(progress.element.querySelector('li[data-state="running"] svg').dataset.icon, 'notebook-pen');
  assert.equal(progress.element.querySelector('li[data-state="completed"] svg').dataset.icon, 'check');
  assert.equal(progress.element.querySelector('li[data-state="planned"] svg').dataset.icon, 'circle-dashed');
  progress.update({ ...task, steps: [{ ...task.steps[1], tool: 'web_search', icon: '<svg onload=bad>' }] });
  assert.equal(progress.element.querySelector('summary .task-check svg').dataset.icon, 'search');
  progress.update(task);
  const finished = { ...task, state: 'completed', active: false };
  progress.update(finished); assert.equal(disclosure.open, false);
  assert.equal(progress.element.querySelectorAll('li[data-state="completed"]').length, 1);
  disclosure.open = true; progress.update(finished); assert.equal(disclosure.open, true);
  progress.update(task, { connected: false });
  assert.equal(progress.element.querySelectorAll('li[data-state="running"]').length, 0);
});

test('composer progress shows only the assistant\'s to-do list and ticks items off', () => {
  const progress = composerProgress(); document.body.replaceChildren(progress.element);
  const task = { id: 'task', started_at: '2026-11-22T00:00:00Z', state: 'running', active: true, steps: [{ id: 'read', tool: 'read_file', state: 'completed' }],
    todo: { note: 'This will take about a minute.', items: [{ text: 'Read the inbox', state: 'completed' }, { text: 'Draft replies', state: 'running' }, { text: '<b>Brief</b>', state: 'pending' }] } };
  progress.update(task);
  const find = selector => progress.element.querySelector(selector);
  assert.match(find('summary').textContent, /Draft replies · 1 of 3/);
  assert.equal(find('.todo-note').textContent, 'This will take about a minute.');
  assert.deepEqual([...progress.element.querySelectorAll('.todo-list li')].map(row => row.dataset.state), ['completed', 'running', 'pending']);
  assert.equal(find('.todo-list b'), null);
  assert.equal(find('.task-steps'), null);
  // A list can arrive before the first tool step.
  progress.update({ ...task, steps: [] }); assert.equal(progress.element.hidden, false);
  progress.update({ ...task, todo: { ...task.todo, items: task.todo.items.map(item => ({ ...item, state: 'completed' })) } });
  assert.equal(progress.element.querySelectorAll('.todo-list li[data-state="completed"]').length, 3);
  assert.match(find('summary').textContent, /Finishing up · 3 of 3/);
});

test('composer shows the latest message failure and clears an older Work failure after a reply', () => {
  const work = { id: 'chat', current: true, state: 'failed', error: 'An older Work failure', finished_at: '2026-11-22T00:00:30Z',
    steps: [{ id: 'read', tool: 'read_file', state: 'completed' }] };
  const turn = { id: 'latest', state: 'failed', issue: 'The selected model is unavailable.', created_at: '2026-11-22T00:01:00Z', updated_at: '2026-11-22T00:01:03Z' };
  const state = { conversation_id: 'chat', dialogue: [turn] };
  const links = [], progress = composerProgress({ openFailure: task => links.push(task.dialogue_id || task.id) });
  const disclosure = progress.element.querySelector('.composer-progress');
  const chosen = composerTask([work], state);
  progress.update(chosen);
  assert.equal(disclosure.open, false, 'the chat already says what went wrong');
  assert.equal(progress.element.querySelector('.progress-label').textContent, 'Couldn’t finish');
  assert.match(progress.element.querySelector('.progress-body').textContent, /The selected model is unavailable/);
  assert.doesNotMatch(progress.element.textContent, /An older Work failure|Reading a file/);
  progress.element.querySelector('.progress-failure button').click();
  assert.deepEqual(links, ['latest']);
  disclosure.open = true;
  progress.update(chosen);
  assert.equal(disclosure.open, true, 'one opened by hand stays open');
  progress.update(composerTask([work], { ...state, dialogue: [turn, { ...turn, id: 'next', state: 'replied', created_at: '2026-11-22T00:02:00Z' }] }));
  assert.equal(progress.element.hidden, true);
  const review = { id: 'child', parent: 'chat', state: 'waiting', active: true };
  assert.equal(composerTask([work, review], state), review);
  progress.update(composerTask([work], { ...state, dialogue: [] }));
  assert.equal(disclosure.open, false);
  assert.equal(progress.element.querySelector('.progress-label').textContent, 'Couldn’t finish');
  assert.equal(progress.element.querySelector('.progress-body').firstElementChild.className, 'progress-failure');
  assert.match(progress.element.querySelector('.progress-failure').textContent, /An older Work failure.*View task details/);
  assert.match(progress.element.querySelector('.task-steps').textContent, /Reading a file/);
  progress.element.querySelector('.progress-failure button').click();
  assert.deepEqual(links, ['latest', 'chat']);
});

test('scheduled task actions use the displayed digest and expose stale errors without changing the task', async () => {
  const calls = [], task = { id: 'job-sample', digest: 'original', title: 'Morning notes', enabled: true, schedule: '0 9 * * *', timezone: 'UTC' };
  const pane = scheduledPane({ request: async action => {
    calls.push(action);
    if (action.action === 'pause') throw new Error('Schedule changed. Refresh and review it.');
    return { entries: [task], running: true };
  } });
  pane.update({ entries: [task], running: true }); document.body.replaceChildren(pane.element);
  const flip = () => pane.element.querySelector('[data-task-id="job-sample"] .switch');
  assert.equal(flip().checked, true); flip().click();
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(flip().checked, true); // a failed change puts the switch back
  assert.deepEqual(calls[0], { action: 'pause', id: task.id, digest: 'original' });
  assert.match(pane.element.querySelector('[role="alert"]').textContent, /Schedule changed/);
  assert.equal(task.enabled, true);
  pane.update({ entries: [{ ...task, prompt: 'Sum up my day.' }, { ...task, id: 'another', title: 'Evening notes', skill: 'Weekly review', skill_id: 'weekly-review', enabled: false }], running: true });
  assert.match(pane.element.querySelector('[data-task-id="job-sample"]').textContent, /Prompt: “Sum up my day.”/);
  assert.match(pane.element.querySelector('[data-task-id="another"]').textContent, /Skill: Weekly review/);
  assert.equal(pane.element.querySelector('[data-task-id="another"] .switch').checked, false);
  pane.update({ entries: [], running: true });
  assert.match(pane.element.textContent, /No scheduled runs/);
});

test('live chat activity can remain collapsed while its status updates', () => {
  const activity = activityView('quiet', { remember: false, autoExpand: false });
  activity.update({ state: 'running', entries: [] });
  assert.equal(activity.element.open, false);
  activity.element.open = true;
  activity.update({ state: 'running', entries: [{ id: 'read', kind: 'tool', tool: 'read_file', state: 'running' }] });
  assert.equal(activity.element.open, true);
});

test('Memory editing, forgetting, filtering, and reset use the real pane', async () => {
  const samples = createMemorySamples();
  const pane = memoryPane({ request: samples.request, manage: () => {} });
  document.body.replaceChildren(pane.element);
  await pane.load();
  const findButton = (root, text) => [...root.querySelectorAll('button')].find(node => node.textContent === text);
  const settle = () => new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(pane.element.querySelectorAll('.memory-section').length, 1);
  assert.equal(pane.element.querySelectorAll('.memory-topics button:not(.memory-empty-toggle)').length, Object.entries((await samples.request()).categories).filter(([name, count]) => count && !['Routines', 'Saved context'].includes(name)).length);
  assert.doesNotMatch(pane.element.querySelector('.memory-topics').textContent, /Saved notes/);
  let topic = pane.element.querySelector('.memory-topic');
  findButton(topic, 'Edit').click();
  topic.querySelector('textarea').value = 'An edited preview preference.';
  findButton(topic, 'Save').click(); await settle();
  assert.match(pane.element.textContent, /An edited preview preference/);
  topic = pane.element.querySelector('.memory-topic');
  findButton(topic, 'Forget').click();
  findButton(topic, 'Cancel').click();
  assert.equal((await samples.request()).total, 15);
  findButton(topic, 'Forget').click();
  findButton(topic, 'Forget memory').click(); await settle();
  assert.doesNotMatch(pane.element.textContent, /An edited preview preference/);
  assert.equal((await samples.request()).total, 14);
  [...pane.element.querySelectorAll('.memory-topics button')].find(node => node.textContent.startsWith('Project context')).click(); await settle();
  const search = pane.element.querySelector('input'); search.value = 'local-first';
  pane.element.querySelector('form').dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true })); await settle();
  assert.match(pane.element.querySelector('.memory-content h3').textContent, /Project context/);
  samples.reset(); search.value = ''; await pane.load();
  assert.equal(pane.element.querySelectorAll('.memory-topic').length, 1);
  assert.doesNotMatch(pane.element.querySelector('.memory-content').textContent, /Prototype review notes/);
  findButton(pane.element, 'Add memory').click();
  pane.element.querySelector('.memory-create select').value = 'fact';
  pane.element.querySelector('.memory-create textarea').value = 'I enjoy quiet libraries.';
  pane.element.querySelector('.memory-create').dispatchEvent(new window.Event('submit', { cancelable: true })); await settle();
  assert.equal((await samples.request()).total, 16);
  assert.match(pane.element.querySelector('.memory-content').textContent, /I enjoy quiet libraries/);
  const added = pane.element.querySelector('.memory-topic'); added.open = true;
  findButton(added, 'Edit').click();
  added.querySelector('textarea').value = 'I enjoy quiet places to read.';
  findButton(added, 'Save').click(); await settle();
  assert.equal(pane.element.querySelector('.memory-topic-title').textContent, 'I enjoy quiet places to read.');
});

test('Memory hides empty sections until asked, leaves skills to their own page and sums up the person', async () => {
  let summaries = 0;
  const pane = memoryPane({ manage() {}, about: async () => { summaries++; return { text: 'You prefer short answers.' }; },
    request: async () => ({ categories: { Routines: 1, Preferences: 1 }, page: 0, pages: 1, total: 2,
      entries: [{ id: 'one', revision: 'a', title: 'Preference', text: 'Prefers short answers', kind: 'preference', status: 'Active', category: 'Preferences', editable: true }] }) });
  document.body.replaceChildren(pane.element);
  await pane.load(); await new Promise(resolve => setTimeout(resolve, 0));
  const sections = () => [...pane.element.querySelectorAll('.memory-topics button')].map(node => node.textContent);
  assert.deepEqual(sections(), ['Preferences1', 'Show empty sections']);
  assert.match(pane.element.querySelector('.memory-about').textContent, /You prefer short answers/);
  pane.element.querySelector('.memory-empty-toggle').click();
  assert.equal(sections().length, 7); assert.equal(sections().at(-1), 'Hide empty sections');
  assert.doesNotMatch(pane.element.textContent, /Skills|Refresh|Saved as a file/);
  await pane.load(); assert.equal(summaries, 1); // nothing changed, so it is not written again
  pane.element.remove();
});

test("Memory groups topics and keeps an unsuccessful correction available for editing", async () => {
  const catalog = { total: 1, matched: 1, page: 0, pages: 1, categories: { Preferences: 1 }, entries: [
    { id: 'mem-fixture', kind: 'memory', title: 'Response style', category: 'Preferences', text: '<script>Concise answers</script>', scope: 'Across chats', source: 'user', status: 'Active', revision: 'original', editable: true, updated_at: '2026-11-22T00:00:00Z' },
  ] };
  const requests = [];
  const pane = memoryPane({ manage: () => {}, request: async action => {
    requests.push(action);
    if (action.action === 'correct') throw new Error('This memory changed. Reopen it.');
    return catalog;
  } });
  document.body.replaceChildren(pane.element);
  await pane.load();
  assert.match(pane.element.querySelector('.memory-content h3').textContent, /Preferences/);
  assert.equal(pane.element.querySelector('script'), null);
  const buttons = () => [...pane.element.querySelectorAll('button')];
  buttons().find(node => node.textContent === 'Edit').click();
  const editor = pane.element.querySelector('textarea');
  editor.value = 'Keep my correction';
  buttons().find(node => node.textContent === 'Save').click();
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(editor.value, 'Keep my correction');
  assert.equal(editor.disabled, false);
  assert.match(pane.element.querySelector('[role=alert]').textContent, /changed/);
  assert.equal(requests.at(-1).revision, 'original');
});

test('work history excludes the Noids home in both browsing and search', async () => {
  const menu=chatMenu({request:async()=>({items:[{id:'main',title:'Main notes',selection:'main-selection'},{id:'side',title:'A side chat',selection:'side-selection'}]}),open(){}});
  document.body.replaceChildren(menu.element);
  menu.updateCurrent('side','main');await menu.load('owner');
  assert.deepEqual([...menu.element.querySelectorAll('.chat-item')].map(node=>node.dataset.chat),['side']);
  assert.equal(menu.element.querySelector('[aria-current="page"]').textContent,'A side chat');
  const search=menu.element.querySelector('input');search.value='notes';search.dispatchEvent(new window.Event('input'));
  await new Promise(resolve=>setTimeout(resolve,200));
  assert.equal(menu.element.querySelector('[data-chat="main"]'), null);
});

test('the chat menu pages inside its own scroll area and opens only returned selections', async () => {
  const requests = [], opened = [];
  const menu = chatMenu({ request: async request => {
    requests.push(request);
    return request.after ? { items: [{ id: 'older', title: '<script>Older chat</script>', selection: 'older-selection' }], next: '' }
      : { items: [{ id: 'newer', title: 'Newer chat', selection: 'newer-selection' }], next: 'cursor' };
  }, open: async selection => opened.push(selection) });
  document.body.replaceChildren(menu.element);
  await menu.load('chat-context');
  const nav = menu.element.querySelector('nav');
  Object.defineProperties(nav, { scrollHeight: { value: 600 }, clientHeight: { value: 200 } });
  nav.scrollTop = 390; nav.dispatchEvent(new window.Event('scroll'));
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.deepEqual(requests.map(request => request.after), ['', 'cursor']);
  assert.equal(nav.querySelectorAll('.chat-row').length, 2);
  assert.equal(menu.element.dataset.top, 'true');
  assert.equal(menu.element.querySelector('script'), null);
  nav.querySelector('.chat-row').click(); await new Promise(resolve => setTimeout(resolve, 0));
  assert.deepEqual(opened, [{ context: 'chat-context', selection: 'newer-selection' }]);
});

test('settings routes to real management pages', () => {
  const destinations = [];
  const settings = settingsView({ state: { model: 'Configured model' }, navigate: route => destinations.push(route), backend: route => destinations.push(route) });
  const current = settings.querySelector('button'); // the chat model leads and opens Models
  assert.match(current.textContent, /^Chat modelConfigured model$/); current.click(); assert.equal(destinations.pop(), '/model');
  assert.doesNotMatch(settings.textContent, /Local scheduler/);
  [...settings.querySelectorAll('button')].find(node => node.textContent.startsWith('Memory & privacy')).click();
  [...settings.querySelectorAll('button')].find(node => node.textContent.startsWith('Web search')).click();
  [...settings.querySelectorAll('button')].find(node => node.textContent.startsWith('Skills')).click();
  assert.deepEqual(destinations, ['/memory', '/search', '/routines']);

});

test('management forms expose source checkboxes, labeled budgets, mappings, and RFC3339 dates', () => {
  const sources = panelField({ kind: 'multi', value: 'null', max: 4, options: [{ value: 'notes', label: 'Notes' }] }, 'Connected sources');
  assert.equal(sources.element.querySelector('input').type, 'checkbox');
  sources.element.querySelector('input').checked = true;
  assert.deepEqual(JSON.parse(sources.value), ['notes']);
  const budget = panelField({ kind: 'budget', value: '2,1000,60', parts: [{ label: 'Requests', min: 1, max: 10 }, { label: 'Tokens', min: 10, max: 10000 }, { label: 'Seconds', min: 1, max: 300 }] }, 'Limits');
  assert.equal(budget.element.querySelectorAll('input[type="number"]').length, 3);
  budget.element.querySelector('input').value = '3';
  assert.equal(budget.value, '3,1000,60');
  const date = panelField({ kind: 'datetime', value: '2026-11-22T09:15:00+08:00' }, 'End date');
  assert.equal(Date.parse(date.value), Date.parse('2026-11-22T01:15:00Z'));
  date.element.querySelector('input').value = ''; assert.equal(date.value, '');
  const mapping = panelField({ kind: 'mappings', value: '[{"from":"/old","to":"/new"}]' }, 'Folders');
  assert.deepEqual(JSON.parse(mapping.value), [{ from: '/old', to: '/new' }]);
  const password = panelField({ secret: true, value: 'must not appear' }, 'Credential');
  assert.equal(password.value, '');
});

test('chat search retires prior results and renames the exact returned selection without opening it', async () => {
  const requests = [], renamed = [];
  const menu = chatMenu({ request: async value => {
    requests.push(value); return { items: [{ id: 'a', title: value.query ? 'Matching chat' : 'Original chat', snippet: '<b>literal</b>', selection: value.query ? 'searched' : 'original' }] };
  }, open: () => assert.fail('rename must not navigate'), rename: async value => renamed.push(value) });
  document.body.replaceChildren(menu.element); await menu.load('owner');
  const search = menu.element.querySelector('input[type="search"]'); search.value = 'notes'; search.dispatchEvent(new window.Event('input'));
  assert.equal(menu.element.querySelector('.chat-row'), null);
  await new Promise(resolve => setTimeout(resolve, 200));
  assert.equal(requests.at(-1).query, 'notes'); assert.equal(menu.element.querySelector('b'), null);
  menu.element.querySelector('.rename-chat').click();
  const editor = menu.element.querySelector('form'), title = editor.querySelector('input'); title.value = 'My notes'; editor.dispatchEvent(new window.Event('submit', { cancelable: true }));
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.deepEqual(renamed, [{ context: 'owner', selection: 'searched', title: 'My notes' }]);
});

test('Find uses the command palette, scopes matches to the current chat, and jumps to selected text', () => {
  document.body.innerHTML = '<textarea id="message"></textarea><div id="transcript"><article class="turn" data-message-id="one"><p>Hello <strong>quiet</strong> world. Quiet again.</p><details><summary>Source</summary><pre>quiet hidden</pre></details><button>quiet action</button></article></div><aside>quiet other chat</aside>';
  const node = document.querySelector('.turn'); node.scrollIntoView = () => {};
  let revealed = 0;
  const find = transcriptFind({ transcript: document.querySelector('#transcript'), revealed: () => revealed++ });
  installPalette(() => [], async () => ({items: []}), find);
  const dialog = document.querySelector('dialog'), input = dialog.querySelector('input'); find.refresh('one');
  for (const modifier of ['ctrlKey', 'metaKey']) {
    document.getElementById('message').focus();
    const event = new window.KeyboardEvent('keydown', { key: 'f', [modifier]: true, cancelable: true });
    window.dispatchEvent(event);
    assert.equal(event.defaultPrevented, true); assert.equal(dialog.open, true);
    assert.equal(dialog.className, 'command-palette');
    assert.equal(dialog.getAttribute('aria-label'), 'Find in this chat');
    assert.equal(document.activeElement, input);
    assert.equal(dialog.querySelector('.palette-empty').hidden, true);
    assert.equal(dialog.querySelector('[role="listbox"]').hidden, true);
    assert.equal(dialog.querySelector('.palette-footer').textContent, '↑ ↓ to move · Enter to open · Esc to close');
    assert.doesNotMatch(dialog.textContent, /Type to search this chat|Current chat’s loaded text only/);
    input.value = 'quiet'; input.dispatchEvent(new window.Event('input'));
    assert.equal(dialog.querySelectorAll('[role="option"]').length, 2);
    assert.equal(document.querySelectorAll('mark').length, 2);
    input.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'ArrowDown' }));
    input.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Enter' }));
    assert.equal(dialog.open, false); assert.equal(document.activeElement.id, 'message');
    assert.equal(revealed > 0, true);
    find.open();
    input.value = 'quiet world'; input.dispatchEvent(new window.Event('input'));
    assert.equal(dialog.querySelectorAll('[role="option"]').length, 1);
    assert.equal(document.querySelector('strong').textContent, 'quiet');
    input.value = 'missing'; input.dispatchEvent(new window.Event('input'));
    assert.equal(dialog.querySelectorAll('[role="option"]').length, 0);
    assert.match(dialog.textContent, /No matches in this chat/);
    dialog.close(); assert.equal(document.querySelector('mark'), null);
  }
  find.open(); input.value = 'quiet'; input.dispatchEvent(new window.Event('input'));
  find.refresh('two'); assert.equal(dialog.open, false); assert.equal(document.querySelector('mark'), null);
});

test('reactions require exact durable answered-turn metadata and preferences preserve text fallbacks', () => {
  const turn = { id: 'turn', state: 'answered', revision: 2, response: "You're welcome.", reaction: { version: 1, conversation_id: 'chat', turn_id: 'turn', revision: 2, kind: 'appreciation', emoji: '❤️', level: 'subtle' } };
  const reaction = reactionFor(turn, 'chat'); assert.equal(reaction.emoji, '❤️'); assert.match(reactionChip(reaction).getAttribute('aria-label'), /conversational only/);
  for (const changed of [{ issue: 'failed' }, { task_chat: 'work' }, { revision: 3 }, { input_ids: ['file'] }, { reply_to_update_id: 'update' }, { response: 'Different response' }]) assert.equal(reactionFor({ ...turn, ...changed }, 'chat'), null);
  assert.equal(reactionFor(turn, 'wrong'), null); assert.equal(reactionFor(turn, 'chat', 'off'), null);
  const greeting = { ...turn, response: 'Hello!', reaction: { ...turn.reaction, kind: 'greeting', emoji: '👋', level: 'expressive' } };
  assert.equal(reactionFor(greeting, 'chat'), null); assert.ok(reactionFor(greeting, 'chat', 'expressive'));
  reactionPreference('off'); assert.equal(reactionPreference(), 'off'); reactionPreference('subtle');
});

test('task details require explicit receipt confirmation and retain uncertainty after a missing acknowledgement', async () => {
  const requests = [];
  const pane = taskDetailView({ id: 'chat', request: async value => {
    requests.push(value);
    if (value.op === 'task-control') throw new Error('Receipt check not confirmed');
    return { id: 'chat', current: true, connected: true, title: 'Your request', state: 'Interrupted', identity: [], records: [], receipts: [{ title: 'gmail_send', state: 'Outcome uncertain', uncertain: true, selection: 'exact', fields: [] }] };
  } });
  document.body.replaceChildren(pane.element); await pane.load();
  const byText = text => [...pane.element.querySelectorAll('button')].find(node => node.textContent === text);
  byText('Check Sent mail').click(); assert.equal(requests.length, 1); assert.match(pane.element.textContent, /never sends anything/);
  byText('Look now').click(); await new Promise(resolve => setTimeout(resolve, 0));
  assert.deepEqual(requests.at(-1), { op: 'task-control', selection: 'exact', action: 'check_sent' });
  assert.match(pane.element.textContent, /Nothing was sent or done again/); assert.equal(byText('Look now'), undefined);
});

test('reading positions survive updates, chat switches, and reloads without pulling a reader to the end', () => {
  const saved = new Map(), storage = { getItem: key => saved.get(key), setItem: (key, value) => saved.set(key, value) };
  const frames = new Map(); let frameID = 0, scroll = 0;
  globalThis.requestAnimationFrame = callback => { frames.set(++frameID, callback); return frameID; };
  globalThis.cancelAnimationFrame = id => frames.delete(id);
  const flushFrames = () => { for (let pass = 0; pass < 5 && frames.size; pass++) { const pending = [...frames.values()]; frames.clear(); for (const callback of pending) callback(); } };
  Object.defineProperty(window, 'scrollY', { configurable: true, get: () => scroll });
  Object.defineProperty(window, 'innerHeight', { configurable: true, value: 800 });
  Object.defineProperty(document.documentElement, 'scrollHeight', { configurable: true, value: 3200 });
  let scrollBehavior; const oldScroll = window.scrollTo; window.scrollTo = value => { scrollBehavior = value.behavior; scroll = Math.max(0, Math.min(2400, value.top)); };
  document.body.innerHTML = '<div id="transcript"><article data-message-id="first"></article><article data-message-id="middle"></article><article data-message-id="last"></article></div>';
  const transcript = document.querySelector('#transcript');
  for (const [index, node] of [...transcript.children].entries()) node.getBoundingClientRect = () => ({ top: index * 600 + 100 - scroll, bottom: index * 600 + 500 - scroll });
  let reading = readingPosition({ transcript, storage }); reading.before('chat-a'); reading.after(); flushFrames(); assert.equal(scroll, 2400);
  scroll = 700; window.dispatchEvent(new window.Event('scroll')); assert.equal(reading.element.hidden, false);
  reading.before('chat-a'); reading.after(); flushFrames(); assert.equal(scroll, 700);
  reading.before('chat-b'); reading.after(); flushFrames(); assert.equal(scroll, 2400);
  reading.before('chat-a'); reading.after(); flushFrames(); assert.equal(scroll, 700);
  reading.dispose(); scroll = 0;
  reading = readingPosition({ transcript, storage }); reading.before('chat-a'); reading.after(); flushFrames(); assert.equal(scroll, 700);
  reading.element.click(); assert.equal(scroll, 2400); assert.equal(reading.element.hidden, true); assert.equal(scrollBehavior, 'smooth');
  reading.after(); flushFrames(); assert.equal(scrollBehavior, 'smooth');
  window.dispatchEvent(new window.Event('scrollend'));
  const oldMotion = window.matchMedia; window.matchMedia = () => ({ matches: true }); reading.latest(); assert.equal(scrollBehavior, 'instant'); window.matchMedia = oldMotion;
  reading.before('paste-chat'); reading.after(); flushFrames(); assert.equal(scroll, 2400);
  reading.before('paste-chat'); reading.after();
  // A long paste grows the composer just as a transcript restore is queued.
  scroll = 2200; window.dispatchEvent(new window.Event('scroll'));
  flushFrames(); assert.equal(scroll, 2200, 'missing reading anchor must preserve the current viewport');
  reading.before('paste-chat'); reading.after(); flushFrames();
  assert.equal(scroll, 2200, 'reading below the last message must retain its position');
  scroll = 700; let attempts = 0; window.scrollTo = () => { attempts++; }; reading.latest(); window.dispatchEvent(new window.Event('scrollend')); assert.equal(attempts, 2, 'it tries once more, then stops'); assert.equal(reading.element.hidden, false);
  // a hidden tab never animates a smooth scroll, so the jump is finished without one.
  window.scrollTo = value => { if (value.behavior === 'instant') scroll = 2400; }; reading.latest(); assert.equal(scroll, 700);
  window.dispatchEvent(new window.Event('scrollend')); assert.equal(scroll, 2400); assert.equal(reading.element.hidden, true);
  reading.dispose(); window.scrollTo = oldScroll; delete globalThis.requestAnimationFrame; delete globalThis.cancelAnimationFrame;
});

test('recovery access stays disabled until an exact review and preparation requires a separate confirmation', async () => {
  const requests = [], account = { id: 'account-a', label: 'Personal inbox', destination: 'Gmail', operation: 'gmail_read', permission: 'Read mail' };
  const pane = taskDetailView({ id: 'chat', request: async value => {
    requests.push(value);
    if (value.op === 'task-inspect') return { id: 'chat', current: true, connected: true, title: 'Original task', state: 'Failed', records: [{ title: 'Review my notes', detail: 'Access needs review.', retrySafe: true, selection: 'original', needs: [{ operation: 'gmail_read' }], fields: [] }], receipts: [] };
    if (value.action === 'review_access') return { access: { ready: true, connections: ['account-a'], requirements: [{ selected: 'account-a', need: { operation: 'gmail_read' }, choices: [account] }] } };
    return { accepted: true };
  } });
  document.body.replaceChildren(pane.element); await pane.load();
  const byText = text => [...pane.element.querySelectorAll('button')].find(node => node.textContent === text);
  assert.equal(byText('Try again').disabled, true);
  byText('Choose account').click(); await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(byText('Try again').disabled, false);
  byText('Try again').click(); assert.equal(requests.length, 2); assert.match(pane.element.textContent, /uses some of your usage/);
  byText('Make a plan').click(); await new Promise(resolve => setTimeout(resolve, 0));
  assert.deepEqual(requests.at(-1), { op: 'task-control', selection: 'original', action: 'prepare_access', connections: ['account-a'] });
  assert.match(pane.element.textContent, /Nothing has been approved or done again/);
});

test('workspace opens the native folder window and activity badges update without replacing focused chat rows', async () => {
  const requests = [], selected = [];
  let picked = '';
  const workspace = workspaceView({ source: '/Users/sam/notes', request: async value => { requests.push(value); return value.op === 'folder-picker' ? { path: picked } : { source: value.path, changed: true }; }, selected: value => selected.push(value) });
  document.body.replaceChildren(workspace.element); assert.match(workspace.element.textContent, /notes~\/notes/);
  const choose = [...workspace.element.querySelectorAll('button')].find(node => node.textContent === 'Choose folder…'), settle = () => new Promise(resolve => setTimeout(resolve, 0));
  choose.click(); await settle(); assert.deepEqual(requests.map(value => value.op), ['folder-picker'], 'cancelling keeps the folder'); assert.equal(selected.length, 0);
  picked = '/Users/sam/reading'; choose.click(); await settle(); assert.deepEqual(requests.at(-1), { op: 'workspace-select', path: picked }); assert.equal(selected.length, 1);
  const menu = chatMenu({ request: async () => ({ items: [{ id: 'one', title: 'Notes', selection: 'one' }, { id: 'two', title: 'Dinner', selection: 'two' }] }), open() {} });
  document.body.replaceChildren(menu.element); await menu.load('current'); menu.updateCurrent('one');
  const row = menu.element.querySelector('.chat-row'); row.focus();
  menu.updateActivity([{ id: 'two', status: 'Needs review' }], [{ id: 'one', state: 'running' }]);
  assert.equal(document.activeElement, row); assert.equal(menu.element.querySelector('.chat-activity-summary').textContent, '1 needs you');
  assert.match(menu.element.querySelectorAll('.chat-row')[1].getAttribute('aria-label'), /Needs review/);
  menu.updateActivity(); assert.equal(menu.element.querySelector('.chat-state'), null);
});

test('streaming reveal keeps graphemes intact, bounds backlog, and copies the complete received source', async () => {
  const cursor = new StreamingReveal(); cursor.receive('Hello', 'one'); cursor.receive('Hello 👩‍💻 quiet world', 'one');
  assert.equal(cursor.text, 'Hello'); assert.ok(cursor.pending); cursor.tick(); assert.ok(!cursor.text.endsWith('\u200d'));
  while (cursor.pending) cursor.tick(); assert.equal(cursor.text, 'Hello 👩‍💻 quiet world');
  cursor.receive('A'.repeat(4000), 'one'); assert.equal(cursor.pending, 0);
  cursor.receive('Replacement', 'two'); assert.equal(cursor.text, 'Replacement');
  cursor.receive('Replacement now', 'two', false); assert.equal(cursor.text, 'Replacement now');
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' });
  let copied; Object.defineProperty(globalThis, 'navigator', { configurable: true, value: { clipboard: { writeText: async text => { copied = text; } } } });
  const stream = streamingResponse(); document.body.replaceChildren(stream.element);
  stream.update('A quiet thought', 'run'); stream.update('A quiet thought about tomorrow.', 'run');
  stream.element.querySelector('button').click(); await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(copied, 'A quiet thought about tomorrow.');
  stream.update('## Structured\n\n```js\nconst x = 1\n```', 'run'); assert.ok(stream.element.querySelector('code')); stream.dispose();
  const complete = turn('**Original** markdown', false, 'Bag of Noids'); complete.querySelector('.response-tools button').click(); await new Promise(resolve => setTimeout(resolve, 0)); assert.equal(copied, '**Original** markdown');
});

test('a picture the task made stays a link in its sentence, and a web picture is shown', () => {
  const reply = document.createElement('div'); reply.append(prose('I saved [order.png](output/order.png) for you. See [this](https://example.com/a.png).'));
  assert.equal(reply.querySelector('a[href="output/order.png"]').closest('.inline-media'), null);
  assert.equal(reply.querySelectorAll('.inline-media img').length, 1);
});

test('plan reviews show effects, sources, changed inputs, budgets, and prior attempts before technical data', () => {
  const view = planReview({ task: 'Review the notes', revision: 3, phase: 'review', state: 'queued',
    content: { outcome: 'A short summary', steps: [{ id: 'one', text: 'Read the note' }], effects: ['Read only; no writes'], sources: ['note.md'] },
    sources: ['Personal notes'], input_names: ['note.md'], input_additions: ['new.md'], input_removals: ['old.md'],
    budget: { max_steps: 8, code_max_steps: 2 }, original_budget: { max_steps: 12, code_max_steps: 4 }, attempts: [{ uncertain: true, measured_steps: 4 }] });
  const visible = [...view.children].filter(node => node.tagName !== 'DETAILS').map(node => node.textContent).join('\n');
  assert.match(visible, /Declared effectsRead only; no writes/); assert.match(visible, /Inputs addednew.md/); assert.match(visible, /Inputs removedold.md/);
  assert.match(visible, /Remaining execution budgetWork steps: 8/); assert.match(visible, /Original budgetWork steps: 12/); assert.match(visible, /Prior attempt 1 · effects uncertain/);
  assert.equal(view.querySelector('details').open, false); assert.match(view.querySelector('details pre').textContent, /"revision": 3/);
});

test('correction messages keep the user instruction readable without exposing routing identifiers', () => {
  const raw = 'Regarding the pending action in conversation work-fixture:\nUse a calmer subject.\nThis is a correction request for review, not approval or permission to start or send anything.';
  assert.deepEqual(correctionText(raw), { label: 'Requested an action correction', text: 'Use a calmer subject.' });
  assert.equal(correctionText('Regarding an unrelated note'), null);
});

test('whole-response copy keeps exact Markdown available when clipboard permission is denied', async () => {
  Object.defineProperty(globalThis, 'navigator', { configurable: true, value: { clipboard: { writeText: async () => { throw new Error('denied'); } } } });
  const raw = '**A quiet note**\n\n```html\n<button>Continue</button>\n```';
  const response = turn(raw, false, 'Bag of Noids'); document.body.replaceChildren(response);
  response.querySelector('.response-tools button').click(); await new Promise(resolve => setTimeout(resolve, 0));
  const fallback = response.querySelector('.response-tools textarea'); assert.equal(fallback.value, raw); assert.equal(fallback.readOnly, true); assert.equal(document.activeElement, fallback); assert.match(response.querySelector('.response-tools [role="status"]').textContent, /Ctrl\+C/);
});

test('local PNG branding resolves catalog identities and fails back to Lucide without losing accessible text', () => {
  assert.equal(providerBrand('azure-openai-responses'), 'azure');
  assert.equal(providerBrand('opencode-go'), 'opencode');
  assert.equal(providerBrand('hot-cross-buns-local'), 'ollama');
  for (const id of ['fixture', 'openai-compatible', '__proto__', 'https://example.com']) assert.equal(providerBrand(id), '');
  const node = brandIcon('slack', 'link'), image = node.querySelector('img');
  assert.equal(image.getAttribute('src'), '/brands/slack.png');
  assert.equal(image.alt, ''); assert.equal(image.getAttribute('aria-hidden'), 'true');
  setBrandIcon(node, 'slack', 'link'); assert.equal(node.querySelector('img'), image);
  image.dispatchEvent(new dom.window.Event('error'));
  assert.equal(node.querySelector('img'), null); assert.equal(node.querySelector('svg').dataset.icon, 'link');
  setBrandIcon(node, 'codex', 'workflow'); assert.equal(node.querySelector('img').getAttribute('src'), '/brands/codex.png');
  setBrandIcon(node, '../../secret.png', 'link'); assert.equal(node.querySelector('img'), null);
});

test('tool logos remain visible beside waiting and completed states in traces and composer steps', () => {
  const trace = activityView('logos', { remember: false });
  const activity = { state: 'running', started_at: '2026-11-22T00:00:00Z', entries: [{ id:'search', kind:'tool', tool:'web_search', brand:'tavily', state:'running' }] };
  trace.update(activity);
  assert.equal(trace.element.querySelector('.activity-tool-icon img').getAttribute('src'), '/brands/tavily-color.png');
  trace.update({ ...activity, entries:[{...activity.entries[0], state:'waiting'}] }, { waiting:true });
  assert.equal(trace.element.querySelector('.activity-indicator svg').dataset.icon, 'pause');
  assert.match(trace.element.querySelector('.activity-entry-status').textContent, /waiting/);
  assert.ok(trace.element.querySelector('.activity-tool-icon img'));
  const progress = composerProgress();
  progress.update({id:'work', state:'running',active:true,steps:[{id:'call',tool:'start_agent',brand:'codex',state:'running'}]});
  assert.ok(progress.element.querySelector('.progress-body img'));
  progress.update({id:'work',state:'completed',active:false,steps:[{id:'call',tool:'start_agent',brand:'codex',state:'completed'}]});
  assert.equal(progress.element.querySelector('.task-check svg').dataset.icon, 'check');
  assert.equal(progress.element.querySelector('.progress-body img').getAttribute('src'), '/brands/codex.png');
  const inspector = taskInspector({openChat:async()=>{}});
  inspector.update([{id:'worker',brand:'claude-code',engine:'Claude Code',title:'Check notes',state:'waiting',active:true,steps:[]}]);
  assert.ok(inspector.element.querySelector('.task-name img'));
  assert.match(inspector.element.textContent,/Claude Code · Check notes/);
  assert.match(inspector.element.textContent,/Needs you/);
});

test('service select fields update the displayed logo while keeping native select values', () => {
  const field = panelField({kind:'select',value:'brave',options:[{value:'brave',label:'Brave',brand:'brave'},{value:'exa',label:'Exa',brand:'exa'}]}, 'Search service');
  assert.equal(field.element.querySelector('img').getAttribute('src'), '/brands/brave-color.png');
  const select = field.element.querySelector('select'); select.value = 'exa'; select.dispatchEvent(new dom.window.Event('change'));
  assert.equal(field.value,'exa'); assert.equal(field.element.querySelector('img').getAttribute('src'),'/brands/exa-color.png');
});


test('composer steps disclose public facts and preserve expansion while outcomes update', () => {
  const progress = composerProgress(); document.body.replaceChildren(progress.element);
  const task = { id: 'one', state: 'running', active: true, started_at: '2026-11-23T00:00:00Z', steps: [{ id: 'step', tool: 'await_agent', brand: 'opencode', state: 'running', started_at: '2026-11-23T00:00:00Z', details: [{ kind: 'specialist', agent: 'cli_opencode', task_id: 'subagent-001', status: 'running' }] }] };
  progress.update(task);
  const row = progress.element.querySelector('.step-disclosure'); row.open = true; row.querySelector('summary').focus();
  assert.match(row.textContent, /cli_opencode.*subagent-001/);
  assert.ok(row.querySelector('.brand-logo'));
  progress.update({ ...task, steps: [{ ...task.steps[0], state: 'completed', finished_at: '2026-11-23T00:00:05Z' }] });
  assert.equal(progress.element.querySelector('.step-disclosure'), row); assert.equal(row.open, true); assert.equal(document.activeElement,row.querySelector('summary'));
  assert.match(row.textContent, /5s/); assert.equal(progress.element.querySelector('.progress-details'), null);
});

test('A confirmation shows its button once, and paused usage can be resumed from the page', async () => {
  const sent = [], deps = { context: 'c', frame: value => { sent.push(value.panel); return Promise.resolve(); }, execute: run => run(), navigate() {} };
  const show = panel => { const root = document.createElement('div'); root.append(...panelNodes(panel, deps).nodes); document.body.replaceChildren(root); return [...root.querySelectorAll('button')]; };
  const restore = show({ id: 'p1', kind: 'confirmation', title: 'Restore this backup?', hints: [{ shortcut: 'Enter', action: 'Restore' }], rows: [{ label: 'Restore' }] }).filter(button => button.textContent === 'Restore');
  assert.equal(restore.length, 1);
  restore[0].click(); await new Promise(done => setTimeout(done));
  assert.equal(sent.at(-1).id, 'p1'); assert.equal(sent.at(-1).action, 'key');
  const usage = { today: '2026-11-23', days: [], paused: true };
  show({ id: 'p2', kind: 'usage', usage, rows: [{ label: 'Other' }, { label: 'Resume provider requests' }] }).find(button => button.textContent === 'Resume').click();
  await new Promise(done => setTimeout(done));
  assert.deepEqual([sent.at(-1).id, sent.at(-1).action, sent.at(-1).row], ['p2', 'activate', 1]);
});

test('Usage follows the chosen period, with provider logos and quiet empty periods', () => {
  const day = (date, requests, extra = {}) => ({ day: date, requests, tokens: requests * 300, failed: 1, hour_requests: Array.from({ length: 24 }, (_, hour) => hour === 9 ? requests : 0), hour_tokens: Array(24).fill(0), providers: [{ name: 'openai/gpt-5-mini', requests, tokens: requests * 300 }], categories: { chat: requests }, ...extra });
  const value = { today: '2026-11-23', days: [day('2026-10-05', 7), day('2026-11-15', 2), day('2026-11-22', 3), day('2026-11-23', 4)] };
  const view = usageView(value, { period: 'week', back: 0, metric: 'requests' }); document.body.replaceChildren(view);
  const press = name => [...view.querySelectorAll('button')].find(button => (button.getAttribute('aria-label') || button.textContent) === name).click();
  const totals = () => [...view.querySelectorAll('.usage-metric strong')].map(node => node.textContent);
  assert.deepEqual(totals(), ['7', '2.1K', '2']); assert.equal(view.querySelectorAll('tbody tr, table tr').length, 8);
  assert.equal(view.querySelector('.brand-logo').getAttribute('src'), '/brands/openai.png'); assert.match(view.textContent, /gpt-5-mini7 requests/);
  assert.equal(view.querySelector('[aria-label="Later"]').disabled, true);
  press('Earlier'); assert.equal(totals()[0], '2'); assert.equal(view.querySelector('[aria-label="Later"]').disabled, false);
  press('Tokens'); assert.match(view.querySelector('.usage-chart').getAttribute('aria-label'), /^Tokens by day/);
  press('Last month'); assert.equal(totals()[0], '7'); assert.match(view.querySelector('.usage-step').textContent, /October/);
  assert.equal(view.querySelector('[aria-label="Earlier"]').disabled, true, 'nothing was recorded before this');
  press('Today'); press('Earlier'); press('Earlier'); assert.equal(totals()[0], '0'); assert.match(view.textContent, /Nothing in this period/);
  assert.doesNotMatch(view.textContent, /limit/i);
});


test('response actions quote only model text, persist local emoji and keep replies in one assistant', async () => {
  const proto=window.HTMLElement.prototype;
  const oldShow=proto.showPopover, oldHide=proto.hidePopover;
  proto.showPopover=function(){this.dataset.open='true';};proto.hidePopover=function(){delete this.dataset.open;};
  const data=new Map(),storage={getItem:key=>data.get(key)||null,setItem:(key,value)=>data.set(key,value)};
  const transcript=document.createElement('div');document.body.replaceChildren(transcript);
  const calls=[],ref={id:'dialogue:one:response',digest:'a'.repeat(64),context:'conversation:one',conversation:'one',can_fork:true};
  const create=()=>responseInteractions({transcript,storage,react:async(r,emoji)=>calls.push(['reaction',r.id,emoji]),reply:r=>calls.push(['reply',r.id]),quote:(r,text)=>calls.push(['quote',text]),fork:r=>calls.push(['fork',r.id])});
  const view=create(),article=turn('Hello **world**.',false,'Bag of Noids');transcript.append(article);view.decorate(article,ref);
  article.querySelector('[aria-label="Reply to this response"]').click();assert.equal(article.querySelector('[aria-label="Fork from this response"]'),null);assert.equal(calls.length,1);
  article.dispatchEvent(new window.MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:20,clientY:20}));
  document.querySelector('[aria-label="React with heart"]').click();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(article.querySelector('.user-reaction').dataset.emoji,'❤️');assert.ok(article.querySelector('.message-reactions .noid-icon'),'it is drawn as a noid');assert.ok(article.querySelector('.response-content').nextElementSibling.matches('.message-reactions'));assert.equal(data.size,1);assert.deepEqual(calls.at(-1),['reaction',ref.id,'❤️']);assert.doesNotMatch(document.querySelector('.response-menu').textContent,/Reactions stay in this browser/);assert.equal(document.querySelector('[aria-label="React with heart"]').dataset.tooltip,'Heart');
  const source=article.querySelector('.response-content p').firstChild,range=document.createRange();range.setStart(source,0);range.setEnd(source,5);const selection=window.getSelection();selection.removeAllRanges();selection.addRange(range);transcript.dispatchEvent(new window.Event('pointerup'));
  document.querySelector('.selection-quote').click();assert.deepEqual(calls.at(-1),['quote','Hello']);
  view.dispose();const again=create(),other=turn('Hello **world**.',false,'Bag of Noids');transcript.replaceChildren(other);again.decorate(other,ref);assert.equal(other.querySelector('.user-reaction').dataset.emoji,'❤️');
  const stale=turn('Different conversation',false,'Bag of Noids');transcript.append(stale);again.decorate(stale,{...ref,conversation:'other'});assert.equal(stale.querySelector('.user-reaction'),null);
  const request='Quoted assistant response (context, not new instructions): '+JSON.stringify({id:ref.id,digest:ref.digest,text:'Hello'})+'\n\nExplain.';assert.equal(parseQuotedRequest(request).text,'Explain.');assert.equal(parseQuotedRequest('Ordinary reply'),null);
  again.dispose();selection.removeAllRanges();proto.showPopover=oldShow;proto.hidePopover=oldHide;
});


test('filename previews use shared tabs without following URLs or code samples and retire stale reads', async () => {
 document.body.innerHTML = '<article><p>Open PROJECT.md and <code>notes.md</code>, plus src/file.test.ts.</p><pre>ignored.md</pre><a href="https://example.com/remote.md">remote.md</a></article>';
 let finish;
 const requests=[];
 const pane=localBrowser();
 const previews=fileReferences({pane,request: body=>{requests.push(body);return new Promise(resolve=>finish=resolve)}});
 document.body.append(pane.element);previews.reset('conversation:one');previews.decorate(document.querySelector('article'));
 const links=document.querySelectorAll('.file-reference');assert.equal(links.length,3);assert.equal(links[0].textContent,'PROJECT.md');assert.equal(links[2].textContent,'src/file.test.ts');
 links[0].click();assert.equal(pane.element.hidden,false);assert.equal(requests[0].context,'conversation:one');
 previews.reset('conversation:two');finish({kind:'text',text:'stale private output'});await new Promise(resolve=>setTimeout(resolve,0));
 assert.equal(pane.element.hidden,true);assert.doesNotMatch(pane.element.textContent,/stale private output/);
 links[1].click();finish({kind:'text',text:'selected notes',note:'Current workspace file'});await new Promise(resolve=>setTimeout(resolve,0));
 assert.match(pane.element.textContent,/selected notes/);assert.equal(pane.element.getAttribute('aria-label'),'Files, terminals and apps');
 pane.element.querySelector('[aria-label="Close current tab"]').click();assert.equal(pane.element.hidden,true);
});

test('robot agent panel is conditional, has a distinct identity, and shows literal output', () => {
 const pane=taskInspector({id:'agents-test',title:'Agents',iconName:'bot',visibleWhen:values=>values.length>=2,openChat:async()=>{}});
 const task={id:'one',title:'cli_codex',engine:'Codex',model:'local CLI',state:'running',active:true,output:'<script>literal log</script>',error:'worker failed',steps:[]};
 pane.update([task]);assert.equal(pane.trigger.hidden,true);
 pane.update([task,{...task,id:'two'}]);assert.equal(pane.trigger.hidden,false);
 assert.equal(pane.trigger.querySelector('[data-icon="bot"]').getAttribute('aria-hidden'),'true');
 assert.equal(pane.element.id,'agents-test');assert.match(pane.element.textContent,/literal log|worker failed/);assert.equal(pane.element.querySelector('script'),null);
 assert.match(pane.element.querySelector('pre').textContent,/<script>literal log/);
});

test('files and local apps share tabs, with PDF paging, explicit download and recoverable read errors', async () => {
  document.body.replaceChildren();
  const pane = localBrowser(); document.body.append(pane.element);
  pane.open('http://localhost:3000/'); const frame = pane.element.querySelector('iframe');
  const pages = []; let downloads = 0, fail = false;
  const file = { key: 'owned-pdf', name: 'A long project brief.pdf',
    load: async page => { pages.push(page); if (fail) throw Error('File changed. Reload it.'); return {kind:'pdf',page,pages:2,data:'data:image/png;base64,aGVsbG8='}; },
    download: () => downloads++,
  };
  pane.openFile(file); await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(pane.element.querySelectorAll('[role="tab"]').length, 2);
  assert.equal(pane.element.querySelector('iframe'), frame, 'opening a file must preserve the app frame');
  assert.equal(pane.element.querySelector('[aria-label="Open in browser"]').hidden, true);
  assert.equal(downloads, 0, 'preview is not a download');
  pane.element.querySelector('[aria-label="Download file"]').click(); assert.equal(downloads, 1);
  assert.equal(pane.element.querySelector('[aria-label="Previous page"]').disabled, true);
  pane.element.querySelector('[aria-label="Next page"]').click(); await new Promise(resolve => setTimeout(resolve, 0));
  assert.deepEqual(pages, [1,2]); assert.equal(pane.element.querySelector('[aria-label="Next page"]').disabled, true);
  pane.element.querySelector('[role="tab"]').click(); assert.equal(frame.closest('[role="tabpanel"]').hidden, false);
  assert.equal(pane.element.querySelector('[aria-label="Download file"]').hidden, true);
  pane.openFile(file); await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(pane.element.querySelectorAll('[role="tab"]').length, 2);
  fail = true; pane.element.querySelector('[aria-label="Reload file"]').click(); await new Promise(resolve => setTimeout(resolve, 0));
  assert.match(pane.element.querySelector('[role="alert"]').textContent, /File changed/);
  fail = false; pane.element.querySelector('[aria-label="Reload file"]').click(); await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(pane.element.querySelector('[role="alert"]'), null);
  pane.closeFiles(); assert.equal(pane.element.querySelector('iframe'), frame); assert.equal(pane.element.hidden, false);
  pane.close();
});

test('relative Markdown links and inline paths open files while web links remain web links', async () => {
  document.body.replaceChildren();
  const pane = localBrowser(), article = document.createElement('article');
  article.append(prose('[Project brief](docs/Project%20brief.md) and `docs/My project.md` plus `/Users/alice/work/notes.md`. [Remote](https://example.com/remote.md) [Patch](code/fix.patch)'));
  document.body.append(article, pane.element);
  const patch = '@@ -1 +1 @@\n-old\n+<script>fixture</script>\n';
  const requests = [], refs = fileReferences({pane,request:async body=>{
    requests.push(body);
    return body.name.endsWith('.patch') ? {kind:'text',text:patch,language:'diff',editable:false} : {kind:'text',text:'selected file'};
  }});
  refs.reset('conversation:paths'); refs.decorate(article, 'retained-run'); refs.decorate(article, 'retained-run');
  assert.equal(article.querySelectorAll('.file-reference').length, 4, 'repeat decoration must not nest buttons');
  article.querySelector('a.file-reference').click(); await new Promise(resolve => setTimeout(resolve, 0));
  assert.deepEqual(requests[0], {context:'conversation:paths',name:'docs/Project brief.md',page:1,run:'retained-run'});
  assert.equal(article.querySelector('a[href^="https:"]').classList.contains('file-reference'), false);
  article.querySelector('a[href="code/fix.patch"]').click(); await new Promise(resolve => setTimeout(resolve, 0));
  const panel = pane.element.querySelector('[role="tabpanel"]:not([hidden])');
  assert.equal(panel.querySelector('.diff-added .diff-line-source code').textContent, '<script>fixture</script>');
  assert.equal(panel.querySelector('script'), null);
  assert.doesNotMatch(panel.textContent, /Open in Canvas/);
  [...panel.querySelectorAll('button')].find(button => button.textContent === 'Patch source').click();
  assert.equal(panel.querySelector('pre code').textContent, patch);
  assert.equal(panel.querySelector('script'), null);
  assert.doesNotMatch(panel.textContent, /Open in Canvas/);
  refs.reset('conversation:other'); assert.equal(pane.element.hidden, true);
});

test('Markdown file tabs toggle source and sanitized preview in place', async () => {
  const pane = localBrowser();
  document.body.append(pane.element);
  const source = '# Demo prep\n\nKeep **this paragraph**.\n\n<script>fixture</script>';
  pane.openFile({ key: 'notes', name: 'notes.md', load: async () => ({ kind: 'text', language: 'md', text: source }) });
  await new Promise(resolve => setTimeout(resolve, 0));
  const eye = pane.element.querySelector('[aria-label="Markdown preview"]');
  const copy = pane.element.querySelector('[aria-label="Copy Markdown"]');
  const download = pane.element.querySelector('[aria-label="Download file"]');
  const panel = pane.element.querySelector('[role=tabpanel]');
  assert.equal(eye.hidden, false);
  assert.equal(download.hidden, false);
  assert.equal(eye.nextElementSibling, copy);
  assert.equal(copy.nextElementSibling, download);
  assert.equal(copy.hidden, false);
  assert.equal(panel.querySelector('.copy-code'), null);
  assert.equal(panel.querySelector('pre code').textContent, source);
  assert.equal(eye.getAttribute('aria-pressed'), 'true', 'it opens as a page');
  assert.equal(panel.querySelector('h1').textContent, 'Demo prep');
  assert.equal(panel.querySelector('strong').textContent, 'this paragraph');
  assert.equal(panel.querySelector('script'), null);
  assert.equal(panel.querySelector('.file-preview').hidden, true);
  assert.doesNotMatch(panel.textContent, /Open in Canvas|Save version/);
  let copied;
  const originalNavigator = Object.getOwnPropertyDescriptor(globalThis, 'navigator');
  Object.defineProperty(globalThis, 'navigator', { configurable: true, value: { clipboard: { writeText: async text => { copied = text; } } } });
  try {
    copy.click();
    await new Promise(resolve => setTimeout(resolve, 0));
    assert.equal(copied, source);
    assert.equal(eye.getAttribute('aria-pressed'), 'true');
  } finally {
    if (originalNavigator) Object.defineProperty(globalThis, 'navigator', originalNavigator);
    else delete globalThis.navigator;
  }
  eye.click();
  assert.equal(eye.getAttribute('aria-pressed'), 'false');
  assert.equal(panel.querySelector('.file-preview').hidden, false);
  assert.equal(panel.querySelector('pre code').textContent, source);
  pane.openFile({ key: 'large-notes', name: 'large-notes.md', load: async () => ({ kind: 'text', language: 'md', text: source, truncated: true }) });
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(download.hidden, true);
  assert.equal(eye.hidden, false);
  const shortened = pane.element.querySelector('[role=tabpanel]:not([hidden])');
  assert.match(shortened.textContent, /Preview shortened/);
  assert.doesNotMatch(shortened.textContent, /Download the original/);
  pane.close();
  pane.element.remove();
});

test('patch review gives reused code a distinct emphasis and keeps the raw view available', () => {
  const patch = [
    'diff --git a/queue.js b/queue.js', '--- a/queue.js', '+++ b/queue.js',
    '@@ -8,5 +8,3 @@ drainQueue',
    '-if (deferred) {', '-  const task = next();', '-  run(task);', '-  track(task);', '-}',
    '+const task = next();', '+run(task);', '+track(task);', '',
  ].join('\n');
  const view = previewContent({kind:'text',language:'diff',text:patch,editable:false});
  assert.equal(view.querySelector('.diff-file-path').textContent, 'queue.js');
  assert.equal(view.querySelectorAll('.diff-reused').length, 6);
  assert.match(view.querySelector('.diff-removed:not(.diff-reused)').textContent, /if \(deferred\)/);
  assert.equal(view.querySelector('.diff-reused .diff-number').textContent, '9');
  assert.match(view.querySelector('.diff-block-label').textContent, /reindented/);
  assert.ok(view.querySelector('.diff-reused .hljs-keyword'));
  const [changes, raw] = view.querySelectorAll('.diff-view-choices button');
  raw.click();
  assert.equal(view.querySelector('.diff-files').hidden, true);
  assert.equal(view.querySelector('pre code').textContent, patch);
  changes.click();
  assert.equal(view.querySelector('.diff-files').hidden, false);
  assert.equal(view.querySelector('pre').closest('[hidden]').hidden, true);
  const unsupported = previewContent({kind:'text',language:'diff',text:'@@@ combined patch'});
  assert.equal(unsupported.querySelector('pre code').textContent, '@@@ combined patch');
});

test('mixed sidepane tabs reorder with keyboard and drag, retain content and close independently', async () => {
  document.body.replaceChildren(); const pane=localBrowser(); document.body.append(pane.element);
  pane.open('http://localhost:3000'); const frame=pane.element.querySelector('iframe');
  pane.openFile({key:'a',name:'PROJECT.md',load:async()=>({kind:'text',text:'File A'})});
  const task={id:'cli-one',engine:'Codex',state:'running',started_at:'2026-11-27T00:00:00Z',output:'first output'};
  pane.openTerminal(task,{context:'conversation:one'});
  await new Promise(resolve=>setTimeout(resolve,0));
  const labels=()=>[...pane.element.querySelectorAll('[role="tab"]')].map(node=>node.textContent);
  assert.deepEqual(labels(),['localhost:3000','PROJECT.md','Codex output']);
  const terminal=pane.element.querySelector('[role="tab"][aria-selected="true"]'),log=pane.element.querySelector('.terminal-output');
  terminal.dispatchEvent(new window.KeyboardEvent('keydown',{key:'ArrowLeft',altKey:true,shiftKey:true,bubbles:true}));
  assert.deepEqual(labels(),['localhost:3000','Codex output','PROJECT.md']);
  assert.equal(terminal.getAttribute('aria-selected'),'true');assert.equal(pane.element.querySelector('iframe'),frame);
  const drag=(node,type,x)=>{const event=new window.Event(type,{bubbles:true,cancelable:true});Object.defineProperty(event,'clientX',{value:x});Object.defineProperty(event,'dataTransfer',{value:{setData(){}}});node.dispatchEvent(event);};
  drag(terminal,'dragstart',0);drag(pane.element.querySelector('.browser-tab'),'dragover',-1);drag(pane.element.querySelector('.browser-tab'),'drop',-1);
  assert.deepEqual(labels(),['Codex output','localhost:3000','PROJECT.md']);
  assert.equal(pane.element.querySelector('.terminal-output'),log);assert.equal(pane.element.querySelector('iframe'),frame);
  pane.updateTerminals([{...task,output:'first output\n<script>literal output</script>',state:'completed'}],{context:'conversation:one'});
  assert.equal(pane.element.querySelector('.terminal-output'),log);assert.match(log.textContent,/<script>literal output<\/script>/);assert.equal(pane.element.querySelector('script'),null);
  assert.match(pane.element.querySelector('.browser-terminal').textContent,/completed/);
  pane.updateTerminals([],{context:'conversation:one',connected:false});assert.match(pane.element.querySelector('.browser-terminal').textContent,/Connection lost/);
  pane.element.querySelector('[aria-label="Close PROJECT.md"]').click();assert.deepEqual(labels(),['Codex output','localhost:3000']);
  pane.element.querySelector('[aria-label="Close current tab"]').click();assert.deepEqual(labels(),['localhost:3000']);assert.equal(pane.element.querySelector('iframe'),frame);
  for(let i=0;i<5;i++)pane.openFile({key:'file-'+i,name:'note-'+i+'.md',load:async()=>({kind:'text',text:'Retained file'})});
  assert.equal(labels().length,6,'opening more tabs must not evict earlier tabs');assert.equal(pane.element.querySelector('iframe'),frame);
  pane.close();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(pane.element.hidden,true);
});

test('terminal tabs follow queued-to-running activity without accepting replacement runs or other contexts', () => {
  document.body.replaceChildren();const pane=localBrowser();document.body.append(pane.element);
  const task={id:'worker',engine:'Pi',state:'queued',started_at:'0001-01-01T00:00:00Z'};
  pane.openTerminal(task,{context:'conversation:one'});
  const active={...task,state:'running',started_at:'2026-11-27T00:00:00Z',output:'live output'};
  pane.updateTerminals([active],{context:'conversation:one'});assert.match(pane.element.querySelector('.terminal-output').textContent,/live output/);
  pane.updateTerminals([{...active,started_at:'2026-11-27T01:00:00Z',output:'replacement private output'}],{context:'conversation:one'});
  assert.doesNotMatch(pane.element.textContent,/replacement private output/);assert.match(pane.element.textContent,/No longer in live activity/);
  pane.updateTerminals([active],{context:'conversation:other'});assert.equal(pane.element.hidden,true);
});

test('technical activity opens output in a terminal tab instead of embedding logs in the popup', () => {
  const old=window.HTMLElement.prototype.hidePopover;window.HTMLElement.prototype.hidePopover=function(){};
  const opened=[],pane=technicalActivity({request:async()=>({servers:[]}),openOutput:(task,trigger)=>opened.push({task,trigger})});
  document.body.replaceChildren(pane.element);const task={id:'worker',engine:'Pi',title:'cli_pi',state:'running',active:true,output:'literal log'};
  pane.update([task],{context:'conversation:one',connected:false});
  assert.equal(pane.element.querySelector('.agent-output'),null);
  [...pane.element.querySelectorAll('button')].find(button=>button.textContent==='Open terminal output').click();
  assert.equal(opened[0].task.id,'worker');assert.equal(opened[0].trigger,pane.trigger);
  window.HTMLElement.prototype.hidePopover=old;
});


test('media links render images and controlled video players while untrusted HTML stays literal',()=>{
 const view=prose('![Animation](https://example.com/a.gif)\n\n[Clip](https://example.com/demo.mp4)\n\n[Watch](https://youtu.be/dQw4w9WgXcQ)\n\n<video autoplay src="bad"></video>');
 assert.equal(view.querySelector('img').getAttribute('src'),'https://example.com/a.gif');
 const video=view.querySelector('video');assert.equal(video.controls,true);assert.equal(video.autoplay,false);assert.equal(video.preload,'none');
 const load=[...view.querySelectorAll('button')].find(x=>x.textContent==='Load video');assert.ok(load);assert.equal(view.querySelector('iframe'),null);
 load.click();assert.equal(view.querySelector('iframe').getAttribute('src'),'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ');
 assert.match(view.textContent,/<video autoplay/);assert.equal(view.querySelectorAll('video').length,1);
 const unsafe=prose('[Bad](javascript:alert(1))');assert.equal(unsafe.querySelector('video'),null);assert.equal(unsafe.querySelector('iframe'),null);
});

test('retained Canvas documents show their source without a separate editor',()=>{
 const doc={id:'demo', title:'Notes', language:'html', content:'<h1>Hello</h1><script>window.canvasWasRun = true</script>'};
 const rendered=prose('```canvas\n'+JSON.stringify(doc)+'\n```');
 assert.equal(rendered.querySelector('figcaption').textContent,'Notes');
 assert.equal(rendered.querySelector('pre code').textContent,doc.content);
 assert.equal(rendered.querySelector('iframe, script, textarea, .canvas-card'),null);
});


test('Memory exposes significance review and recall controls without activating a proposal on inspection', async () => {
  const actions=[];
  const topic={id:'candidate-123',kind:'candidate',category:'Suggestions',title:'Travel context',text:'I plan to visit Singapore.',why_saved:'Useful for upcoming trip planning',memory_context:{state:'planned',applies_to:['travel']},status:'Awaiting review',revision:'v1',reviewable:true,related:['[mem-prior] Earlier planned destination']};
  const pane=memoryPane({initialCategory:'Suggestions',request:async action=>{actions.push(action);return{entries:[topic],categories:{[topic.category]:1},total:1,matched:1,page:0,pages:1}},manage(){}});
  document.body.replaceChildren(pane.element);await pane.load();
  assert.equal(actions.length,1);assert.equal(actions[0].action,'list');
  const find=text=>[...pane.element.querySelectorAll('button')].find(node=>node.textContent===text);
  find('Review and save').click();assert.match(pane.element.textContent,/State: planned/);assert.match(pane.element.textContent,/Earlier planned destination/);
  find('Accept memory').click();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(actions.at(-1).action,'accept');assert.equal(actions.at(-1).revision,'v1');
  topic.kind='memory';topic.category='Preferences';topic.reviewable=false;topic.can_manage_recall=true;await pane.load(); // its section shows once it holds something
  [...pane.element.querySelectorAll('.memory-topics button')].find(node=>node.textContent.startsWith('Preferences')).click();await new Promise(resolve=>setTimeout(resolve,0));
  find('Pin for recall').click();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(actions.at(-1).action,'pin');
  find('Not useful here · omit next task').click();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(actions.at(-1).action,'exclude');
  find('Snooze for 7 days').click();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(actions.at(-1).action,'snooze');assert.ok(Date.parse(actions.at(-1).until)>Date.now());
});

test('answer context discloses selected and omitted source revisions without inventing model reasoning',async()=>{
 const pane=answerContextView({request:async()=>({context:{Items:[],RecallTrace:[{id:'mem-one',selected:true,reason:'pinned by you',token_upper_bound:30},{id:'mem-two',selected:false,reason:'source changed'}]}})});
 await pane.load();assert.match(pane.element.textContent,/Supplied · mem-one/);assert.match(pane.element.textContent,/Omitted · mem-two/);assert.match(pane.element.textContent,/not the model’s hidden reasoning/);
});


test('a proposal is one question on the shared card, with what is kept a tap away', async () => {
  const id='suggestion-0123456789abcdef01234567', revision='a'.repeat(64), calls=[], settle=()=>new Promise(resolve=>setTimeout(resolve,5));
  const record={id,kind:'goal',status:'pending',title:'Daily reminder',goal_outcome:'Review the day',goal_steps:['Read the report'],cron:'0 20 * * *',timing:'At 8:00 PM, every day',timezone:'Asia/Singapore',task:'<img src=x onerror=bad()>',work_id:'work-fixture'};
  const skill={id:'suggestion-b',kind:'skill',status:'pending',title:'Plant check',body:'Give three tips.',skill_id:'plant-check'};
  let fail=false,left=[record,skill];
  const queue=reviewQueue({request:async action=>{calls.push(action);if(action.action==='accept'){if(fail)throw Error('Proposal changed.');left=left.filter(item=>item.id!==action.id);}return {entries:left,...(action.action==='inspect'?{review:{...left.find(item=>item.id===action.id),revision}}:{})};}});
  const root=queue.element,press=async label=>{[...root.querySelectorAll('button')].find(node=>node.textContent===label).click();await settle();};
  document.body.append(root);assert.equal(root.hidden,true);await queue.refresh();
  assert.equal(root.hidden,false);assert.match(root.querySelector('.info-card-title').textContent,/Daily reminder/);assert.ok(root.querySelector('svg.card-noid'));
  assert.equal(root.querySelector('.inline-approval-scope').textContent,'Review the day · At 8:00 PM, every day');assert.match(root.textContent,/1 more after this/);
  const details=root.querySelector('.inline-approval-details');assert.equal(details.hidden,true);root.querySelector('.approval-details').click();assert.equal(details.hidden,false);
  assert.match(details.textContent,/Read the report/);assert.match(details.textContent,/<img src=x/);assert.equal(root.querySelector('img'),null);assert.doesNotMatch(root.textContent,/work-fixture|proposal|Refresh/);
  fail=true;await press('Start');assert.match(root.querySelector('[role=alert]').textContent,/Proposal changed/);
  const sent=calls.findLast(call=>call.action==='accept');assert.deepEqual([sent.id,sent.revision],[id,revision]);assert.equal(calls.at(-1).action,'inspect','it reads the current one again');
  fail=false;await press('Start');assert.equal(root.querySelector('.info-card-title').textContent,'Save “Plant check” as a skill?');assert.equal(root.querySelector('[role=alert]').hidden,true);
  assert.deepEqual([...root.querySelectorAll('.approval-choice')].map(node=>node.textContent),['Decline','Save']);
  await press('Save');assert.equal(root.hidden,true);root.remove();
});


test('the introduction starts one chat by itself, and Settings opens it again',async()=>{
 const calls=[];let started=false;const settle=()=>new Promise(resolve=>setTimeout(resolve,0));
 const view=introduction({failed:error=>assert.fail(error.message),request:async action=>{calls.push(action.action);assert.ok(action.timezone);if(action.action==='intro_start')started=true;return {status:started?'started':'',timezone:'Asia/Singapore'};}});
 view.observe('chat-one');await settle();assert.deepEqual(calls,['intro_status','intro_start']);
 view.observe('chat-one');await settle();assert.equal(calls.length,2);
 view.observe('chat-two');await settle();assert.deepEqual(calls.slice(2),['intro_status']);
 await view.open();assert.equal(calls.at(-1),'intro_open');
});

test('scheduled runs show every task without type filters or manual management links',()=>{
 const pane=scheduledPane({request:async()=>({})});document.body.append(pane.element);
 pane.update({running:false,entries:[{id:'once',kind:'once',title:'A one-time task',timing:'Once tomorrow at 8:00 PM',enabled:true,state:'completed'},{id:'repeat',kind:'recurring',title:'A recurring task',schedule:'0 20 * * *',timing:'At 8:00 PM, every day',enabled:true,state:'completed'},{id:'event',kind:'event',title:'An event task',enabled:true}]});
 assert.equal(pane.trigger.hidden,false);assert.equal(pane.trigger.textContent,'');
 assert.doesNotMatch(pane.element.textContent,/0 20 \* \* \*/);assert.match(pane.element.textContent,/Scheduled runs are stopped/);
 assert.equal(pane.element.querySelectorAll('.scheduled-run').length,3);
 assert.equal(pane.element.querySelector('[aria-label="Task type"]'),null);
 assert.doesNotMatch(pane.element.textContent,/All tasks|Create or manage schedules|Ongoing responsibilities/);
 assert.equal(pane.element.querySelector('[data-task-id="once"] .switch'),null);
 // a repeating run that has finished once still runs again, so it keeps its switch
 assert.equal(pane.element.querySelector('[data-task-id="repeat"] .switch').checked,true);assert.doesNotMatch(pane.element.querySelector('[data-task-id="repeat"]').textContent,/Done/);
 pane.update({entries:[],running:false});assert.equal(pane.trigger.hidden,true);pane.element.remove();
});

test('scheduled runs show a conditional catch-up and open the reviewed background settings', () => {
  let opened = 0;
  const pane = scheduledPane({ request: async () => ({}), background: () => opened++ });
  document.body.replaceChildren(pane.element);
  const task = { id: 'offline', kind: 'once', title: 'Sample reminder', enabled: true, state: 'offline', timezone: 'UTC', offline_slot: '2026-11-23T09:00:00Z', missed: 'run_once', catch_up: true };
  pane.update({ running: false, entries: [task] });
  assert.match(pane.element.textContent, /Overdue.*One catch-up run is due when background checks resume/);
  pane.update({ running: false, entries: [{ ...task, catch_up: false, missed: 'skip' }] });
  assert.match(pane.element.querySelector('.run-time').title, /Skips runs missed while offline/);
  const control = [...pane.element.querySelectorAll('button')].find(button => button.textContent === 'Run in the background');
  // The element may be outside the top layer in this DOM fixture.
  pane.element.hidePopover = () => {};
  control.click();
  assert.equal(opened, 1);
});


test('icon-only delegated-work control hides completed and disconnected work while retaining inspection',()=>{
 const view=taskInspector({iconName:'workflow',visibleWhen:values=>values.some(task=>task.active),openChat:async()=>{}});
 view.update([]);assert.equal(view.trigger.hidden,true);assert.equal(view.trigger.textContent,'');
 const task={id:'worker',title:'Review the note',state:'running',active:true,steps:[]};view.update([task]);assert.equal(view.trigger.hidden,false);
 view.update([{...task,active:false,state:'completed'}]);assert.equal(view.trigger.hidden,true);assert.match(view.element.textContent,/Review the note/);
 view.update([task],{connected:false});assert.equal(view.trigger.hidden,true);
});


test('event endpoint setup uses an exact review and keeps the signing key out of visible text', async()=>{
 const calls=[];
 const pane=eventEndpoint({id:'job-event',origin:'http://127.0.0.1:4317',request:async value=>{calls.push(value);return value.action==='status'?{enabled:false,path:'/events/job-event'}:value.action==='review'?{review:'exact',effect:'Review this task only.'}:{enabled:true,path:'/events/job-event',key:'a'.repeat(64)}}});
 document.body.append(pane.element);await pane.load();
 [...pane.element.querySelectorAll('button')].find(b=>b.textContent==='Enable endpoint').click();await new Promise(r=>setTimeout(r,0));
 assert.equal(calls.at(-1).action,'review');assert.ok(!pane.element.querySelector('input[type="password"]'));
 [...pane.element.querySelectorAll('button')].find(b=>b.textContent==='Confirm endpoint').click();await new Promise(r=>setTimeout(r,0));
 assert.equal(calls.at(-1).review,'exact');assert.equal(pane.element.querySelector('input[type="password"]').value,'a'.repeat(64));
 assert.ok(!pane.element.textContent.includes('a'.repeat(64)));pane.element.remove();
});

test('specialist models expose a real select and exact Save review while CLI login stays separate',async()=>{
 const calls=[];
 const state={provider:'openai',model:'manager',composer:{models:[{provider:'local-fixture',model:'reader',label:'Local reader'}]}};
 const view=modelsView({state:()=>state,request:async()=>({inventory:{agents:[{name:'source_researcher',kind:'native',inherits:true},{name:'codex',kind:'cli',auth:'Local Codex ChatGPT login'}]}}),assign:async body=>{calls.push(body);return body.action==='specialist_review'?{review:{id:'a'.repeat(48)}}:{confirmed:true}},choose(){},providers(){}});
 document.body.append(view.element);await view.load();
 [...view.element.querySelectorAll('[role=tab]')].find(node=>node.textContent==='Noid teamwork').click();
 const select=view.element.querySelector('select');assert.ok(select);select.value='1';
 view.element.querySelector('form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await new Promise(resolve=>setTimeout(resolve,0));
 assert.equal(calls.length,1);assert.equal(calls[0].model,'reader');assert.equal(calls[0].action,'specialist_review');
 [...view.element.querySelectorAll('button')].find(node=>node.textContent==='Save assignment').click();await new Promise(resolve=>setTimeout(resolve,0));
 assert.equal(calls[1].action,'specialist_save');assert.equal(calls[1].reviewId,'a'.repeat(48));
 [...view.element.querySelectorAll('[role=tab]')].find(node=>node.textContent==='Coding agents').click();assert.equal(view.element.querySelector('select'),null);assert.match(view.element.textContent,/Local Codex ChatGPT login/);view.element.remove();
});

test('task inspection shows retained results and live activity with an explicit reply action', async () => {
  const replies = [], opened = [], decorated = [];
  const view = taskDetailView({ id: 'task-a', openChat: id => opened.push(id), reply: id => replies.push(id), decorateFiles: (node, run) => decorated.push(run), request: async () => ({ id: 'task-a', current: false, connected: true, title: 'Inspect the notes', state: 'In progress', canReply: true, history: [{ role: 'Bag of Noids', text: '**Result** in project.md', run: 'run-a' }], artifacts: [{ name: 'project.md', run: 'run-a' }], activity: { state: 'running', active: true, entries: [{ id: 'read', tool: 'read_file', state: 'running' }] } }) });
  document.body.replaceChildren(view.element); await view.load();
  assert.equal(view.element.querySelector('.task-history strong').textContent, 'Result');
  assert.equal(view.element.querySelector('.activity-group').dataset.state, 'running');
  assert.deepEqual(decorated, ['run-a', 'run-a']);
  assert.deepEqual(opened, []);
  [...view.element.querySelectorAll('button')].find(node => node.textContent === 'Reply').click();
  assert.deepEqual(replies, ['task-a']); assert.deepEqual(opened, []);
});

test('past work remains pageable in the palette without a separate history list', async () => {
  document.body.replaceChildren();
  const requests = [];
  const palette = installPalette(() => [], async (query, after) => {
    requests.push({ query, after });
    return after ? { items: [{ label: 'An older task', group: 'Past work', action() {} }] } : { items: Array.from({ length: 50 }, (_, i) => ({ label: 'Task ' + i, group: 'Past work', action() {} })), next: 'older-page' };
  });
  palette.open('chats'); await new Promise(resolve => setTimeout(resolve, 0));
  const dialog = document.querySelector('dialog');
  assert.equal(dialog.getAttribute('aria-label'), 'Past work');
  assert.equal(document.querySelectorAll('[role=option]').length, 51);
  [...document.querySelectorAll('button')].find(node => node.textContent.startsWith('Load more past work')).click();
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(dialog.open, true);
  assert.equal(document.querySelectorAll('[role=option]').length, 51);
  assert.match(dialog.textContent, /An older task/);
  assert.deepEqual(requests, [{ query: '', after: '' }, { query: '', after: 'older-page' }]);
});

test('the retained task list requests only agent-created conversations and keeps search', async () => {
  const calls=[];
  const menu=chatMenu({tasksOnly:true,request:async request=>{calls.push(request);return {items:[{id:'research',title:'2025 Iran war',selection:'research-choice'}]};},open(){}});
  document.body.replaceChildren(menu.element);await menu.load('main-context');
  assert.equal(calls[0].tasksOnly,true);
  assert.equal(menu.element.querySelector('input').placeholder,'Search tasks…');
  assert.equal(menu.element.querySelector('nav').getAttribute('aria-label'),'Task conversations');
  const search=menu.element.querySelector('input');search.value='Iran';search.dispatchEvent(new window.Event('input'));
  await new Promise(resolve=>setTimeout(resolve,200));assert.equal(calls.at(-1).query,'Iran');assert.equal(calls.at(-1).tasksOnly,true);
});


test('task handoffs name the task, distinguish continuation and keep identity across surfaces', async () => {
  // Two noids are the same one when their bodies have the same colours.
  const colour=node=>[...node.querySelectorAll('.noid-icon stop')].slice(0,2).map(stop=>stop.getAttribute('stop-color')).join();
  let opened = 0;
  const first = taskHandoff({id:'research-2025',title:'2025 Iran war',state:'running',open:()=>opened++});
  const follow = taskHandoff({id:'research-2025',title:'2025 Iran war',state:'completed',continuing:true,open:()=>opened++});
  assert.equal(colour(first),colour(follow));
  assert.match(first.getAttribute('aria-label'),/Opened task: 2025 Iran war · Working on it/);
  assert.match(follow.getAttribute('aria-label'),/Continued task: 2025 Iran war · Done/);
  assert.equal(first.querySelector('.noid-icon').getAttribute('aria-hidden'),'true');
  first.click();assert.equal(opened,1);
  const unknown = taskHandoff({id:'unconfirmed',title:'Check my inbox',open(){}});
  assert.match(unknown.textContent,/Awaiting confirmation/);assert.doesNotMatch(unknown.textContent,/Working on it/);
  const menu=chatMenu({tasksOnly:true,request:async()=>({items:[{id:'research-2025',title:'2025 Iran war',selection:'selected'}]}),open(){}});
  await menu.load('main');assert.equal(colour(menu.element),colour(first));
  const unsafe=taskHandoff({id:'safe',title:'<script>bad()</script>',state:'failed',open(){}});assert.equal(unsafe.querySelector('script'),null);
});


test('technical activity lists checked apps, hides internal services and exposes real agent output', async () => {
  let opened;
  const pane = technicalActivity({request: async () => ({servers:[
    {id:'1:4317',pid:1,port:4317,process:'node',url:'http://127.0.0.1:4317',application:'Bag of Noids'},
    {id:'2:4318',pid:2,port:4318,process:'node',url:'http://127.0.0.1:4318'},
    {id:'3:52239',pid:3,port:52239,process:'runtime',url:'http://127.0.0.1:52239',internal:true},
  ]}),openChat(){},openServer:url=>opened=url});
  pane.element.hidePopover=()=>{};
  pane.update([{id:'main:cli',title:'Review',engine:'Pi',active:true,state:'running',output:'Reading init.lua',steps:[]}],{connected:true,context:'main'});
  await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(pane.trigger.hidden,false);
  assert.match(pane.element.querySelector('.agent-output pre').textContent,/Reading init.lua/);
  const buttons=pane.element.querySelectorAll('.technical-server');
  assert.equal(buttons.length,1);assert.equal(buttons[0].tagName,'BUTTON');
  buttons[0].click();assert.equal(opened,'http://127.0.0.1:4318/');
  pane.update([],{connected:false,context:'main'});assert.equal(pane.trigger.hidden,true);
});


test('a task keeps its own noid, and one of the person’s noids brings its own look', () => {
  const colours=node=>{const path=node.querySelector('path');return path.getAttribute('stroke')+path.getAttribute('d')};
  assert.equal(colours(taskNoid('research-2025')),colours(taskNoid('research-2025')));
  assert.notEqual(colours(taskNoid('research-2025')),colours(taskNoid('another-task')));
  const chosen=taskHandoff({id:'new-task',title:'Report',look:{line:'clock',color:'#3d6bff'},open(){}});
  assert.ok(chosen.querySelector('.noid-icon path[stroke="#3d6bff"]'));
});

test('repeated tools share a live count while every call and mixed outcome stays inspectable', () => {
  const view=activityView('counted',{remember:false});
  const first={id:'fetch-1',kind:'tool',tool:'http_fetch',icon:'globe',state:'running',details:[{kind:'fetched',domain:'first.example'}]};
  view.update({state:'running',entries:[first]});
  const row=view.element.querySelector('.activity-entry');row.open=true;
  view.update({state:'running',entries:[{...first,state:'failed'}, {id:'read',kind:'tool',tool:'read_file',state:'completed'}, {...first,id:'fetch-2',icon:'book-open',state:'running',details:[{kind:'fetched',domain:'second.example'}]}]});
  assert.equal(view.element.querySelectorAll('.activity-entry').length,2);
  assert.equal(view.element.querySelector('.activity-entry'),row);
  assert.equal(row.open,true);
  assert.equal(row.querySelector('.activity-entry-label').textContent,'Fetching a page (2)');
  assert.match(row.querySelector('.activity-entry-status').textContent,/1 running.*1 failed/);
  assert.equal(row.dataset.state,'running');
  assert.equal(row.querySelectorAll('.activity-call').length,2);
  assert.match(row.textContent,/first.example/);assert.match(row.textContent,/second.example/);
  const call=row.querySelector('.activity-call');call.open=true;
  const values=[{...first,state:'failed'},{...first,id:'fetch-2',state:'completed'},{...first,id:'fetch-3',state:'running'}];
  view.update({state:'running',entries:values});
  assert.equal(row.querySelector('.activity-entry-label').textContent,'Fetching a page (3)');
  assert.equal(row.querySelector('.activity-call'),call);assert.equal(call.open,true);
  view.update({state:'completed',entries:values.map(value=>({...value,state:value.id==='fetch-1'?'failed':'completed'}))});
  assert.equal(row.querySelector('.activity-entry-label').textContent,'Fetching a page (3)');
  assert.equal(row.querySelector('.activity-entry-status').textContent,'1 failed · 2 completed');
  assert.equal(row.dataset.state,'failed');
});

test('tool groups keep provider identities separate and counts reset for a different run', () => {
  const view=activityView('providers',{remember:false});
  const call={id:'one',kind:'tool',tool:'web_search',state:'completed',brand:'google'};
  view.update({state:'completed',truncated:true,entries:[call,{...call,id:'two',brand:'openai'},{...call,id:'three',kind:'status',text:'A status'}]});
  assert.equal(view.element.querySelectorAll('.activity-entry').length,3);
  assert.doesNotMatch(view.element.querySelector('.activity-entry-label').textContent,/\(2\)/);
  assert.match(view.element.querySelector('.activity-truncated').textContent,/truncated/);
  view.update({state:'running',entries:[{...call,id:'new-run',state:'running'}]});
  assert.equal(view.element.querySelectorAll('.activity-entry').length,1);
  assert.equal(view.element.querySelectorAll('.activity-call').length,0);
});

test('composer and task popup share grouped tools and preserve nested inspection during live updates', () => {
  const inspector=taskInspector({openChat(){}}), progress=composerProgress();
  inspector.element.removeAttribute('popover');
  document.body.replaceChildren(inspector.element,progress.element);
  const steps=[{id:'one',tool:'http_fetch',state:'completed'},{id:'two',tool:'http_fetch',state:'running'}];
  const task={id:'counted-task',title:'Research',active:true,state:'running',steps};
  inspector.update([task]);progress.update(task);
  for (const root of [inspector.element,progress.element]) {
    assert.equal(root.querySelectorAll('.observed-step').length,1);
    assert.equal(root.querySelector('.step-name').textContent,'Fetching a page (2)');
    assert.equal(root.querySelectorAll('.activity-call').length,2);
    root.querySelector('.step-disclosure').open=true;
    root.querySelector('.activity-call').open=true;
  }
  assert.equal(progress.element.querySelector('.progress-label').textContent,'Fetching a page (2)');
  const focused=inspector.element.querySelector('.activity-call > summary');focused.tabIndex=0;focused.focus();
  assert.equal(document.activeElement,focused);
  const updated={...task,steps:[...steps,{id:'three',tool:'http_fetch',state:'running'}]};
  inspector.update([updated]);progress.update(updated);
  assert.equal(document.activeElement,focused);
  for (const root of [inspector.element,progress.element]) {
    assert.equal(root.querySelector('.step-name').textContent,'Fetching a page (3)');
    assert.equal(root.querySelector('.step-disclosure').open,true);
    assert.equal(root.querySelector('.activity-call').open,true);
  }
  progress.update({...task,id:'another-task',steps:[steps[0]]});
  assert.equal(progress.element.querySelector('.step-name').textContent,'Fetching a page');
});

test('robot task browser keeps active work above a collapsed searchable past-task list', async () => {
  const requests=[],opened=[];
  const pane=taskConversations({request:async body=>{requests.push(body);return {items:[
    {id:'live',title:'Meiji research',selection:'live-selection'},
    {id:'past',title:'Japan summary',selection:'past-selection'},
  ]};},openChat:id=>opened.push(id),openSelection:body=>opened.push(body.selection)});
  pane.element.hidePopover=()=>{};
  const task={id:'live',title:'Meiji research',parent:'main',active:true,state:'running',canOpen:true,steps:[]};
  pane.update([task],{context:'main-context',connected:true,current:'main',primary:'main'});
  await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(pane.trigger.hidden,false);
  assert.equal(pane.element.querySelector('.inactive-tasks').open,false);
  assert.match(pane.element.querySelector('.task-list').textContent,/Meiji research/);
  assert.equal(pane.element.querySelector('.inactive-tasks [data-chat="live"]'),null);
  assert.ok(pane.element.querySelector('.inactive-tasks [data-chat="past"]'));
  assert.equal(pane.element.querySelector('.inactive-tasks input[type="search"]'),null);
  const search=pane.element.querySelector('input[type="search"]');
  assert.equal(search.getAttribute('aria-label'),'Search task conversations');
  search.value='Japan';search.dispatchEvent(new window.Event('input'));
  assert.equal(pane.element.querySelector('.inactive-tasks').open,true);
  await new Promise(resolve=>setTimeout(resolve,210));
  assert.equal(requests.at(-1).tasksOnly,true);assert.equal(requests.at(-1).query,'Japan');
  pane.element.querySelector('.inactive-tasks [data-chat="past"] button').click();
  await new Promise(resolve=>setTimeout(resolve,0));assert.deepEqual(opened,['past-selection']);
  search.value='';search.dispatchEvent(new window.Event('input'));
  assert.equal(pane.element.querySelector('.inactive-tasks').open,false);
  pane.update([{...task,active:false,state:'completed'}],{context:'main-context',connected:true,current:'main',primary:'main'});
  await new Promise(resolve=>setTimeout(resolve,210));
  assert.equal(pane.trigger.hidden,false);assert.equal(pane.element.querySelectorAll('.task-item').length,0);
  assert.ok(pane.element.querySelector('.inactive-tasks [data-chat="live"]'));
});

test('technical popup clears a stopped app when refreshed', async () => {
  const app={id:'app',pid:2,port:4318,url:'http://127.0.0.1:4318',process:'node'};
  let servers=[app],fail=false;
  const pane=technicalActivity({request:async()=>{if(fail)throw Error('Discovery unavailable');return {servers};},openChat(){},openServer(){}});
  const refresh=async()=>{
    pane.element.querySelector('.task-links > button').click();
    await new Promise(resolve=>setTimeout(resolve,0));
  };
  pane.update([],{connected:true,context:'main'});
  await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(pane.element.querySelectorAll('.technical-server').length,1);
  servers=[];
  await refresh();
  assert.equal(pane.element.querySelectorAll('.technical-server').length,0);
  assert.equal(pane.trigger.hidden,true);
  assert.match(pane.element.textContent,/No live local apps/);
  servers=[app];
  await refresh();
  assert.equal(pane.element.querySelectorAll('.technical-server').length,1);
  fail=true;
  await refresh();
  assert.equal(pane.element.querySelectorAll('.technical-server').length,0);
  assert.match(pane.element.textContent,/Discovery unavailable/);
});

test('retained edit history does not make the live terminals popup visible', async () => {
  const pane = technicalActivity({request:async()=>({servers:[]}),openChat(){},openServer(){},openChanges(){}});
  pane.element.showPopover = () => assert.fail('Idle activity must stay closed');
  pane.update([{id:'finished',state:'completed',active:false}],{connected:true,context:'main'});
  await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(pane.trigger.hidden,true);
  pane.open();
});

test('technical activity checks for a newly started app after an in-flight refresh', async () => {
  let finishInitial, calls=0;
  const app={id:'app',pid:2,port:4318,url:'http://127.0.0.1:4318',process:'node'};
  const pane=technicalActivity({
    request:()=>++calls===1 ? new Promise(resolve=>{finishInitial=resolve;}) : Promise.resolve({servers:[app]}),
    openChat(){},openServer(){},
  });
  pane.update([{id:'worker',state:'running',active:true}],{connected:true,context:'main'});
  pane.update([{id:'worker',state:'completed',active:false}],{connected:true,context:'main'});
  finishInitial({servers:[]});
  await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(calls,2);
  assert.equal(pane.trigger.hidden,false);
  assert.ok(pane.element.querySelector('button[aria-label="Preview localhost:4318"]'));
});

test('source pills use real web identities or Lucide memory marks and open the supporting view', async () => {
  let opened=0;
  const memory=sourceChip({request:async()=>({context:{Items:[{Kind:'preference',Title:'Reply style',Text:'Keep it casual.'}]},references:[]}),open:()=>opened++});
  await memory.load();await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(memory.element.textContent,'Memory');assert.equal(memory.element.getAttribute('aria-label'),'View memory');
  assert.ok(memory.element.querySelector('svg'));assert.equal(memory.element.querySelector('img'),null);
  memory.element.click();assert.equal(opened,1);
  const web=sourceChip({request:async()=>({references:[{kind:'web',locator:'https://github.com/a'},{kind:'web',locator:'https://github.com/b'},{kind:'web',locator:'https://en.wikipedia.org/wiki/Meiji'}]}),open(){}});
  await web.load();await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(web.element.querySelector('.source-chip-marks').children.length,2);
  assert.match(web.element.textContent,/Sources/);assert.ok(web.element.querySelector('.brand-logo'));
  assert.equal(web.element.querySelector('img[src*="wikipedia"]').getAttribute('referrerpolicy'),'no-referrer');
  const empty=sourceChip({request:async()=>({context:{Items:[]},references:[]}),open(){}});
  await empty.load();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(empty.element.hidden,true);
  const stale=sourceChip({request:async()=>({context:{Items:[{Kind:'memory',Text:'Never show'}]}}),current:()=>false,open(){}});
  await stale.load();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(stale.element.textContent,'Sources');
});

test('source details lead with grouped readable evidence and keep diagnostics collapsed', async () => {
  const view=answerContextView({request:async()=>({context:{Outcome:'A long original task',Permission:'inspect',Recall:'technical recall trace',Usage:'15 model requests',Items:[{Kind:'preference',Title:'preference',Text:'Please keep replies casual.',Source:'internal-source-record',Updated:'Supplied at run start'}]},references:[{kind:'web',label:'History reference',original_url:'https://example.com/history',locator:'https://example.com/history',preview:{text:'Japan modernized its institutions.'}},{kind:'file',label:'notes.md',locator:'source/notes.md',preview:{text:'Local notes'}}]})});
  await view.load();
  assert.deepEqual([...view.element.querySelectorAll('.context-source-group > h3')].map(node=>node.textContent),['Memory','Web sources','Files and references']);
  assert.match(view.element.querySelector('.context-source-group').textContent,/Please keep replies casual/);
  const diagnostics=view.element.querySelector('.source-technical-details');assert.equal(diagnostics.open,false);
  assert.match(diagnostics.textContent,/technical recall trace/);assert.match(diagnostics.textContent,/internal-source-record/);
  assert.doesNotMatch(view.element.querySelector('.context-source-group').textContent,/internal-source-record|15 model requests/);
  assert.equal(view.element.querySelector('a').href,'https://example.com/history');
});


test('legacy HTML sources show inert readable text and keep original markup collapsed', async () => {
  const html='<!doctype html><html><head><title>Meiji history</title><style>unreadable CSS</style></head><body><nav>Menu clutter</nav><main><h1>Restoration</h1><p>Japan modernized its institutions.</p><script>throw Error("never execute")</script><img src="https://example.com/tracker"></main></body></html>';
  const view=answerContextView({request:async()=>({references:[{kind:'web',locator:'https://example.com/history',preview:{text:html}}]})});
  await view.load();
  assert.equal(view.element.querySelector('a').textContent,'Meiji history');
  assert.equal(view.element.querySelector('.context-excerpt').textContent,'Restoration Japan modernized its institutions.');
  assert.equal(view.element.querySelector('.source-record-details').open,false);
  assert.equal(view.element.querySelector('.source-record-details pre').textContent,html);
  assert.equal(view.element.querySelector('script'),null);
  assert.equal(view.element.querySelector('img[src*="tracker"]'),null);
});


test('structured web captures expose retained descriptions instead of transport metadata', async () => {
  const text=JSON.stringify({server:'internal-transport',metadata:{title:'The Meiji Restoration',creator:['A historian'],description:'A history of political change.'}});
  const view=answerContextView({request:async()=>({references:[{kind:'web',locator:'https://archive.org/metadata/meiji',preview:{text}}]})});
  await view.load();
  assert.equal(view.element.querySelector('a').textContent,'The Meiji Restoration');
  assert.equal(view.element.querySelector('.context-excerpt').textContent,'The Meiji Restoration · A historian · A history of political change.');
  assert.equal(view.element.querySelector('.source-record-details pre').textContent,text);
  assert.equal(view.element.querySelector('.source-record-details').open,false);
});


test('local previews explain blocked or stopped apps and create frames only after ownership admission',async()=>{
  document.body.replaceChildren();
  let answer={state:'external',message:'This app blocks embedded previews.'};
  const pane=localBrowser({inspect:async()=>answer});document.body.append(pane.element);
  pane.open('http://localhost:3000/');assert.match(pane.element.textContent,/Checking local app/);assert.equal(pane.element.querySelector('iframe'),null);
  await new Promise(resolve=>setTimeout(resolve,0));
  assert.match(pane.element.querySelector('[role="alert"]').textContent,/blocks embedded previews/);
  assert.equal(pane.element.querySelector('.browser-notice a').href,'http://localhost:3000/');assert.equal(pane.element.querySelector('iframe'),null);
  answer={state:'ready'};pane.element.querySelector('[aria-label="Reload local app"]').click();await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(pane.element.querySelector('iframe').src,'http://localhost:3000/');
  answer={state:'unavailable',message:'This app is not responding.'};pane.element.querySelector('[aria-label="Reload local app"]').click();await new Promise(resolve=>setTimeout(resolve,0));
  assert.match(pane.element.querySelector('[role="alert"]').textContent,/not responding/);assert.equal(pane.element.querySelector('iframe'),null);
  pane.close();
  let release;
  const late=localBrowser({inspect:()=>new Promise(resolve=>{release=resolve;})});document.body.append(late.element);
  late.open('http://localhost:4000');late.close();release({state:'ready'});await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(late.element.hidden,true);assert.equal(late.element.querySelector('iframe'),null);
  late.element.remove();pane.element.remove();
});


test('memory sync settings keep credentials out of visible status and expose exact conflict choices',async()=>{
  const calls=[];let configured=false;
  const request=async body=>{calls.push(body);if(body.action==='configure')configured=true;return {revision:'settings-revision',config:configured?{enabled:true,folder:'/shared',endpoint:'http://127.0.0.1:8384',folder_id:'memory'}:{},report:{delivery:'Saved locally; waiting for paired devices',conflicts:configured?[{key:'memory:one',revision:'conflict-revision',choices:[{device:'local-device',hash:'local-hash',text:'Keep it casual.'},{device:'other-device',hash:'other-hash',text:'Keep it formal.'}]}]:[]}};};
  const view=memorySyncView({request});document.body.replaceChildren(view.element);await view.load();
  assert.equal(view.element.open,false);
  view.element.querySelector('[aria-label="Syncthing folder ID"]').value='memory';view.element.querySelector('[aria-label="Syncthing API key"]').value='private-fixture-key';
  view.element.querySelector('form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await new Promise(resolve=>setTimeout(resolve,0));
  assert.equal(calls.at(-1).api_key,'private-fixture-key');assert.equal(calls.at(-1).revision,'settings-revision');assert.doesNotMatch(view.element.textContent,/private-fixture-key/);
  assert.equal(view.element.querySelector('[type="password"]').value,'');
  view.element.querySelector('.memory-sync-conflict button').click();await new Promise(resolve=>setTimeout(resolve,0));
  assert.deepEqual(calls.at(-1),{action:'resolve',key:'memory:one',revision:'conflict-revision',choice:'local-hash'});
  assert.match(view.element.textContent,/waiting for paired devices/);
});

test('assistant emoji choices attach to user messages and silent turns stay silent even with acknowledgements off',()=>{
 for(const emoji of ['👍','❤️','😂','😮','😢','🎉']){
  const value={id:'emoji',state:'answered',revision:2,response:emoji,reaction:{version:1,conversation_id:'chat',turn_id:'emoji',revision:2,kind:emoji,emoji,level:'subtle'}};
  assert.equal(reactionFor(value,'chat').emoji,emoji);assert.equal(reactionFor({...value,revision:3},'chat'),null);
 }
 const silent={id:'silent',state:'answered',revision:2,response:'Acknowledged.',reaction:{version:1,conversation_id:'chat',turn_id:'silent',revision:2,kind:'silent',emoji:'',level:'subtle'}};
 assert.equal(reactionFor(silent,'chat','off').silent,true);
 assert.equal(reactionFor({...silent,response:'Some other text'},'chat','off'),null);
});

test('user prompts expose the same reply and reaction controls as assistant messages',()=>{
 const transcript=document.createElement('div');document.body.append(transcript);const calls=[];
 const view=responseInteractions({transcript,reply:ref=>calls.push(ref.id),quote:()=>{},storage:{getItem:()=>null,setItem(){}}});
 const article=turn('My **prompt**',true,'You');transcript.append(article);view.decorate(article,{id:'user:one',digest:'a'.repeat(64),conversation:'chat',role:'user'});
 article.querySelector('[aria-label="Reply to this message"]').click();assert.deepEqual(calls,['user:one']);assert.ok(article.querySelector('[aria-label="React to this message"]'));assert.equal(article.querySelector('strong').textContent,'prompt');view.dispose();transcript.remove();
});

test('each noid at work has one row saying what it is doing now', () => {
  const lead = { id: 'chat', title: 'Plan the trip', state: 'running', active: true, current: true, started_at: new Date().toISOString(), steps: [{ id: 'a', tool: 'delegate_agents', state: 'running' }] };
  const other = { id: 'audit', parent: 'chat', title: 'Check the budget', state: 'running', active: true, steps: [], noid: { name: 'Audit' } };
  const helper = (id, state, steps = []) => ({ id: 'chat:' + id, conversation: 'chat', title: id, helper: id, state, active: ['running', 'queued'].includes(state), assignment: 'Look at ' + id, steps, started_at: lead.started_at });
  const agents = [helper('Trains', 'running', [{ id: 's1', tool: 'web_search', state: 'completed' }, { id: 's2', tool: 'http_fetch', state: 'running' }]), helper('Hotels', 'queued'), { ...helper('Weather', 'completed'), finished_at: new Date(Date.now() + 1000).toISOString() }, { ...helper('Last time', 'completed'), finished_at: '2026-01-01T10:00:00Z' }, { ...helper('Elsewhere', 'running'), conversation: 'unrelated' }];
  const team = workingNoids([lead, other], agents, lead, { conversation_id: 'chat' });
  assert.deepEqual(team.map(item => item.title), ['Trains', 'Hotels', 'Weather', 'Check the budget']);
  const progress = composerProgress(); document.body.replaceChildren(progress.element);
  progress.update(lead, { team });
  const rows = [...progress.element.querySelectorAll('.progress-team .task-item')];
  assert.equal(rows.length, 4);
  assert.ok(rows.every(row => row.querySelector('.task-noid svg')), 'every row has its noid');
  assert.deepEqual(rows.map(row => row.querySelector('.task-status').textContent), [doing(agents[0]), 'Waiting for its turn', 'Done', 'Thinking']);
  assert.notEqual(doing(agents[0]), 'Thinking');
  assert.deepEqual(rows.map(row => row.querySelector('.task-job').textContent), ['Look at Trains', 'Look at Hotels', 'Look at Weather', '']);
  assert.ok(rows.every(row => !row.open));
  // An open row and a noid that has not changed stay as they are.
  rows[0].open = true; const face = rows[0].querySelector('.task-noid svg');
  progress.update({ ...lead, steps: [...lead.steps, { id: 'b', tool: 'read_file', state: 'running' }] }, { team: [{ ...agents[0], steps: [{ id: 's3', tool: 'read_file', state: 'running' }] }, ...team.slice(1)] });
  assert.equal(progress.element.querySelector('.progress-team .task-item'), rows[0]);
  assert.equal(rows[0].open, true);
  assert.equal(rows[0].querySelector('.task-noid svg'), face);
  progress.update({ ...lead, active: false, state: 'completed' }, { team: [] });
  assert.equal(progress.element.querySelector('.progress-team').hidden, true);
});
