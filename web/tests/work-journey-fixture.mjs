import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { pdfFixture } from '../../app-host/tests/pdf-fixture.mjs';
import { fixture } from './fixture.mjs';

export const journeyPrompts = {
  understanding: 'What does the second page of brief.pdf say? Run the document understanding fixture.',
  diagnostics: 'Read the second page of brief.pdf. Run the diagnostic feedback fixture.',
  extraction: 'Quick extraction: Turn alpha.txt into inventory.json with fields entries.',
  text: 'Generate report.txt and companion text files. Run the text files fixture.',
  document: 'Create a DOCX report called handover.docx. Run the document creation fixture.',
  grounded: 'Grounded draft: Read brief.pdf and create handover.docx about page two.',
  pdf: 'Create a PDF report called handover.pdf. Run the PDF creation fixture.',
  workbook: 'Create a spreadsheet called inventory.xlsx. Run the workbook fixture.',
  presentation: 'Create a slide deck called briefing.pptx. Run the presentation fixture.',
  delegation: 'Explain both sources with two independent specialists. Run the delegation fixture.',
  coding: 'Fix greeting.js to return hello. Run the coding fixture.',
  interruption: 'Summarize the note. Run the interruption fixture.',
  dispatch: 'Publish the fixture release update. Run the dispatch fixture.',
  scheduleRecovery: 'Read calendar.md and message.md. Draft a conflict-free 20-minute plan for my review in meeting.md. Run the schedule recovery fixture.',
  artifactRecovery: 'Read page two of brief.pdf and total posted fees in charges.csv. Produce handover.xlsx and exceptions.md. Run the artifact recovery fixture.',
  artifactDirect: 'Read page two of brief.pdf and total posted fees in charges.csv. Produce handover.xlsx and exceptions.md. Run the artifact direct fixture.',
  handoffRecovery: 'Fix greeting.js to return hello, and provide a verified patch for review. Run the handoff recovery fixture.',
};

export const scheduleCorrection = 'Correction: do not start before 14:25 Singapore time. Keep the meeting 20 minutes long.';

const answer = content => ({role:'assistant', content});
const call = (id, name, args) => ({
  role:'assistant',
  tool_calls:[{id, type:'function', function:{name, arguments:JSON.stringify(args)}}],
});

export async function workJourneyFixture({scheduleHold, ...options} = {}) {
  return fixture({
    inlineWork:true,
    chatCount:1,
    introductionStatus:'skipped',
    async prepareWorkspace(workspace) {
      await Promise.all([
        writeFile(join(workspace,'brief.pdf'),pdfFixture()),
        writeFile(join(workspace,'greeting.js'),'export const greet = () => "hi";\n'),
        writeFile(join(workspace,'alpha.txt'),'ALPHA has 12 entries.\n'),
        writeFile(join(workspace,'beta.txt'),'BETA has 34 entries.\n'),
        writeFile(join(workspace,'calendar.md'),'On 2033-11-03 (UTC+08:00), busy 13:00–13:30 and 14:00–14:25.\n'),
        writeFile(join(workspace,'message.md'),'Mira can meet for 20 minutes between 13:30 and 15:00 Singapore time.\n'),
        writeFile(join(workspace,'charges.csv'),'status,fee\nposted,18.25\npending,99.00\nposted,-4.25\nposted,12.50\n'),
      ]);
    },
    async respond(value, {system, classification, prompt, decision, routed}) {
      if (decision && routed?.message === journeyPrompts.scheduleRecovery) {
        return answer('{"kind":"work","text":"","tool":"check_availability"}');
      }
      if (classification && prompt.includes(journeyPrompts.scheduleRecovery)) {
        return answer('{"mode":"draft"}');
      }
      if (system.includes('Draft the requested evidence brief.')) {
        return answer(JSON.stringify({sections:[{heading:'Page two',sources:[2]}]}));
      }
      if (system.includes('Extract the requested fields from the numbered source.')) {
        return answer(JSON.stringify({entries:{value:12,location:1,quote:'ALPHA has 12 entries.'}}));
      }
      if (!value.tools?.length) return undefined;
      const available = new Set(value.tools.map(tool => tool.function.name));
      const messages = value.messages;
      const anchor = messages.findLastIndex(message => message.role === 'user' &&
        /(?:run the [a-z ]+ fixture|inspect fixture (?:alpha|beta))/i.test(message.content));
      if (anchor < 0) return undefined;
      const task = messages[anchor].content.toLowerCase();
      const results = new Map(messages.slice(anchor + 1).filter(message => message.role === 'tool').map(message => [message.tool_call_id, message.content]));
      const send = (id, name, args) => available.has(name) ? call(id,name,args)
        : available.has('discover_tools') && !results.has('find-'+id) ? call('find-'+id,'discover_tools',{query:name})
          : answer('Fixture could not find required tool '+name);
      const next = (steps, finish) => {
        const step = steps.find(([id]) => !results.has(id));
        return step ? send(...step) : answer(finish());
      };
      if (task.includes('schedule recovery fixture')) {
        const reads = [
          ['calendar','read_file',{path:'source/calendar.md'}],
          ['message','read_file',{path:'source/message.md'}],
        ];
        const unread = reads.find(([id]) => !results.has(id));
        if (unread) return send(...unread);
        if (!results.get('calendar').includes('14:25') || !results.get('message').includes('20 minutes')) {
          return answer('Scheduling evidence is incomplete.');
        }
        if (!messages.some(message => message.role === 'user' && message.content.includes(scheduleCorrection))) {
          const draft = {path:'meeting.md',content:'Draft 13:30–13:50.'};
          if (!available.has('write_artifact')) return send('stale','write_artifact',draft);
          if (scheduleHold) {
            scheduleHold.ready();
            await scheduleHold.resume;
          }
          return next([['stale','write_artifact',draft]], () => 'Initial meeting draft ready.');
        }
        const time = (clock) => `2033-11-03T${clock}:00+08:00`;
        const proposed = `${time('14:25')}/${time('14:45')}`;
        if (!results.has('availability')) return send('availability','check_availability',{
          proposed_start:time('14:25'),duration_minutes:20,
          busy:[{start:time('13:00'),end:time('13:30')},{start:time('14:00'),end:time('14:25')}],
        });
        const receipt = JSON.parse(results.get('availability'));
        if (!receipt.ok || receipt.result.conflicts.length || receipt.result.busy.length !== 2) return answer('Could not verify availability.');
        return next([['corrected','write_artifact',{path:'meeting.md',content:`# Meeting draft\n\n${proposed}\n\nMira requested 20 minutes. Checked both calendar blocks. For review.\n`}]], () => 'Corrected meeting draft ready for review.');
      }
      if (task.includes('artifact recovery fixture') || task.includes('artifact direct fixture')) {
        const recovery = task.includes('artifact recovery fixture');
        if (recovery && !results.has('missing-source')) return send('missing-source','extract_document',{path:'missing.pdf'});
        if (!results.has('pdf-read')) return send('pdf-read','extract_document',{path:'brief.pdf'});
        if (!results.has('fee-sum')) return send('fee-sum','sum_table',{path:'source/charges.csv',column:'fee',where:{status:'posted'}});
        const total = JSON.parse(results.get('fee-sum')).result?.total;
        if (!results.get('pdf-read').includes('Second page') || !total) return answer('Evidence is incomplete.');
        if (!results.has('handover-book')) return send('handover-book','work_write_workbook',{path:'handover.xlsx',workbook:{sheets:[{
          name:'Fees',columns:[{header:'Source'},{header:'Posted total'}],rows:[[{value:'charges.csv'},{value:Number(total)}]],
        }]}});
        if (recovery && !results.has('exceptions') && !messages.some(message => message.role === 'user' && message.content.includes('You cannot complete the task yet:'))) {
          return answer('The workbook is ready.');
        }
        return next([['exceptions','write_artifact',{path:'exceptions.md',content:`# Exceptions\n\nPosted total ${total}. A pending fee was excluded. brief.pdf page 2 says “Second page”.\n`}]], () => 'Verified workbook and exceptions note are ready.');
      }
      if (task.includes('handoff recovery fixture')) {
        const patch = 'diff --git a/greeting.js b/greeting.js\n--- a/greeting.js\n+++ b/greeting.js\n@@ -1 +1 @@\n-export const greet = () => "hi";\n+export const greet = () => "hello";\n';
        if (system.includes('internal Bag of Noids Code specialist')) {
          return next([
            ['child-read','read_file',{path:'greeting.js'}],
            ['child-edit','apply_patch',{patch}],
            ['child-status','git_status',{}],
            ['child-diff','git_diff',{}],
            ['child-verify','run_command',{argv:['git','diff','--check']}],
          ], () => 'Verified a staged greeting.js patch with git diff --check.');
        }
        if (!results.has('blocked-attempt')) return send('blocked-attempt','read_file',{path:'source/missing-greeting.js'});
        if (!messages.some(message => message.role === 'user' && message.content.includes('useful authorized recovery step'))) {
          return answer('I could not find the source.');
        }
        if (!results.has('available-workers')) return send('available-workers','list_agents',{});
        if (!results.get('available-workers').includes('"name":"code"')) return answer('The code specialist is unavailable.');
        if (!results.has('handoff')) return send('handoff','delegate_agents',{tasks:[{agent:'code',task:journeyPrompts.handoffRecovery}]});
        const worker = JSON.parse(results.get('handoff')).results?.[0];
        return answer(worker?.status === 'completed' && worker.result?.ArtifactPath
          ? 'Verified specialist patch ready for review.' : 'The specialist did not return a verified patch. '+(worker?.error || 'Missing patch receipt.'));
      }
      if (task.includes('fixture alpha') || task.includes('fixture beta')) {
        const name = task.includes('fixture alpha') ? 'alpha' : 'beta';
        return next([['source','read_file',{path:'source/'+name+'.txt'}]], () => {
          return results.get('source').match(/(?:ALPHA|BETA) has \d+ entries\./)?.[0] || 'Fixture source evidence unavailable';
        });
      }
      if (task.includes('document understanding fixture')) {
        return next([['extract','extract_document',{path:'brief.pdf'}]], () =>
          results.get('extract').includes('Second page') ? 'Page 2 says “Second page”.' : 'Fixture extraction did not contain page 2.');
      }
      if (task.includes('diagnostic feedback fixture')) {
        if (results.has('missing') && !results.has('pdf-range') && !system.includes('A source read failed. Check its exact path and file type')) {
          return answer('Fixture did not receive host diagnostic feedback.');
        }
        return next([
          ['missing','read_file',{path:'source/missing.txt'}],
          ['pdf-range','read_file',{path:'source/brief.pdf',start_line:1,end_line:500}],
        ], () => results.get('pdf-range').includes('Second page') ? 'Read the correct PDF after the failed lookup.' : 'PDF range was unavailable.');
      }
      if (task.includes('text files fixture')) {
        return next([
          ['plain','write_artifact',{path:'report.txt',content:'Ordinary text report.\n'}],
          ['manual','write_artifact',{path:'manual.adoc',content:'= Café guide\n'}],
          ['notes','write_artifact',{path:'NOTES',content:'No extension needed.\n'}],
        ], () => 'Created the three text outputs.');
      }
      if (task.includes('document creation fixture') || task.includes('pdf creation fixture')) {
        const path = task.includes('pdf creation fixture') ? 'handover.pdf' : 'handover.docx';
        return next([['document','work_write_document',{path, document:{
          title:'Handover briefing',
          blocks:[{kind:'heading',level:1,text:'Next steps'},{kind:'paragraph',text:'Review the 46 fixture entries before Friday.'}],
        }}]], () => 'Created '+path+' from the fixture brief.');
      }
      if (task.includes('workbook fixture')) {
        return next([['workbook','work_write_workbook',{path:'inventory.xlsx',workbook:{sheets:[
          {name:'Inventory',columns:[{header:'Group'},{header:'Entries'}],rows:[
            [{value:'Alpha'},{value:12}],[{value:'Beta'},{value:34}],[{value:'Total'},{formula:'SUM(B2:B3)'}],
          ]},
        ]}}]], () => 'Created inventory.xlsx with a total formula.');
      }
      if (task.includes('presentation fixture')) {
        return next([['deck','work_write_presentation',{path:'briefing.pptx',presentation:{
          title:'Inventory briefing',slides:[{title:'Inventory',body:['46 entries in two groups.']}],
        }}]], () => 'Created briefing.pptx with one inventory slide.');
      }
      if (task.includes('delegation fixture')) {
        return next([['delegate','delegate_agents',{tasks:[
          {agent:'source_researcher',task:'Inspect fixture alpha'},
          {agent:'source_researcher',task:'Inspect fixture beta'},
        ]}]], () => {
          const receipt = results.get('delegate');
          return receipt.includes('ALPHA has 12 entries.') && receipt.includes('BETA has 34 entries.')
            ? 'Both specialists verified 12 + 34 = 46 entries.' : 'Fixture specialist results were incomplete.';
        });
      }
      if (task.includes('coding fixture')) {
        return next([
          ['before','code_read_file',{path:'greeting.js'}],
          ['change','code_apply_patch',{patch:'diff --git a/greeting.js b/greeting.js\n--- a/greeting.js\n+++ b/greeting.js\n@@ -1 +1 @@\n-export const greet = () => "hi";\n+export const greet = () => "hello";\n'}],
          ['status','code_git_status',{}],
          ['diff','code_git_diff',{}],
          ['verify','code_run_command',{argv:['git','diff','--check']}],
          ['stage','code_stage',{}],
        ], () => 'Coding fixture review is ready.');
      }
      if (task.includes('interruption fixture')) {
        return next([['read','read_file',{path:'source/note.md'}]], () => 'Inspected the original request.');
      }
      if (task.includes('dispatch fixture') && system.includes('connected')) {
        return next([['send','connector_fixture_publish',{payload:{release:'fixture-only'}}]], () => 'Dispatch fixture answered.');
      }
      return undefined;
    },
    ...options,
  });
}
