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
