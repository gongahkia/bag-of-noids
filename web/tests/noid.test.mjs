import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { CHOICES, COLORS, DEFAULT_LOOK, lookFor, lookKey, MOODS, moodFor, normalLook, randomLook } from '../public/noid-look.mjs';
import { drawing, noidMarkup, pose } from '../public/noid.mjs';
import { encodeGif } from '../public/gif.mjs';
import { chatControl } from '../public/chat-controls.mjs';
import { avatarSettings, ICON_SIZES, validIcon } from '../avatar-settings.mjs';

test('a look keeps only what can be drawn', () => {
  assert.deepEqual(normalLook({ shape: 'star', color: '#ABCDEF', finish: 'rings', eyes: 'one', move: 'spin' }), { ...DEFAULT_LOOK, shape: 'star', color: '#abcdef', finish: 'rings', eyes: 'one', move: 'spin' });
  assert.deepEqual(normalLook({ shape: 'pizza', color: 'red; background:url(x)', finish: 1, eyes: '<b>', move: null }), DEFAULT_LOOK);
  for (const value of [null, 'star', 7]) assert.deepEqual(normalLook(value), DEFAULT_LOOK);
  for (const [, , accent] of COLORS) assert.match(accent, /^#[0-9a-f]{6}$/);
  for (let i = 0; i < 50; i++) { const look = randomLook(); assert.deepEqual(normalLook({ ...look, name: 'Pip' }), { ...look, name: 'Pip' }); }
});

test('a name is plain, short and not part of the icons', () => {
  assert.equal(normalLook({ name: '  <b>Pip</b>\n the   noid ' }).name, 'b Pip /b the noid');
  assert.equal(normalLook({ name: 'x'.repeat(40) }).name.length, 24);
  assert.equal(normalLook({ name: '   ' }).name, DEFAULT_LOOK.name);
  assert.equal(lookKey({ name: 'Pip' }), lookKey(DEFAULT_LOOK));
  assert.notEqual(lookKey({ eyes: 'one' }), lookKey(DEFAULT_LOOK));
});

test('the same task always gets the same noid, and tasks differ', () => {
  assert.deepEqual(lookFor('work-1'), lookFor('work-1'));
  assert.ok(new Set(Array.from({ length: 40 }, (_, i) => lookKey(lookFor('work-' + i)))).size > 35);
});

const still = at => flat({ ...at, ringSize: at.ring < .001 ? 0 : at.ringSize });
// Where a dot that can't be seen is doesn't matter.
const flat = value => typeof value === 'number' ? [value] : 'size' in value && value.size * (value.fade ?? 1) < .001 ? [0, 0, 0, 0].slice(0, Object.keys(value).length) : Object.values(value).flatMap(flat);
test('every mood of every shape and way of moving loops without a jump and stays in view', () => {
  for (const [shape] of CHOICES.shape) for (const mood of MOODS) for (const [move] of mood === 'idle' ? CHOICES.move : [['float']]) {
    const look = { ...DEFAULT_LOOK, shape, move };
    const start = still(pose(look, mood, 0)), end = still(pose(look, mood, 1 - 1e-9));
    start.forEach((value, i) => { assert.ok(Number.isFinite(value)); assert.ok(Math.abs(value - end[i]) < .01, `${shape} ${mood} ${move} jumps`); });
    for (let p = 0; p < 1; p += .05) { const at = pose(look, mood, p); assert.ok(Math.max(...at.radii) * Math.max(at.wide, at.tall) + Math.hypot(at.x, at.y) < 55, `${shape} ${mood} leaves the frame`); }
  }
});

test('every finish and pair of eyes is drawn, and helpers circle the noid', () => {
  for (const [finish] of CHOICES.finish) for (const [eyes] of CHOICES.eyes) {
    const text = noidMarkup({ ...DEFAULT_LOOK, finish, eyes });
    assert.match(text, /^<svg /); assert.doesNotMatch(text, /NaN|undefined|Infinity/);
  }
  const dots = helpers => drawing(DEFAULT_LOOK, pose(DEFAULT_LOOK, 'idle', .1, { helpers }), 'x')[3][2].filter(([, attributes]) => attributes.r > 0).length;
  assert.deepEqual([0, 1, 3, 20].map(dots), [0, 1, 3, 9]);
});

// Reads a GIF back, so the writer is checked against the format and not itself.
function decodeGif(bytes) {
  let at = 13 + 768; const palette = bytes.slice(13, at), frames = [];
  while (bytes[at] !== 0x3b) {
    if (bytes[at] === 0x21) { at += 2; while (bytes[at]) at += bytes[at] + 1; at++; continue; }
    assert.equal(bytes[at], 0x2c); at += 10; assert.equal(bytes[at++], 8);
    const data = []; while (bytes[at]) { data.push(...bytes.slice(at + 1, at + 1 + bytes[at])); at += bytes[at] + 1; } at++;
    let codes, width, previous, bit = 0; const pixels = [], reset = () => { codes = Array.from({ length: 258 }, (_, i) => [i]); width = 9; previous = undefined; }; reset();
    for (;;) {
      let code = 0; for (let i = 0; i < width; i++, bit++) code |= (data[bit >> 3] >> (bit & 7) & 1) << i;
      if (code === 256) { reset(); continue; } if (code === 257) break;
      const entry = codes[code] || [...previous, previous[0]];
      pixels.push(...entry); if (previous && codes.length < 4096) codes.push([...previous, entry[0]]);
      previous = entry; if (codes.length === 1 << width && width < 12) width++;
    }
    frames.push(pixels);
  }
  return { frames, palette };
}
test('a GIF holds the frames it was given', () => {
  const size = 90, colours = [[250, 100, 60], [20, 20, 30], [255, 255, 255], [60, 110, 250]];
  // Enough change from pixel to pixel to fill the code table more than once.
  const make = seed => { const data = new Uint8ClampedArray(size * size * 4); let state = seed; for (let i = 0; i < size * size; i++) { state = Math.imul(state, 1103515245) + 12345 >>> 0; data.set([...colours[state >>> 16 & 3], 255], i * 4); } return data; };
  const images = [make(1), make(2)], bytes = encodeGif(images, size, size, 8);
  assert.equal(Buffer.from(bytes.slice(0, 6)).toString(), 'GIF89a');
  const { frames, palette } = decodeGif(bytes);
  assert.equal(frames.length, 2);
  frames.forEach((pixels, f) => { assert.equal(pixels.length, size * size); for (let i = 0; i < pixels.length; i++) for (let c = 0; c < 3; c++) if (palette[pixels[i] * 3 + c] !== images[f][i * 4 + c]) assert.fail(`frame ${f} pixel ${i}`); });
});

test('the mood follows what the app is doing', () => {
  const tool = (name, state = 'running') => ({ entries: [{ kind: 'tool', tool: name, state }] });
  assert.equal(moodFor({}), 'idle');
  assert.equal(moodFor({ connected: false, running: true }), 'sleeping');
  assert.equal(moodFor({ running: true, waiting: true }), 'waiting');
  assert.equal(moodFor({ running: true }), 'thinking');
  assert.equal(moodFor({ running: true, activity: tool('shell') }), 'working');
  assert.equal(moodFor({ running: true, activity: tool('web_search') }), 'browsing');
  assert.equal(moodFor({ running: true, activity: tool('shell', 'completed') }), 'thinking');
  assert.equal(moodFor({ failed: true }), 'upset');
  assert.equal(moodFor({ finishedAt: 1000, now: 3000 }), 'happy');
  assert.equal(moodFor({ finishedAt: 1000, now: 9000 }), 'idle');
});

async function folder(t) { const dir = await mkdtemp(join(tmpdir(), 'noids-look-')); t.after(() => rm(dir, { recursive: true, force: true })); return dir; }
test('the look is saved on the laptop, the model gets every option, and its choice is picked up', async t => {
  const dir = await folder(t), file = join(dir, 'avatar.json'), settings = avatarSettings(file);
  await settings.ready();
  assert.deepEqual(settings.current(), DEFAULT_LOOK);
  const options = JSON.parse(await readFile(join(dir, 'look-options.json'), 'utf8'));
  for (const [field, list] of Object.entries(CHOICES)) assert.deepEqual(options.choices[field].map(({ id }) => id), list.map(([id]) => id));
  const look = { ...DEFAULT_LOOK, shape: 'cloud', color: '#9b7cc4' };
  assert.deepEqual(await settings.set({ shape: 'cloud', color: '#9B7CC4', extra: 'dropped' }), look);
  assert.deepEqual(JSON.parse(await readFile(file, 'utf8')), { version: 3, look, icon: { for: '', version: 0 } });
  assert.equal(await settings.reload(), false);
  await writeFile(file, JSON.stringify({ version: 3, look: { ...look, eyes: 'wink' }, icon: { for: '', version: 0 } }));
  assert.equal(await settings.reload(), true);
  assert.equal(settings.current().eyes, 'wink');
});

test('a bread from before the rename becomes a noid and keeps the name it was given', async t => {
  const dir = await folder(t), file = join(dir, 'avatar.json');
  for (const [name, expected] of [['Pip', 'Pip'], ['Hot Cross Buns', DEFAULT_LOOK.name]]) {
    await writeFile(file, JSON.stringify({ version: 2, look: { kind: 'croissant', color: '#336699', hat: 'beret', name }, icon: { for: 'x', version: 4 } }));
    const settings = avatarSettings(file); await settings.ready();
    assert.deepEqual(settings.current(), { ...DEFAULT_LOOK, name: expected });
    assert.equal(settings.icon().current, false);
  }
});

const png = size => { const bytes = Buffer.alloc(40); Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]).copy(bytes); bytes.writeUInt32BE(13, 8); bytes.write('IHDR', 12, 'latin1'); bytes.writeUInt32BE(size, 16); bytes.writeUInt32BE(size, 20); return bytes; };
test('icons are square PNGs kept for the current look', async t => {
  assert.equal(validIcon(png(192), 192), true); assert.equal(validIcon(png(192), 512), false); assert.equal(validIcon(Buffer.from('<svg>'), 32), false);
  const settings = avatarSettings(join(await folder(t), 'avatar.json')); await settings.ready();
  const images = Object.fromEntries(ICON_SIZES.map(size => [size, png(size).toString('base64')]));
  await assert.rejects(settings.setIcons(lookKey({ shape: 'star' }), images), /changed/);
  await assert.rejects(settings.setIcons(lookKey(DEFAULT_LOOK), { ...images, 192: png(32).toString('base64') }), /not valid/);
  assert.deepEqual(await settings.setIcons(lookKey(DEFAULT_LOOK), images), { current: true, want: lookKey(DEFAULT_LOOK), version: 1 });
  await settings.set({ shape: 'star' });
  assert.deepEqual(settings.icon(), { current: false, want: lookKey({ shape: 'star' }), version: 1 });
  assert.deepEqual(await settings.iconBytes(32), png(32));
});

test('chat messages about the noid are left to the model', () => {
  for (const text of ['Make my noid a star', 'i want my guy to be blue and bouncy', 'call yourself Pip']) assert.equal(chatControl(text), undefined, text);
});
