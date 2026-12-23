// What a noid can look like and which mood it is in. A noid is an abstract
// shape with eyes; noid.mjs draws and moves it. The laptop, the pages, the side
// panel and the model all choose from the lists here.
export const NAME_LENGTH = 24;

export const SHAPES = Object.freeze([
  ['pebble', 'Pebble'], ['dot', 'Dot'], ['squircle', 'Squircle'], ['pill', 'Pill'], ['arch', 'Arch'], ['drop', 'Drop'], ['triangle', 'Soft triangle'],
  ['hexagon', 'Hexagon'], ['clover', 'Clover'], ['flower', 'Flower'], ['star', 'Star'], ['burst', 'Burst'], ['cloud', 'Cloud'],
]);
export const FINISHES = Object.freeze([
  ['soft', 'Soft blend of both colours'], ['flat', 'One flat colour'], ['rings', 'Rings of the second colour'], ['glass', 'Two see-through layers'],
  ['aura', 'Glow of the second colour'], ['outline', 'Outline only'],
]);
export const EYES = Object.freeze([['bars', 'Tall bars'], ['dots', 'Dots'], ['wide', 'Wide open'], ['square', 'Squares'], ['happy', 'Smiling'], ['sleepy', 'Half shut'], ['wink', 'Winking'], ['one', 'One big eye']]);
export const MOVES = Object.freeze([['float', 'Floats'], ['bounce', 'Bounces'], ['sway', 'Sways'], ['spin', 'Turns slowly'], ['ripple', 'Ripples'], ['pulse', 'Pulses']]);
// A main colour and one that goes with it.
export const COLORS = Object.freeze([
  ['#ff6a3d', 'Persimmon', '#ffc145'], ['#f2486f', 'Raspberry', '#ff9d7a'], ['#f59fc0', 'Blush', '#ffe0c2'], ['#8f6bff', 'Iris', '#ff9ecb'], ['#3d6bff', 'Cobalt', '#62d6ff'],
  ['#19b8c4', 'Lagoon', '#a8f0c6'], ['#1f9d68', 'Fern', '#c6e65a'], ['#c3d62f', 'Lime', '#fff27a'], ['#ffb800', 'Sun', '#ff7847'], ['#2b2a33', 'Ink', '#6d6a86'], ['#e9e4d8', 'Bone', '#ffb38a'],
]);
// Everything chosen from a list.
export const CHOICES = Object.freeze({ shape: SHAPES, finish: FINISHES, eyes: EYES, move: MOVES });
export const DEFAULT_LOOK = Object.freeze({ shape: 'pebble', color: '#ff6a3d', accent: '#ffc145', finish: 'soft', eyes: 'bars', move: 'float', name: 'Bag of Noids' });

export function normalName(value) {
  const text = typeof value === 'string' ? value.replace(/[<>\p{C}]/gu, ' ').replace(/\s+/g, ' ').trim() : '';
  return [...text].slice(0, NAME_LENGTH).join('').trim() || DEFAULT_LOOK.name;
}
const hex = /^#[0-9a-f]{6}$/i;
export function normalLook(look) {
  const value = look && typeof look === 'object' ? look : {}, result = {};
  for (const [field, list] of Object.entries(CHOICES)) result[field] = list.some(([id]) => id === value[field]) ? value[field] : DEFAULT_LOOK[field];
  for (const field of ['color', 'accent']) result[field] = typeof value[field] === 'string' && hex.test(value[field]) ? value[field].toLowerCase() : DEFAULT_LOOK[field];
  result.name = normalName(value.name);
  return result;
}

export function hashText(text) {
  let hash = 2166136261;
  for (const character of String(text)) hash = Math.imul(hash ^ character.codePointAt(0), 16777619) >>> 0;
  return hash;
}
// A short, stable name for how a look is drawn (for icon files); the noid's
// name is not drawn, so it is left out.
export function lookKey(look) {
  const { name, ...value } = normalLook(look);
  return [value.shape, value.color.slice(1), value.finish, hashText(JSON.stringify(value)).toString(36)].join('-');
}

export function randomLook(random = Math.random) {
  const any = list => list[Math.floor(random() * list.length)];
  const [color, , accent] = any(COLORS);
  return { shape: any(SHAPES)[0], color, accent, finish: any(FINISHES)[0], eyes: any(EYES)[0], move: any(MOVES)[0] };
}
// The same look every time for the same words: a task keeps its noid across
// reloads and screens without anything being saved.
export function lookFor(seed) {
  let state = hashText(seed);
  return normalLook({ ...randomLook(() => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = Math.imul(state ^ state >>> 15, 1 | state);
    t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t;
    return ((t ^ t >>> 14) >>> 0) / 4294967296;
  }), finish: 'soft' });
}

export const MOOD_LABELS = Object.freeze({ idle: 'Here', thinking: 'Thinking', working: 'Working on the laptop', browsing: 'Looking around the web', waiting: 'Waiting for you',
  happy: 'Done', sleeping: 'Asleep', upset: 'Something went wrong' });
export const MOODS = Object.freeze(Object.keys(MOOD_LABELS));

const browsingTool = /browser|web|fetch|search|url|page|tab/i;
// The mood from what the app is doing. `finishedAt` is when work last stopped,
// so the noid can celebrate for a moment.
export function moodFor({ connected = true, running = false, working = false, waiting = false, failed = false, activity, finishedAt = 0, now = Date.now() } = {}) {
  if (!connected) return 'sleeping';
  if (waiting) return 'waiting';
  if (running || working) {
    const entries = activity?.entries || [];
    const tool = entries.findLast?.(entry => entry?.kind === 'tool' && ['running', 'waiting'].includes(entry.state));
    if (tool) return browsingTool.test(String(tool.tool || '')) ? 'browsing' : 'working';
    return entries.at?.(-1)?.kind === 'text' ? 'working' : 'thinking';
  }
  if (failed) return 'upset';
  if (finishedAt && now - finishedAt < 4000) return 'happy';
  return 'idle';
}
// A task's mood from its state in a list.
export const taskMood = state => ({ running: 'working', queued: 'thinking', review: 'waiting', failed: 'upset', interrupted: 'upset', completed: 'idle' })[state] || 'idle';
