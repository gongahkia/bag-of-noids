import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { COLORS, DEFAULT_LOOK, lookFor, lookKey, MOODS, moodFor, normalLook } from '../public/noid-look.mjs';
import { LINES, linePoints, trace } from '../public/noid-lines.mjs';
import { drawing, morph, mountNoid, noidElement, noidMarkup, pose, STILL } from '../public/noid.mjs';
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

test('a noid drawn when there was a circle round it is drawn again', async t => {
  const file = join(await folder(t), 'avatar.json'), asked = [];
  await writeFile(file, JSON.stringify({ version: 3, look: { points: own, round: true, color: '#c8202f', reason: 'a ball', name: 'Ball' }, drawn: 'Ball', icon: { for: '', version: 0 } }));
  const settings = avatarSettings(file, { draw: async words => { asked.push(words); return { points: '10 80, 50 10!, 90 80, 10 80', color: '#c4460b', reason: 'a ball' }; } });
  await settings.ready();
  assert.deepEqual(settings.current(), { points: own, color: '#c8202f', reason: 'a ball', name: 'Ball' });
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

test('a new line is wound out of a ball of string, one end first', () => {
  const old = normalLook({ line: LINES[0].id }), next = normalLook({ points: own }), ball = pose(old, 'becoming', 0), end = spots(pose(old, 'becoming', 1 - 1e-9));
  spots(ball).forEach((value, i) => assert.ok(Math.abs(value - end[i]) < .01, 'the ball jumps'));
  for (let p = 0; p < 1; p += .05) assert.ok(Math.max(...spots(pose(old, 'becoming', p)).map(Math.abs)) < 50);
  const to = pose(next, 'idle', STILL), far = (at, i) => Math.hypot(at.points[i] - to.points[i], at.points[i + 1] - to.points[i + 1]);
  assert.deepEqual(morph(ball, to, 0).points, ball.points); morph(ball, to, 1).points.forEach((value, i) => assert.ok(Math.abs(value - to.points[i]) < 1e-9));
  const half = morph(ball, to, .6); assert.ok(far(half, 0) < far(ball, 0) * .3 && far(half, half.points.length - 2) > far(ball, half.points.length - 2) * .3);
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
