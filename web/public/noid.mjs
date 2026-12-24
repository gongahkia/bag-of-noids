// Draws a noid as one line and moves it. pose() works out one instant: where
// the stroke's COUNT evenly spaced places are, and how the whole of it is moved.
// Everything in it repeats exactly every LOOP seconds, so any mood is also a
// seamless GIF. A live noid eases from one pose to the next, which is why it
// melts between moods. While its new line is being drawn (`becoming`) it winds
// itself into a ball of string and runs through the app's colours; then it unwinds
// into the new line, one end first, and settles on its colour.
import { COLORS, hashText, normalLook, pointsOf } from './noid-look.mjs';
import { linePoints, trace } from './noid-lines.mjs';

export const LOOP = 4;
// The moment shown when a noid does not move; every way of moving has its whole
// line drawn then.
export const STILL = .6;
// How thick the stroke is, of 100 across. Thin lines vanish at the size of text.
export const SMALL = 8;
const WEIGHT = 4.6, COUNT = 180, REACH = 38, TAU = Math.PI * 2;
// Seconds the unwinding takes, how much later its far end lets go, and seconds on each colour.
const MORPH = 1.6, TRAIL = .45, HUE = .9;
const clamp = (value, low, high) => Math.min(high, Math.max(low, value));
const smooth = value => { const t = clamp(value, 0, 1); return t * t * (3 - 2 * t); };
const mix = (from, to, amount) => from + (to - from) * amount;

// Each line, and what sets its noid apart in every mood: how it idles, the shape
// it calls from, how many petals it opens when done and which way it turns.
const kept = new Map(), GAITS = ['float', 'sway', 'pulse', 'ripple', 'draw'];
function lineOf(look) {
  const text = pointsOf(look);
  if (!kept.has(text)) {
    if (kept.size > 200) kept.clear();
    const hash = hashText(text), points = linePoints(pointsOf(look));
    kept.set(text, { places: trace(points, COUNT, REACH), gait: GAITS[hash % GAITS.length], sides: 3 + (hash >>> 4) % 6, petals: 3 + (hash >>> 9) % 7, turns: hash >>> 14 & 1 ? 1 : -1 });
  }
  return kept.get(text);
}

// `helpers` is how many noids are working for this one: each is a dot round it.
export function pose(look, mood = 'idle', phase = 0, { helpers = 0 } = {}) {
  const p = ((phase % 1) + 1) % 1, wave = (cycles, offset = 0) => Math.sin(TAU * (cycles * p + offset));
  const { places, gait, sides, petals, turns } = lineOf(look);
  let x = 0, y = 0, tilt = 0, wide = 1, tall = 1, from = 0, to = 1, fade = 0, alert = 0, across = 0, waves = 0, speed = 0, place;
  if (mood === 'becoming') {
    // A ball of string, rolling: loops that keep crossing in new places.
    tilt = 360 * p * turns; wide = tall = 1 + .05 * wave(2);
    place = a => { const r = 24 + 9 * Math.sin(5 * a + TAU * p) + 3 * wave(1); return [r * Math.sin(3 * a), -r * Math.cos(3 * a + .5 * wave(1))]; };
  } else if (mood === 'thinking') {
    // It comes undone into loops and turns itself over.
    tilt = 360 * p * turns; y = 1.2 * wave(1);
    const loop = 6 + 1.6 * wave(2);
    place = (a, px, py) => [.72 * px + loop * Math.sin(7 * a + TAU * 2 * p), .72 * py + loop * Math.cos(7 * a + TAU * 2 * p)];
  } else if (mood === 'working') {
    across = 2.5; waves = 10; speed = 4; y = .8 - 1.8 * Math.abs(wave(4)); tilt = 3 * wave(2) * turns;
  } else if (mood === 'browsing') {
    const side = smooth(.5 + wave(1) * .9) * 2 - 1; x = 6 * side; tilt = 9 * side; across = .9; waves = 5; speed = 2;
  } else if (mood === 'waiting') {
    // A sign with an exclamation mark, hopping.
    const lift = Math.max(0, wave(2)); y = 2 - 6 * lift; wide = 1 + .05 * (1 - lift) ** 6; tall = 1 - .05 * (1 - lift) ** 6; alert = 1;
    place = a => { const r = 31 * (1 + .07 * Math.cos(sides * a)); return [r * Math.sin(a), -r * Math.cos(a)]; };
  } else if (mood === 'happy') {
    y = 1 - 4 * Math.abs(wave(2)); tilt = 360 * p * turns;
    const size = 1 + .06 * wave(3);
    place = a => { const r = size * (23 + 13 * Math.cos(petals * a + TAU * p)); return [r * Math.sin(a), -r * Math.cos(a)]; };
  } else if (mood === 'sleeping') {
    // The line goes slack.
    fade = .45; tall = 1 + .12 * wave(1);
    place = a => [66 * (a / TAU - .5), 10 + 3 * Math.sin(2 * a - TAU * p)];
  } else if (mood === 'upset') {
    x = 1.4 * wave(8) * (p < .4 ? Math.sin(Math.PI * p / .4) : 0); y = 4; tilt = -7; tall = .86; fade = .25; across = 1.5; waves = 19;
  } else if (gait === 'float') { y = 2 * wave(1); tilt = 3 * wave(1, .2); across = .5; waves = 3; speed = 1; }
  else if (gait === 'sway') { tilt = 8 * wave(1); x = 1.6 * wave(1); }
  else if (gait === 'pulse') wide = tall = 1 + .045 * wave(2);
  else if (gait === 'ripple') { across = 1.3; waves = 4; speed = 2; }
  // It draws itself, rests, and is taken up again from where it began.
  else { to = smooth(p / .42); from = smooth((p - .84) / .16); }
  const points = new Array(COUNT * 2);
  for (let i = 0; i < COUNT; i++) {
    const u = i / (COUNT - 1), px = places[i * 2], py = places[i * 2 + 1];
    let [qx, qy] = place ? place(TAU * u, px, py) : [px, py];
    if (across) {
      const before = Math.max(0, i - 1) * 2, after = Math.min(COUNT - 1, i + 1) * 2, dx = places[after] - places[before], dy = places[after + 1] - places[before + 1], far = Math.hypot(dx, dy) || 1;
      const push = across * Math.sin(TAU * (waves * u - speed * p)); qx -= dy / far * push; qy += dx / far * push;
    }
    points[i * 2] = qx; points[i * 2 + 1] = qy;
  }
  const dots = Math.min(9, Math.max(0, helpers));
  const satellites = Array.from({ length: 9 }, (_, i) => { const angle = TAU * (p + i / Math.max(1, dots)); return { x: 46 * Math.sin(angle), y: -46 * Math.cos(angle), size: i < dots ? 3.4 : 0 }; });
  return { points, x, y, turn: tilt, wide, tall, from, to, fade, alert, satellites };
}

function ease(from, to, amount) {
  if (typeof to === 'number') return mix(from, to, amount);
  if (Array.isArray(to)) return to.map((value, i) => ease(from[i], value, amount));
  return Object.fromEntries(Object.entries(to).map(([key, value]) => [key, ease(from[key], value, amount)]));
}

// Part of the way from one pose to another, the start of the line going first.
export function morph(from, to, amount) {
  const at = ease(from, to, smooth(amount)), last = to.points.length / 2 - 1;
  at.points = to.points.map((value, i) => mix(from.points[i], value, smooth(amount * (1 + TRAIL) - TRAIL * (i >> 1) / last)));
  return at;
}

const n = value => Math.round(value * 100) / 100;
const channels = color => [1, 3, 5].map(at => parseInt(color.slice(at, at + 2), 16));
export function blend(from, to, amount) {
  const a = channels(from), b = channels(to);
  return '#' + a.map((value, i) => Math.round(mix(value, b[i], amount)).toString(16).padStart(2, '0')).join('');
}

// One instant as a plain tree of [tag, attributes, children], for both the live
// SVG and the text of a still. `ink` draws it in another colour, on a tile.
export function drawing(look, at, { weight = WEIGHT, ink = look.color } = {}) {
  const color = blend(ink, '#a9a6a0', ink === look.color ? at.fade : 0);
  let path = '';
  for (let i = 0; i < at.points.length; i += 2) path += (i ? 'L' : 'M') + n(at.points[i]) + ' ' + n(at.points[i + 1]);
  const shown = clamp(at.to - at.from, 0, 1), part = shown < .999 ? { pathLength: 1, 'stroke-dasharray': `${n(shown * 100) / 100} 2`, 'stroke-dashoffset': -n(at.from * 100) / 100 } : {};
  return [
    ['g', { transform: `translate(${n(50 + at.x)} ${n(50 + at.y)}) rotate(${n(at.turn)}) scale(${n(at.wide)} ${n(at.tall)})` }, [
      ['path', { d: path, fill: 'none', stroke: color, 'stroke-width': weight, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-opacity': shown < .004 ? 0 : 1, ...part }]]],
    ['g', { transform: `translate(${n(50 + at.x)} ${n(50 + at.y)})`, 'fill-opacity': n(at.alert) }, [
      ['rect', { x: n(-weight * .62), y: -16, width: n(weight * 1.24), height: 20, rx: n(weight * .62), fill: color }], ['circle', { cx: 0, cy: 13, r: n(weight * .78), fill: color }]]],
    ['g', {}, at.satellites.map(dot => ['circle', { cx: n(50 + dot.x), cy: n(50 + dot.y), r: n(Math.max(0, dot.size)), fill: color }])],
  ];
}

const text = nodes => nodes.map(([tag, attributes, children = []]) => `<${tag}${Object.entries(attributes).map(([key, value]) => ` ${key}="${value}"`).join('')}>${text(children)}</${tag}>`).join('');
// A still as SVG text: the noid in its colour, or in white on a tile of it with
// corners rounded by `round`.
export function noidMarkup(look, { mood = 'idle', phase = STILL, size = 100, tile = false, round = 0, scale = 1, weight = WEIGHT, helpers = 0 } = {}) {
  const value = normalLook(look), inside = text(drawing(value, pose(value, mood, phase, { helpers }), { weight, ...(tile ? { ink: '#ffffff' } : {}) }));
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
  patch(svg, drawing(value, pose(value, mood, STILL), { weight: SMALL }));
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
export function mountNoid(svg, { look, mood = 'idle', motion = true, helpers = 0, follow = true, weight = WEIGHT } = {}) {
  const view = svg.ownerDocument.defaultView;
  let current = normalLook(look), now = pose(current, mood, STILL, { helpers }), color = current.color;
  let phase = STILL, last = 0, frame, stopped = false, away = 0, push = 0, pushAt = 0, lookX = 0, lookY = 0;
  let becoming = false, becameAt = 0, change;
  const paint = () => patch(svg, drawing({ ...current, color }, now, { weight }));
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
    // The line leans after the mouse, and the side nearest it reaches out.
    let wantX = 0, wantY = 0;
    if (follow && pointer.here && !['sleeping', 'browsing', 'happy'].includes(mood)) {
      const box = svg.getBoundingClientRect(), dx = pointer.x - box.left - box.width / 2, dy = pointer.y - box.top - box.height / 2, far = Math.hypot(dx, dy) || 1;
      const reach = Math.min(1, far / 160); wantX = dx / far * reach; wantY = dy / far * reach;
    }
    const quick = 1 - Math.exp(-passed * 9);
    lookX = mix(lookX, wantX, quick); lookY = mix(lookY, wantY, quick);
    next.x += 3 * lookX; next.y += 2.5 * lookY;
    if (Math.abs(lookX) + Math.abs(lookY) > .01) {
      // Pulled in the direction of the page, whichever way the line has turned.
      const turn = -next.turn * Math.PI / 180, wx = lookX * Math.cos(turn) - lookY * Math.sin(turn), wy = lookX * Math.sin(turn) + lookY * Math.cos(turn);
      for (let i = 0; i < next.points.length; i += 2) { const pull = 5 * Math.max(0, (next.points[i] * wx + next.points[i + 1] * wy) / REACH); next.points[i] += pull * wx; next.points[i + 1] += pull * wy; }
    }
    // A nudge plucks the line, and it rings and settles.
    if (push > .01) {
      const since = (time - pushAt) / 1000; push *= Math.exp(-passed * 2.6);
      next.wide += .14 * push * Math.sin(since * 15); next.tall -= .14 * push * Math.sin(since * 15);
      for (let i = 0; i < next.points.length; i++) next.points[i] *= 1 + .07 * push * Math.sin((i >> 1) / COUNT * TAU * 8 + since * 16);
    }
    if (change) { next.from = 0; next.to = 1; } // the whole line shows while it changes
    // A full turn, and a line taken up and begun again, both start over.
    if (now.turn - next.turn > 180) now.turn -= 360; else if (next.turn - now.turn > 180) now.turn += 360;
    if (next.to < now.to - .5 && now.from > .5) { now.to = 0; now.from = 0; }
    if (change) {
      change.at ??= time;
      // The ball keeps rolling as it unwinds, so it starts from where it would be now.
      const amount = clamp((time - change.at) / 1000 / MORPH, 0, 1), turn = ((change.from.turn - next.turn) % 360 + 540) % 360 - 180;
      now = morph({ ...change.from, turn: next.turn + turn }, next, amount); color = blend(change.color, current.color, smooth(amount));
      if (amount === 1) change = undefined;
    } else now = ease(now, next, 1 - Math.exp(-passed * (becoming ? 5 : 11)));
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
    // Its new line is being drawn: it is a ball of string until setLook or false.
    setBecoming(next) {
      if (becoming === !!next || !motion) return;
      becoming = !!next; if (becoming) { becameAt = last; change = undefined; } else if (!change) change = { from: now, color };
    },
    setMood(next) { if (mood === next) return; mood = next; if (!motion) still(); },
    setHelpers(next) { if (helpers === next) return; helpers = next; if (!motion) still(); },
    // Something happened (a press, a keystroke, words arriving): wobble.
    nudge(amount = 1) { if (push < .05) pushAt = last; push = Math.min(1.2, push + amount); },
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
// phones leave when they crop, small ones have rounded corners and a thick line.
export async function noidIcons(look, sizes = [512, 192, 32]) {
  const icons = {};
  for (const size of sizes) {
    const canvas = document.createElement('canvas'), context = canvas.getContext('2d'), big = size >= 100;
    canvas.width = canvas.height = size;
    await paintInto(context, noidMarkup(look, { size, tile: true, round: big ? 0 : 24, scale: big ? .8 : .94, weight: big ? 5.4 : 9 }), size);
    icons[size] = await new Promise((done, fail) => canvas.toBlob(blob => blob ? done(blob) : fail(new Error('The icon could not be drawn.')), 'image/png'));
  }
  return icons;
}
