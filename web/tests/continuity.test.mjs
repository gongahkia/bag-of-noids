import assert from 'node:assert/strict';
import test from 'node:test';
import {randomUUID} from 'node:crypto';
import {DatabaseSync} from 'node:sqlite';
import {setTimeout as delay} from 'node:timers/promises';
import {fixture} from './fixture.mjs';

async function events(app){
 const abort=new AbortController(),response=await fetch(app.url+'/api/events',{signal:abort.signal}),reader=response.body.pipeThrough(new TextDecoderStream()).getReader();let buffer='';
 return {close:()=>abort.abort(),async until(predicate){const timer=setTimeout(()=>abort.abort(),20000);try{while(true){const end=buffer.indexOf('\n\n');if(end>=0){const value=JSON.parse(buffer.slice(6,end));buffer=buffer.slice(end+2);if(predicate(value)&&!value.switching)return value;}else{const part=await reader.read();if(part.done)throw Error('Stream closed');buffer+=part.value;}}}finally{clearTimeout(timer);}}};
}
async function action(app,body){const response=await fetch(app.url+'/api/action',{method:'POST',headers:{'Content-Type':'application/json',Origin:app.url},body:JSON.stringify(body)});const result=await response.json();assert.equal(response.status,200,JSON.stringify(result));return result;}
function routed(app){return app.payloads.flatMap(payload=>{try{const value=JSON.parse(payload.messages.findLast(message=>message.role==='user').content);return typeof value.can_start_task==='boolean'?[value]:[];}catch{return [];}});}
async function say(app,live,context,text){await action(app,{op:'send',context,id:randomUUID(),text,files:[]});return live.until(value=>value.state?.dialogue?.some(turn=>turn.text===text&&turn.state==='answered'));}

test('main chat carries durable summaries and current editable memories through normal replies and cold restart',{timeout:60000},async()=>{
 const app=await fixture({contextWindow:32768,nativeStructured:true,chatCount:1,dialogueCount:24,memories:['I prefer quiet interfaces.'],conversationalReplies:true});let live;
 try{
  live=await events(app);let state=await live.until(value=>value.state?.primary);
  state=await say(app,live,state.context,'Tell me about our ongoing conversation.');
  let request=routed(app).at(-1),context=JSON.parse(request.continuity_context);
  assert.equal(context.summarized_turns,0,'first reply should not wait for summary generation');
  await waitForSummary(app);
  state=await say(app,live,state.context,'Use the cached background context.');
  request=routed(app).at(-1);context=JSON.parse(request.continuity_context);
  assert.ok(context.summarized_turns>0&&context.summarized_turns<24);assert.equal(state.state.composer.context.last.summarized,true);assert.match(context.earlier_conversation_summary,/Fixture answer/);
  assert.ok(context.current_memories.some(memory=>memory.text==='I prefer quiet interfaces.'));
  assert.equal(request.recent_messages.at(-1).text,"A continuing conversation.");
  const summaryCalls=()=>app.payloads.filter(payload=>payload.messages.some(message=>message.role==='system'&&message.content.includes('factual rolling conversation summary'))).length;
  assert.equal(summaryCalls(),1);assert.equal(state.state.running,false);
  const summaryPayload=app.payloads.find(payload=>payload.messages.some(message=>message.role==='system'&&message.content.includes('factual rolling conversation summary')));
  assert.match(summaryPayload.messages.find(message=>message.role==='user').content,/A thought for the day 1/);
  live.close();await app.restart();live=await events(app);state=await live.until(value=>value.state?.primary);
  state=await say(app,live,state.context,'Continue our conversation after reopening.');assert.equal(summaryCalls(),1);
  let catalog=await action(app,{op:'memory',action:'list',context:state.context}),item=catalog.entries[0];
  catalog=await action(app,{op:'memory',action:'correct',context:state.context,id:item.id,revision:item.revision,text:'I prefer detailed interfaces.'});
  state=await say(app,live,state.context,'What interface style should you use for me?');
  context=JSON.parse(routed(app).at(-1).continuity_context);
  assert.ok(context.current_memories.some(memory=>memory.text==='I prefer detailed interfaces.'));
  assert.ok(!context.current_memories.some(memory=>memory.text==='I prefer quiet interfaces.'));
  assert.equal(summaryCalls(),1);
  item=catalog.entries.find(entry=>entry.id===item.id);
  await action(app,{op:'memory',action:'forget',context:state.context,id:item.id,revision:item.revision});
  await say(app,live,state.context,'What do you know about my interface preference now?');
  context=JSON.parse(routed(app).at(-1).continuity_context);
  assert.ok(!context.current_memories?.some(memory=>memory.id===item.id));
 }finally{live?.close();await app.close();}
});

test('a new main chat uses conversational routing before starting any task',{timeout:25000},async()=>{
 const app=await fixture({conversationalReplies:true});let live;
 try{live=await events(app);const state=await live.until(value=>value.state?.primary);const done=await say(app,live,state.context,'Hello, how are we doing today?');assert.equal(done.context,state.context);assert.equal(done.state.running,false);assert.equal(routed(app).length,1);assert.equal(app.payloads.length,1);assert.equal(done.state.dialogue.length,1);}finally{live?.close();await app.close();}
});

test('a mixed route and prose get a bounded tool-free repair before any task starts',{timeout:30000},async()=>{
 const question='Give me one line of advice for my first pottery class.';
 const reply='Start with an easy shape and enjoy learning how the clay moves.';
 const app=await fixture({contextWindow:8192,introductionStatus:'skipped',inlineWork:true,respond(request,{system}){
  if(request.messages.at(-1).content!==question || request.tools?.length) return;
  if(system.includes('The last response mixed a routing marker with prose.')) return {role:'assistant',content:reply};
  return {role:'assistant',content:'[Noids:WORK]\nI checked the class schedule.'};
 }});let live;
 try{
  live=await events(app);const initial=await live.until(value=>value.state?.primary);
  const done=await say(app,live,initial.context,question);
  assert.equal(done.state.dialogue.find(turn=>turn.text===question).response,reply);
  assert.equal(done.state.running,false);
  assert.equal(app.payloads.length,2);
  assert.ok(app.payloads.every(payload=>!payload.tools?.length&&payload.messages.at(-1).content===question));
 }finally{live?.close();await app.close();}
});

test('compact chat puts an edited saved fact after the old answer',{timeout:30000},async()=>{
 const before='I prefer the North Studio for my workshops.';
 const after='I prefer the East Studio for my workshops.';
 const question='Which studio do I prefer for workshops?';
 const correctedQuestion='Which studio is in my current saved workshop preference?';
 const app=await fixture({contextWindow:8192,introductionStatus:'skipped',memories:[before],respond(request){
  const messages=request.messages;
  const latest=messages.at(-1).content;
  const current=messages.at(-2).content;
  assert.match(current,/^Current saved memory,/);
  if(latest===question){
   assert.match(current,/North Studio/);
   return {role:'assistant',content:'North Studio.'};
  }
  assert.equal(latest,correctedQuestion);
  assert.match(current,/East Studio/);
  assert.doesNotMatch(current,/North Studio/);
  assert.ok(messages.slice(0,-2).some(message=>message.role==='assistant'&&message.content==='North Studio.'));
  return {role:'assistant',content:'East Studio.'};
 }});let live;
 try{
  live=await events(app);const state=await live.until(value=>value.state?.primary);
  await say(app,live,state.context,question);
  const catalog=await action(app,{op:'memory',action:'list',context:state.context});
  const item=catalog.entries.find(entry=>entry.text===before);
  assert.ok(item);
  await action(app,{op:'memory',action:'correct',context:state.context,id:item.id,revision:item.revision,text:after});
  const done=await say(app,live,state.context,correctedQuestion);
  assert.equal(done.state.dialogue.find(turn=>turn.text===correctedQuestion).response,'East Studio.');
 }finally{live?.close();await app.close();}
});

test('main chat can discuss a completed delegated result after its worker has closed',{timeout:45000},async()=>{
 const app=await fixture({conversationalReplies:true});let live;
 try{
  live=await events(app);const main=await live.until(value=>value.state?.primary);
  await action(app,{op:'send',context:main.context,id:randomUUID(),text:'Run fixture activity. Read the note and summarize it.',files:[]});
  const completed=await live.until(value=>value.state?.peers?.some(peer=>peer.state==='completed'));
  const child=completed.state.peers.find(peer=>peer.state==='completed').conversation_id;
  const calls=app.payloads.length;
  live.close();await app.restart();live=await events(app);
  const reopened=await live.until(value=>value.state?.primary);
  assert.equal(app.payloads.length,calls);
  await say(app,live,reopened.context,'How did that note summary go?');
  const context=JSON.parse(routed(app).at(-1).continuity_context);
  const result=context.retained_task_results.find(result=>result.conversation_id===child);
  assert.ok(result);assert.equal(result.reported_state,'completed');assert.match(result.summary,/Fixture answer/);
  assert.equal(result.can_guide,false);assert.equal(result.can_stop,false);assert.equal(result.can_correct_action,false);
 }finally{live?.close();await app.close();}
});

test('casual chat fits a 4K model after a retained task',{timeout:45000},async()=>{
 const app=await fixture({conversationalReplies:true,contextWindow:65536,modelWindows:{'fixture-small':4096}});let live;
 try {
  live=await events(app);
  const initial=await live.until(value=>value.state?.primary);
  await action(app,{op:'send',context:initial.context,id:randomUUID(),text:'Run fixture activity. Read the note and summarize it.',files:[]});
  const completed=await live.until(value=>value.state?.peers?.some(peer=>peer.state==='completed'));
  const child=completed.state.peers.find(peer=>peer.state==='completed').conversation_id;
  await action(app,{op:'frame',context:initial.context,frame:{type:'composer',composer:{id:completed.state.composer.id,request_id:randomUUID(),action:'model',provider:'fixture',model:'fixture-small'}}});
  await live.until(value=>value.state?.model==='fixture-small');
  const text='What system are we on?';
  await action(app,{op:'send',context:initial.context,id:randomUUID(),text,files:[]});
  const done=await live.until(value=>value.state?.dialogue?.some(turn=>turn.text===text&&['answered','failed'].includes(turn.state)));
  const turn=done.state.dialogue.find(turn=>turn.text===text);
  assert.equal(turn.state,'answered',turn.issue);
  const submitted=routed(app).at(-1);
  assert.equal(submitted.message,'What system are we on?');
  assert.ok(submitted.tasks.some(task=>task.id===child&&task.can_continue&&!task.can_stop));
  const system=app.payloads.at(-1).messages.find(message=>message.role==='system').content;
  assert.match(system,/For a simple question use reply/);
 } finally {
  live?.close();
  await app.close();
 }
});

test('a constrained local endpoint handles a correction in one natural reply per turn',{timeout:25000},async()=>{
 const original='Our studio closes at 17:00. Is 16:30 a good time to arrive?';
 const correction='Correction: the studio closes at 16:00 today. What time should I arrive instead?';
 const app=await fixture({contextWindow:4096,introductionStatus:'skipped',respond(request){
  const messages=request.messages.filter(message=>message.role!=='system');
  assert.equal(request.response_format,undefined);
  assert.equal(request.tools?.length||0,0);
  const latest=messages.at(-1);
  assert.equal(latest.role,'user');
  if(latest.content===original) return {role:'assistant',content:'16:30 is before closing.'};
  assert.equal(latest.content,correction);
  assert.ok(messages.some(message=>message.role==='assistant'&&message.content==='16:30 is before closing.'));
  return {role:'assistant',content:'Go before 16:00, for example at 15:30.'};
 }});let live;
 try {
  live=await events(app);const initial=await live.until(value=>value.state?.primary);
  await say(app,live,initial.context,original);
  const state=await say(app,live,initial.context,correction);
  const turn=state.state.dialogue.find(value=>value.text===correction);
  assert.equal(turn.state,'answered',turn.issue);
  assert.equal(turn.response,'Go before 16:00, for example at 15:30.');
  assert.equal(app.payloads.length,2);
 } finally {
  live?.close();
  await app.close();
 }
});

async function waitForSummary(app){
 const deadline=Date.now()+15000;
 while(Date.now()<deadline){
  let db;try{db=new DatabaseSync(app.historyCache,{readOnly:true});if(db.prepare('SELECT count(*) AS count FROM history_nodes WHERE dirty=0').get().count>0)return;}catch(error){if(![5,6].includes(error.errcode & 255))throw error;}finally{db?.close();}
  await delay(50);
 }
 throw Error('Background summary did not publish');
}
