import assert from 'node:assert/strict';
import test from 'node:test';
import { mkdtemp, mkdir, writeFile, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { codingClis } from '../coding-clis.mjs';

test('coding subscriptions are detected from status only, and sign-in starts the tool itself', async t => {
  const home = await mkdtemp(join(tmpdir(), 'noids-clis-'));
  t.after(() => rm(home, { recursive: true, force: true }));
  await mkdir(join(home, '.pi/agent'), { recursive: true });
  await writeFile(join(home, '.pi/agent/auth.json'), JSON.stringify({ anthropic: { type: 'oauth' } }));
  const started = [], terminals = [];
  const clis = codingClis({ system: {
    home,
    find: async binary => ({ codex: '/bin/codex', pi: '/bin/pi' })[binary] ?? null,
    run: async (file, args) => file === '/bin/codex' && args.join(' ') === 'login status' ? { code: 1, out: 'Not logged in' } : { code: 1, out: '' },
    start: (file, args) => started.push([file, ...args]),
    terminal: async command => terminals.push(command),
  } });
  const list = Object.fromEntries((await clis.list()).map(item => [item.kind, item]));
  assert.deepEqual([list.codex.installed, list.codex.signed_in], [true, false]);
  assert.deepEqual([list.claude.installed, list.claude.signed_in], [false, false]);
  assert.deepEqual([list.pi.installed, list.pi.signed_in], [true, true]);
  assert.match((await clis.signIn('codex')).how, /browser/);
  assert.deepEqual(started, [['/bin/codex', 'login']]);
  assert.equal((await clis.list()).find(item => item.kind === 'codex').signing_in, true);
  await assert.rejects(clis.signIn('claude'), /not installed/);
  await clis.signIn('pi');
  assert.deepEqual(terminals, ['"/bin/pi"']);
});

