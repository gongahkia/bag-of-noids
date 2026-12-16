import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { DEFAULT_LOOK, moodFor, normalLook } from '../public/bread-look.mjs';
import { avatarSettings } from '../avatar-settings.mjs';

test('a look keeps only known kinds, textures, accessories and plain colours', () => {
  assert.deepEqual(normalLook({ kind: 'toast', color: '#ABCDEF', texture: 'seeded', accessory: 'beret' }), { kind: 'toast', color: '#abcdef', texture: 'seeded', accessory: 'beret' });
  assert.deepEqual(normalLook({ kind: 'pizza', color: 'red; background:url(x)', texture: 1, accessory: '<b>' }), DEFAULT_LOOK);
  assert.deepEqual(normalLook(null), DEFAULT_LOOK);
  assert.deepEqual(normalLook('bun'), DEFAULT_LOOK);
});

test('the bread’s mood follows what the app is doing', () => {
  const tool = (name, state = 'running') => ({ entries: [{ kind: 'tool', tool: name, state }] });
  assert.equal(moodFor({}), 'idle');
  assert.equal(moodFor({ connected: false, running: true }), 'sleeping');
  assert.equal(moodFor({ running: true, waiting: true }), 'waiting');
  assert.equal(moodFor({ running: true }), 'thinking');
  assert.equal(moodFor({ working: true, activity: { entries: [{ kind: 'reasoning' }] } }), 'thinking');
  assert.equal(moodFor({ running: true, activity: tool('shell') }), 'working');
  assert.equal(moodFor({ running: true, activity: tool('browser_navigate') }), 'browsing');
  assert.equal(moodFor({ running: true, activity: tool('web_search') }), 'browsing');
  assert.equal(moodFor({ running: true, activity: tool('shell', 'completed') }), 'thinking');
  assert.equal(moodFor({ running: true, activity: { entries: [{ kind: 'text', text: 'Hi' }] } }), 'working');
  assert.equal(moodFor({ failed: true }), 'upset');
  assert.equal(moodFor({ finishedAt: 1000, now: 3000 }), 'happy');
  assert.equal(moodFor({ finishedAt: 1000, now: 9000 }), 'idle');
});

test('the look is saved on the laptop and survives a restart', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'hcb-avatar-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const file = join(dir, 'app', 'avatar.json');
  const first = avatarSettings(file);
  await first.ready();
  assert.deepEqual(first.current(), DEFAULT_LOOK);
  assert.deepEqual(await first.set({ kind: 'croissant', color: '#9B7CC4', texture: 'glazed', accessory: 'glasses', extra: 'dropped' }),
    { kind: 'croissant', color: '#9b7cc4', texture: 'glazed', accessory: 'glasses' });
  assert.deepEqual(JSON.parse(await readFile(file, 'utf8')), { version: 1, look: { kind: 'croissant', color: '#9b7cc4', texture: 'glazed', accessory: 'glasses' } });
  const again = avatarSettings(file);
  await again.ready();
  assert.equal(again.current().kind, 'croissant');
});
