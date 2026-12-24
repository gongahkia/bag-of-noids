import assert from 'node:assert/strict';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { build } from 'esbuild';
import { fileURLToPath } from 'node:url';
const {window}=new JSDOM('');globalThis.document=window.document;globalThis.window=window;
const result=await build({stdin:{contents:'export {settingsView} from "./public/views.mjs"',resolveDir:fileURLToPath(new URL('..',import.meta.url)),loader:'js'},bundle:true,write:false,platform:'browser',format:'esm',plugins:[{name:'icons',setup(builder){builder.onResolve({filter:/^\/vendor\/render-deps\.mjs$/},()=>({path:fileURLToPath(new URL('../render-deps.mjs',import.meta.url))}));builder.onResolve({filter:/^\/vendor\/icons-entry\.mjs$/},()=>({path:fileURLToPath(new URL('../icons-entry.mjs',import.meta.url))}));}}]});
const {settingsView}=await import('data:text/javascript;base64,'+Buffer.from(result.outputFiles[0].contents).toString('base64'));
test('Settings has a daily limit that saves itself, and no Recovery or Computer access page',async()=>{
 const asked=[];let requests=100;const view=settingsView({navigate(){},backend(){},dailyLimit:async body=>{asked.push(body);if(body.requests!==undefined)requests=body.requests;return {requests};}});
 await new Promise(resolve=>setTimeout(resolve));
 const titles=[...view.querySelectorAll('strong')].map(node=>node.textContent);
 assert.ok(titles.includes('Usage'));assert.ok(!titles.includes('Recovery')&&!titles.includes('Computer access'));
 const limit=()=>view.querySelector('[aria-label="Daily limit"]');assert.equal(limit().value,'100');
 limit().value='500';limit().dispatchEvent(new window.Event('change'));await new Promise(resolve=>setTimeout(resolve));
 assert.deepEqual(asked,[{},{requests:500}]);assert.equal(limit().value,'500');
});
