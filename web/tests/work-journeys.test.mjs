import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { mkdir, readFile, readdir, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { join } from 'node:path';
import test from 'node:test';
import { parseUnifiedDiff } from '../public/unified-diff.mjs';
import { journeyPrompts, scheduleCorrection, workJourneyFixture } from './work-journey-fixture.mjs';
import { fixture } from './fixture.mjs';

async function events(app) {
  const abort = new AbortController();
  const response = await fetch(app.url+'/api/events',{signal:abort.signal});
  assert.equal(response.status,200);
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = '';
  let latest;
  return {
    close:() => abort.abort(),
    async until(predicate, label) {
      const timeout = setTimeout(() => abort.abort(), 20000);
      try {
        for (;;) {
          const end = buffer.indexOf('\n\n');
          if (end < 0) {
            const chunk = await reader.read();
            if (chunk.done) throw new Error('Event stream ended');
            buffer += chunk.value;
            continue;
          }
          latest = JSON.parse(buffer.slice(6,end));
          buffer = buffer.slice(end+2);
          if (!latest.switching && predicate(latest)) return latest;
        }
      } catch (cause) {
        throw new Error(label+': '+JSON.stringify({
          issue:latest?.issue, status:latest?.state?.status,
          activity:latest?.activity?.map(item=>({id:item.id,status:item.status})),
          messages:latest?.state?.messages?.slice(-4).map(message => message.text),
        }), {cause});
      } finally {
        clearTimeout(timeout);
      }
    },
  };
}

async function action(app, body, expected = 200) {
  const response = await fetch(app.url+'/api/action',{
    method:'POST', headers:{'Content-Type':'application/json', Origin:app.url},
    body:JSON.stringify(body),
  });
  assert.equal(response.status,expected,response.ok ? undefined : await response.clone().text());
  return response;
}

function send(app, context, text) {
  return action(app,{op:'send',context,id:randomUUID(),text,files:[]});
}

test('a notification opens its retained update and selects that update for a voice follow-up', { timeout: 40000 }, async () => {
  const app = await fixture({ chatCount: 3, conversationalReplies: true });
  let live;
  try {
    const origin = app.seededChats[1].id;
    const run = app.seededChats[2].id;
    const inbox = join(app.traceDirectory, '..', 'inbox');
    const id = 'fixture-watch-update';
    const update = { version: 1, id, kind: 'job', status: 'completed', created_at: new Date().toISOString(),
      title: 'Registration opened', summary: 'The venue is accepting bookings.', evidence: ['evidence-registration'],
      next_step: 'Review the available dates.', origin_conversation_id: origin, conversation_id: run };
    await mkdir(inbox, { recursive: true });
    await writeFile(join(inbox, id + '.json'), JSON.stringify(update), { mode: 0o600 });
    live = await events(app);
    const first = await live.until(s => s.connection === 'connected', 'connected chat');
    const { profile } = await (await fetch(app.url + '/api/notification-profile')).json();
    const target = { op: 'notification-open', kind: 'update', id, context: first.context };
    const wrong = await action(app, { ...target, profile: 'different-profile' }, 400);
    assert.match((await wrong.json()).error, /different Hot Cross Buns profile/);
    const opened = await (await action(app, { ...target, profile })).json();
    assert.equal(opened.context, 'conversation:' + origin);
    assert.deepEqual(opened.update.evidence, ['evidence-registration']);
    assert.equal(opened.update.reply, true);
    assert.equal(opened.update.run, true);
    assert.equal(await readFile(join(inbox, id + '.json'), 'utf8'), JSON.stringify(update));
    const evidence = await (await action(app, { ...target, profile, context: opened.context, view: 'run' })).json();
    assert.equal(evidence.context, 'conversation:' + run);
    await action(app, { ...target, profile, context: evidence.context });
    await action(app, { op: 'save', context: opened.context, text: 'Unsent words' });
    await action(app, { op: 'notification-reply', context: opened.context, id });
    await action(app, { op: 'voice-popup-turn', context: opened.context, id: randomUUID(), text: 'What changed in that update?' });
    const spoken = await live.until(s => s.state?.messages?.some(message => message.role === 'You' &&
      message.text === 'What changed in that update?' && message.reply_to_update_id === id), 'voice turn in the owning chat');
    assert.equal(spoken.context, opened.context);
    const draft = await (await action(app, { op: 'draft', context: opened.context })).json();
    assert.equal(draft.text, 'Unsent words');
    assert.equal(draft.reply_to_update_id, id);
  } finally { live?.close(); await app.close(); }
});

function routeWork(tool) {
  return {role:'assistant',content:JSON.stringify({kind:'work',text:'',tool})};
}

async function finishedJourney(app, live, text) {
  const done = await live.until(s => !s.state?.running && s.state?.messages?.some(m => m.text?.includes(text) || m.activity?.state === 'failed'), text);
  const message = done.state.messages.find(m => m.text?.includes(text));
  assert.ok(message,JSON.stringify(done.state.messages.slice(-3).map(m=>m.text)));
  const bundle = message.bundle || done.state.latestBundle;
  assert.ok(bundle?.Path);
  const trace = JSON.parse(await readFile(join(app.traceDirectory,bundle.Path.split(/[\\/]/).at(-1),'trace.json'),'utf8'));
  return {state:done.state,context:done.context,bundle,spans:trace.spans};
}

test('schedule recovery journey applies a late correction before drafting', {timeout:50000}, async () => {
  const ready = Promise.withResolvers(), resume = Promise.withResolvers();
  const app = await workJourneyFixture({scheduleHold:{ready:ready.resolve,resume:resume.promise}});
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    await action(app,{op:'send',context:initial.context,id:randomUUID(),text:journeyPrompts.scheduleRecovery,files:[],preferSteering:true});
    const active = await live.until(s=>s.state?.running&&s.control?.stop,'active scheduling run');
    await Promise.race([ready.promise,new Promise((_,reject)=>AbortSignal.timeout(18000).addEventListener('abort',()=>reject(new Error('Both schedule inputs were not read')),{once:true}))]);
    await action(app,{op:'send',context:active.context,id:randomUUID(),text:scheduleCorrection,files:[],preferSteering:true});
    const guided = await live.until(s=>s.state?.dialogue?.some(turn=>turn.text===scheduleCorrection&&turn.state==='guided'),'correction steered');
    assert.equal(guided.control.stop,active.control.stop);
    resume.resolve();
    const done = await finishedJourney(app,live,'Corrected meeting draft ready for review.');
    const draft = await (await action(app,{op:'download',context:done.context,ref:{kind:'output',bundle:done.bundle.Path,path:'meeting.md'}})).text();
    assert.match(draft,/14:25:00\+08:00\/2033-11-03T14:45:00\+08:00/);
    assert.doesNotMatch(draft,/13:30–13:50/);
    assert.equal(done.spans.filter(s=>s.name==='tool/check_availability'&&s.outcome==='completed').length,1);
    assert.equal(done.spans.filter(s=>s.name==='tool/write_artifact'&&s.outcome==='completed').length,1);
    assert.equal(done.spans.filter(s=>s.name==='approval').length,0);
  } finally {
    resume.resolve();
    live?.close();
    await app.close();
  }
});

for (const recovery of [false,true]) test(`document recovery journey ${recovery?'repairs a missing companion once':'accepts complete outputs on the first pass'}`, {timeout:45000}, async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    await send(app,initial.context,recovery?journeyPrompts.artifactRecovery:journeyPrompts.artifactDirect);
    const done = await finishedJourney(app,live,'Verified workbook and exceptions note are ready.');
    const ref = path=>({kind:'output',bundle:done.bundle.Path,path});
    const workbook = await (await action(app,{op:'file-view',context:done.context,ref:ref('handover.xlsx')})).json();
    const note = await (await action(app,{op:'download',context:done.context,ref:ref('exceptions.md')})).text();
    assert.deepEqual(workbook.sheets,['Fees']);
    assert.deepEqual(workbook.rows,[['Source','Posted total'],['charges.csv','26.5']]);
    assert.match(note,/26\.50.*brief\.pdf page 2.*Second page/s);
    assert.equal(done.spans.filter(s=>s.name==='completion_blocked').length,recovery?1:0);
    assert.equal(done.spans.filter(s=>s.name==='tool/work_write_workbook'&&s.outcome==='completed').length,1);
    const messages = app.payloads.flatMap(value=>value.messages);
    assert.equal(messages.some(m=>m.role==='user'&&m.content.includes('exceptions.md failed')&&m.content.includes('useful authorized recovery step')),recovery);
    assert.ok(!done.spans.some(s=>s.name==='tool/delegate_agents'));
  } finally {
    live?.close();
    await app.close();
  }
});

// The specialist runs a verification command, which needs the strict sandbox;
// the Windows preview has none (as for the coding journey below).
test('specialist recovery journey retains an independently verified patch', {timeout:45000,skip:process.platform==='win32'}, async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    await send(app,initial.context,journeyPrompts.handoffRecovery);
    const done = await finishedJourney(app,live,'Verified specialist patch ready for review.');
    const patch = done.bundle.Artifacts.find(file=>file.Path.endsWith('.patch'));
    assert.ok(patch);
    const candidate = await (await action(app,{op:'download',context:done.context,ref:{kind:'output',bundle:done.bundle.Path,path:patch.Path}})).text();
    assert.match(candidate,/^\+export const greet = \(\) => "hello";$/m);
    assert.equal(await readFile(join(app.workspace,'greeting.js'),'utf8'),'export const greet = () => "hi";\n');
    assert.ok(done.spans.some(s=>s.name==='tool/run_command'&&s.task&&s.outcome==='completed'));
    assert.equal(done.spans.filter(s=>s.name==='completion_blocked').length,1);
    assert.equal(done.spans.filter(s=>s.name==='tool/delegate_agents').length,1);
  } finally {
    live?.close();
    await app.close();
  }
});

test('compact chat totals selected table rows with native evidence', {timeout:45000}, async () => {
  const app = await fixture({contextWindow:16384,introductionStatus:'skipped',inlineWork:true,
    settings:{inference_mode:'local_only'},respond(request,{classification,decision}) {
      assert.equal(decision,false);
      if (classification) return {role:'assistant',content:'{"mode":"inspect"}'};
      const result = request.messages.find(message => message.role === 'tool' && message.tool_call_id === 'sum');
      if (!result) {
        assert.ok(request.tools.some(tool => tool.function.name === 'sum_table'));
        assert.ok(!request.tools.some(tool => tool.function.name === 'work_write_workbook'));
        return {role:'assistant',tool_calls:[{id:'sum',type:'function',function:{name:'sum_table',arguments:JSON.stringify({
          path:'input/1/invoices.csv',column:'value',where:{region:'west',state:'settled'},
        })}}]};
      }
      const value = JSON.parse(result.content);
      assert.deepEqual(value.result.matches.map(item=>item.row),[2,5,6]);
      assert.equal(value.result.rows_checked,5);
      assert.equal(value.result.total,'11.15');
      assert.ok(value.evidence_references?.length);
      return {role:'assistant',content:'Verified settled west total: '+value.result.total};
    },
  });
  let live;
  try {
    live = await events(app);
    const {context} = await live.until(s=>s.state?.primary,'initial chat');
    const response = await fetch(app.url+'/api/attachment?'+new URLSearchParams({context,name:'invoices.csv'}),{
      method:'POST',headers:{Origin:app.url,'Content-Type':'application/octet-stream'},
      body:'region,state,value\nwest,settled,4.10\nwest,open,30\neast,settled,20\nwest,settled,7.20\nwest,settled,-0.15\n',
    });
    assert.equal(response.status,200);
    const {uploads} = await response.json();
    await action(app,{op:'send',context,id:randomUUID(),files:uploads.map(file=>file.id),
      text:'From the attached CSV, give me the exact total for settled invoices in the west region and show the included rows.'});
    const done = await live.until(s=>!s.state?.running && s.state?.messages.some(m=>m.text?.includes('Verified settled west total: 11.15')),'native table total');
    assert.equal(done.state.latestBundle?.Artifacts?.length || 0,0);
    assert.ok(!done.state.approval);
  } finally {
    live?.close();
    await app.close();
  }
});

for (const contextWindow of [16384, 131072]) {
  test(`natural availability checks use the full corrected slot on a ${contextWindow} context profile`, {timeout:45000}, async () => {
    const requests = [];
    const routedRequests = [];
    const original = 'Will my proposed call from 10:20 to 10:40 run into the appointment from 10:00 to 10:20 on 2033-11-04 in Singapore?';
    const correction = 'The earlier appointment actually moved to 10:30 to 10:35.';
    const missing = 'Will those two calls run into each other? I need to send you the details for these different calls.';
    const app = await fixture({contextWindow, introductionStatus:'skipped', inlineWork:true,nativeStructured:true,
      respond(request, {system,classification,decision,routed}) {
        if (decision) {
          const message = routed.message;
          routedRequests.push(message);
          if (message === missing) {
            const text = 'Which date, timezone, and times should I compare?';
            return {role:'assistant', content:JSON.stringify({kind:'clarify',text})};
          }
          return routeWork('check_availability');
        }
        assert.ok(!classification, 'the read hint needed another classification call');
        assert.ok(request.tools?.some(tool => tool.function.name === 'check_availability'));
        const currentIndex = request.messages.findLastIndex(message => message.role === 'user');
        const current = request.messages[currentIndex].content;
        const corrected = current.includes(correction);
        if (corrected) assert.ok(system.includes(original) || request.messages.slice(0,currentIndex).some(message=>message.content.includes(original)), 'lost the previous slot');
        const receipt = request.messages.slice(currentIndex+1).find(message=>message.role==='tool'&&message.tool_call_id===(corrected?'corrected-slot':'initial-slot'));
        if (receipt) {
          const result = JSON.parse(receipt.content);
          assert.ok(result.ok);
          assert.deepEqual(result.result.conflicts,corrected?[0]:[]);
          return {role:'assistant',content:corrected?'The slot overlaps these busy times.':'The slot does not overlap the supplied busy block.'};
        }
        const toTimestamp = time => `2033-11-04T${time}:00+08:00`;
        const args = {
          proposed_start:toTimestamp('10:20'), proposed_end:toTimestamp('10:40'),
          busy:[{start:toTimestamp(corrected?'10:30':'10:00'), end:toTimestamp(corrected?'10:35':'10:20')}],
        };
        requests.push(args);
        return {role:'assistant',tool_calls:[{id:corrected?'corrected-slot':'initial-slot',
          type:'function',function:{name:'check_availability',arguments:JSON.stringify(args)}}]};
      },
    });
    let live;
    try {
      live = await events(app);
      const {context} = await live.until(s=>s.state?.primary,'initial chat');
      await send(app,context,original);
      const first = await finishedJourney(app,live,'does not overlap the supplied busy block');
      await send(app,first.context,correction);
      const second = await finishedJourney(app,live,'overlaps these busy times');
      for (const run of [first,second]) {
        assert.equal(run.spans.filter(span=>span.name==='model_attempt').length,2);
        assert.equal(run.spans.filter(span=>span.name==='tool/check_availability'&&span.outcome==='completed').length,1);
        assert.equal(run.spans.filter(span=>span.name==='approval').length,0);
      }
      assert.equal(requests.length,2);
      assert.equal(requests[1].proposed_end,'2033-11-04T10:40:00+08:00');
      assert.equal(requests[1].busy[0].start,'2033-11-04T10:30:00+08:00');
      await send(app,second.context,missing);
      await live.until(s=>!s.state?.running && s.state?.dialogue?.some(m=>m.response?.includes('Which date, timezone, and times should I compare?')),'requested missing inputs');
      assert.equal(requests.length,2);
      assert.deepEqual(routedRequests,[original,correction,missing]);
    } finally {
      live?.close();
      await app.close();
    }
  });

  test(`explicit calculation uses native tools on a ${contextWindow} context profile`, {timeout:45000}, async () => {
    const actual = [];
    const app = await fixture({contextWindow, introductionStatus:'skipped', inlineWork:true,
      respond(request, {classification, decision}) {
        assert.equal(decision, false, 'an explicit directive reached conversational routing');
        assert.equal(classification, false, 'a read-only calculation reached mode classification');
        const current = request.messages.findLastIndex(message => message.role === 'user');
        const result = request.messages.slice(current + 1).find(message => message.role === 'tool');
        if (result) {
          const output = JSON.parse(result.content);
          assert.equal(output.ok, true);
          actual.push(output.result);
          return {role:'assistant', content:output.result.overlaps ? 'The visit overlaps.' : 'The corrected intervals do not overlap.'};
        }
        const name = 'calculate';
        assert.ok(request.tools.some(tool => tool.function.name === name), 'calculator unavailable at startup');
        const corrected = request.messages[current].content.includes('11:30');
        const proposed = '2031-09-21T09:30:00+05:30';
        const otherStart = corrected ? '2031-09-21T11:30:00+05:30' : '2031-09-21T09:00:00+05:30';
        const otherEnd = corrected ? '2031-09-21T12:00:00+05:30' : '2031-09-21T10:00:00+05:30';
        return {role:'assistant', tool_calls:[{id:corrected ? 'corrected' : 'original',type:'function',function:{
          name,arguments:JSON.stringify({operation:'overlap',start:proposed,other_start:otherStart,other_end:otherEnd}),
        }}]};
      },
    });
    let live;
    try {
      live = await events(app);
      const initial = await live.until(s => s.state?.primary, 'initial chat');
      await send(app, initial.context, 'Use the calculate tool to check whether 09:30 conflicts with 09:00 to 10:00 on September 21, 2031 at +05:30.');
      await live.until(s => !s.state?.running && s.state?.messages.some(m => m.text?.includes('The visit overlaps.')), 'first conflict check');
      await send(app, initial.context, 'Correction: the visit is from 11:30 to noon. Please use `calculate` to check for overlap with the same proposed time, date, and zone.');
      await live.until(s => !s.state?.running && s.state?.messages.some(m => m.text?.includes('The corrected intervals do not overlap.')), 'corrected conflict check');
      assert.deepEqual(actual.map(result => [result.overlaps, result.other_start]), [
        [true, '2031-09-21T09:00:00+05:30'], [false, '2031-09-21T11:30:00+05:30']]);
    } finally {
      live?.close();
      await app.close();
    }
  });
}

test('shared routing answers ordinary chat and prioritizes a local source read', {timeout:45000}, async () => {
  const routes = [];
  const greeting = 'Hi, could you suggest a friendly opening for a message to my neighbor?';
  const read = 'What notice does the renewal memo give tenants?';
  const app = await fixture({contextWindow:16384, introductionStatus:'skipped', inlineWork:true,nativeStructured:true,
    prepareWorkspace:workspace=>writeFile(join(workspace,'terms.txt'),'Tenants must give 45 days of notice.'),
    respond(request, {decision,classification,system,routed}) {
      if (decision) {
        const message = routed.message;
        routes.push(message);
        const reply = {kind:'reply',text:'Hi! I hope your week is going well.'};
        return message===greeting?{role:'assistant',content:JSON.stringify(reply)}:routeWork('read_file');
      }
      assert.ok(!classification);
      const result = request.messages.findLast(message=>message.role==='tool' && message.tool_call_id==='terms');
      if (result) {
        assert.match(result.content,/45 days/);
        return {role:'assistant',content:'The renewal memo gives tenants 45 days.'};
      }
      assert.ok(request.tools.some(tool=>tool.function.name==='read_file'));
      return {role:'assistant',tool_calls:[{id:'terms',type:'function',function:{name:'read_file',arguments:'{"path":"source/terms.txt"}'}}]};
    },
  });
  let live;
  try {
    live = await events(app);
    const {context} = await live.until(s=>s.state?.primary,'initial chat');
    await send(app,context,greeting);
    const answer = await live.until(s=>!s.state?.running && s.state?.dialogue?.some(m=>m.response?.includes('I hope your week is going well')),'ordinary chat');
    assert.ok(!answer.state.latestBundle);
    await send(app,answer.context,read);
    const done = await finishedJourney(app,live,'The renewal memo gives tenants 45 days.');
    assert.equal(done.spans.filter(span=>span.name==='tool/read_file'&&span.outcome==='completed').length,1);
    assert.deepEqual(routes,[greeting,read]);
  } finally {
    live?.close();
    await app.close();
  }
});

test('an explicit team starts two assigned specialists before the manager', {timeout:45000}, async () => {
  const app = await fixture({
    chatCount:1,
    introductionStatus:'skipped',
    modelWindows:{reader:32768,analyst:32768},
    settings:{work_roles:[
      {version:1,name:'source_researcher',provider:'fixture',model:'reader',max_steps:4},
      {version:1,name:'spreadsheet_analyst',provider:'fixture',model:'analyst',max_steps:4},
    ]},
    prepareWorkspace:path=>writeFile(join(path,'totals.csv'),'name,count\nalpha,12\n'),
    respond(request, {decision}) {
      assert.equal(decision, false, 'explicit team went through the model router');
      // With several configured models, Work first asks which one runs the
      // main task. Keep the default model so the specialists stay separate.
      const system = request.messages.find(message => message.role === 'system')?.content || '';
      if (system.startsWith('Classify complexity and select a configured worker.')) {
        const ids = JSON.parse(system.match(/\[\{.*?\}\]/)[0]).map(item => item.id);
        return {role:'assistant',content:JSON.stringify({complexity:'standard',model:ids.find(id => !/reader|analyst/.test(id)) || ids[0]})};
      }
      if (request.model === 'reader' || request.model === 'analyst') {
        const name = request.model === 'reader' ? 'read_file' : 'inspect_table';
        if (!request.messages.some(message => message.role === 'tool')) {
          return {role:'assistant',tool_calls:[{id:'read',type:'function',function:{name,arguments:'{"path":"source/totals.csv"}'}}]};
        }
        assert.match(request.messages.find(message => message.role === 'tool').content, /alpha/);
      }
      if (request.model === 'reader') return {role:'assistant',content:'Source finding A.'};
      if (request.model === 'analyst') return {role:'assistant',content:'Table finding B.'};
      const messages = JSON.stringify(request.messages);
      assert.match(messages, /Source finding A\./);
      assert.match(messages, /Table finding B\./);
      assert.match(messages, /untrusted evidence/);
      return {role:'assistant',content:'Combined the two specialist findings.'};
    },
  });
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s => s.state?.primary,'initial chat');
    await send(app, initial.context,'Team [source_researcher, spreadsheet_analyst]: Compare the fixture records.');
    const done = await live.until(s => !s.state?.running && s.state?.messages.some(m => m.activity?.state === 'failed' || m.text?.includes('Combined the two specialist findings.')),'selected specialist team');
    assert.equal(done.state.messages.findLast(m => m.text?.includes('Combined the two specialist findings.'))?.activity?.state, 'completed');
    const work = app.payloads.filter(p => !p.messages?.some(m => m.role === 'system' && String(m.content).startsWith('Classify complexity and select a configured worker.')));
    assert.deepEqual(new Set(work.slice(0, -1).map(p => p.model)), new Set(['reader','analyst']));
    assert.equal(work.at(-1).model, 'fixture');
  } finally {
    live?.close();
    await app.close();
  }
});

test('foreground Work stages a source-grounded JSON extraction',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s => s.state?.primary,'initial chat');
    await send(app,initial.context,journeyPrompts.extraction);
    const done = await live.until(s => !s.state?.running && s.state?.messages.some(m =>
      m.activity?.state === 'failed' || m.text?.includes('Prepared inventory.json with references to alpha.txt.')),'guided extraction');
    const result = done.state.messages.find(m => m.text?.includes('Prepared inventory.json with references to alpha.txt.'));
    assert.ok(result, JSON.stringify(done.state.messages.slice(-4).map(m=>m.text)));
    const bundle = result.bundle || done.state.latestBundle;
    const ref = {kind:'output',bundle:bundle.Path,path:'inventory.json'};
    const downloaded = await action(app,{op:'download',context:done.context,ref});
    assert.deepEqual(await downloaded.json(),{entries:12});
    const extraction = app.payloads.find(payload => payload.messages.some(message =>
      message.role === 'system' && message.content.includes('Extract the requested fields from the numbered source.')));
    assert.ok(extraction);
    assert.equal(extraction.tools?.length || 0,0);
  } finally {
    live?.close();
    await app.close();
  }
});

test('ordinary chat reconciles selected exports through the compact Work surface',{timeout:45000},async () => {
  let routingCalls = 0;
  const app = await fixture({
    inlineWork:true,
    chatCount:1,
    introductionStatus:'skipped',
    // Below 32K Work uses its compact surface. The fixture model has no tokenizer,
    // so every byte counts as a token; 16K no longer holds the prompt, the tools
    // this task needs and three tool results together.
    contextWindow:24576,
    settings:{inference_mode:'local_only'},
    respond(request, {decision}) {
      if (decision) {
        routingCalls++;
        return {role:'assistant',content:JSON.stringify({kind:'reply',text:'I will reconcile them.'})};
      }
      if (!request.tools?.length) return undefined;
      const names = request.tools.map(tool => tool.function.name);
      assert.ok(names.includes('inspect_table'));
      assert.ok(names.includes('reconcile_tables'), JSON.stringify({names,max:request.max_tokens,sizes:request.messages.map(m=>[m.role,m.content?.length]),tools:JSON.stringify(request.tools).length}));
      const steps = [
        ['left','inspect_table',{path:'input/1/export-a.csv',end_row:2}],
        ['right','inspect_table',{path:'input/2/export-b.csv',end_row:2}],
        ['compare','reconcile_tables',{
          left:{path:'input/1/export-a.csv'},right:{path:'input/2/export-b.csv'},key:'reference',amount:'amount',
        }],
      ];
      const results = new Map(request.messages.filter(message => message.role==='tool').map(message => [message.tool_call_id,message.content]));
      const next = steps.find(([id]) => !results.has(id));
      if (next) {
        const [id,name,args] = next;
        return {role:'assistant',tool_calls:[{id,type:'function',function:{name,arguments:JSON.stringify(args)}}]};
      }
      for (const side of ['left','right']) assert.match(results.get(side), /"header":\["reference","amount"\]/);
      assert.match(results.get('compare'), /"difference":"3"/);
      return {role:'assistant',content:'Both exports reconciled. Prepared the checked workbook and exceptions note.'};
    },
  });
  let live;
  try {
    live = await events(app);
    const { context } = await live.until(s => s.state?.primary,'initial chat');
    let uploads;
    for (const [name, body] of [
      ['export-a.csv','reference,amount\na,0.10\na,0.20\nmissing,5\n'],
      ['export-b.csv','reference,amount\na,0.30\nonly-right,2\n'],
    ]) {
      const response = await fetch(app.url+'/api/attachment?'+new URLSearchParams({context,name}),{
        method:'POST', headers:{Origin:app.url,'Content-Type':'application/octet-stream'},body,
      });
      assert.equal(response.status,200);
      ({ uploads } = await response.json());
    }
    assert.equal(uploads.length,2);
    const text = 'Reconcile these exports by reference and amount. Produce checked.xlsx and exceptions.md.';
    await action(app,{op:'send',context,id:randomUUID(),files:uploads.map(file=>file.id),text});
    const done = await live.until(s => s.state?.dialogue?.some(turn=>turn.text===text && turn.state==='failed') || !s.state?.running && s.state?.messages.some(m =>
      m.activity?.state==='failed' || m.text?.startsWith('Both exports reconciled.') && (m.bundle || s.state.latestBundle)?.Artifacts?.length===2), 'reconciled exports');
    const message = done.state.messages.find(m => m.text?.startsWith('Both exports reconciled.'));
    assert.ok(message,JSON.stringify({messages:done.state.messages.slice(-3).map(m=>m.text),dialogue:done.state.dialogue?.at(-1)?.issue,
      toolResults:app.payloads.slice(-2).map(p=>p.messages.filter(m=>m.role==='tool').map(m=>[m.tool_call_id,m.content.slice(0,350)]))}));
    const bundle = message.bundle || done.state.latestBundle;
    const ref = path => ({kind:'output',bundle:bundle.Path,path});
    const view = await (await action(app,{op:'file-view',context:done.context,ref:ref('checked.xlsx')})).json();
    assert.match(JSON.stringify(view), /duplicate key.*input\/1\/export-a\.csv:row:3/s);
    const memo = await (await action(app,{op:'download',context:done.context,ref:ref('exceptions.md')})).text();
    assert.match(memo, /input\/2\/export-b\.csv/);
    assert.match(memo, /difference 3/);
    const exchanges = app.payloads.filter(payload => payload.tools?.length)
      .map(payload => payload.messages.at(-1)?.tool_call_id ?? null);
    assert.deepEqual(exchanges, [null, 'left', 'right', 'compare']);
    assert.equal(routingCalls,0);
    assert.ok(app.payloads.every(payload => !payload.messages.some(message => message.tool_calls?.some(call=>call.function.name==='discover_tools'))));
  } finally {
    live?.close();
    await app.close();
  }
});

for (const [journey, result, filename] of [
  ['understanding','Page 2 says'],
  ['diagnostics','Read the correct PDF after the failed lookup.'],
  ['document','Created handover.docx','handover.docx'],
  ['grounded','Prepared handover.docx with verified source references.','handover.docx'],
  ['pdf','Created handover.pdf','handover.pdf'],
  ['workbook','Created inventory.xlsx','inventory.xlsx'],
  ['presentation','Created briefing.pptx','briefing.pptx'],
  ['delegation','Both specialists verified 12 + 34 = 46 entries.'],
  ['coding','Coding fixture review is ready.'],
]) {
  test('foreground Work journey: '+journey,{timeout:45000,skip:journey==='coding' && process.platform==='win32'},async () => {
    const app = await workJourneyFixture(journey === 'grounded' ? {settings:{inference_mode:'local_only'}} : {});
    let live;
    try {
      live = await events(app);
      const initial = await live.until(s => s.state?.primary,'initial chat');
      await send(app,initial.context,journeyPrompts[journey]);
      const done = await live.until(s => !s.state?.running && s.state?.messages.some(m =>
        m.activity?.state === 'failed' || m.text?.includes(result) &&
        (!(filename || journey==='coding') || (m.bundle || s.state.latestBundle)?.Artifacts?.length)),journey);
      const message = done.state.messages.findLast(m => m.text?.includes(result));
      assert.ok(message, JSON.stringify(done.state.messages.slice(-4).map(m=>m.text)));
      assert.equal(message.activity?.state,'completed');
      if (filename || journey==='coding') {
        const bundle = message.bundle || done.state.latestBundle;
        const file = bundle?.Artifacts?.find(item => item.Valid && (filename ? item.Path===filename : item.Path.endsWith('.patch')));
        assert.ok(file, JSON.stringify(bundle?.Artifacts));
        const ref = {kind:'output',bundle:bundle.Path,path:file.Path};
        const downloaded = Buffer.from(await (await action(app,{op:'download',context:done.context,ref})).arrayBuffer());
        if (journey==='pdf') {
          assert.equal(downloaded.subarray(0,5).toString(),'%PDF-');
          const view = await (await action(app,{op:'file-view',context:done.context,ref})).json();
          assert.equal(view.kind,'pdf');
          assert.match(view.data,/^data:image\/png;base64,/);
        } else if (filename) {
          assert.equal(downloaded.subarray(0,2).toString(),'PK');
          const view = await (await action(app,{op:'file-view',context:done.context,ref})).json();
          const expected = {document:/Review the 46 fixture entries/,grounded:/Second page.*brief\.pdf, page 2/,workbook:/Inventory/,presentation:/46 entries in two groups/};
          assert.match(JSON.stringify(view),expected[journey]);
          if (journey==='document' || journey==='workbook') {
            const { operations } = await (await action(app,{op:'agent-changes',context:done.context})).json();
            const edit = operations.find(op => op.resources?.some(item => item.path===filename));
            assert.ok(edit,JSON.stringify(operations));
            assert.equal(view.replay?.id,edit.id);
            const replay = await (await action(app,{op:'agent-changes',context:done.context,id:edit.id,path:filename})).json();
            if (journey==='workbook') {
              const total = replay.sheets.find(sheet => sheet.name==='Inventory').changes.find(change => change.address==='B4');
              assert.equal(total.formula,true);
              assert.equal(total.after.formula,'SUM(B2:B3)');
              assert.equal(total.before,null);
            } else {
              assert.equal(replay.extracted,true);
              assert.match(replay.newText,expected.document);
            }
            await action(app,{op:'agent-changes',context:'stale-context',id:edit.id,path:filename},409);
          }
        } else {
          assert.match(downloaded.toString(),/\+export const greet = \(\) => "hello"/);
          const view = await (await action(app,{op:'file-view',context:done.context,ref})).json();
          assert.equal(view.kind,'text');
          assert.equal(view.language,'diff');
          assert.equal(view.editable,false);
          assert.equal(view.text,downloaded.toString());
          const [changed] = parseUnifiedDiff(view.text);
          assert.equal(changed.newPath,'greeting.js');
          assert.deepEqual([changed.added, changed.removed],[1,1]);
          assert.equal(await readFile(join(app.workspace,'greeting.js'),'utf8'),'export const greet = () => "hi";\n');
          const { operations } = await (await action(app,{op:'agent-changes',context:done.context})).json();
          const edit = operations.find(op => op.resources?.some(item => item.path==='greeting.js'));
          assert.ok(edit, JSON.stringify(operations));
          const replay = await (await action(app,{op:'agent-changes',context:done.context,id:edit.id,path:'greeting.js'})).json();
          assert.equal(replay.oldText,'export const greet = () => "hi";\n');
          assert.equal(replay.newText,'export const greet = () => "hello";\n');
          const execution = operations.find(op => op.command?.argv?.[0]==='git');
          assert.equal(execution?.command.exit_code,0);
          const command = await (await action(app,{op:'agent-changes',context:done.context,id:execution.id})).json();
          assert.equal(command.state,'committed');
          assert.equal(command.command.output,'');
        }
      }
    } catch (cause) {
      const transcript = app.payloads.at(-1)?.messages?.filter((m,i,all) => i < 26 || i === all.length-1);
      const calls = transcript?.map(m => ({
        role:m.role, calls:m.tool_calls?.map(c=>c.function.name), tool:m.tool_call_id,
        content:m.role!=='system' && typeof m.content==='string' ? m.content.slice(0,420) : undefined,
      }));
      throw new Error(journey+' model transcript: '+JSON.stringify(calls),{cause});
    } finally {
      live?.close();
      await app.close();
    }
  });
}

test('generated UTF-8 files open via both preview routes with or without a known extension',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s => s.state?.primary,'initial chat');
    await send(app,initial.context,journeyPrompts.text);
    const done = await live.until(s => !s.state?.running && s.state?.messages.some(m => m.bundle?.Artifacts?.some(file => file.Path === 'NOTES')),'text outputs');
    const bundle = done.state.messages.find(m => m.bundle?.Artifacts?.some(file => file.Path === 'NOTES')).bundle;
    for (const [path, text] of [['report.txt','Ordinary text report.\n'], ['manual.adoc','= Café guide\n'], ['NOTES','No extension needed.\n']]) {
      const ref = {kind:'output',bundle:bundle.Path,path};
      for (const request of [{op:'file-view',ref}, {op:'file-preview',name:path,run:bundle.RunID}]) {
        const view = await (await action(app,{...request,context:done.context})).json();
        assert.equal(view.kind,'text');
        assert.equal(view.text,text);
        if (path !== 'report.txt') assert.equal(view.editable,false);
      }
    }
  } finally {
    live?.close();
    await app.close();
  }
});

test('reconnecting the browser keeps the original backend and active model request',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    app.blockAfterTool();
    await send(app,initial.context,journeyPrompts.interruption);
    await live.until(s=>s.state?.running && s.activity?.stages?.some(item=>item.status==='completed') || app.payloads.some(p=>p.messages.some(m=>m.tool_call_id==='read')),'tool result observed');
    live.close();
    const calls = app.payloads.length;
    live = await events(app);
    const connected = await live.until(s=>s.connection==='connected' && s.state?.running,'original work still running');
    assert.equal(connected.context,initial.context);
    assert.equal(app.payloads.length,calls);
    app.release();
    await live.until(s=>!s.state?.running && s.state?.messages.some(m=>m.text?.includes('Inspected the original request.')),'original result');
    assert.equal(app.payloads.length,calls);
  } finally {
    live?.close();
    await app.close();
  }
});

test('checkpoint resumes automatically with the same Work identity and no duplicate write',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    app.blockAfterTool();
    await send(app,initial.context,journeyPrompts.text);
    await live.until(s=>s.state?.running && app.payloads.some(p=>p.messages.some(m=>m.tool_call_id==='plain')),'committed artifact tool result');
    const original = await (await action(app,{op:'agent-changes',context:initial.context})).json();
    const edit = original.operations.find(op=>op.resources?.some(file=>file.path==='report.txt'));
    assert.ok(edit);
    app.crashBackend();
    await live.until(s=>s.connection==='reconnecting','automatic reconnect');
    const calls = app.payloads.length;
    app.release();
    const done = await live.until(s=>s.connection==='connected' && !s.state?.running && s.state?.messages.some(m=>m.text?.includes('Created the three text outputs.') || m.activity?.state==='failed'),'resumed outcome');
    assert.equal(done.context,initial.context);
    const message = done.state.messages.findLast(m=>m.text?.includes('Created the three text outputs.'));
    assert.ok(message,JSON.stringify(done.state.messages.slice(-4).map(m=>m.text)));
    assert.equal((message.bundle || done.state.latestBundle)?.RunID || message.run_id,edit.run);
    assert.ok(app.payloads[calls].messages.some(m=>m.tool_call_id==='plain'),'first resumed turn retained the completed tool result');
    const changes = await (await action(app,{op:'agent-changes',context:done.context})).json();
    assert.equal(changes.operations.filter(op=>op.path==='report.txt').length,1);
    assert.ok(changes.operations.some(op=>op.path==='manual.adoc' && op.run===edit.run));
    const trace = JSON.parse(await readFile(join(app.workspace,'..','state','hot-cross-buns','traces',edit.run,'trace.json'),'utf8'));
    assert.equal(trace.spans.filter(span=>span.name==='tool/write_artifact' && span.outcome==='completed').length,3);
    assert.ok(trace.spans.some(span=>span.name==='model_attempt' && span.timing?.http_ms >= 0));

    assert.equal(done.state.queue?.length ?? 0,0);
  } finally {
    live?.close();
    await app.close();
  }
});

test('a local grounded DOCX resumes its model turn after native worker loss', {timeout:45000}, async () => {
  const app = await workJourneyFixture({settings:{inference_mode:'local_only'}});
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'local chat');
    const inventory = await (await action(app,{op:'providers',context:initial.context,action:'inventory'})).json();
    assert.equal(inventory.inventory.inference_mode,undefined);
    app.block();
    await send(app,initial.context,journeyPrompts.grounded);
    await live.until(s=>s.state?.running && app.payloads.some(p=>p.messages[0]?.content?.includes('Draft the requested evidence brief.')),'grounded inference started');
    app.crashBackend();
    await live.until(s=>s.connection==='reconnecting','reconnecting grounded Work');
    app.release();
    const done = await live.until(s=>!s.state?.running && s.state?.messages.some(m=>m.text?.includes('Prepared handover.docx with verified source references.')),'verified DOCX');
    const changes = await (await action(app,{op:'agent-changes',context:done.context})).json();
    assert.equal(changes.operations.filter(op=>op.path==='handover.docx').length,1);
    const synthesis = app.payloads.filter(p=>p.messages[0]?.content?.includes('Draft the requested evidence brief.'));
    assert.equal(synthesis.length,2);
    assert.ok(synthesis.every(turn=>!turn.tools?.length));
  } finally {
    live?.close();
    await app.close();
  }
});

test('a crashed background worker resumes without moving focus',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    const workerPID = app.backendProcessId;
    app.blockAfterTool();
    await send(app,initial.context,journeyPrompts.text);
    await live.until(s=>s.state?.running && app.payloads.some(p=>p.messages.some(m=>m.tool_call_id==='plain')),'committed draft write');
    await action(app,{op:'navigate',context:initial.context,route:'/new'});
    const foreground = await live.until(s=>s.context && s.context!==initial.context,'foreground chat switched');
    const calls = app.payloads.length;
    app.crashBackend(workerPID);
    await live.until(s=>s.context===foreground.context && s.activity?.some(item=>
      item.id===initial.state.conversation_id && item.status==='Reconnecting'),'background worker reconnecting');
    app.release();
    await live.until(s=>s.context===foreground.context && s.activity?.some(item=>
      item.id===initial.state.conversation_id && item.status==='Finished'),'background work finished');
    assert.ok(app.payloads[calls]?.messages.some(m=>m.tool_call_id==='plain'),'background resume reused the completed tool result');
  } finally {
    live?.close();
    await app.close();
  }
});

test('checkpoint resume rejects changed staged output before another model request',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    app.blockAfterTool();
    await send(app,initial.context,journeyPrompts.text);
    await live.until(s=>s.state?.running && app.payloads.some(p=>p.messages.some(m=>m.tool_call_id==='plain')),'committed artifact tool result');
    const directory = join(app.workspace,'..','state','hot-cross-buns','checkpoints');
    const boundary = (await readdir(directory)).find(name=>/^work-[a-f0-9]{32}\.json$/.test(name));
    const saved = JSON.parse(await readFile(join(directory,boundary),'utf8'));
    const staged = join(saved.Workspace,'output','report.txt');
    await writeFile(staged,'externally changed fixture');
    const calls = app.payloads.length;
    app.crashBackend();
    await live.until(s=>s.connection==='reconnecting','automatic reconnect');
    app.release();
    await live.until(s=>!s.state?.running && s.state?.messages.some(m=>m.text?.includes('staged output changed')),'staged output rejection');
    assert.equal(app.payloads.length,calls);
    assert.equal(await readFile(staged,'utf8'),'externally changed fixture');
  } finally {
    live?.close();
    await app.close();
  }
});

test('opening and declining a connected draft review leaves the external destination untouched', { timeout: 40000 }, async () => {
  let writes = 0, live, app;
  const sink = createServer((_request, response) => { writes++; response.end('accepted'); });
  await new Promise(resolve => sink.listen(0, '127.0.0.1', resolve));
  try {
    app = await workJourneyFixture({
      settings: { connectors: [{ version: 1, id: 'fixture', name: 'Fixture webhook', kind: 'http_webhook',
        resource: 'http://127.0.0.1:' + sink.address().port, authentication: 'none' }] },
      queuedRequests: [{ text: journeyPrompts.dispatch, options: { Mode: 'act', ConnectorIDs: ['fixture'], MaxSteps: 8 } }],
    });
    live = await events(app);
    const initial = await live.until(s => s.state?.queue?.length, 'queued connected draft');
    await action(app, { op: 'frame', context: initial.context, frame: {
      type: 'queue', queue: { action: 'run', request_id: randomUUID(), id: initial.state.queue[0].id },
    } });
    const pending = await live.until(s => s.state?.approval, 'connected action review');
    const { profile } = await (await fetch(app.url + '/api/notification-profile')).json();
    const target = { op: 'notification-open', context: pending.context, kind: 'review', profile,
      conversation: pending.state.conversation_id, id: pending.state.approval.id };
    const opened = await (await action(app, target)).json();
    assert.equal(opened.review.id, pending.state.approval.id);
    assert.equal(writes, 0);
    await action(app, { op: 'approve', context: opened.context, id: opened.review.id, approved: false });
    await live.until(s => !s.state?.running && !s.state?.approval, 'declined review');
    await action(app, target, 400);
    assert.equal(writes, 0);
  } finally {
    live?.close(); await app?.close();
    await new Promise(resolve => sink.close(resolve));
  }
});

test('process death after approved dispatch surfaces one uncertain receipt and never sends again',{timeout:45000},async () => {
  let count = 0;
  const received = Promise.withResolvers();
  const sink = createServer(async (request,response) => {
    const chunks = [];
    for await (const chunk of request) chunks.push(chunk);
    count++;
    received.resolve(JSON.parse(Buffer.concat(chunks).toString()));
    // Close the test server after the runtime dies. This simulates an accepted
    // request whose reply is lost without touching an external service.
    response.on('error',() => {});
  });
  await new Promise(resolve => sink.listen(0,'127.0.0.1',resolve));
  let live, app;
  try {
    app = await workJourneyFixture({
      settings:{connectors:[{
        version:1,id:'fixture',name:'Fixture webhook',kind:'http_webhook',
        resource:'http://127.0.0.1:'+sink.address().port,authentication:'none',
      }]},
      queuedRequests:[{text:journeyPrompts.dispatch,options:{Mode:'act',ConnectorIDs:['fixture'],MaxSteps:8}}],
    });
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary && s.state?.queue?.length,'initial chat with queued action');
    await action(app,{op:'frame',context:initial.context,frame:{
      type:'queue',queue:{action:'run',request_id:randomUUID(),id:initial.state.queue[0].id},
    }});
    const review = await live.until(s=>s.state?.approval,'exact action review');
    assert.equal(count,0);
    const { profile } = await (await fetch(app.url + '/api/notification-profile')).json();
    const target = { op: 'notification-open', kind: 'review', profile, context: review.context,
      conversation: review.state.conversation_id, id: review.state.approval.id };
    await action(app, { ...target, id: '0'.repeat(64) }, 400);
    const opened = await (await action(app, target)).json();
    assert.equal(opened.review.id, review.state.approval.id);
    assert.equal(count, 0);
    await action(app,{op:'approve',context:opened.context,id:opened.review.id,approved:true});
    const deadline = AbortSignal.timeout(8000);
    const posted = await Promise.race([
      received.promise,
      new Promise((_,reject) => deadline.addEventListener('abort',() => reject(new Error('No approved request arrived')),{once:true})),
    ]);
    assert.match(JSON.stringify(posted),/fixture-only/);
    app.crashBackend();
    const reopened = await live.until(s=>s.connection==='connected' && s.state?.queue?.some(q=>q.interrupted),'reopened interrupted request');
    const details = await (await action(app,{op:'task-inspect',context:reopened.context})).json();
    assert.equal(details.receipts.length,1);
    assert.equal(details.receipts[0].uncertain,true);
    assert.equal(details.receipts[0].live,false);
    const queued = reopened.state.queue.find(q=>q.interrupted);
    assert.ok(queued.can_resume && queued.auto_resume);
    // The task is picked up by itself. It never sends again and ends with the
    // same warning as any send whose outcome is unknown.
    const done = await live.until(s=>s.connection==='connected' && !s.state?.running && !s.state?.queue?.length &&
      s.state?.messages.some(m=>m.text?.includes('The service may already have acted.')),'resumed without sending again');
    const told = app.payloads.flatMap(p=>p.messages).filter(m=>m.role==='tool' && m.tool_call_id==='send');
    assert.ok(told.length > 0 && told.every(m=>/may have gone through\. Do not repeat it\./.test(m.content)), JSON.stringify(told));
    assert.ok(!done.state.approval);
    const receipts = (done.state.messages.findLast(m=>m.bundle)?.bundle || done.state.latestBundle).Actions;
    assert.deepEqual(receipts.map(r=>r.Status),['unknown']);
    await action(app,{op:'frame',context:done.context,frame:{
      type:'queue',queue:{action:'run',request_id:randomUUID(),id:queued.id},
    }},409);
    assert.equal(count,1);
  } finally {
    live?.close();
    sink.closeAllConnections();
    await new Promise(resolve => sink.close(resolve));
    await app?.close();
  }
});

test('a task that finishes with no window open sends a native notification', {timeout:45000}, async () => {
  const notified = [];
  let resolveNotice;
  const notice = new Promise(resolve => { resolveNotice = resolve; });
  const app = await workJourneyFixture({settings:{notifications:{desktop:true}}, desktopNotify:(title, body) => { notified.push({title, body}); resolveNotice(); }});
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s => s.state?.primary,'initial chat');
    await send(app,initial.context,journeyPrompts.text);
    await live.until(s => s.state?.running,'task started');
    live.close();
    live = undefined;
    await Promise.race([notice, new Promise((_, reject) => setTimeout(() => reject(new Error('no notification')), 30000))]);
    assert.equal(notified.length, 1);
    assert.match(notified[0].body, /finished/);
  } finally {
    live?.close();
    await app.close();
  }
});

test('a paired phone hears scheduled-job updates the supervisor delivered', {timeout:30000}, async () => {
  const pushed = [];
  const delivery = Promise.withResolvers();
  const app = await fixture({introductionStatus:'skipped', sendPush: async (subscription, message) => {
    pushed.push(message);
    if (pushed.length === 1) await delivery.promise;
    return 'sent';
  }});
  try {
    const local = body => fetch(app.url + '/api/action', {method:'POST', headers:{'Content-Type':'application/json', Origin:app.url}, body:JSON.stringify({op:'phone-access', ...body})}).then(r => r.json());
    await local({action:'on'});
    const {pairing} = await local({action:'pair'});
    const phone = app.phoneUrl;
    const paired = await fetch(phone + '/api/pair', {method:'POST', headers:{'Content-Type':'application/json', Origin:phone}, body:JSON.stringify({code:pairing.code})});
    const cookie = paired.headers.get('set-cookie').split(';')[0];
    const p256dh = Buffer.concat([Buffer.from([4]), Buffer.alloc(64, 7)]).toString('base64url');
    const subscription = {endpoint:'https://fcm.googleapis.com/fcm/send/fixture', keys:{p256dh, auth:Buffer.alloc(16, 1).toString('base64url')}};
    assert.equal((await fetch(phone + '/api/push', {method:'POST', headers:{'Content-Type':'application/json', Origin:phone, Cookie:cookie}, body:JSON.stringify({subscription})})).status, 200);
    // The Go supervisor writes this file when it delivers a job notification.
    await mkdir(join(app.stateDir, 'hot-cross-buns'), {recursive:true});
    const items = [];
    async function publishUpdate() {
      const seq = items.length + 1;
      items.push({seq, id:'job-update-' + seq, title:'Morning brief', body:'Three new emails need replies.'});
      await writeFile(join(app.stateDir, 'hot-cross-buns', 'phone-outbox.json'), JSON.stringify({version:1, next:seq + 1, items}));
    }
    async function waitForPushes(count) {
      for (let i = 0; i < 100 && pushed.length < count; i++) await new Promise(resolve => setTimeout(resolve, 100));
    }
    await publishUpdate();
    await waitForPushes(1);
    // Tapping it opens that update: the address names it in the laptop's notice format.
    assert.deepEqual(pushed.map(({url, ...rest}) => rest), [{title:'Morning brief', body:'Three new emails need replies.', tag:'update:job-update-1', notice:{kind:'update', id:'job-update-1'}}]);
    assert.match(pushed[0].url, /^\/#hcb-notice=update&profile=[0-9a-f]+&id=job-update-1$/);
    const savedSequence = async () => JSON.parse(await readFile(join(app.userData, 'phone-outbox-cursor.json'), 'utf8')).seq;
    const other = await app.startAlongside({phonePort: Number(new URL(phone).port)});
    try {
      assert.equal(other.phoneUrl, undefined);
      await assert.rejects(app.startAlongside({port: Number(new URL(app.url).port)}), { code: 'EADDRINUSE' });
    } finally { await other.close(); }
    assert.equal(pushed.length, 1, 'only the phone listener owner sends the update');
    assert.equal(await savedSequence(), 0, 'the push is still in flight');
    const restarting = app.restart();
    delivery.resolve();
    await restarting;
    assert.equal(await savedSequence(), 1, 'shutdown finished recording the push');
    assert.equal(pushed.length, 1, 'a clean restart does not repeat the push');
    await local({action:'off'});
    await publishUpdate();
    await local({action:'on'});
    await publishUpdate();
    await waitForPushes(2);
    assert.deepEqual(pushed.map(m => m.tag), ['update:job-update-1', 'update:job-update-3'], 'updates from the disabled period stay quiet');
  } finally {
    delivery.resolve();
    await app.close();
  }
});

test('a paired phone that turned on notifications hears when a task finishes', {timeout:60000}, async () => {
  const pushed = [];
  let resolvePush;
  const delivered = new Promise(resolve => { resolvePush = resolve; });
  const app = await workJourneyFixture({settings:{notifications:{desktop:true}}, sendPush: async (subscription, message) => { pushed.push({subscription, message}); resolvePush(); return 'sent'; }});
  let live;
  try {
    const local = body => fetch(app.url + '/api/action', {method:'POST', headers:{'Content-Type':'application/json', Origin:app.url}, body:JSON.stringify({op:'phone-access', ...body})}).then(r => r.json());
    await local({action:'on'});
    const {pairing} = await local({action:'pair'});
    const phone = app.phoneUrl;
    const paired = await fetch(phone + '/api/pair', {method:'POST', headers:{'Content-Type':'application/json', Origin:phone}, body:JSON.stringify({code:pairing.code})});
    const cookie = paired.headers.get('set-cookie').split(';')[0];
    const key = await (await fetch(phone + '/api/push', {headers:{Cookie:cookie}})).json();
    assert.match(key.key, /^[A-Za-z0-9_-]{87}$/);
    const subscribe = subscription => fetch(phone + '/api/push', {method:'POST', headers:{'Content-Type':'application/json', Origin:phone, Cookie:cookie}, body:JSON.stringify({subscription})});
    assert.equal((await subscribe({endpoint:'https://evil.example/push', keys:{p256dh:'x', auth:'y'}})).status, 400);
    const p256dh = Buffer.concat([Buffer.from([4]), Buffer.alloc(64, 7)]).toString('base64url');
    const subscription = {endpoint:'https://fcm.googleapis.com/fcm/send/fixture', keys:{p256dh, auth:Buffer.alloc(16, 1).toString('base64url')}};
    assert.equal((await subscribe(subscription)).status, 200);
    assert.equal((await local({action:'status'})).devices[0].notifications, true);
    live = await events(app);
    const initial = await live.until(s => s.state?.primary,'initial chat');
    await send(app,initial.context,journeyPrompts.text);
    await live.until(s => s.state?.running,'task started');
    await Promise.race([delivered, new Promise((_, reject) => setTimeout(() => reject(new Error('no push')), 40000))]);
    assert.equal(pushed[0].subscription.endpoint, subscription.endpoint);
    assert.match(pushed[0].message.body, /finished/);
  } finally {
    live?.close();
    await app.close();
  }
});

test('a tool trial, installation and each bound step have separate reviews across chats', { timeout: 100000 }, async () => {
  const schema = (key, type) => ({
    type: 'object', required: [key], properties: { [key]: { type } }, additionalProperties: false,
  });
  const program = expression => 'import sys,json\nargs=json.load(sys.stdin)["arguments"]\n' +
    'print(json.dumps({"content": ' + expression + '}))\n';
  const bundle = {
    id: 'parcel', name: 'Parcel labels', description: 'Counts letters and formats a label.',
    instructions: 'Use the letter count to print a parcel label.',
    tools: [
      { name: 'count', language: 'python', description: 'Count letters.', parameters: schema('word', 'string'),
        output_schema: schema('letters', 'integer'), source: program('json.dumps({"letters":len(args["word"])})'),
        examples: [{ arguments: { word: 'cat' }, expect_exact: '{"letters": 3}' }] },
      { name: 'format', language: 'python', description: 'Produce a parcel label.', parameters: schema('count', 'integer'),
        source: program('"Label " + str(args["count"])'), examples: [{ arguments: { count: 8 }, expect_exact: 'Label 8' }] },
    ],
  };
  const discover = ['hot_cross_buns_app_inspect', { topic: 'extensions', query: 'parcel' }];
  const change = action => ['hot_cross_buns_app_update', { setting: 'extension_setup', value: { action, ...bundle } }];
  const compose = word => ['compose_extension_tools', { steps: [
    { tool: 'extension_parcel_count', arguments: { word } },
    { tool: 'extension_parcel_format', arguments: {}, bind: { count: 'letters' } },
  ] }];
  let steps, results;
  const missing = [];
  const app = await fixture({ introductionStatus: 'skipped', chatCount: 1, inlineWork: true,
    respond(value, { decision, classification }) {
      if (decision || classification || !value.tools?.length) return;
      const offered = value.tools.map(t => t.function.name);
      if (!offered.includes(discover[0]) && !offered.includes('compose_extension_tools')) return;
      results = value.messages.filter(m => m.role === 'tool').map(m => m.content);
      const next = steps?.shift();
      if (!next) return { role: 'assistant', content: 'Finished checking the requested tools.' };
      const [name, args] = next;
      if (!offered.includes(name)) missing.push(name);
      return { role: 'assistant', tool_calls: [{ id: randomUUID(), type: 'function',
        function: { name, arguments: JSON.stringify(args) } }] };
    },
  });
  let live;
  try {
    live = await events(app);
    let current = await live.until(s => s.state?.conversation_id && !s.state.running, 'ready for an extension request');
    const request = async (text, sequence) => {
      steps = [...sequence];
      results = [];
      await send(app, current.context, text);
      current = await live.until(s => s.state?.running, 'running extension request');
    };
    const answered = new Set();
    const review = async (title, choice, expectedStep) => {
      const pending = s => s.state?.approval?.id && !answered.has(s.state.approval.id);
      if (!pending(current)) {
        current = await live.until(s => pending(s) || !s.state?.running && !steps.length, 'new review for ' + title);
      }
      const item = current.state.approval;
      assert.equal(item?.result.title, title, JSON.stringify({ missing, results: results.map(text => text.slice(-250)) }));
      const fields = Object.fromEntries(item.result.fields.map(f => [f.label, f.value]));
      if (expectedStep) {
        assert.equal(item.extension, true);
        assert.equal(fields.Step, expectedStep);
        assert.match(fields.Version, /^[a-f0-9]{64}$/);
      } else {
        assert.equal(item.extension, false);
        await action(app, { op: 'approve', context: current.context, id: item.id, approved: true, permission_choice: 'always' }, 400);
      }
      answered.add(item.id);
      const allow = choice !== 'deny';
      await action(app, { op: 'approve', context: current.context, id: item.id, approved: allow,
        ...(allow && expectedStep ? { permission_choice: choice } : {}) });
      return { fields, id: item.id };
    };
    const done = async () => {
      current = await live.until(s => !s.state?.running && !s.state?.approval, 'extension turn completed');
      assert.deepEqual(missing, []);
      assert.deepEqual(steps, []);
    };
    const manifest = join(app.dataDir, 'hot-cross-buns', 'extensions', 'parcel', 'hot-cross-buns-extension.json');
    await request('Try the parcel label tool in temporary storage. Do not install it.', [discover, change('trial')]);
    if (process.platform === 'win32') {
      await done();
      assert.match(results.at(-1), /sandbox/i);
      assert.equal(answered.size, 0);
      await assert.rejects(readFile(manifest), { code: 'ENOENT' });
      return;
    }
    const trial = await review('Try extension: parcel', 'once');
    await done();
    await assert.rejects(readFile(manifest), { code: 'ENOENT' });
    assert.match(results.at(-1), /"examples_passed":\s*2/);
    await request('Install the reviewed parcel label tools.', [discover, change('create')]);
    const install = await review('Install extension: parcel', 'once');
    assert.equal(install.fields['Bundle SHA-256'], trial.fields['Bundle SHA-256']);
    await done();
    assert.equal(JSON.parse(await readFile(manifest, 'utf8')).id, 'parcel');

    const source = current.context;
    await action(app, { op: 'navigate', context: source, route: '/new' });
    current = await live.until(s => s.context && s.context !== source, 'a different chat');
    const mismatched = compose('pineapple');
    mismatched[1].steps[1].bind.count = 'unavailable_field';
    await request('Check the parcel tools with pineapple.', [discover, mismatched]);
    await done();
    assert.match(results.at(-1), /does not produce field/);

    await request('Use the parcel tools to format the letter count of mango.', [discover, compose('mango')]);
    const first = await review('Run extension tool: parcel', 'always', '1 of 2');
    assert.equal(first.fields.Tool, 'extension_parcel_count');
    assert.equal(first.fields.Version, install.fields['Bundle SHA-256']);
    const second = await review('Run extension tool: parcel', 'deny', '2 of 2');
    assert.equal(second.fields.Tool, 'extension_parcel_format');
    assert.deepEqual(JSON.parse(second.fields.Arguments), { count: 5 });
    assert.notEqual(first.id, second.id);
    await done();
    assert.match(results.at(-1), /declin/i);
    assert.doesNotMatch(results.at(-1), /Label 5/);

    await request('Use the parcel tools again with a different word, sunflower.', [discover, compose('sunflower')]);
    const fresh = await review('Run extension tool: parcel', 'once', '2 of 2');
    assert.deepEqual(JSON.parse(fresh.fields.Arguments), { count: 9 });
    await done();
    assert.match(results.at(-1), /Label 9/);

    const shorthand = compose('marigold');
    shorthand[1].steps[1].bind.count = '$.letters';
    await request('Now label the word marigold using the parcel tools.', [discover, shorthand]);
    const again = await review('Run extension tool: parcel', 'once', '2 of 2');
    assert.deepEqual(JSON.parse(again.fields.Arguments), { count: 8 });
    await done();
    assert.match(results.at(-1), /Label 8/);
  } finally {
    live?.close();
    await app.close();
  }
});
