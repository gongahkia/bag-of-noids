import assert from 'node:assert/strict';
import test from 'node:test';
import { createHash } from 'node:crypto';
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'esbuild';
import { JSDOM } from 'jsdom';
import { agentChanges } from '../agent-changes.mjs';

const dom = new JSDOM('<textarea id="human">A human draft</textarea><div id="preview"></div>');
globalThis.window = dom.window;
globalThis.document = dom.window.document;
const preview = document.querySelector('#preview');

const result = await build({
  stdin: {
    contents: 'export * from "./public/attachments.mjs"; export * from "./public/edit-replay.mjs"; export * from "./public/agent-activity.mjs"; export * from "./public/local-browser.mjs";',
    resolveDir: fileURLToPath(new URL('..', import.meta.url)),
  },
  bundle: true, format: 'esm', write: false, platform: 'browser',
  define: { PACKAGE_VERSION: '"test"' },
  external: ['/vendor/mermaid-entry.mjs'],
  plugins: [{ name: 'local-browser-fixture', setup(builder) {
    builder.onResolve({ filter: /^\/vendor\/(math-entry|render-deps|icons-entry)\.mjs$/ }, args => ({
      path: fileURLToPath(new URL('..' + args.path.replace('/vendor', ''), import.meta.url)),
    }));
  } }],
});
const { editParts, textSteps, presentFileEdit, previewContent, agentActivityPanel, agentEditFollower, localBrowser } =
  await import('data:text/javascript;base64,' + Buffer.from(result.outputFiles[0].contents).toString('base64'));

function clock() {
  const tasks = new Map();
  let seq = 0;
  const timer = (fn, repeat, delay) => { tasks.set(++seq, { fn, repeat, delay }); return seq; };
  return {
    setTimeout: (fn, delay) => timer(fn, false, delay), clearTimeout: id => tasks.delete(id),
    setInterval: fn => timer(fn, true), clearInterval: id => tasks.delete(id),
    step() {
      const next = [...tasks].find(([, task]) => !task.repeat);
      if (!next) return false;
      tasks.delete(next[0]); next[1].fn(); return true;
    },
    flush() { for (let i = 0; this.step(); i++) assert.ok(i < 500, 'rendering work exceeded budget'); },
    tick() { for (const {fn,repeat} of [...tasks.values()]) if (repeat) fn(); },
    get delay() { return [...tasks.values()][0]?.delay; },
    get size() { return tasks.size; },
  };
}

function mount() { preview.replaceChildren(); return preview; }
const textView = (text, language) => ({ kind: 'text', text, language });
function render(oldText, newText, options, language) {
  const original = textView(oldText, language), result = textView(newText, language);
  const file = previewContent(original);
  mount().append(file);
  return presentFileEdit(file, { original, result }, options);
}
const turn = async () => { for (let i=0;i<8;i++) await Promise.resolve(); };

test('replacement masks its final text, then removes and reveals graphemes without touching the human draft', () => {
  const human = document.querySelector('#human');
  human.focus(); human.setSelectionRange(2, 7);
  const time = clock(), followed = [];
  render('a wrong result', 'a 👩🏽‍💻e\u0301 result', { clock:time, follow:span=>followed.push(span) });
  const text = preview.querySelector('pre');
  assert.equal(text.textContent,'a wrong result');
  assert.equal(preview.querySelector('.file-edit-target').textContent, 'wrong');
  assert.ok(time.delay >= 1000);
  time.step();
  assert.equal(preview.querySelector('.agent-edit-removed').textContent,'wrong');
  time.step();
  assert.equal(text.textContent,'a  result');
  time.step();
  assert.equal(preview.querySelector('.agent-edit-inserted').textContent,'👩🏽‍💻');
  time.step();
  assert.equal(text.textContent,'a 👩🏽‍💻e\u0301 result');
  time.flush();
  assert.equal(preview.querySelector('.file-edit-target, .file-edit-active'),null);
  assert.equal(followed.length,1);
  assert.deepEqual([human.value,human.selectionStart,human.selectionEnd,document.activeElement],['A human draft',2,7,human]);
  assert.equal(time.size,0);
});

test('disjoint edits, insertions, deletions, moves and large changes produce exact final text', () => {
  const examples = [
    ['', 'hello'], ['text',''],
    ['old\nanchor\nno\n','new\nanchor\nyes\n'],
    ['move me\nfirst\nsecond\n','first\nsecond\nmove me\n'],
    ['left\r\n👨‍👧‍👦'.repeat(4000), 'right\r\n🐈‍⬛'.repeat(3500)],
  ];
  for (const [before,after] of examples) {
    const parts=editParts(before,after);
    assert.equal(parts.map(part=>part.text??part.old.join('')).join(''),before);
    assert.equal(parts.map(part=>part.text??part.next.join('')).join(''),after);
    const steps=textSteps(parts);
    assert.ok(steps.length<=130);
    const firstInsert=steps.findIndex(step=>step.phase==='inserted');
    if (firstInsert!==-1) assert.ok(!steps.slice(firstInsert).some(step=>step.phase==='removed'));
    const time=clock();
    render(before,after,{clock:time});time.flush();
    assert.equal(preview.querySelector('pre').textContent,after);
  }
  assert.equal(editParts(examples[2][0],examples[2][1]).filter(part=>part.old).length,2);
});

test('interruption, obsolete revisions, reduced motion and closure cancel callbacks', () => {
  const time=clock();
  let valid=true;
  render('start','next',{clock:time,valid:()=>valid});
  time.step(); valid=false; time.flush();
  assert.equal(preview.querySelector('pre').textContent,'start');
  assert.equal(time.size,0);
  const stop=render('one','two',{clock:time}); time.step();
  preview.querySelector('pre').dispatchEvent(new dom.window.Event('wheel',{bubbles:true}));
  assert.equal(preview.querySelector('pre').textContent,'two');
  assert.equal(time.size,0);
  stop();
  render('one','two',{clock:time,motion:{matches:true}});
  assert.equal(preview.querySelector('pre').textContent,'two');
  assert.equal(time.size,0);
  const close=render('first','second',{clock:time}); close(); time.flush();
  assert.equal(preview.querySelector('pre').textContent,'first');
});

test('closing activity discards an outstanding poll', async () => {
  const time = clock();
  let resolve;
  const pane = agentActivityPanel(mount(), {
    clock: time, request: () => new Promise(done => { resolve = done; }),
  });
  pane.activate();
  pane.deactivate();
  resolve({ operations: [{ id: 'late', kind: 'edit', path: 'late.txt' }] });
  await turn();
  assert.equal(time.size, 0);
  assert.doesNotMatch(preview.textContent, /late\.txt/);
});

test('automatic file edits follow the active chat and respect dismissal for the current run', async () => {
  const time = clock();
  const seen = [], requests = [];
  let now = 10;
  const entry = (ms, scope, source = 'main') => ({
    id: String(ms * 1_000_000).padStart(20, '0') + '-aaaaaaaaaaaaaaaa',
    state: 'committed', scope, source, resources: [{ path: 'note.md' }],
  });
  const old = entry(9, 'Live file'), own = entry(11, 'Live file'), child = entry(13, 'Staged code', 'child');
  let operations = [old, own, entry(12, 'Staged output'), { ...child, state: 'executing' }];
  const follower = agentEditFollower({
    clock: time, now: () => now,
    request: async (context, options) => { requests.push({ context, ...options }); return { operations }; },
    open: (context, operation) => seen.push([context, operation]),
  });
  follower.observe('main', false);
  assert.equal(requests.length, 0);
  follower.observe('main', true);
  await turn();
  assert.deepEqual(seen, [['main', own]]);
  operations = [own, child];
  follower.observe('main', false);
  await turn();
  assert.deepEqual(seen, [['main', own], ['main', child]]);
  follower.observe('main', true);
  follower.dismiss();
  operations = [entry(14, 'Live file')];
  time.tick();
  await turn();
  follower.observe('main', false);
  await turn();
  assert.equal(seen.length, 2);
  now = 15;
  const next = entry(16, 'Live file');
  operations = [...operations, next];
  follower.observe('main', true);
  await turn();
  assert.deepEqual(seen.at(-1), ['main', next]);
  assert.equal(seen.length, 3);
  follower.observe('other', false);
  assert.equal(time.size, 0);
});

test('a chat can follow a linked task journal without reading unrelated edits', async () => {
  const root = await mkdtemp(join(tmpdir(), 'noids-edit-journal-'));
  const digest = text => createHash('sha256').update(text).digest('hex');
  const id = '01700000000000000000-aaaaaaaaaaaaaaaa';
  const backend = { state: { conversation_id: 'main', dialogue: [{ task_chat: 'child' }] } };
  const host = { backend, backendStateRoot: root, sessions: { workers: new Set() } };
  try {
    for (const source of ['child', 'unrelated']) {
      const folder = join(root, 'bag-of-noids', 'agent-changes', digest(source));
      await mkdir(folder, { recursive: true });
      const revision = text => ({ sha256: digest(text), data: Buffer.from(text).toString('base64') });
      const before = revision('before'), after = revision('after');
      const summary = { id, state: 'committed', scope: 'Staged code' };
      await writeFile(join(folder, id + '.index.json'), JSON.stringify({ ...summary, resources: [{ path: 'note.txt' }] }));
      await writeFile(join(folder, id + '.json'), JSON.stringify({ ...summary, changes: [{ path: 'note.txt', before, after }] }));
    }
    assert.deepEqual((await agentChanges(host, { children: true })).operations.map(op => op.source), ['child']);
    const edit = await agentChanges(host, { id, source: 'child', path: 'note.txt', format: 'file' });
    assert.equal(edit.result.text, 'after');
    await assert.rejects(agentChanges(host, { id, source: 'unrelated', path: 'note.txt' }), { status: 409 });
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('bulk edits open ordinary file tabs with marked targets and dismiss the history tab', async () => {
  const sidebar = localBrowser();
  document.body.append(sidebar.element);
  const resources = ['src/a.ts', 'src/b.ts', 'tests/a.test.ts'].map(path => ({ path, before: 'a', after: 'b' }));
  const operation = { id: 'edit', agent: 'Noids', scope: 'Staged code', state: 'committed', resources };
  try {
    sidebar.openActivity({ context: 'conversation', request: async body => body.id
      ? { before: 'a', after: 'b', original: textView('let oldName = 1;', 'ts'), result: textView('let newName = 1;', 'ts') }
      : { operations: [operation] } });
    await turn();
    [...sidebar.element.querySelectorAll('button')].find(node => node.textContent === 'Open all changed files').click();
    await turn();
    const tabs = [...sidebar.element.querySelectorAll('[role="tab"]')];
    assert.deepEqual(tabs.map(tab => tab.textContent), resources.map(resource => resource.path));
    assert.ok(tabs.every(tab => tab.parentElement.classList.contains('file-edit-target')));
    assert.equal(sidebar.element.querySelectorAll('.file-preview .code-block .file-edit-target').length, 3);
    assert.equal(sidebar.element.querySelectorAll('.browser-panel:not([hidden])').length, 1);
    assert.equal(sidebar.element.querySelector('.browser-panel:not([hidden]) pre').textContent, 'let oldName = 1;');
    assert.equal(sidebar.element.querySelector('.agent-activity'), null);
  } finally {
    sidebar.close();
    sidebar.element.remove();
  }
});

test('the existing sidebar opens the recorded command in its terminal output tab',async()=>{
  const sidebar=localBrowser();
  document.body.append(sidebar.element);
  const operation={id:'command-1',agent:'Bag of Noids',scope:'Staged code',state:'failed',command:{argv:['formatter'],exit_code:7}};
  sidebar.openActivity({context:'conversation',request:async body=>body.id?{...operation,error:'Command failed',command:{...operation.command,output:'real output',truncated:true}}:{operations:[operation]}});
  await turn();
  const output=[...sidebar.element.querySelectorAll('button')].find(node=>node.textContent==='Open output');
  assert.ok(output);
  output.click(); await turn();
  assert.equal(sidebar.element.querySelector('.terminal-output').textContent,'real output');
  assert.match(sidebar.element.querySelector('.browser-terminal').textContent,/failed · exit 7 · output truncated/i);
  sidebar.updateTerminals([], {context:'next conversation'});
  assert.equal(sidebar.element.hidden,true);
  sidebar.element.remove();
});

test('the native workbook grid marks each changed cell and retains adjacent cells', () => {
  const time = clock();
  const original = { kind: 'table', rows: [['4', '=A1*2', 'Elsewhere']] };
  const result = { kind: 'table', rows: [['6', '=A1*3', 'Elsewhere']] };
  const file = previewContent(original);
  mount().append(file);
  presentFileEdit(file, { original, result }, { clock: time });
  const values = () => Array.from(file.querySelector('table').rows[0].cells, entry => entry.textContent);
  assert.deepEqual(values(), ['4', '=A1*2', 'Elsewhere']);
  assert.equal(file.querySelectorAll('td.file-edit-target').length, 2);
  time.step();
  assert.deepEqual(values(), ['6', '=A1*2', 'Elsewhere']);
  assert.equal(file.querySelector('td.file-edit-active').textContent, '6');
  time.step();
  assert.deepEqual(values(), ['6', '=A1*3', 'Elsewhere']);
  time.flush();
  assert.equal(file.querySelector('td.file-edit-active, td.file-edit-target'), null);
});
