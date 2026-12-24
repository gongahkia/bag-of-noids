import test from 'node:test';
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { whisperInstaller } from '../whisper-install.mjs';

test('Install Whisper runs one fixed Homebrew command and reports a failure', async () => {
  const runs = [];
  const start = (file, args) => { const child = Object.assign(new EventEmitter(), { stderr: new EventEmitter() }); runs.push({ file, args, child }); return child; };
  const installer = whisperInstaller({ env: {}, start, find: async () => '/opt/homebrew/bin/brew' });
  assert.deepEqual(await installer.status(), { available: true, installing: false, issue: '' });
  assert.equal((await installer.install()).installing, true);
  await installer.install();
  assert.deepEqual(runs.map(({ file, args }) => [file, args]), [['/opt/homebrew/bin/brew', ['install', 'whisper-cpp']]], 'a second press does not start another install');
  runs[0].child.stderr.emit('data', 'Warning\nError: no space left\n'); runs[0].child.emit('close', 1);
  assert.deepEqual(await installer.status(), { available: true, installing: false, issue: 'Whisper could not be installed. Homebrew said: Error: no space left' });
  await installer.install(); runs[1].child.emit('close', 0);
  assert.equal((await installer.status()).issue, '');
});

test('Install Whisper says so when Homebrew is missing', async () => {
  const installer = whisperInstaller({ env: {}, start: () => assert.fail('nothing to run'), find: async () => undefined });
  assert.equal((await installer.status()).available, false);
  await assert.rejects(installer.install(), /needs Homebrew/);
  assert.equal((await installer.status()).installing, false);
});
