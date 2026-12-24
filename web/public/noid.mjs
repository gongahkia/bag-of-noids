// Draws a noid and moves it: one bold thing in one colour with two eyes. pose()
// works out one instant: where its edges, marks and eyes are, and how the whole of
// it is moved. Everything in it repeats exactly every LOOP seconds, so any mood is
// also a seamless GIF. A live noid eases from one pose to the next, which is why it
// melts between moods. While its new shape is being drawn (`becoming`) it rolls
// itself into a ball and runs through the app's colours; then it unfolds into the
// new shape and settles on its colour.
import { COLORS, hashText, normalLook, pointsOf } from './noid-look.mjs';
import { MARKS, PARTS, readDrawing, trace } from './noid-shapes.mjs';

export const LOOP = 4;
// The moment shown when a noid does not move; its eyes are open then.
export const STILL = .6;
const EACH = 56, REACH = 41, EDGE = 5, TAU = Math.PI * 2;
// Seconds the unfolding takes, how much later its last part lets go, and seconds on each colour.
const MORPH = 1.3, TRAIL = .4, HUE = .9;
// What a click makes it do, in turn, and how many seconds each takes.
const PLAY = { hop: .7, spin: .8, wobble: .8, wink: .9, startle: .8 }, POKES = ['hop', 'spin', 'wobble'];
const clamp = (value, low, high) => Math.min(high, Math.max(low, value));
const smooth = value => { const t = clamp(value, 0, 1); return t * t * (3 - 2 * t); };
const mix = (from, to, amount) => from + (to - from) * amount;

// Each shape, and what sets its noid apart: how it idles, when it blinks and
// which way it leans first.
const kept = new Map(), GAITS = ['float', 'sway', 'breathe', 'bob', 'peek'];
function shapeOf(look) {
  const text = pointsOf(look);
  if (!kept.has(text)) {
    if (kept.size > 200) kept.clear();
    const hash = hashText(text);
    kept.set(text, { ...trace(readDrawing(text), EACH, REACH), gait: GAITS[hash % GAITS.length], blink: .74 + (hash >>> 4) % 16 / 100, turns: hash >>> 14 & 1 ? 1 : -1 });
  }
  return kept.get(text);
}

// `helpers` is how many noids are working for this one: each is a dot round it.
export function pose(look, mood = 'idle', phase = 0, { helpers = 0 } = {}) {
  const p = ((phase % 1) + 1) % 1, wave = (cycles, offset = 0) => Math.sin(TAU * (cycles * p + offset));
  const { outlines, used, marks, marked, eyes, gait, blink, turns } = shapeOf(look);
  // glance: where the pupils are, of 1. open: how far the eyes are open. joy: eyes
  // squeezed shut in a smile. wake: how big the eyes are.
  let x = 0, y = 0, tilt = 0, wide = 1, tall = 1, fade = 0, alert = 0, gx = .35 * wave(1), gy = .12 * wave(1, .3), open = 1, joy = 0, wake = 1, rolled = 0;
  const shut = at => 1 - Math.max(0, 1 - Math.abs(p - at) / .028);
  open = shut(blink);
  if (mood === 'becoming') {
    rolled = 1; y = -3 * Math.abs(wave(2)); wide = 1 + .06 * wave(4); tall = 1 - .06 * wave(4); gx = .8 * Math.cos(TAU * 2 * p); gy = .8 * wave(2); open = 1; wake = 1.1;
  } else if (mood === 'thinking') {
    tilt = 7 * wave(1) * turns; y = 1.2 * wave(2); gx = .75 * wave(1) * turns; gy = -.8;
  } else if (mood === 'working') {
    const beat = Math.abs(wave(4)); y = 1 - 3.2 * beat; wide = 1.03 - .05 * beat; tall = .97 + .05 * beat; tilt = 2.5 * wave(2) * turns; gx = .6 * Math.sign(wave(4)) * smooth(Math.abs(wave(4)) * 3); gy = .55;
  } else if (mood === 'browsing') {
    const side = smooth(.5 + wave(1) * .9) * 2 - 1; x = 4 * side; tilt = 6 * side; gx = side; gy = .1;
  } else if (mood === 'waiting') {
    // It hops to be noticed, wide eyed, with an exclamation mark beside it.
    const lift = Math.max(0, wave(2)), land = (1 - lift) ** 6; y = 2 - 7 * lift; wide = 1 + .06 * land; tall = 1 - .07 * land; alert = 1; wake = 1.16; gx = 0; gy = 0;
  } else if (mood === 'happy') {
    y = 1 - 6 * Math.abs(wave(2)); tilt = 360 * smooth(p * 2) * turns; joy = 1;
  } else if (mood === 'sleeping') {
    fade = .45; y = 5; tall = .86 + .04 * wave(1); wide = 1.05 - .02 * wave(1); tilt = 5 * turns; open = 0; gx = gy = 0;
  } else if (mood === 'upset') {
    x = 1.4 * wave(8) * (p < .4 ? Math.sin(Math.PI * p / .4) : 0); y = 4; tilt = -7 * turns; tall = .92; fade = .25; gx = -.2; gy = .8; open = Math.min(open, .6);
  } else if (gait === 'float') { y = 2 * wave(1); tilt = 3 * wave(1, .2); }
  else if (gait === 'sway') { tilt = 6 * wave(1); x = 1.4 * wave(1); }
  else if (gait === 'breathe') { wide = 1 + .025 * wave(2); tall = 1 - .025 * wave(2); }
  else if (gait === 'bob') { y = -2.2 * Math.abs(wave(2)); tilt = 2 * wave(1); }
  else { tilt = 5 * wave(1); gx = .9 * wave(1); }
  let edges = outlines, spots = marked, look2 = eyes;
  if (rolled) {
    // Every part of it is the same soft ball, so nothing is left out in the open.
    const ball = [];
    for (let i = 0; i < EACH; i++) { const a = TAU * i / EACH, r = 27 + 1.8 * Math.sin(3 * a + TAU * 2 * p) + 1.2 * Math.sin(5 * a - TAU * 3 * p); ball.push(r * Math.sin(a), -r * Math.cos(a)); }
    edges = Array.from({ length: PARTS }, () => ball); spots = marked.map(() => 0); look2 = [-10.5, -2, 10.5, -2];
  }
  const dots = Math.min(9, Math.max(0, helpers));
  const satellites = Array.from({ length: 9 }, (_, i) => { const angle = TAU * (p + i / Math.max(1, dots)); return { x: 46 * Math.sin(angle), y: -46 * Math.cos(angle), size: i < dots ? 3.4 : 0 }; });
  // Three thought bubbles puff up beside it, one after another, and drift off.
  const bubbles = [[84, 27, 2.6], [92, 17, 3.8], [103, 5, 5.4]].map(([bx, by, r], i) => {
    const t = (2 * p + 1 - .11 * i) % 1, puff = mood !== 'thinking' ? 0 : smooth(t / .2) * (1 - smooth((t - .66) / .2));
    return { x: bx, y: by - 3 * smooth((t - .6) / .3), size: r * (.3 + .7 * puff), seen: puff };
  });
  const apart = Math.hypot(look2[0] - look2[2], look2[1] - look2[3]);
  return { points: edges.flat(), shown: Array.from({ length: PARTS }, (_, i) => rolled || i < used ? 1 : 0), marks: marks.flat(), spots, eyes: look2, eye: clamp(apart * .36, 4.6, 8.6), gx, gy, open, joy, wake, x, y, turn: tilt, wide, tall, fade, alert, satellites, wink: 0, bubbles };
}

// `lids` is for the eyelids, which are quicker than the rest.
function ease(from, to, amount, lids = amount) {
  if (typeof to === 'number') return mix(from, to, amount);
  if (Array.isArray(to)) return to.map((value, i) => ease(from[i], value, amount));
  return Object.fromEntries(Object.entries(to).map(([key, value]) => [key, ease(from[key], value, key === 'open' ? lids : amount)]));
}

// Part of the way from one pose to another, its first outline going first.
export function morph(from, to, amount) {
  const at = ease(from, to, smooth(amount)), late = i => smooth(amount * (1 + TRAIL) - TRAIL * i / (PARTS - 1));
  at.points = to.points.map((value, i) => mix(from.points[i], value, late(Math.floor(i / (EACH * 2)))));
  // Its marks come in once there is a shape for them to lie on.
  at.marks = amount < .5 ? from.marks : to.marks; at.spots = (amount < .5 ? from : to).spots.map(value => value * Math.abs(1 - 2 * smooth(amount)));
  return at;
}

const n = value => Math.round(value * 100) / 100;
const channels = color => [1, 3, 5].map(at => parseInt(color.slice(at, at + 2), 16));
export function blend(from, to, amount) {
  const a = channels(from), b = channels(to);
  return '#' + a.map((value, i) => Math.round(mix(value, b[i], amount)).toString(16).padStart(2, '0')).join('');
}
function path(points, from, count, closed) {
  let d = '';
  for (let i = from; i < from + count; i += 2) d += (i > from ? 'L' : 'M') + n(points[i]) + ' ' + n(points[i + 1]);
  return closed ? d + 'Z' : d;
}

// One instant as a plain tree of [tag, attributes, children], for both the live
// SVG and the text of a still. `small` is for the size of text: bigger eyes and
// no fine marks. `tile` draws it in white, on a tile of its colour.
export function drawing(look, at, { small = false, tile = false } = {}) {
  const color = tile ? '#ffffff' : blend(look.color, '#a9a6a0', at.fade), dark = blend(tile ? look.color : color, '#1a1208', tile ? 0 : .36);
  const white = tile ? look.color : '#ffffff', pupil = tile ? '#ffffff' : '#1f160d';
  const body = [], round = { 'stroke-linecap': 'round', 'stroke-linejoin': 'round' };
  for (let i = 0; i < PARTS; i++) {
    const seen = at.shown[i] > .02;
    body.push(['path', { d: seen ? path(at.points, i * EACH * 2, EACH * 2, true) : '', fill: color, stroke: color, 'stroke-width': n(EDGE * Math.min(1, at.shown[i] * 2)), ...round }]);
  }
  for (let i = 0; i < MARKS; i++) body.push(['path', { d: at.spots[i] > .02 ? path(at.marks, i * EACH, EACH, false) : '', fill: 'none', stroke: dark, 'stroke-width': n((small ? 4.4 : 3.2) * at.spots[i]), ...round }]);
  // Two eyes never run into each other, however close they sit.
  const size = at.eye * at.wake * (small ? 1.22 : 1);
  for (const i of [0, 2]) {
    // a wink is one eye smiling shut.
    const ex = at.eyes[i], ey = at.eyes[i + 1], w = size * .8, joy = i ? Math.max(at.joy, at.wink) : at.joy, tallness = clamp(at.open, .02, 1) * (1 - joy), closed = Math.max(joy, at.open < .22 ? 1 - at.open / .22 : 0), bend = joy > .5 ? -size * .9 : size * .35;
    body.push(['ellipse', { cx: n(ex), cy: n(ey), rx: n(size), ry: n(size * tallness), fill: white, 'fill-opacity': n(1 - closed) }]);
    body.push(['ellipse', { cx: n(ex + at.gx * size * .42), cy: n(ey + at.gy * size * .42 * tallness), rx: n(size * .52), ry: n(size * .52 * tallness), fill: pupil, 'fill-opacity': n(1 - closed) }]);
    body.push(['path', { d: `M${n(ex - w)} ${n(ey)}Q${n(ex)} ${n(ey + bend)} ${n(ex + w)} ${n(ey)}`, fill: 'none', stroke: white, 'stroke-width': n(size * .36), 'stroke-opacity': n(closed), ...round }]);
  }
  return [
    ['g', { transform: `translate(${n(50 + at.x)} ${n(50 + at.y)}) rotate(${n(at.turn)}) scale(${n(at.wide)} ${n(at.tall)})` }, body],
    ['g', { transform: `translate(91 ${n(17 + at.y * .4)})`, 'fill-opacity': n(at.alert) }, [
      ['rect', { x: small ? -4.5 : -3.4, y: -12, width: small ? 9 : 6.8, height: 16, rx: small ? 4.5 : 3.4, fill: color }], ['circle', { cx: 0, cy: 11, r: small ? 5 : 3.9, fill: color }]]],
    ['g', {}, at.satellites.map(dot => ['circle', { cx: n(50 + dot.x), cy: n(50 + dot.y), r: n(Math.max(0, dot.size)), fill: color }])],
    ['g', {}, at.bubbles.map(dot => ['circle', { cx: n(dot.x), cy: n(dot.y), r: n(dot.size), fill: color, 'fill-opacity': n(dot.seen) }])],
  ];
}

const text = nodes => nodes.map(([tag, attributes, children = []]) => `<${tag}${Object.entries(attributes).map(([key, value]) => ` ${key}="${value}"`).join('')}>${text(children)}</${tag}>`).join('');
// A still as SVG text: the noid in its colour, or in white on a tile of it with
// corners rounded by `round`.
export function noidMarkup(look, { mood = 'idle', phase = STILL, size = 100, tile = false, round = 0, scale = 1, small = false, helpers = 0 } = {}) {
  const value = normalLook(look), inside = text(drawing(value, pose(value, mood, phase, { helpers }), { small, tile }));
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}" viewBox="0 0 100 100">${tile ? `<rect width="100" height="100" rx="${round}" fill="${value.color}"/>` : ''}<g transform="translate(${n(50 - 50 * scale)} ${n(50 - 50 * scale)}) scale(${scale})">${inside}</g></svg>`;
}

const SVG = 'http://www.w3.org/2000/svg';
function patch(parent, nodes) {
  nodes.forEach(([tag, attributes, children = []], i) => {
    let node = parent.childNodes[i];
    if (!node || node.nodeName !== tag) { const made = parent.ownerDocument.createElementNS(SVG, tag); node ? node.replaceWith(made) : parent.append(made); node = made; node.kept = {}; }
    const kept = node.kept ||= {};
    for (const key of Object.keys(kept)) if (!(key in attributes)) { node.removeAttribute(key); delete kept[key]; }
    for (const [key, value] of Object.entries(attributes)) if (kept[key] !== value) { node.setAttribute(key, value); kept[key] = value; }
    patch(node, children);
  });
  while (parent.childNodes.length > nodes.length) parent.lastChild.remove();
}
export function noidElement(doc = document) {
  const svg = doc.createElementNS(SVG, 'svg');
  svg.setAttribute('viewBox', '0 0 100 100'); svg.setAttribute('aria-hidden', 'true');
  return svg;
}
// A still noid the size of the text beside it, for lists.
export function noidIcon(look, { mood = 'idle', doc = document } = {}) {
  const svg = noidElement(doc), value = normalLook(look);
  svg.setAttribute('class', 'noid-icon');
  patch(svg, drawing(value, pose(value, mood, STILL), { small: true }));
  return svg;
}

// Where the mouse is, shared by every noid on the page. A finger is not followed.
const pointer = { x: 0, y: 0, here: false };
let listening = false;
function listen(view) {
  if (listening) return; listening = true;
  view.addEventListener('pointermove', event => { if (event.pointerType !== 'touch') Object.assign(pointer, { x: event.clientX, y: event.clientY, here: true }); }, { passive: true });
  view.document.documentElement.addEventListener('pointerleave', () => { pointer.here = false; });
  view.addEventListener('blur', () => { pointer.here = false; });
}

// A live noid in `svg`. It rests while the page is hidden and stops for good
// once its SVG has been off the page for a while.
export function mountNoid(svg, { look, mood = 'idle', motion = true, helpers = 0, follow = true, small = false } = {}) {
  const view = svg.ownerDocument.defaultView;
  let current = normalLook(look), now = pose(current, mood, STILL, { helpers }), color = current.color;
  let phase = STILL, last = 0, frame, stopped = false, away = 0, push = 0, pushAt = 0, lookX = 0, lookY = 0;
  let becoming = false, becameAt = 0, change, play = '', playAt = 0, poked = -1;
  const paint = () => patch(svg, drawing({ ...current, color }, now, { small }));
  const still = () => { change = undefined; now = pose(current, mood, STILL, { helpers }); color = current.color; paint(); };
  function step(time) {
    frame = undefined;
    if (stopped) return;
    if (!svg.isConnected) { away ||= time; if (time - away > 5000) { stopped = true; return; } } else away = 0;
    frame = view.requestAnimationFrame(step);
    const passed = Math.min(.1, (time - last) / 1000);
    if (passed < 1 / 34 || !svg.isConnected) return;
    last = time; phase = (phase + passed / LOOP) % 1;
    const next = pose(current, becoming ? 'becoming' : mood, phase, { helpers });
    // It leans after the mouse and looks at it.
    let wantX = 0, wantY = 0;
    if (follow && pointer.here && !['sleeping', 'browsing', 'happy'].includes(mood)) {
      const box = svg.getBoundingClientRect(), dx = pointer.x - box.left - box.width / 2, dy = pointer.y - box.top - box.height / 2, far = Math.hypot(dx, dy) || 1;
      const reach = Math.min(1, far / 160); wantX = dx / far * reach; wantY = dy / far * reach;
    }
    const quick = 1 - Math.exp(-passed * 9);
    lookX = mix(lookX, wantX, quick); lookY = mix(lookY, wantY, quick);
    next.x += 3 * lookX; next.y += 2.5 * lookY;
    const near = Math.min(1, Math.hypot(lookX, lookY) * 1.6);
    if (near > .01) {
      // Its eyes go towards the page's direction, whichever way it has turned.
      const turn = -next.turn * Math.PI / 180, wx = lookX * Math.cos(turn) - lookY * Math.sin(turn), wy = lookX * Math.sin(turn) + lookY * Math.cos(turn);
      next.gx = mix(next.gx, wx, near); next.gy = mix(next.gy, wy, near);
    }
    // A nudge squashes it, and it wobbles and settles.
    if (push > .01) {
      const since = (time - pushAt) / 1000; push *= Math.exp(-passed * 2.6);
      next.wide += .14 * push * Math.sin(since * 15); next.tall -= .14 * push * Math.sin(since * 15);
    }
    if (play) {
      const t = (time - (playAt ||= time)) / 1000 / PLAY[play];
      if (t >= 1) play = '';
      else {
        const arc = Math.sin(Math.PI * t), glad = smooth(Math.min(t, 1 - t) * 8);
        if (play === 'hop') { next.y -= 11 * Math.max(0, Math.sin(Math.PI * (t * 1.3 - .15))); next.wide += .1 * Math.cos(TAU * t * 1.5); next.tall -= .1 * Math.cos(TAU * t * 1.5); }
        else if (play === 'spin') next.turn += 360 * smooth(t);
        else if (play === 'wobble') next.turn += 12 * Math.sin(TAU * 2 * t) * (1 - t);
        else if (play === 'startle') { next.y -= 6 * arc; next.tall += .1 * arc; next.wake = 1.25; next.open = 1; }
        if (play === 'wink') next.wink = glad; else if (play !== 'startle') next.joy = Math.max(next.joy, glad);
      }
    }
    // A full turn starts over.
    if (now.turn - next.turn > 180) now.turn -= 360; else if (next.turn - now.turn > 180) now.turn += 360;
    if (change) {
      change.at ??= time;
      // It keeps turning as it unfolds, so it starts from where it would be now.
      const amount = clamp((time - change.at) / 1000 / MORPH, 0, 1), turn = ((change.from.turn - next.turn) % 360 + 540) % 360 - 180;
      now = morph({ ...change.from, turn: next.turn + turn }, next, amount); color = blend(change.color, current.color, smooth(amount));
      if (amount === 1) change = undefined;
    } else now = ease(now, next, 1 - Math.exp(-passed * (becoming ? 5 : 11)), 1 - Math.exp(-passed * 30));
    if (change) { /* its colour goes with its shape */ } else if (becoming) {
      const at = (time - becameAt) / 1000 / HUE, first = COLORS.findIndex(([value]) => value === current.color), hue = i => COLORS[(first + 4 * i) % COLORS.length]?.[0] || current.color;
      color = blend(color, blend(hue(Math.floor(at) + 1), hue(Math.floor(at) + 2), smooth(at % 1)), quick / 2);
    } else if (color !== current.color) { const near = blend(color, current.color, quick); color = near === color ? current.color : near; }
    paint();
  }
  paint();
  if (motion) { listen(view); frame = view.requestAnimationFrame(step); }
  return {
    setLook(next) {
      const before = current; current = normalLook(next);
      if (!motion) return still();
      if (pointsOf(before) !== pointsOf(current) || before.color !== current.color) { change = { from: now, color }; becoming = false; }
    },
    // Its new shape is being drawn: it is a ball until setLook or false.
    setBecoming(next) {
      if (becoming === !!next || !motion) return;
      becoming = !!next; if (becoming) { becameAt = last; change = undefined; } else if (!change) change = { from: now, color };
    },
    setMood(next) { if (mood === next) return; mood = next; if (!motion) still(); },
    setHelpers(next) { if (helpers === next) return; helpers = next; if (!motion) still(); },
    // Something happened (a press, a keystroke, words arriving): wobble.
    nudge(amount = 1) { if (push < .05) pushAt = last; push = Math.min(1.2, push + amount); },
    // It was clicked: it smiles and hops, spins or wobbles, a different one each time.
    poke(moves = POKES) { if (!motion || play) return; poked = (poked + 1) % moves.length; play = moves[poked]; playAt = 0; },
    dispose() { stopped = true; if (frame) view.cancelAnimationFrame(frame); },
  };
}

// ---------- pictures ----------

async function paintInto(context, markup, size) {
  const image = new Image();
  image.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(markup);
  await image.decode();
  context.clearRect(0, 0, size, size); context.drawImage(image, 0, 0, size, size);
}
// The noid in white on a tile of its colour: big icons keep inside the part
// phones leave when they crop, small ones have rounded corners and bigger eyes.
export async function noidIcons(look, sizes = [512, 192, 32]) {
  const icons = {};
  for (const size of sizes) {
    const canvas = document.createElement('canvas'), context = canvas.getContext('2d'), big = size >= 100;
    canvas.width = canvas.height = size;
    await paintInto(context, noidMarkup(look, { size, tile: true, round: big ? 0 : 24, scale: big ? .8 : .94, small: !big }), size);
    icons[size] = await new Promise((done, fail) => canvas.toBlob(blob => blob ? done(blob) : fail(new Error('The icon could not be drawn.')), 'image/png'));
  }
  return icons;
}
