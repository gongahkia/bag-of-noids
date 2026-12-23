// Plugin pages and buttons: drawn from data with the app's own parts, one
// press at a time, and a button never overwrites words typed meanwhile.
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { build } from 'esbuild';
import { fileURLToPath } from 'node:url';
import { pluginScreens as serverScreens } from '../plugin-screens.mjs';
const { window } = new JSDOM('<div id="menu"></div><div id="composer"><div class="compose-trailing"></div></div><div id="detail"></div>');
globalThis.document = window.document; globalThis.window = window;
const result = await build({
  stdin: { contents: 'export {pluginScreens, drawPage} from "./public/plugin-screens.mjs"; export {icon} from "./public/icons.mjs"', resolveDir: fileURLToPath(new URL('..', import.meta.url)), loader: 'js' },
  bundle: true, write: false, platform: 'browser', format: 'esm',
  plugins: [{ name: 'icons', setup(builder) {
    builder.onResolve({ filter: /^\/vendor\/render-deps\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../render-deps.mjs', import.meta.url)) }));
    builder.onResolve({ filter: /^\/vendor\/icons-entry\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../icons-entry.mjs', import.meta.url)) }));
  } }],
});
const { pluginScreens, drawPage, icon } = await import('data:text/javascript;base64,' + Buffer.from(result.outputFiles[0].contents).toString('base64'));
const settle = () => new Promise(done => setTimeout(done, 0));
const entry = { plugin: 'packing', plugin_name: 'Packing', hash: 'h1', icon: 'list-checks' };
const listPage = on => ({ sections: [{ title: 'Bag', items: [{ type: 'switch', id: 'socks', title: 'Socks', on }, { type: 'field', id: 'add', title: 'Add' }, { type: 'button', id: 'clear', title: 'Clear', confirm: 'Clear it all?' }] }] });

function app(answer, entries) {
  let draft = 'hello';
  const calls = [], detail = document.getElementById('detail'), menu = document.getElementById('menu'), composer = document.getElementById('composer');
  const view = pluginScreens({ menu, composer, openDetail: (title, node) => detail.replaceChildren(node), readDraft: () => draft, writeDraft: text => { draft = text; return true; },
    request: async body => { if (body.action === 'list') return { entries }; calls.push(body); return answer(body); } });
  return { view, calls, detail, menu, composer, draft: () => draft, type: text => { draft = text; } };
}

test('every icon a plugin may choose is one the app has', async () => {
  const source = await readFile(new URL('../../internal/extension/screen.go', import.meta.url), 'utf8');
  const names = JSON.parse('[' + source.match(/ScreenIcons = \[\]string\{(.*?)\}/)[1] + ']');
  assert.ok(names.length > 20);
  for (const name of names) assert.equal(icon(name).dataset.icon, name);
});

test('a page shows markup as text and skips parts it does not know', () => {
  const root = drawPage({ sections: [{ items: [{ type: 'row', title: '<img src=x onerror=alert(1)>' }, { type: 'text', body: '<script>alert(1)</script>**bold**' }, { type: 'constructor', title: 'x' },
    { type: 'table', columns: ['A'], rows: [['<b>1</b>']] }, { type: 'progress', title: 'Packed', amount: 0.25 }] }] }, () => {});
  assert.equal(root.querySelector('img,script,b'), null);
  assert.match(root.textContent, /<img src=x/);
  assert.match(root.textContent, /25%/);
});

test('a menu page opens, saves a switch, asks before a risky button and keeps focus', async () => {
  let on = false;
  const { view, calls, detail, menu } = app(body => { if (body.item === 'socks') on = body.value; return { page: listPage(on) }; }, [{ ...entry, kind: 'page', name: 'list', title: 'Packing list', place: 'menu' }]);
  await view.refresh();
  menu.querySelector('button').click(); await settle();
  assert.deepEqual([calls[0].event, calls[0].hash, 'draft' in calls[0]], ['open', 'h1', false]);
  const toggle = detail.querySelector('[role=switch]'); toggle.focus(); toggle.checked = true; toggle.dispatchEvent(new window.Event('change')); await settle();
  assert.deepEqual([calls[1].event, calls[1].item, calls[1].value], ['change', 'socks', true]);
  assert.equal(document.activeElement.dataset.item, 'socks');
  detail.querySelector('button[data-item=clear]').click(); await settle();
  assert.equal(calls.length, 2, 'nothing runs before the question is answered');
  assert.match(detail.textContent, /Clear it all\?/);
  [...detail.querySelectorAll('button')].find(node => node.textContent === 'Clear').click(); await settle();
  assert.deepEqual([calls[2].event, calls[2].item], ['press', 'clear']);
  assert.deepEqual(view.commands().map(item => item.label), ['Packing list']);
});

test('a composer button rewrites the draft with Undo, but not over newer words', async () => {
  let release;
  const { view, composer, draft, type, calls } = app(async () => { if (release) await release; return { draft: 'Hello.' }; }, [{ ...entry, kind: 'button', name: 'tidy', title: 'Tidy', place: 'composer' }]);
  await view.refresh();
  const button = composer.querySelector('.plugin-button');
  button.click(); await settle();
  assert.equal(calls[0].draft, 'hello');
  assert.equal(draft(), 'Hello.');
  view.notice.querySelector('button').click();
  assert.equal(draft(), 'hello');
  let go; release = new Promise(done => { go = done; });
  button.click(); type('hello and more'); go(); await settle(); await settle();
  assert.equal(draft(), 'hello and more');
  assert.match(view.notice.textContent, /left it alone/);
});

test('the server refuses odd presses and runs one at a time per plugin', async () => {
  const order = [];
  const screens = serverScreens({}, async (host, args, input) => { order.push('start ' + input.item); await settle(); order.push('end ' + input.item); return {}; });
  const press = item => screens.press({ plugin: 'packing', hash: 'h1', kind: 'page', name: 'list', event: 'change', item, value: true });
  await Promise.all([press('a'), press('b')]);
  assert.deepEqual(order, ['start a', 'end a', 'start b', 'end b']);
  await assert.rejects(screens.press({ plugin: 'packing', hash: 'h1', kind: 'page', name: 'list', event: 'boom' }));
  await assert.rejects(screens.press({ plugin: 'packing', hash: 'h1', kind: 'page', name: 'list', event: 'change', item: 'a', value: { x: 1 } }));
});
