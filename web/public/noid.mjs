// Draws a noid in SVG and moves it. pose() works out one instant: the outline
// as 96 distances from the middle, plus where the body, eyes and small orbiting
// dots are. Everything in it repeats exactly every LOOP seconds, so any mood is
// also a seamless GIF. A live noid eases from one pose to the next, which is
// why it melts between shapes and moods instead of switching.
import { DEFAULT_LOOK, hashText, normalLook } from './noid-look.mjs';

export const LOOP = 4;
const POINTS = 96, TAU = Math.PI * 2, RADIUS = 31;
const clamp = (value, low, high) => Math.min(high, Math.max(low, value));
const smooth = value => { const t = clamp(value, 0, 1); return t * t * (3 - 2 * t); };
const mix = (from, to, amount) => from + (to - from) * amount;

// Distance from the middle at an angle, clockwise from straight up.
const oval = (wide, tall, power) => angle => (Math.abs(Math.sin(angle) / wide) ** power + Math.abs(Math.cos(angle) / tall) ** power) ** (-1 / power);
const OUTLINES = {
  dot: () => 1,
  pebble: angle => 1.02 + .075 * Math.cos(2 * angle + .9) + .05 * Math.cos(3 * angle - .6),
  squircle: oval(.98, .98, 4),
  pill: oval(1.2, .8, 3.4),
  arch: angle => Math.cos(angle) > 0 ? oval(.98, 1.08, 2.2)(angle) : oval(.98, .84, 7)(angle),
  drop: angle => .93 + .34 * Math.max(0, Math.cos(angle)) ** 7 + .05 * Math.max(0, -Math.cos(angle)),
  triangle: angle => .93 + .19 * Math.cos(3 * angle) + .02 * Math.cos(6 * angle),
  hexagon: angle => 1.02 + .055 * Math.cos(6 * angle) - .008 * Math.cos(12 * angle),
  clover: angle => .95 + .2 * Math.cos(4 * angle + Math.PI),
  flower: angle => .98 + .13 * Math.cos(6 * angle),
  star: angle => .93 + .22 * Math.cos(5 * angle) + .035 * Math.cos(10 * angle),
  burst: angle => .99 + .1 * Math.cos(12 * angle),
  cloud: angle => .9 + .16 * Math.abs(Math.cos(3.5 * (angle < Math.PI ? angle : TAU - angle))) + (Math.cos(angle) < -.55 ? -.1 : 0),
};
// A drawn outline is softened a little so no shape has a hard corner.
const tables = new Map();
function table(shape) {
  if (!tables.has(shape)) {
    const outline = OUTLINES[shape] || OUTLINES[DEFAULT_LOOK.shape];
    const raw = Array.from({ length: 360 }, (_, i) => outline(i / 360 * TAU));
    tables.set(shape, raw.map((_, i) => { let sum = 0; for (let k = -5; k <= 5; k++) sum += raw[(i + k + 360) % 360]; return sum / 11; }));
  }
  return tables.get(shape);
}
function distance(shape, angle) {
  const at = ((angle / TAU % 1) + 1) % 1 * 360, low = Math.floor(at), values = table(shape);
  return mix(values[low % 360], values[(low + 1) % 360], at - low);
}
// Through a list of shapes once a loop, resting on each.
function morph(shapes, phase, angle) {
  const at = phase * shapes.length, index = Math.floor(at) % shapes.length;
  return mix(distance(shapes[index], angle), distance(shapes[(index + 1) % shapes.length], angle), smooth((at - Math.floor(at) - .45) / .55));
}
// 1 except for a quick dip at each given phase.
const blink = (phase, ...times) => times.reduce((open, time) => Math.min(open, clamp(Math.abs(((phase - time + 1.5) % 1) - .5) / .022, 0, 1)), 1);

// `helpers` is how many noids are working for this one: each is a dot round it.
export function pose(look, mood = 'idle', phase = 0, { helpers = 0 } = {}) {
  const p = ((phase % 1) + 1) % 1, wave = (cycles, offset = 0) => Math.sin(TAU * (cycles * p + offset));
  const offset = hashText(look.name + look.shape) % 100 / 100;
  let x = 0, y = 0, tilt = 0, wide = 1, tall = 1, turn = 0, shapes = [look.shape], ripple = 0, waves = 5, speed = 1, breath = .012;
  let eyeX = 0, eyeY = -2, open = 1, smile = 0, ring = 0, ringSize = 1, dots = 0, dotRadius = 43, dotSize = 2.6, dotTurns = 1, scatter = 0, fade = 0, bubbles = 0;
  if (mood === 'idle') {
    open = blink(p, .31, .36, .82);
    eyeX = 2.6 * smooth((wave(1, offset) - .35) * 2.4) - 2.6 * smooth((-wave(1, offset) - .35) * 2.4);
    if (look.move === 'float') { y = 1.7 * wave(1); tilt = 2 * wave(1, .2); ripple = .014; waves = 3; }
    else if (look.move === 'bounce') { const lift = Math.abs(wave(1)); y = 2.5 - 5.5 * lift; const squash = .07 * (1 - lift) ** 5; wide = 1 + squash; tall = 1 - squash; }
    else if (look.move === 'sway') { tilt = 7 * wave(1); x = 2.4 * wave(1); }
    else if (look.move === 'spin') turn = TAU * p;
    else if (look.move === 'ripple') { ripple = .035; waves = 5; }
    else { wide = tall = 1 + .035 * wave(2); }
  } else if (mood === 'thinking') {
    shapes = [look.shape, 'dot', look.shape === 'flower' ? 'clover' : 'flower', 'squircle'];
    turn = .35 * wave(1); y = 1.2 * wave(1); tilt = -5 + 2 * wave(1);
    eyeX = 3.2 * wave(1, .1); eyeY = -7; open = blink(p, .62); dots = 3; dotSize = 2.2; dotRadius = 42;
  } else if (mood === 'working') {
    ripple = .045; waves = 6; speed = 2;
    const beat = Math.abs(wave(4)); y = 1.6 - 2.6 * beat; wide = 1.03 - .05 * beat; tall = .97 + .05 * beat;
    eyeX = 3.4 * wave(4, .1); eyeY = 2.5; open = .72 * blink(p, .52); dots = 2; dotTurns = 2; dotSize = 3;
  } else if (mood === 'browsing') {
    const side = smooth(.5 + wave(1) * .9) * 2 - 1;
    x = 4.5 * side; tilt = 7 * side; eyeX = 8.5 * side; eyeY = -3; open = blink(p, .25, .75); wide = 1.02; ripple = .012;
    ring = 2 * ((2 * p) % 1) * (1 - (2 * p) % 1); ringSize = 1.02 + .32 * ((2 * p) % 1);
  } else if (mood === 'waiting') {
    const lift = Math.max(0, wave(2)); y = 2 - 7.5 * lift; wide = 1 + .06 * (1 - lift) ** 6; tall = 1 - .06 * (1 - lift) ** 6;
    eyeY = -4; open = 1.18 * blink(p, .06); ring = 3 * ((2 * p) % 1) * (1 - (2 * p) % 1); ringSize = 1.04 + .3 * ((2 * p) % 1);
  } else if (mood === 'happy') {
    shapes = [look.shape, 'burst', 'star', 'flower']; turn = TAU * p; y = 1.5 - 7 * Math.abs(wave(2)); tilt = 5 * wave(2); smile = 1; dots = 8; scatter = 1; dotSize = 2.6; dotRadius = 44;
  } else if (mood === 'sleeping') {
    y = 5; wide = 1.07 + .02 * wave(1); tall = .84 - .025 * wave(1); open = 0; eyeY = 1.5; fade = .45; bubbles = 3; ripple = .006; waves = 2;
  } else if (mood === 'upset') {
    x = 1.3 * wave(8) * (p < .4 ? 1 : 0) * Math.sin(Math.PI * clamp(p / .4, 0, 1)); y = 4; wide = 1.05; tall = .9; tilt = -5; eyeY = 5; open = .55 * blink(p, .7); fade = .2; ripple = .02; waves = 4;
  }
  if (look.eyes === 'sleepy' && mood === 'idle') open *= .45;
  if (helpers > 0) { dots = Math.min(9, helpers); dotSize = 4.2; dotRadius = 43; dotTurns = 1; scatter = 0; }
  const radii = new Array(POINTS);
  for (let i = 0; i < POINTS; i++) {
    const angle = i / POINTS * TAU;
    radii[i] = RADIUS * (shapes.length > 1 ? morph(shapes, p, angle - turn) : distance(shapes[0], angle - turn))
      * (1 + breath * wave(2) + ripple * Math.sin(waves * angle + TAU * speed * p) * (.6 + .4 * wave(1, angle / TAU)));
  }
  const satellites = Array.from({ length: 9 }, (_, i) => {
    const angle = TAU * (dotTurns * p + i / Math.max(1, dots)), burst = scatter ? ((2 * p + i % 2 / 2) % 1) : 0;
    const reach = dotRadius * (scatter ? .86 + .24 * burst : 1);
    return { x: reach * Math.sin(angle), y: -reach * Math.cos(angle) * (scatter || helpers ? 1 : .86), size: i < dots ? dotSize * (scatter ? 4 * burst * (1 - burst) : .82 + .18 * Math.sin(angle)) : 0 };
  });
  const puffs = Array.from({ length: 3 }, (_, i) => { const at = (p + i / 3) % 1; return { x: 17 + 11 * at + 2 * Math.sin(TAU * at), y: -20 - 21 * at, size: i < bubbles ? 4.4 * at : 0, fade: 1 - at }; });
  return { radii, x, y, tilt, wide, tall, eyeX, eyeY, open, smile, ring, ringSize, fade, satellites, puffs };
}

function ease(from, to, amount) {
  if (typeof to === 'number') return mix(from, to, amount);
  if (Array.isArray(to)) return to.map((value, i) => ease(from[i], value, amount));
  return Object.fromEntries(Object.entries(to).map(([key, value]) => [key, ease(from[key], value, amount)]));
}

const n = value => Math.round(value * 100) / 100;
function outline(radii, scale = 1) {
  const points = radii.map((radius, i) => { const angle = i / radii.length * TAU; return [radius * scale * Math.sin(angle), -radius * scale * Math.cos(angle)]; });
  const middle = (a, b) => `${n((a[0] + b[0]) / 2)} ${n((a[1] + b[1]) / 2)}`;
  let path = 'M' + middle(points.at(-1), points[0]);
  points.forEach((point, i) => { path += `Q${n(point[0])} ${n(point[1])} ${middle(point, points[(i + 1) % points.length])}`; });
  return path + 'Z';
}
const channels = color => [1, 3, 5].map(at => parseInt(color.slice(at, at + 2), 16));
export function blend(from, to, amount) {
  const a = channels(from), b = channels(to);
  return '#' + a.map((value, i) => Math.round(mix(value, b[i], amount)).toString(16).padStart(2, '0')).join('');
}
const lightness = color => { const [r, g, b] = channels(color); return (.299 * r + .587 * g + .114 * b) / 255; };

let count = 0;
export const nextID = () => 'noid' + ++count;
// One instant as a plain tree of [tag, attributes, children], for both the live
// SVG and the text of a still.
export function drawing(look, at, id) {
  const color = blend(look.color, '#8f8c88', at.fade), accent = blend(look.accent, '#b9b6b0', at.fade);
  const body = outline(at.radii), hollow = look.finish === 'outline';
  const ink = hollow ? color : lightness(blend(color, accent, look.finish === 'soft' ? .35 : 0)) > .42 ? '#1b1a20' : '#ffffff';
  const place = `translate(${n(50 + at.x)} ${n(50 + at.y)}) rotate(${n(at.tilt)}) scale(${n(at.wide)} ${n(at.tall)})`;
  const defs = [], layers = [];
  if (look.finish === 'soft') defs.push(['radialGradient', { id: id + 'a', cx: .34, cy: .26, r: .86 }, [['stop', { offset: 0, 'stop-color': accent }], ['stop', { offset: .72, 'stop-color': color }], ['stop', { offset: 1, 'stop-color': blend(color, '#000000', .1) }]]]);
  if (look.finish === 'aura') {
    defs.push(['radialGradient', { id: id + 'b', cx: .5, cy: .5, r: .5 }, [['stop', { offset: .55, 'stop-color': accent, 'stop-opacity': .85 }], ['stop', { offset: 1, 'stop-color': accent, 'stop-opacity': 0 }]]]);
    layers.push(['circle', { cx: 0, cy: 0, r: 46, fill: `url(#${id}b)` }]);
  }
  if (look.finish === 'glass') layers.push(['path', { d: outline(at.radii, .97), fill: accent, 'fill-opacity': .8, transform: `rotate(${n(28 + at.tilt * 2)}) translate(3.5 2.5)` }]);
  layers.push(['path', { d: body, fill: hollow ? 'none' : look.finish === 'soft' ? `url(#${id}a)` : color, 'fill-opacity': look.finish === 'glass' ? .82 : 1, stroke: hollow ? color : 'none', 'stroke-width': hollow ? 5 : 0, 'stroke-linejoin': 'round' }]);
  if (look.finish === 'rings') for (const scale of [.8, .56]) layers.push(['path', { d: outline(at.radii, scale), fill: 'none', stroke: accent, 'stroke-width': 2.6 }]);
  // Eyes: bars that shorten to blink, or an arc when smiling.
  const eye = (side, style) => {
    const single = style === 'one', cx = n(at.eyeX + (single ? 0 : side * 7.8)), smiling = at.smile > .5 || style === 'happy' && at.open > .5 || style === 'wink' && side > 0 && at.open > .5;
    if (smiling) return ['path', { d: `M${n(cx - 4.2)} ${n(at.eyeY + 2)}Q${cx} ${n(at.eyeY - 6)} ${n(cx + 4.2)} ${n(at.eyeY + 2)}`, fill: 'none', stroke: ink, 'stroke-width': 3.1, 'stroke-linecap': 'round' }];
    const [width, height, round] = { dots: [7, 7, 3.5], wide: [9.4, 10.6, 4.7], square: [8, 8.4, 1.8], one: [13, 14, 6.5], sleepy: [7.4, 11, 3] }[style] || [6, 14, 3];
    const tall = Math.max(2.2, height * at.open), across = mix(Math.max(width, 6.4), width, clamp(at.open * 1.6, 0, 1));
    return ['rect', { x: n(cx - across / 2), y: n(at.eyeY - tall / 2), width: n(across), height: n(tall), rx: n(Math.min(round, tall / 2)), fill: ink }];
  };
  layers.push(...(look.eyes === 'one' ? [eye(0, 'one')] : [eye(-1, look.eyes), eye(1, look.eyes)]));
  const dot = value => ['circle', { cx: n(50 + value.x), cy: n(50 + value.y), r: n(Math.max(0, value.size)), fill: accent, 'fill-opacity': n(value.fade ?? 1) }];
  return [
    ['defs', {}, defs],
    ['path', { d: outline(at.radii, at.ringSize), transform: place, fill: 'none', stroke: accent, 'stroke-width': 2.4, 'stroke-opacity': n(at.ring) }],
    ['g', { transform: place }, layers],
    ['g', {}, at.satellites.map(dot)], ['g', {}, at.puffs.map(dot)],
  ];
}

const text = nodes => nodes.map(([tag, attributes, children = []]) => `<${tag}${Object.entries(attributes).map(([key, value]) => ` ${key}="${value}"`).join('')}>${text(children)}</${tag}>`).join('');
// A still as SVG text. `tile` puts it on a filled square, `scale` sizes it there.
export function noidMarkup(look, { mood = 'idle', phase = .1, size = 100, tile = '', scale = 1, helpers = 0 } = {}) {
  const value = normalLook(look);
  const inside = text(drawing(value, pose(value, mood, phase, { helpers }), nextID()));
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}" viewBox="0 0 100 100">${tile ? `<rect width="100" height="100" fill="${tile}"/>` : ''}<g transform="translate(${n(50 - 50 * scale)} ${n(50 - 50 * scale)}) scale(${scale})">${inside}</g></svg>`;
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
  patch(svg, drawing(value, pose(value, mood, .1), nextID()));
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
export function mountNoid(svg, { look, mood = 'idle', motion = true, helpers = 0, follow = true } = {}) {
  const view = svg.ownerDocument.defaultView, id = nextID();
  let current = normalLook(look), now = pose(current, mood, .1, { helpers }), color = { color: current.color, accent: current.accent };
  let phase = Math.random(), last = 0, frame, stopped = false, away = 0, push = 0, pushAt = 0, lookX = 0, lookY = 0;
  const paint = () => patch(svg, drawing({ ...current, ...color }, now, id));
  const still = () => { now = pose(current, mood, .1, { helpers }); color = { color: current.color, accent: current.accent }; paint(); };
  function step(time) {
    frame = undefined;
    if (stopped) return;
    if (!svg.isConnected) { away ||= time; if (time - away > 5000) { stopped = true; return; } } else away = 0;
    frame = view.requestAnimationFrame(step);
    const passed = Math.min(.1, (time - last) / 1000);
    if (passed < 1 / 34 || !svg.isConnected) return;
    last = time; phase = (phase + passed / LOOP) % 1;
    const next = pose(current, mood, phase, { helpers });
    // The mouse draws its eyes, and the body leans after them.
    let wantX = 0, wantY = 0;
    if (follow && pointer.here && !['sleeping', 'browsing', 'happy'].includes(mood)) {
      const box = svg.getBoundingClientRect(), dx = pointer.x - box.left - box.width / 2, dy = pointer.y - box.top - box.height / 2, far = Math.hypot(dx, dy) || 1;
      const reach = Math.min(1, far / 160); wantX = dx / far * reach; wantY = dy / far * reach;
    }
    const quick = 1 - Math.exp(-passed * 9);
    lookX = mix(lookX, wantX, quick); lookY = mix(lookY, wantY, quick);
    next.eyeX = next.eyeX * (1 - .7 * Math.abs(lookX)) + 8 * lookX; next.eyeY += 6.5 * lookY; next.x += 2 * lookX; next.y += 1.5 * lookY; next.tilt += 4 * lookX;
    // A nudge wobbles the outline and dies away.
    if (push > .01) {
      const since = (time - pushAt) / 1000; push *= Math.exp(-passed * 2.6);
      next.wide += .16 * push * Math.sin(since * 15); next.tall -= .16 * push * Math.sin(since * 15);
      next.radii = next.radii.map((radius, i) => radius * (1 + .05 * push * Math.sin(i / POINTS * TAU * 4 + since * 13)));
    }
    now = ease(now, next, 1 - Math.exp(-passed * 11));
    for (const key of ['color', 'accent']) if (color[key] !== current[key]) { const near = blend(color[key], current[key], quick); color[key] = near === color[key] ? current[key] : near; }
    paint();
  }
  paint();
  if (motion) { listen(view); frame = view.requestAnimationFrame(step); } else still();
  return {
    setLook(next) { current = normalLook(next); if (!motion) still(); },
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
const canvasOf = (size, options) => { const canvas = document.createElement('canvas'); canvas.width = canvas.height = size; return { canvas, context: canvas.getContext('2d', options) }; };
export const tileFor = look => blend(normalLook(look).color, '#ffffff', .86);
// Big icons sit on a tile, inside the part phones keep when they crop; small
// ones are the noid alone.
export async function noidIcons(look, sizes = [512, 192, 32]) {
  const icons = {};
  for (const size of sizes) {
    const { canvas, context } = canvasOf(size), big = size >= 100;
    await paintInto(context, noidMarkup(look, { size, tile: big ? tileFor(look) : '', scale: big ? .94 : 1.4 }), size);
    icons[size] = await new Promise((done, fail) => canvas.toBlob(blob => blob ? done(blob) : fail(new Error('The icon could not be drawn.')), 'image/png'));
  }
  return icons;
}
// One loop of a mood as a GIF.
export async function noidGif(look, { mood = 'idle', size = 320, frames = 50, helpers = 0 } = {}) {
  const { encodeGif } = await import('./gif.mjs');
  const { context } = canvasOf(size, { willReadFrequently: true }), images = [];
  for (let i = 0; i < frames; i++) {
    await paintInto(context, noidMarkup(look, { mood, phase: i / frames, size, tile: tileFor(look), scale: .94, helpers }), size);
    images.push(context.getImageData(0, 0, size, size).data);
  }
  return new Blob([encodeGif(images, size, size, Math.round(LOOP * 100 / frames))], { type: 'image/gif' });
}
