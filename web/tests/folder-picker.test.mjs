import { build } from 'esbuild';
import { JSDOM } from 'jsdom';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import assert from 'node:assert/strict';
import { folderPicker, folderPickerCommand } from '../folder-picker.mjs';

test('the folder window gets its starting folder as data, never as script', () => {
  const start = '/tmp/a" & do shell script "x';
  const [file, args] = folderPickerCommand('darwin', start);
  assert.equal(file, 'osascript'); assert.equal(args.at(-1), start); assert.equal(args[1].includes(start), false);
  assert.equal(folderPickerCommand('win32', start)[1].join(' ').includes(start), false);
});

test('choosing returns the folder, cancelling returns nothing, and only one window opens', async () => {
  let finish; const picker = folderPicker({ platform: 'darwin', run: (_file, _args, _options, done) => { finish = done; } });
  const first = picker.choose('/notes'); assert.throws(() => picker.choose('/notes'), /already open/);
  finish(null, '/notes/reading/\n'); assert.deepEqual(await first, { path: '/notes/reading' });
  const second = picker.choose('/notes'); finish(Object.assign(new Error('User canceled. (-128)'), { code: 1 }), ''); assert.deepEqual(await second, { path: '' });
  const third = picker.choose('/notes'); finish(Object.assign(new Error('syntax'), { code: 1 }), ''); await assert.rejects(third, /could not open/);
});

test('a file can be chosen the same way', async () => {
  for (const platform of ['darwin', 'linux', 'win32']) assert.notDeepEqual(folderPickerCommand(platform, '/notes', true), folderPickerCommand(platform, '/notes'));
  assert.match(folderPickerCommand('darwin', '/notes', true)[1][1], /choose file with prompt/); assert.equal(folderPickerCommand('linux', '/notes', true)[1].includes('--directory'), false);
  let finish; const picker = folderPicker({ platform: 'darwin', run: (_file, _args, _options, done) => { finish = done; } });
  const chosen = picker.choose('/notes', true); finish(null, '/notes/my backup.tar.gz\n'); assert.deepEqual(await chosen, { path: '/notes/my backup.tar.gz' });
});

test('a form offers the window for files and folders, but not on a phone', async () => {
  const { window } = new JSDOM(''); globalThis.window = window; globalThis.document = window.document; globalThis.Event = window.Event; globalThis.matchMedia = () => ({ matches: true });
  const { outputFiles } = await build({ entryPoints: [fileURLToPath(new URL('../public/fields.mjs', import.meta.url))], bundle: true, write: false, platform: 'browser', format: 'esm', external: ['/vendor/*'], plugins: [{ name: 'icons', setup(b) { b.onResolve({ filter: /^\/vendor\// }, args => ({ path: fileURLToPath(new URL('..' + args.path.slice(7), import.meta.url)) })); } }] });
  const { panelField } = await import('data:text/javascript;base64,' + Buffer.from(outputFiles[0].contents).toString('base64'));
  let answer = '/notes/backup.tar.gz'; const asked = [], settle = () => new Promise(done => setTimeout(done, 0));
  const field = panelField({ kind: 'file' }, 'Backup file', async kind => { asked.push(kind); if (answer instanceof Error) throw answer; return answer; });
  const button = field.element.querySelector('button'); assert.equal(button.textContent, 'Choose file…');
  button.click(); await settle(); assert.deepEqual(asked, ['file']); assert.equal(field.value, answer);
  answer = ''; button.click(); await settle(); assert.equal(field.value, '/notes/backup.tar.gz', 'closing the window keeps the file');
  answer = new Error('No window here.'); button.click(); await settle(); assert.match(field.element.textContent, /No window here/); assert.equal(button.disabled, false);
  assert.equal(panelField({ kind: 'file' }, 'Backup file').element.querySelector('button'), null);
});
