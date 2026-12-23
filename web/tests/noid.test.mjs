import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { COLORS, DEFAULT_LOOK, lookFor, lookKey, MOODS, moodFor, normalLook } from '../public/noid-look.mjs';
import { inRing, LINES, linePoints, trace } from '../public/noid-lines.mjs';
import { drawing, noidMarkup, pose, STILL } from '../public/noid.mjs';
import { encodeGif } from '../public/gif.mjs';
import { chatControl } from '../public/chat-controls.mjs';
import { avatarSettings, ICON_SIZES, validIcon } from '../avatar-settings.mjs';

const own = '10 80, 50 10!, 90 80, 10 80';
test('a look keeps only what can be drawn', () => {
  assert.deepEqual(normalLook({ line: 'clock', color: '#C4460B', eyes: 'one' }), { line: 'clock', color: '#c4460b', reason: LINES.find(line => line.id === 'clock').reason, name: DEFAULT_LOOK.name });
  assert.deepEqual(normalLook({ points: own, line: 'clock', reason: 'a <b>tent</b>' }), { points: own, color: DEFAULT_LOOK.color, reason: 'a b tent /b', name: DEFAULT_LOOK.name });
  for (const value of [null, 'star', 7, { line: 'pizza', color: 'red; background:url(x)', shape: 'star' }, { points: '1 1' }]) assert.deepEqual(normalLook(value), DEFAULT_LOOK);
});

test('a line is a few points inside the paper', () => {
  for (const text of ['', '10 10, 90 90', '10 10, 20 20, 30 101', '10 10, 12 12, 14 14', '10 10, x, 90 90', '-1 10, 20 20, 90 90', Array(65).fill('1 1, 90 90').join(', '), 7, undefined]) assert.equal(linePoints(text), undefined, String(text));
  assert.deepEqual(linePoints(own)[1], { x: 50, y: 10, sharp: true });
  for (const line of LINES) {
    assert.ok(linePoints(line.points), line.id); assert.ok(line.reason.length < 100);
    const places = trace(linePoints(line.points), 140, 38), steps = [];
    for (let i = 0; i < places.length; i += 2) { assert.ok(Math.hypot(places[i], places[i + 1]) < 38.01, line.id); if (i) steps.push(Math.hypot(places[i] - places[i - 2], places[i + 1] - places[i - 1])); }
    assert.ok(Math.max(...steps) < 6, line.id + ' has a gap');
  }
  assert.equal(new Set(LINES.map(line => line.id)).size, LINES.length);
});

test('a name is plain, short and not part of the icons', () => {
  assert.equal(normalLook({ name: '  <b>Pip</b>\n the   noid ' }).name, 'b Pip /b the noid');
  assert.equal(normalLook({ name: 'x'.repeat(40) }).name.length, 24);
  assert.equal(normalLook({ name: '   ' }).name, DEFAULT_LOOK.name);
  assert.equal(lookKey({ name: 'Pip' }), lookKey(DEFAULT_LOOK));
  assert.notEqual(lookKey({ line: 'clock' }), lookKey(DEFAULT_LOOK));
  assert.notEqual(lookKey({ points: own }), lookKey(DEFAULT_LOOK));
});

test('the same task always gets the same noid, and tasks differ', () => {
  assert.deepEqual(lookFor('work-1'), lookFor('work-1'));
  assert.ok(new Set(Array.from({ length: 40 }, (_, i) => lookKey(lookFor('work-' + i)))).size > 25);
  // A task's line never claims to stand for something it does not.
  for (let i = 0; i < 40; i++) assert.ok(LINES.find(line => line.id === lookFor('work-' + i).line).plain);
});

const spots = at => { const turn = at.turn * Math.PI / 180, out = []; for (let i = 0; i < at.points.length; i += 2) { const x = at.points[i] * at.wide, y = at.points[i + 1] * at.tall; out.push(x * Math.cos(turn) - y * Math.sin(turn) + at.x, x * Math.sin(turn) + y * Math.cos(turn) + at.y); } return out; };
test('every line loops in every mood without a jump and stays in view', () => {
  for (const { id } of LINES) for (const mood of MOODS) {
    const look = normalLook({ line: id }), start = spots(pose(look, mood, 0)), end = spots(pose(look, mood, 1 - 1e-9));
    start.forEach((value, i) => { assert.ok(Number.isFinite(value)); assert.ok(Math.abs(value - end[i]) < .01, `${id} ${mood} jumps`); });
    for (let p = 0; p < 1; p += .05) assert.ok(Math.max(...spots(pose(look, mood, p)).map(Math.abs)) < 50, `${id} ${mood} leaves the frame`);
    const at = pose(look, mood, STILL); assert.ok(at.to - at.from > .999, `${id} ${mood} is not whole when still`);
  }
});

test('noids differ in every mood, and helpers circle the noid', () => {
  for (const mood of MOODS.filter(mood => mood !== 'sleeping')) assert.ok(new Set(LINES.map(({ id }) => spots(pose(normalLook({ line: id }), mood, .3)).map(Math.round).join())).size > (['waiting', 'happy'].includes(mood) ? 4 : 20), mood);
  for (const mood of MOODS) for (const tile of [false, true]) { const text = noidMarkup({ points: own }, { mood, tile, phase: .02 }); assert.match(text, /^<svg /); assert.doesNotMatch(text, /NaN|undefined|Infinity/); }
  const dots = helpers => drawing(DEFAULT_LOOK, pose(DEFAULT_LOOK, 'idle', .1, { helpers }))[2][2].filter(([, attributes]) => attributes.r > 0).length;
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
test('only the words are saved, and the backend gets the lines and colours', async t => {
  const dir = await folder(t), file = join(dir, 'avatar.json'), settings = avatarSettings(file);
  await settings.ready();
  assert.deepEqual(settings.current(), DEFAULT_LOOK);
  const options = JSON.parse(await readFile(join(dir, 'look-options.json'), 'utf8'));
  assert.deepEqual(options.lines, LINES.map(line => ({ ...line }))); assert.deepEqual(options.colors, COLORS.map(([id, label]) => ({ id, label })));
  const look = { ...DEFAULT_LOOK, name: 'Pip' };
  assert.deepEqual(await settings.set({ line: 'clock', points: own, color: '#9B7CC4', name: 'Pip' }), look);
  assert.equal(await settings.reload(), false);
  await writeFile(file, JSON.stringify({ version: 3, look: { shape: 'star', name: 'Pop' }, icon: { for: '', version: 0 } }));
  assert.equal(await settings.reload(), true);
  assert.deepEqual(settings.current(), { ...DEFAULT_LOOK, name: 'Pop' });
});

const until = async check => { for (let i = 0; i < 200; i++) { if (check()) return; await new Promise(r => setTimeout(r, 5)); } assert.fail('never happened'); };
test('the noid turns into what it is called, or what it is said to be', async t => {
  const file = join(await folder(t), 'avatar.json'), asked = [], waiting = [];
  const settings = avatarSettings(file, { draw: words => { asked.push(words); return new Promise((resolve, reject) => waiting.push({ resolve, reject })); } });
  await settings.ready();
  const fox = { points: '10 80, 50 10!, 90 80, 10 80', color: '#c8202f', reason: 'a fox, after the name' };
  await settings.redraw(); assert.deepEqual(asked, [], 'an unnamed noid keeps its own line');

  await settings.set({ name: 'Foxy' });
  const first = settings.redraw(); await until(() => asked.length === 1);
  assert.equal(settings.status(), 'drawing'); assert.equal(settings.current().line, DEFAULT_LOOK.line, 'the old drawing stays meanwhile');
  waiting[0].resolve(fox); await first;
  assert.deepEqual(settings.current(), { points: fox.points, round: true, color: fox.color, reason: fox.reason, name: 'Foxy' });
  await settings.redraw(); assert.equal(asked.length, 1, 'already drawn');

  // What it is wins over its name, and a newer wish wins over one still being drawn.
  await settings.set({ name: 'Foxy', about: 'a teapot' }); const teapot = settings.redraw(); await until(() => asked.length === 2);
  await settings.set({ name: 'Foxy', about: 'a kite' }); const kite = settings.redraw(); await until(() => asked.length === 3);
  waiting[1].resolve({ ...fox, reason: 'a teapot' }); await teapot; assert.equal(settings.current().reason, fox.reason);
  waiting[2].reject(new Error('no model')); await kite;
  assert.equal(settings.status(), 'failed'); assert.equal(settings.current().points, fox.points);

  const again = avatarSettings(file, { draw: async () => ({ ...fox, reason: 'a kite' }) }); await again.ready();
  await again.redraw(); assert.equal(again.current().reason, 'a kite'); assert.equal(again.current().about, 'a kite');
  await again.set({ name: '', about: '' }); await again.redraw();
  assert.deepEqual(again.current(), DEFAULT_LOOK);
});

test("the person's own noid is a circle whose line runs on into its drawing", () => {
  const points = inRing(linePoints(own)), edge = points.slice(0, 25);
  assert.ok(edge.every(point => Math.abs(Math.hypot(point.x - 50, point.y - 50) - 46) < .01));
  assert.ok(points.slice(25).every(point => Math.hypot(point.x - 50, point.y - 50) <= 37.01));
  assert.notEqual(lookKey({ points: own, color: '#c8202f' }), lookKey({ points: own, color: '#c8202f', round: true }));
  assert.doesNotMatch(noidMarkup({ points: own, round: true }), /NaN/);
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
  await assert.rejects(settings.setIcons(lookKey({ line: 'clock' }), images), /changed/);
  await assert.rejects(settings.setIcons(lookKey(DEFAULT_LOOK), { ...images, 192: png(32).toString('base64') }), /not valid/);
  assert.deepEqual(await settings.setIcons(lookKey(DEFAULT_LOOK), images), { current: true, want: lookKey(DEFAULT_LOOK), version: 1 });
  await settings.set({ name: 'Pip' });
  assert.deepEqual(settings.icon(), { current: true, want: lookKey(DEFAULT_LOOK), version: 1 });
  assert.deepEqual(await settings.iconBytes(32), png(32));
});

test('chat messages about the noid are left to the model', () => {
  for (const text of ['Make my noid a star', 'i want my guy to be blue and bouncy', 'call yourself Pip']) assert.equal(chatControl(text), undefined, text);
});
