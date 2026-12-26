// Factory reset, on throwaway folders only: a stand-in runtime plays
// `bag-of-noids factory-reset --yes`, HOME points at a temporary folder and
// NOIDS_TEST_SECRETS_DIR keeps every key out of the real Keychain.
import assert from 'node:assert/strict';
import test from 'node:test';
import { mkdtemp, mkdir, writeFile, readdir, readFile, access } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { factoryReset, ownFolder } from '../factory-reset.mjs';
import { fixture } from './fixture.mjs';

const exists = path => access(path).then(() => true, () => false);

async function profile({ fails = false } = {}) {
  const base = await mkdtemp(join(tmpdir(), 'noids-reset-'));
  const home = join(base, 'home'), userData = join(home, 'Library', 'Application Support', 'Bag of Noids');
  const secrets = join(base, 'secrets'), state = join(base, 'state'), projects = join(base, 'projects');
  const files = {
    [join(userData, 'avatar.json')]: '{"name":"Synthetic"}', [join(userData, 'followups.json')]: '{}',
    [join(userData, 'drafts', 'd.json')]: '{}', [join(userData, 'workspace', 'note.md')]: 'synthetic',
    [join(secrets, 'search-key')]: 'synthetic key', [join(secrets, 'passwords', 'example.com')]: 'synthetic password',
    [join(projects, 'mine.txt')]: 'the person’s own project',
  };
  for (const [path, text] of Object.entries(files)) { await mkdir(join(path, '..'), { recursive: true }); await writeFile(path, text); }
  // The stand-in runtime is Node itself, so it runs on Windows too: a file
  // loaded first records the arguments, then succeeds or refuses.
  const standIn = join(base, 'runtime.mjs');
  await writeFile(standIn, `import { writeFileSync } from 'node:fs';
import { basename } from 'node:path';
const [, command, ...rest] = process.argv;
writeFileSync(${JSON.stringify(join(base, 'ran'))}, [basename(command), ...rest, process.env.BAG_OF_NOIDS_STATE_DIR].join(' '));
${fails ? "console.error('Bag of Noids is still working on something; finish or stop it, then try again'); process.exit(1);" : "console.log('{\"reset\":true}'); process.exit(0);"}
`);
  const binary = process.execPath;
  const env = { HOME: home, PATH: process.env.PATH, NODE_OPTIONS: '--import=' + pathToFileURL(standIn).href, NOIDS_TEST_SECRETS_DIR: secrets, BAG_OF_NOIDS_STATE_DIR: state };
  return { base, home, userData, secrets, state, projects, binary, env, workspace: projects };
}

test('only a folder of its own can be emptied', () => {
  assert.equal(ownFolder('/Users/fixture/Library/Application Support/Bag of Noids', '/Users/fixture'), true);
  assert.equal(ownFolder('/', '/Users/fixture'), false);
  assert.equal(ownFolder('/Users/fixture', '/Users/fixture'), false);
  assert.equal(ownFolder('/Users', '/Users/fixture'), false);
});

test('a reset runs the runtime first, then clears keys, passwords and the app folder only', async () => {
  const p = await profile();
  await factoryReset({ binary: p.binary, workspace: p.workspace, userData: p.userData, env: p.env, platform: 'linux' });
  assert.equal((await readFile(join(p.base, 'ran'), 'utf8')).trim(), 'factory-reset --yes ' + p.state);
  assert.deepEqual(await readdir(p.userData), []);
  assert.deepEqual((await readdir(p.secrets)).filter(name => name !== 'passwords'), []);
  assert.deepEqual(await readdir(join(p.secrets, 'passwords')), []);
  // A workspace outside the app folder is the person's own and stays.
  assert.equal(await readFile(join(p.projects, 'mine.txt'), 'utf8'), 'the person’s own project');
});

// the stand-in accepts anything; the real runtime refuses a command the app did not mark as its own
test('the real runtime accepts the reset as main.mjs sends it', async () => {
  const p = await profile(), chat = join(p.state, 'bag-of-noids', 'conversations', 'c1', 'transcript.jsonl');
  await mkdir(join(chat, '..'), { recursive: true }); await writeFile(chat, '{}');
  const { NODE_OPTIONS, ...env } = p.env;
  const binary = process.env.BAG_OF_NOIDS_WEB_BINARY || fileURLToPath(new URL('../../runtime/bag-of-noids-runtime' + (process.platform === 'win32' ? '.exe' : ''), import.meta.url));
  await factoryReset({ binary, workspace: p.workspace, userData: p.userData, env: { ...env, SystemRoot: process.env.SystemRoot, BAG_OF_NOIDS_CONFIG_DIR: join(p.base, 'config') } });
  assert.equal(await exists(chat), false);
  assert.deepEqual(await readdir(p.userData), []);
});

test('a refused reset deletes nothing and says why', async () => {
  const p = await profile({ fails: true });
  await assert.rejects(factoryReset({ binary: p.binary, workspace: p.workspace, userData: p.userData, env: p.env, platform: 'linux' }), /still working/);
  assert.equal(await exists(join(p.userData, 'avatar.json')), true);
  assert.equal(await exists(join(p.secrets, 'search-key')), true);
  assert.equal(await exists(join(p.secrets, 'passwords', 'example.com')), true);
});

test('a home folder given as the app folder is refused before anything runs', async () => {
  const p = await profile();
  await assert.rejects(factoryReset({ binary: p.binary, workspace: p.workspace, userData: p.home, env: p.env, platform: 'linux' }), /not Bag of Noids’ own/);
  assert.equal(await exists(join(p.base, 'ran')), false);
});

test('the server starts a reset only when RESET is typed, once at a time, and reports the result once', { timeout: 60000 }, async () => {
  let started = 0, result = { ok: false, error: 'Synthetic refusal.' };
  const app = await fixture({ factoryReset: () => { started++; }, resetResult: () => { const value = result; result = undefined; return value; } });
  try {
    const action = async body => {
      const response = await fetch(app.url + '/api/action', { method: 'POST', headers: { Origin: app.url, 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
      return { status: response.status, value: await response.json() };
    };
    assert.equal((await action({ op: 'factory-reset', confirm: 'reset' })).status, 400);
    assert.equal(started, 0);
    assert.deepEqual((await action({ op: 'factory-reset-result' })).value, { result: { ok: false, error: 'Synthetic refusal.' } });
    assert.deepEqual((await action({ op: 'factory-reset-result' })).value, {});
    const answer = await action({ op: 'factory-reset', confirm: 'RESET' });
    assert.deepEqual([answer.status, answer.value], [200, { resetting: true }]);
    await new Promise(done => setTimeout(done, 400));
    assert.equal(started, 1);
    assert.equal((await action({ op: 'factory-reset', confirm: 'RESET' })).status, 409);
    assert.equal((await fetch(app.url + '/reset-view.mjs')).status, 200);
  } finally { await app.close(); }
});
