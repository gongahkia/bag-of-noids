import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { DEFAULT_LOOK, moodFor, normalLook } from '../public/bread-look.mjs';
import { avatarSettings, ICON_SIZES, lookKey, validIcon } from '../avatar-settings.mjs';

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
  assert.deepEqual(JSON.parse(await readFile(file, 'utf8')), { version: 1, look: { kind: 'croissant', color: '#9b7cc4', texture: 'glazed', accessory: 'glasses' }, icon: { for: '', version: 0 } });
  const again = avatarSettings(file);
  await again.ready();
  assert.equal(again.current().kind, 'croissant');
});

// A minimal valid PNG header of the given size (enough for the checks).
const png = size => { const bytes = Buffer.alloc(40); Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]).copy(bytes); bytes.writeUInt32BE(13, 8); bytes.write('IHDR', 12, 'latin1'); bytes.writeUInt32BE(size, 16); bytes.writeUInt32BE(size, 20); return bytes; };

test('only square PNGs of the expected size are kept as icons', () => {
  assert.equal(validIcon(png(192), 192), true);
  assert.equal(validIcon(png(192), 512), false);
  assert.equal(validIcon(Buffer.from('<svg>'), 32), false);
  assert.equal(validIcon(Buffer.concat([png(32), Buffer.alloc(600 * 1024)]), 32), false);
});

test('icons are kept for the current look and versioned for browsers', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'hcb-avatar-icons-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const settings = avatarSettings(join(dir, 'avatar.json'));
  await settings.ready();
  assert.deepEqual(settings.icon(), { current: false, want: 'bun-d9a05b-soft-none', version: 0 });
  assert.equal(await settings.iconBytes(192), undefined);
  const images = Object.fromEntries(ICON_SIZES.map(size => [size, png(size).toString('base64')]));
  await assert.rejects(settings.setIcons('toast-d9a05b-soft-none', images), /changed/);
  await assert.rejects(settings.setIcons(lookKey(DEFAULT_LOOK), { ...images, 192: png(32).toString('base64') }), /not valid/);
  assert.deepEqual(await settings.setIcons(lookKey(DEFAULT_LOOK), images), { current: true, want: 'bun-d9a05b-soft-none', version: 1 });
  assert.deepEqual(await settings.iconBytes(512), png(512));
  // A new look keeps the old icons until new ones are drawn.
  await settings.set({ kind: 'toast' });
  assert.deepEqual(settings.icon(), { current: false, want: 'toast-d9a05b-soft-none', version: 1 });
  assert.deepEqual(await settings.iconBytes(32), png(32));
  const again = avatarSettings(join(dir, 'avatar.json'));
  await again.ready();
  assert.equal(again.icon().version, 1);
});
