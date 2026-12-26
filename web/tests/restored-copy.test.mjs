// Opening a restored copy, on throwaway folders only.
import assert from 'node:assert/strict';
import test from 'node:test';
import { mkdtemp, mkdir, readFile, realpath, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { copyProfile, leaveCopy, openCopy, openedCopy, restoredCopy } from '../restored-copy.mjs';
import { fixture } from './fixture.mjs';

async function made() {
  const base = await realpath(await mkdtemp(join(tmpdir(), 'noids-copy-'))), copy = join(base, 'copy'), userData = join(base, 'app');
  const control = join(copy, 'bag-of-noids', 'data-control');
  await mkdir(control, { recursive: true }); await mkdir(userData);
  await writeFile(join(control, 'restored.json'), JSON.stringify({ Plan: { Target: copy } }));
  await writeFile(join(userData, 'avatar.json'), '{"name":"Synthetic"}');
  // Node itself plays the runtime, so this runs on Windows too.
  const ran = join(base, 'ran'), standIn = join(base, 'runtime.mjs');
  await writeFile(standIn, `import { writeFileSync } from 'node:fs'; import { basename } from 'node:path';
writeFileSync(${JSON.stringify(ran)}, JSON.stringify([process.argv.slice(1).map(value => basename(value)), process.env.BAG_OF_NOIDS_STATE_DIR])); process.exit(0);`);
  return { base, copy, userData, ran, binary: process.execPath, env: { PATH: process.env.PATH, SystemRoot: process.env.SystemRoot, NODE_OPTIONS: '--import=' + pathToFileURL(standIn).href } };
}

test('only a folder a restore made can be opened', async () => {
  const p = await made();
  assert.equal(await restoredCopy(p.copy), p.copy);
  for (const path of [p.base, 'copy', undefined]) await assert.rejects(restoredCopy(path));
  await writeFile(join(p.copy, 'bag-of-noids', 'data-control', 'restored.json'), JSON.stringify({ Plan: { Target: p.base } }));
  await assert.rejects(restoredCopy(p.copy), /no longer there/);
});

test('an opened copy stays open, keeps its own folder, and can be left or lost', async () => {
  const p = await made();
  assert.equal(await openedCopy(p.userData), undefined);
  await openCopy({ path: p.copy, ...p });
  assert.deepEqual(JSON.parse(await readFile(p.ran, 'utf8')), [['data', 'use-copy'], p.copy]);
  assert.equal(await openedCopy(p.userData), p.copy);
  const profile = copyProfile(p.copy, { KEPT: '1', BAG_OF_NOIDS_STATE_DIR: '/usual' });
  assert.deepEqual([profile.env.KEPT, profile.env.BAG_OF_NOIDS_STATE_DIR, profile.userData], ['1', p.copy, join(p.copy, 'app')]);
  assert.match(await readFile(join(profile.userData, 'avatar.json'), 'utf8'), /Synthetic/);
  await leaveCopy(p.userData);
  assert.equal(await openedCopy(p.userData), undefined);
  await openCopy({ path: p.copy, ...p }); await rm(p.copy, { recursive: true });
  assert.equal(await openedCopy(p.userData), undefined, 'a deleted copy falls back to the usual chats');
});

test('the server switches once, and only to a real copy', { timeout: 60000 }, async () => {
  const p = await made(), changes = [], app = await fixture({ restoredCopy: { current: () => undefined, change: path => changes.push(path) } });
  try {
    const action = async body => { const response = await fetch(app.url + '/api/action', { method: 'POST', headers: { Origin: app.url, 'Content-Type': 'application/json' }, body: JSON.stringify({ op: 'restored-copy', ...body }) }); return [response.status, await response.json()]; };
    assert.deepEqual(await action({ action: 'status' }), [200, { available: true }]);
    assert.equal((await action({ action: 'open', path: p.base }))[0], 409);
    assert.deepEqual(await action({ action: 'open', path: p.copy }), [200, { restarting: true }]);
    assert.equal((await action({ action: 'leave' }))[0], 409);
    await new Promise(done => setTimeout(done, 400));
    assert.deepEqual(changes, [p.copy]);
  } finally { await app.close(); }
});
