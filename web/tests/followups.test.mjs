import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { followupItems, followups, readOverview } from '../followups.mjs';

const runtime = fileURLToPath(new URL('../../runtime/hot-cross-buns-runtime', import.meta.url));

const now = Date.parse('2026-12-16T09:00:00Z');
const overview = (extra = []) => ({ sections: [
  { id: 'changed', items: [{ id: 'work-1', title: 'Finished report', detail: 'Work done' }] },
  { id: 'needs', items: [{ id: 'decision-a-1', kind: 'decision', title: 'Send the invoice', detail: 'Waiting for your approval' }, ...extra] },
  { id: 'next', items: [{ id: 'check-due', kind: 'check', title: 'Weekly review', detail: 'Due', at: '2026-12-16T08:00:00Z' },
    { id: 'check-later', kind: 'check', title: 'Later check', detail: 'Tomorrow', at: '2026-12-17T08:00:00Z' }] },
  { id: 'blocked', items: [{ id: 'interrupted-b', kind: 'work', title: 'Tidy photos', detail: 'Interrupted Work' }] },
  { id: 'delayed', items: [] },
] });

test('follow-ups take what needs you, is due, or is blocked, most pressing first', () => {
  assert.deepEqual(followupItems(overview(), now).map(item => [item.id, item.section]), [
    ['needs:decision-a-1', 'Needs you'], ['next:check-due', 'Due now'], ['blocked:interrupted-b', 'Blocked']]);
  assert.deepEqual(followupItems(undefined, now), []);
  assert.deepEqual(followupItems({ sections: [{ id: 'needs', items: [{ id: 3 }, null] }] }, now), []);
});

test('Not now hides shown items until the next day, a new one is raised at once, and it is remembered', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'hcb-followups-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  let clock = now, view = overview(), changes = 0, reads = 0;
  const make = () => followups({ read: async () => { reads++; return view; }, file: join(dir, 'followups.json'), now: () => clock, changed: () => changes++ });
  const raised = make();
  await raised.refresh();
  assert.equal(raised.current().items.length, 3);
  assert.equal(changes, 1);
  await raised.refresh();
  assert.equal(reads, 1, 'read at most every ten minutes');
  await raised.dismiss(raised.current().items.map(item => item.id).concat('needs:not-shown'));
  assert.equal(raised.current(), undefined);
  assert.deepEqual(Object.keys(JSON.parse(await readFile(join(dir, 'followups.json'), 'utf8')).dismissed).sort(),
    ['blocked:interrupted-b', 'needs:decision-a-1', 'next:check-due']);
  view = overview([{ id: 'decision-c-2', kind: 'decision', title: 'Book the venue', detail: 'Waiting' }]);
  clock += 11 * 60 * 1000;
  await raised.refresh();
  assert.deepEqual(raised.current().items.map(item => item.title), ['Book the venue']);
  // A restart keeps what was dismissed.
  const again = make();
  await again.refresh(true);
  assert.deepEqual(again.current().items.map(item => item.title), ['Book the venue']);
  clock += 21 * 60 * 60 * 1000;
  await again.refresh(true);
  assert.equal(again.current().items.length, 4, 'dismissed items return the next day while still pending');
});

test('an overview that cannot be read raises nothing and is not retried on every load', async () => {
  let reads = 0;
  const raised = followups({ read: async () => { reads++; throw new Error('offline'); }, now: () => now });
  await raised.refresh(); await raised.refresh();
  assert.equal(raised.current(), undefined);
  assert.equal(reads, 1);
});

test('the overview is read through the app’s own command line', { skip: !existsSync(runtime) && 'build the runtime first' }, async t => {
  const dir = await mkdtemp(join(tmpdir(), 'hcb-followups-cli-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const env = { PATH: process.env.PATH, HOME: dir, XDG_CONFIG_HOME: join(dir, 'config'), XDG_CACHE_HOME: join(dir, 'cache'), HOT_CROSS_BUNS_INTERNAL_COMMANDS: '1' };
  const overview = await readOverview({ binary: runtime, workspace: dir, env, backendStateRoot: join(dir, 'state') });
  assert.deepEqual(overview.sections.map(section => section.id), ['changed', 'needs', 'next', 'blocked', 'delayed']);
  assert.ok(Array.isArray(followupItems(overview)));
});
