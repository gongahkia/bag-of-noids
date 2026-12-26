import assert from 'node:assert/strict';
import test from 'node:test';
import {randomUUID,createHmac} from 'node:crypto';
import {readFile} from 'node:fs/promises';
import {dirname,join} from 'node:path';
import {fixture} from './fixture.mjs';

async function events(app){
 const abort=new AbortController(),response=await fetch(app.url+'/api/events',{signal:abort.signal}),reader=response.body.pipeThrough(new TextDecoderStream()).getReader();let buffer='',latest;
 return {close:()=>abort.abort(),async until(predicate){const timer=setTimeout(()=>abort.abort(),35000);try{while(true){const end=buffer.indexOf('\n\n');if(end>=0){const value=JSON.parse(buffer.slice(6,end));latest=value;buffer=buffer.slice(end+2);if(predicate(value)&&!value.switching)return value;}else{const part=await reader.read();if(part.done)throw Error('Stream closed');buffer+=part.value;}}}catch(error){throw new Error('Awaited event state: '+JSON.stringify({issue:latest?.issue,running:latest?.state?.running,approval:!!latest?.state?.approval,scheduled:latest?.scheduled,messages:latest?.state?.messages?.slice(-2).map(m=>m.text)}),{cause:error})}finally{clearTimeout(timer);}}};
}
async function action(app,body){const response=await fetch(app.url+'/api/action',{method:'POST',headers:{Origin:app.url,'Content-Type':'application/json'},body:JSON.stringify(body)});return {status:response.status,value:await response.json()};}

test('an exact reminder opens review and saves a literal one-time job without inference',{timeout:35000},async()=>{
 const app=await fixture({introductionStatus:'skipped'});let live;
 try{
  live=await events(app);
  const initial=await live.until(s=>s.state?.primary);const context=initial.context;
  const text='Remind me tomorrow at 7:20 PM Asia/Singapore to water the basil. Ask me before saving.';
  const send={op:'send',context,id:randomUUID(),text,files:[]};
  assert.equal((await action(app,send)).status,200);
  const pending=await live.until(s=>s.state?.approval?.scheduling);
  const review=pending.state.approval;
  assert.match(JSON.stringify(review.result.sections),/water the basil/);
  assert.match(JSON.stringify(review.result.sections),/19:20|7:20 PM/);
  assert.doesNotMatch(JSON.stringify(review.result.sections),/tokens|Execution:|work steps/);
  assert.equal(pending.scheduled?.entries?.length||0,0);
  assert.equal((await action(app,{op:'approve',context,id:review.id,approved:true,permission_choice:'once'})).status,200);
  const saved=await live.until(s=>!s.state?.running&&s.scheduled?.entries?.length===1);
  assert.ok(saved.state.messages.some(m=>m.text?.includes('Reminder saved for')));
  assert.equal(saved.scheduled.entries[0].kind,'once');
  const stateRoot=join(dirname(dirname(dirname(app.draftFile))),'state','bag-of-noids');
  const id=saved.scheduled.entries[0].id;
  const record=JSON.parse(await readFile(join(stateRoot,'jobs','definitions',id+'.json'),'utf8'));
  assert.equal(record.reminder,true);
  assert.equal(record.objective,'water the basil');
  assert.equal(record.timezone,'Asia/Singapore');
  assert.match(record.run_at,/T19:20:00\+08:00$/);
  assert.equal((await action(app,send)).status,200);
  assert.equal(app.payloads.length,0);
 }finally{live?.close();await app.close();}
});

for(const choice of ['once','always','deny'])test(`chat schedule ${choice} uses an inline exact-action review and retains permission scope`,{timeout:35000},async()=>{
 const app=await fixture({startInSide:true,schedulingTask:true});let live;
 try{
  live=await events(app);let state=await live.until(value=>value.connection==='connected');const context=state.context;
  const send=await action(app,{op:'send',context,id:randomUUID(),text:'Schedule a fixture garden reminder for one hour from now.',files:[]});assert.equal(send.status,200);
  state=await live.until(value=>value.state?.approval?.scheduling);const review=state.state.approval;
  assert.equal(review.result.title,'Schedule this?');assert.match(review.result.summary,/ · Once on/);assert.match(JSON.stringify(review.result.sections),/Once on/);assert.doesNotMatch(JSON.stringify(review.result.sections),/\bcron\b/);
  assert.equal((await action(app,{op:'approve',context,id:'stale',approved:true,permission_choice:'always'})).status,409);
  assert.equal((await action(app,{op:'approve',context,id:review.id,approved:true,permission_choice:'full'})).status,400);
  assert.equal((await action(app,{op:'approve',context,id:review.id,approved:choice!=='deny',...(choice==='deny'?{}:{permission_choice:choice})})).status,200);
  state=await live.until(value=>!value.state?.running&&!value.state?.needsApproval&&value.state?.messages?.some(message=>message.text?.includes('Fixture answer')));
  if(choice!=='deny')state=await live.until(value=>value.scheduled?.entries?.length===1);
  assert.equal(state.scheduled.entries.length,choice==='deny'?0:1);
  const root=dirname(dirname(dirname(app.draftFile))),path=join(root,'state','bag-of-noids','schedule-permissions','permissions.json');
  let permission;try{permission=JSON.parse(await readFile(path,'utf8'));}catch(error){assert.equal(error.code,'ENOENT');}
  assert.equal(permission?.always_allow===true,choice==='always');
  assert.equal((await action(app,{op:'navigate',context,route:'/permissions'})).status,200);
  state=await live.until(value=>value.state?.panel?.kind==='permissions');
  assert.equal(state.state.panel.rows.some(row=>row.label==='Ask before schedule changes'),choice==='always');
  if(choice==='always'){
   const index=state.state.panel.rows.findIndex(row=>row.label==='Ask before schedule changes');
   assert.equal((await action(app,{op:'frame',context,frame:{type:'panel',panel:{id:state.state.panel.id,action:'activate',row:index}}})).status,200);
   await live.until(value=>value.state?.panel?.notice?.includes('Scheduling permissions updated'));
   assert.equal(JSON.parse(await readFile(path,'utf8')).always_allow,false);
  }
 }finally{live?.close();await app.close();}
});


test('a signed event executes one reviewed background task with saved personal context', {timeout:60000}, async()=>{
 const preference='Present unresolved decisions first.';
 const app=await fixture({startInSide:true,schedulingTask:'event',startScheduler:true,memories:[preference],respond:(request)=>{
  const preparing=request.tools?.some(tool=>tool.function?.name==='bag_of_noids_app_update');
  const inspected=request.messages.some(item=>item.role==='tool'&&item.content.includes('"management_permission"'));
  if (!preparing || !inspected || request.messages.some(item=>item.role==='tool'&&item.content.includes('"setting":"schedule"'))) return;
  return {role:'assistant',tool_calls:[{id:'create-personal-schedule',type:'function',function:{
   name:'bag_of_noids_app_update',arguments:JSON.stringify({setting:'schedule',value:{action:'create',title:'Fixture issue review',
    prompt:'Review the received item.',personal_context:true,trigger:{types:['issue'],match:{repository:'fixture'}}}})
  }}]};
 }});let live;
 try{
  live=await events(app);let state=await live.until(v=>v.connection==='connected');const context=state.context;
  assert.equal((await action(app,{op:'send',context,id:randomUUID(),text:'Create a background task for fixture issue events and use my saved preferences.',files:[]})).status,200);
  state=await live.until(v=>v.state?.approval?.scheduling);const approval=state.state.approval;
  assert.match(JSON.stringify(approval.result.sections),/Personal context/);
  assert.equal((await action(app,{op:'approve',context,id:approval.id,approved:true,permission_choice:'once'})).status,200);
  state=await live.until(v=>!v.state?.running&&v.scheduled?.entries?.some(t=>t.kind==='event'));
  const id=state.scheduled.entries.find(t=>t.kind==='event').id;
  const reviewed=await action(app,{op:'event-hooks',context,id,action:'review'});assert.equal(reviewed.status,200);
  const enabled=await action(app,{op:'event-hooks',context,id,action:'enable',review:reviewed.value.review});assert.equal(enabled.status,200);
  const key=enabled.value.key,path=enabled.value.path;
  assert.ok(!JSON.stringify(state).includes(key));
  const raw=JSON.stringify({type:'issue',data:{repository:'fixture',title:'Check the evidence'}}),timestamp=String(Math.floor(Date.now()/1000)),delivery=randomUUID();
  const signature=createHmac('sha256',key).update(timestamp+'.'+delivery+'.'+raw).digest('hex');
  const headers={'Content-Type':'application/json','X-HCB-Timestamp':timestamp,'X-HCB-Event-ID':delivery,'X-HCB-Signature':signature};
  let response=await fetch(app.url+path,{method:'POST',headers:{...headers,'X-HCB-Signature':'f'.repeat(64)},body:raw});assert.equal(response.status,409);
  response=await fetch(app.url+path,{method:'POST',headers,body:raw});assert.equal(response.status,202);assert.equal((await response.json()).queued,true);
  response=await fetch(app.url+path,{method:'POST',headers,body:raw});assert.equal(response.status,202);assert.equal((await response.json()).duplicate,true);
  state=await live.until(v=>v.scheduled?.entries?.some(t=>t.id===id&&t.last_success));
  assert.ok(!JSON.stringify(state).includes(key));
  assert.ok(app.payloads.some(p=>JSON.stringify(p.messages).includes('Authenticated event delivery metadata')&&JSON.stringify(p.messages).includes(preference)));
 }finally{live?.close();await app.close()}
});
