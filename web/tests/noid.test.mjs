import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { COLORS, DEFAULT_LOOK, lookFor, lookKey, MOODS, moodFor, normalLook } from '../public/noid-look.mjs';
import { MARKS, PARTS, readDrawing, SHAPES, trace } from '../public/noid-shapes.mjs';
import { drawing, morph, mountNoid, noidElement, noidMarkup, pose, STILL } from '../public/noid.mjs';
import { chatControl } from '../public/chat-controls.mjs';
import { avatarSettings, ICON_SIZES, validIcon } from '../avatar-settings.mjs';

const own = '10 80, 50 10!, 90 80 / @ 42 58, 58 58';
test('a look keeps only what can be drawn', () => {
  assert.deepEqual(normalLook({ line: 'clock', color: '#C4460B', eyes: 'one' }), { line: 'clock', color: '#c4460b', reason: SHAPES.find(shape => shape.id === 'clock').reason, name: DEFAULT_LOOK.name });
  assert.deepEqual(normalLook({ points: own, line: 'clock', reason: 'a <b>tent</b>' }), { points: own, color: DEFAULT_LOOK.color, reason: 'a b tent /b', name: DEFAULT_LOOK.name });
  for (const value of [null, 'star', 7, { color: 'red; background:url(x)', shape: 'star' }, { points: '' }]) assert.deepEqual(normalLook(value), DEFAULT_LOOK);
  // One drawn in an older form is a plain shape, the same each time, until it is drawn again.
  const old = normalLook({ points: '10 80, 50 10!, 90 80, 10 80', color: '#c4460b' });
  assert.equal(old.points, undefined); assert.ok(SHAPES.find(shape => shape.id === old.line).plain); assert.deepEqual(normalLook({ points: '10 80, 50 10!, 90 80, 10 80', color: '#c4460b' }), old);
});

test('a drawing is a few filled pieces with two eyes on them', () => {
  for (const text of ['', '10 80, 50 10!, 90 80', '10 80, 90 80 / @ 42 58, 58 58', '10 80, 50 101, 90 80 / @ 42 58, 58 58', '10 80, x, 90 80 / @ 42 58, 58 58', '40 60, 50 40, 60 60 / @ 44 56, 56 56', own + ' / @ 42 58, 58 58', '10 80, 50 10!, 90 80 / @ 12 12, 58 58',
    '10 80, 50 10!, 90 80 / @ 50 58, 54 58', '10 80, 50 10!, 90 80 / @ o 42 58 9 9', 'o 50 50 40 40 / o 90 50 2 2 / @ 42 58, 58 58', Array(7).fill('10 80, 50 10!, 90 80').join(' / ') + ' / @ 42 58, 58 58', Array(95).fill('1 1').join(', ') + ' / @ 42 58, 58 58', 7, undefined]) assert.equal(readDrawing(text), undefined, String(text));
  assert.deepEqual(readDrawing(own).parts[0][1], { x: 50, y: 10, sharp: true });
  assert.equal(readDrawing('o 50 50 40 40 / ~ 30 70, 70 70 / ~ o 50 50 20 20 / @ 42 48, 58 48').marks.length, 2);
  for (const shape of SHAPES) {
    const read = readDrawing(shape.points); assert.ok(read, shape.id); assert.ok(shape.reason.length < 100);
    const { outlines, used, marks, marked, eyes } = trace(read, 56, 41);
    assert.equal(outlines.length, PARTS); assert.equal(marks.length, MARKS); assert.equal(used, read.parts.length); assert.equal(marked.filter(Boolean).length, read.marks.length, shape.id + ' has a mark off its shape');
    for (const places of [...outlines, ...marks, eyes]) for (let i = 0; i < places.length; i += 2) assert.ok(Math.hypot(places[i], places[i + 1]) < 41.01, shape.id);
    for (const places of outlines.slice(0, used)) for (let i = 2; i < places.length; i += 2) assert.ok(Math.hypot(places[i] - places[i - 2], places[i + 1] - places[i - 1]) < 9, shape.id + ' has a gap');
  }
  assert.equal(new Set(SHAPES.map(shape => shape.id)).size, SHAPES.length);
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
  // A task's shape never claims to stand for something it does not.
  for (let i = 0; i < 40; i++) assert.ok(SHAPES.find(shape => shape.id === lookFor('work-' + i).line).plain);
});

const spots = at => { const turn = at.turn * Math.PI / 180, out = []; for (let i = 0; i < at.points.length; i += 2) { const x = at.points[i] * at.wide, y = at.points[i + 1] * at.tall; out.push(x * Math.cos(turn) - y * Math.sin(turn) + at.x, x * Math.sin(turn) + y * Math.cos(turn) + at.y); } return out; };
test('every shape loops in every mood without a jump and stays in view', () => {
  for (const { id } of SHAPES) for (const mood of MOODS) {
    const look = normalLook({ line: id }), start = spots(pose(look, mood, 0)), end = spots(pose(look, mood, 1 - 1e-9));
    start.forEach((value, i) => { assert.ok(Number.isFinite(value)); assert.ok(Math.abs(value - end[i]) < .01, `${id} ${mood} jumps`); });
    for (let p = 0; p < 1; p += .05) assert.ok(Math.max(...spots(pose(look, mood, p)).map(Math.abs)) < 50, `${id} ${mood} leaves the frame`);
    if (mood !== 'sleeping' && mood !== 'upset') assert.equal(pose(look, mood, STILL).open, 1, `${id} ${mood} blinks when still`);
  }
});

test('noids differ in every mood, and helpers circle the noid', () => {
  for (const mood of MOODS) assert.ok(new Set(SHAPES.map(({ id }) => spots(pose(normalLook({ line: id }), mood, .3)).map(Math.round).join())).size >= SHAPES.length - 1, mood); // two of them are hearts
  for (const mood of MOODS) for (const tile of [false, true]) { const text = noidMarkup({ points: own }, { mood, tile, phase: .02 }); assert.match(text, /^<svg /); assert.doesNotMatch(text, /NaN|undefined|Infinity/); }
  const dots = helpers => drawing(DEFAULT_LOOK, pose(DEFAULT_LOOK, 'idle', .1, { helpers }))[2][2].filter(([, attributes]) => attributes.r > 0).length;
  assert.deepEqual([0, 1, 3, 20].map(dots), [0, 1, 3, 9]);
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
test('only the words are saved, and the backend gets the shapes and colours', async t => {
  const dir = await folder(t), file = join(dir, 'avatar.json'), settings = avatarSettings(file);
  await settings.ready();
  assert.deepEqual(settings.current(), DEFAULT_LOOK);
  const options = JSON.parse(await readFile(join(dir, 'look-options.json'), 'utf8'));
  assert.deepEqual(options.lines, SHAPES.map(shape => ({ ...shape }))); assert.deepEqual(options.colors, COLORS.map(([id, label]) => ({ id, label })));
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
  const fox = { points: own, color: '#c8202f', reason: 'a fox, after the name' };
  await settings.redraw(); assert.deepEqual(asked, [], 'an unnamed noid keeps its own shape');

  await settings.set({ name: 'Foxy' });
  const first = settings.redraw(); await until(() => asked.length === 1);
  assert.equal(settings.status(), 'drawing'); assert.equal(settings.current().line, DEFAULT_LOOK.line, 'the old drawing stays meanwhile');
  waiting[0].resolve(fox); await first;
  assert.deepEqual(settings.current(), { points: fox.points, color: fox.color, reason: fox.reason, name: 'Foxy' });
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

test('a noid drawn as one line is drawn again', async t => {
  const file = join(await folder(t), 'avatar.json'), asked = [];
  await writeFile(file, JSON.stringify({ version: 4, look: { points: '10 80, 50 10!, 90 80, 10 80', color: '#c8202f', reason: 'a ball', name: 'Ball' }, drawn: 'Ball', icon: { for: '', version: 0 } }));
  const settings = avatarSettings(file, { draw: async words => { asked.push(words); return { points: own, color: '#c4460b', reason: 'a ball' }; } });
  await settings.ready();
  assert.equal(settings.current().points, undefined); assert.equal(settings.current().name, 'Ball');
  await settings.redraw(); await settings.redraw();
  assert.deepEqual(asked, [{ name: 'Ball', about: '' }]); assert.equal(settings.current().color, '#c4460b');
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

test('a new shape unfolds out of a ball, body first', () => {
  const old = normalLook({ line: 'house' }), next = normalLook({ line: 'cat' }), ball = pose(old, 'becoming', 0), end = spots(pose(old, 'becoming', 1 - 1e-9));
  spots(ball).forEach((value, i) => assert.ok(Math.abs(value - end[i]) < .01, 'the ball jumps'));
  for (let p = 0; p < 1; p += .05) assert.ok(Math.max(...spots(pose(old, 'becoming', p)).map(Math.abs)) < 50);
  const to = pose(next, 'idle', STILL);
  assert.deepEqual(morph(ball, to, 0).points, ball.points); morph(ball, to, 1).points.forEach((value, i) => assert.ok(Math.abs(value - to.points[i]) < 1e-9));
  morph(ball, to, 1).eyes.forEach((value, i) => assert.ok(Math.abs(value - to.eyes[i]) < 1e-9)); assert.ok(morph(ball, to, .5).spots.every(value => value < .01), 'its marks show before its shape');
});

test('its eyes close to sleep, smile when done and look up to think', () => {
  const look = normalLook({ line: 'cat' });
  assert.equal(pose(look, 'sleeping', STILL).open, 0); assert.equal(pose(look, 'happy', STILL).joy, 1); assert.ok(pose(look, 'thinking', STILL).gy < -.5);
  const open = Array.from({ length: 100 }, (_, i) => pose(look, 'idle', i / 100).open); assert.ok(Math.min(...open) < .4 && open.filter(value => value < 1).length < 10, 'it blinks once, quickly');
});

test('a live noid runs through colours while it is drawn, then melts into its new shape and colour', () => {
  const { window } = new JSDOM('<body></body>'), frames = []; window.requestAnimationFrame = run => frames.push(run); window.cancelAnimationFrame = () => {};
  const svg = noidElement(window.document); window.document.body.append(svg);
  const noid = mountNoid(svg, { look: { ...DEFAULT_LOOK }, follow: false }), stroke = () => svg.querySelector('path').getAttribute('stroke'), line = () => svg.querySelector('path').getAttribute('d');
  let time = 0; const run = seconds => { const seen = new Set(); for (const end = time + seconds * 1000; time < end;) { time += 40; frames.shift()(time); seen.add(stroke()); } return seen; };
  run(.5); noid.setBecoming(true); assert.ok(run(3).size > 30, 'the colour stands still while it is drawn');
  const before = line(); noid.setLook({ points: own, color: '#c8202f', name: 'Pip' }); run(.04); assert.notEqual(stroke(), '#c8202f');
  const seen = run(1.7); assert.ok(seen.size > 20, 'the colour jumped'); assert.equal(stroke(), '#c8202f'); assert.notEqual(line(), before); noid.dispose();
});
