import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { followupItems, followups, readOverview } from '../followups.mjs';
import { heedCardAnswers, showCards } from '../card-answers.mjs';

const runtime = fileURLToPath(new URL('../../runtime/bag-of-noids-runtime', import.meta.url));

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
  assert.deepEqual(followupItems({ sections: [{ id: 'next', items: [{ id: 'running-a', kind: 'work', title: 'Now', detail: 'Work is running', at: '2026-12-16T08:59:00Z' }] }] }, now), []);
  assert.deepEqual(followupItems(undefined, now), []);
  assert.deepEqual(followupItems({ sections: [{ id: 'needs', items: [{ id: 3 }, null] }] }, now), []);
});

test('a longer Markdown body passes through for the card, capped; detail stays short', () => {
  const [item] = followupItems(overview([{ id: 'inbox-1', kind: 'inbox', title: 'NVIDIA', detail: 'd'.repeat(300), body: 'Up **3%**\n\n- a\n- b' }]), now).slice(1);
  assert.equal(item.detail.length, 240);
  assert.equal(item.body, 'Up **3%**\n\n- a\n- b');
  const [long] = followupItems(overview([{ id: 'inbox-2', title: 'x', body: 'b'.repeat(5000) }]), now).slice(1);
  assert.equal(long.body.length, 1201);
  assert.equal('body' in followupItems(overview(), now)[0], false);
});

test('saved preferences mute or lift follow-ups, and raised clashes are follow-ups', () => {
  const steered = overview([
    { id: 'clash-1', kind: 'clash', title: 'Calendar clash: Design review overlaps Lantern sync', detail: 'Both at 14:00', at: '2026-12-16T14:00:00Z' },
    { id: 'news', kind: 'decision', title: 'Weekly newsletter', detail: 'Read it?', steered: 'muted' },
  ]);
  steered.sections[3].items[0].steered = 'raised';
  assert.deepEqual(followupItems(steered, now).map(item => item.id), [
    'blocked:interrupted-b', 'needs:decision-a-1', 'needs:clash-1', 'next:check-due']);
});

test('later hides shown items until the next day, a new one is raised at once, and it is remembered', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'noids-followups-'));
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
  const dir = await mkdtemp(join(tmpdir(), 'noids-followups-cli-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const env = { PATH: process.env.PATH, HOME: dir, XDG_CONFIG_HOME: join(dir, 'config'), XDG_CACHE_HOME: join(dir, 'cache'), BAG_OF_NOIDS_INTERNAL_COMMANDS: '1' };
  const overview = await readOverview({ binary: runtime, workspace: dir, env, backendStateRoot: join(dir, 'state') });
  assert.deepEqual(overview.sections.map(section => section.id), ['changed', 'needs', 'next', 'blocked', 'delayed']);
  assert.ok(Array.isArray(followupItems(overview)));
});

test('new follow-ups are announced once per check; the first check and restarts stay quiet', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'noids-followups-announce-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  let clock = now, view = overview();
  const calls = [];
  const make = () => followups({ read: async () => view, file: join(dir, 'followups.json'), now: () => clock, announce: items => { calls.push(items.map(item => item.title)); } });
  const raised = make();
  await raised.refresh();
  assert.deepEqual(calls, [], 'what was already pending at the first check is not announced');
  view = overview([{ id: 'decision-c-2', kind: 'decision', title: 'Book the venue', detail: 'Waiting' }, { id: 'decision-d-3', kind: 'decision', title: 'Pay the plumber', detail: 'Waiting' }]);
  clock += 11 * 60 * 1000;
  await raised.refresh();
  assert.deepEqual(calls, [['Book the venue', 'Pay the plumber']], 'one call for the whole batch');
  clock += 11 * 60 * 1000;
  await raised.refresh();
  assert.equal(calls.length, 1, 'nothing new, nothing announced');
  // A restart remembers what was announced.
  const again = make();
  await again.refresh(true);
  assert.equal(calls.length, 1);
  // An item that goes away and comes back is new again.
  view = overview();
  await again.refresh(true);
  view = overview([{ id: 'decision-c-2', kind: 'decision', title: 'Book the venue', detail: 'Waiting' }]);
  await again.refresh(true);
  assert.deepEqual(calls.at(-1), ['Book the venue']);
  // Dismissed items are not announced.
  await again.dismiss(again.current().items.map(item => item.id));
  view = overview([{ id: 'decision-e-4', kind: 'decision', title: 'Renew passport', detail: 'Waiting' }]);
  await again.refresh(true);
  assert.deepEqual(calls.at(-1), ['Renew passport']);
  assert.equal(calls.length, 3);
});

test('a failing announcement does not stop follow-ups', async () => {
  let view = { sections: [] };
  const raised = followups({ read: async () => view, now: () => now, announce: async () => { throw new Error('push down'); } });
  await raised.refresh(true);
  view = overview();
  await raised.refresh(true);
  assert.equal(raised.current().items.length, 3);
});

test('Dismiss drops one item while it stays the same, and it returns if it changes', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'noids-followups-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  let clock = now, view = overview();
  const make = () => followups({ read: async () => view, file: join(dir, 'followups.json'), now: () => clock });
  const raised = make();
  await raised.refresh();
  await raised.drop('needs:decision-a-1');
  await raised.drop('needs:not-shown');
  assert.deepEqual(raised.current().items.map(item => item.id), ['next:check-due', 'blocked:interrupted-b']);
  clock += 2 * 60 * 60 * 1000;
  const again = make();
  await again.refresh(true);
  assert.deepEqual(again.current().items.map(item => item.id), ['next:check-due', 'blocked:interrupted-b'], 'kept across a restart');
  view = { sections: [{ id: 'needs', items: [{ id: 'decision-a-1', kind: 'decision', title: 'Send the invoice', detail: 'Now overdue' }] }] };
  clock += 11 * 60 * 1000;
  await again.refresh(true);
  assert.deepEqual(again.current().items.map(item => item.detail), ['Now overdue'], 'a changed item is raised again');
});

test('what happens to each follow-up is recorded for the scorecard', async () => {
  const events = [];
  let sections = [{ id: 'needs', items: [{ id: 'a', title: 'Approve the invoice' }] }];
  const raised = followups({ read: async () => ({ sections }), record: event => events.push(event.outcome + ':' + event.id) });
  await raised.refresh(true);
  sections = [{ id: 'needs', items: [{ id: 'a', title: 'Approve the invoice' }, { id: 'b', title: 'Reply to Sam' }, { id: 'c', title: 'Call the plumber' }] }];
  await raised.refresh(true);
  raised.acted('needs:a');
  await raised.drop('needs:b');
  await raised.dismiss(['needs:c']);
  assert.deepEqual(events, ['raised:needs:b', 'raised:needs:c', 'acted:needs:a', 'dismissed:needs:b', 'not_now:needs:c']);
});

test('the noid is told which cards show, and its answers reach only those', async t => {
  const root = await mkdtemp(join(tmpdir(), 'noids-card-answers-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  const raised = followups({ read: async () => overview(), now: () => now, show: items => showCards(root, items) });
  const shown = async () => JSON.parse(await readFile(join(root, 'cards-shown.json'), 'utf8')).cards.map(card => card.id);
  await raised.refresh();
  assert.deepEqual(await shown(), ['needs:decision-a-1', 'next:check-due', 'blocked:interrupted-b']);
  await heedCardAnswers(root, raised); // nothing answered yet
  await writeFile(join(root, 'card-answers.jsonl'), ['{"id":"next:check-due","answer":"dismiss"}', 'not json', '{"id":"needs:made-up","answer":"dismiss"}', '{"id":"blocked:interrupted-b","answer":"later"}', '{"id":"needs:decision-a-1","answer":"approve"}', ''].join('\n'));
  await heedCardAnswers(root, raised);
  assert.deepEqual(raised.current().items.map(item => item.id), ['needs:decision-a-1']);
  assert.deepEqual(await shown(), ['needs:decision-a-1']);
  assert.equal(existsSync(join(root, 'card-answers.jsonl')), false, 'each answer is used once');
});
