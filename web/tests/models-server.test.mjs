import assert from 'node:assert/strict';
import test from 'node:test';
import {fixture} from './fixture.mjs';

test('model inventory is a separate read-only operation and preserves the conversation draft',{timeout:30000},async()=>{
  const app=await fixture();const abort=new AbortController();
  try {
    const response=await fetch(app.url+'/api/events',{signal:abort.signal}),reader=response.body.pipeThrough(new TextDecoderStream()).getReader();let buffer='';
    while(!buffer.includes('\n\n')){const part=await reader.read();if(part.done)throw Error('Missing state');buffer+=part.value;}
    const state=JSON.parse(buffer.slice(6,buffer.indexOf('\n\n'))),context=state.context;
    const action=async body=>{const result=await fetch(app.url+'/api/action',{method:'POST',headers:{Origin:app.url,'Content-Type':'application/json'},body:JSON.stringify(body)});return {status:result.status,value:await result.json()}};
    await action({op:'save',context,text:'Keep my model research note'});
    const inventory=await action({op:'providers',action:'inventory',context});assert.equal(inventory.status,200);assert.equal(inventory.value.inventory.agents.length,7);assert.equal(app.payloads.length,0);
    const openRouter = inventory.value.inventory.providers.find(provider => provider.id === 'openrouter');
    assert.ok(openRouter.models.includes('thinkingmachines/inkling-2-mini'));
    assert.ok(openRouter.models.includes('thinkingmachines/inkling-2-small'));
    const fireworks = inventory.value.inventory.providers.find(provider => provider.id === 'fireworks');
    assert.ok(fireworks.models.includes('accounts/fireworks/models/inkling-2-small'));
    assert.equal((await action({op:'draft',context})).value.text,'Keep my model research note');
    assert.equal((await action({op:'providers',action:'inventory',context:'conversation:another'})).status,409);
    assert.equal((await fetch(app.url+'/models-view.mjs')).status,200);
  }finally{abort.abort();await app.close()}
});

// Local models were removed on 17 December 2026. A saved Local Only flag is
// ignored, and the retired local-model and loopback-import actions are gone.
test('retired Local Only and local-model actions are rejected and preserve the draft', {timeout:30000}, async () => {
  const app = await fixture({settings:{inference_mode:'local_only'}});
  const abort = new AbortController();
  try {
    const response = await fetch(app.url+'/api/events',{signal:abort.signal});
    const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
    let buffer = '';
    while (!buffer.includes('\n\n')) {
      const part = await reader.read();
      assert.equal(part.done,false);
      buffer += part.value;
    }
    const {context} = JSON.parse(buffer.slice(6,buffer.indexOf('\n\n')));
    const call = async body => {
      const response = await fetch(app.url+'/api/action',{
        method:'POST',headers:{Origin:app.url,'Content-Type':'application/json'},
        body:JSON.stringify({context,...body}),
      });
      return {status:response.status, value:await response.json()};
    };
    const inventory = await call({op:'providers',action:'inventory'});
    assert.equal(inventory.status,200,JSON.stringify(inventory.value));
    assert.equal(inventory.value.inventory.inference_mode,undefined);
    await call({op:'save',text:'An unsent note'});
    assert.equal((await call({op:'providers',action:'inference_mode',mode:'allow_cloud'})).status,400);
    assert.equal((await call({op:'providers',action:'endpoint_review',provider:'local-test',endpoint:'http://localhost:11434/v1'})).status,400);
    assert.equal((await call({op:'local-models',action:'local_status'})).status,400);
    for (const path of ['/local-models.mjs','/local-endpoint.mjs']) assert.notEqual((await fetch(app.url+path)).status,200);
    assert.equal((await call({op:'draft'})).value.text,'An unsent note');
    assert.equal(app.payloads.length,0);
  } finally {
    abort.abort();
    await app.close();
  }
});

test('specialist model assignment traverses the native bridge with an exact single-use review',{timeout:30000},async()=>{
 const app=await fixture();const abort=new AbortController();
 try {
  const response=await fetch(app.url+'/api/events',{signal:abort.signal}),reader=response.body.pipeThrough(new TextDecoderStream()).getReader();let buffer='';
  while(!buffer.includes('\n\n'))buffer+=(await reader.read()).value;
  const {context}=JSON.parse(buffer.slice(6,buffer.indexOf('\n\n')));
  const action=async body=>{const r=await fetch(app.url+'/api/action',{method:'POST',headers:{Origin:app.url,'Content-Type':'application/json'},body:JSON.stringify({op:'providers',context,...body})});return {status:r.status,value:await r.json()}};
  const review=await action({action:'specialist_review',role:'source_researcher',provider:'fixture',model:'fixture',max_steps:5,inherit:false});assert.equal(review.status,200,JSON.stringify(review.value));assert.equal(review.value.review.role,'source_researcher');
  const before=await action({action:'inventory'});assert.equal(before.value.inventory.agents.find(a=>a.name==='source_researcher').inherits,true);
  const saved=await action({action:'specialist_save',reviewId:review.value.review.id});assert.equal(saved.status,200,JSON.stringify(saved.value));assert.equal(saved.value.confirmed,true);
  const after=await action({action:'inventory'});const role=after.value.inventory.agents.find(a=>a.name==='source_researcher');assert.equal(role.provider,'fixture');assert.equal(role.model,'fixture');assert.equal(role.max_steps,5);assert.equal(role.inherits,false);
  assert.equal((await action({action:'specialist_save',reviewId:review.value.review.id})).status,409);assert.equal(app.payloads.length,0);
 }finally{abort.abort();await app.close()}
});

test('approving and rejecting models found on this computer traverses the native bridge',{timeout:30000},async()=>{
 const app=await fixture();const abort=new AbortController();
 try {
  const response=await fetch(app.url+'/api/events',{signal:abort.signal}),reader=response.body.pipeThrough(new TextDecoderStream()).getReader();let buffer='';
  while(!buffer.includes('\n\n'))buffer+=(await reader.read()).value;
  const {context}=JSON.parse(buffer.slice(6,buffer.indexOf('\n\n')));
  const action=async body=>{const r=await fetch(app.url+'/api/action',{method:'POST',headers:{Origin:app.url,'Content-Type':'application/json'},body:JSON.stringify({op:'providers',context,...body})});return {status:r.status,value:await r.json()}};
  const before=await action({action:'inventory'});assert.deepEqual(before.value.inventory.agent_models,[]);assert.deepEqual(before.value.inventory.rejected_agent_models,[]);
  const saved=await action({action:'agent_models',approved:[{provider:'acp',model:'opencode'}],rejected:[{provider:'pi',model:'openai-codex/gpt-5.6-luna'}]});assert.equal(saved.status,200,JSON.stringify(saved.value));assert.equal(saved.value.confirmed,true);
  const after=await action({action:'inventory'});
  assert.deepEqual(after.value.inventory.agent_models,[{provider:'acp',model:'opencode'}]);
  assert.deepEqual(after.value.inventory.rejected_agent_models,[{provider:'pi',model:'openai-codex/gpt-5.6-luna'}]);
  assert.equal((await action({action:'agent_models',approved:[{provider:'openai',model:'gpt-6-luna'}],rejected:[]})).status,400);
  assert.equal((await action({action:'agent_models',approved:[{provider:'acp',model:'gemini'}],rejected:[{provider:'acp',model:'gemini'}]})).status,409);
  assert.equal(app.payloads.length,0);
 }finally{abort.abort();await app.close()}
});
