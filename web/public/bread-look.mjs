// What the Hot Cross Buns bread looks like and how it feels, without any 3D
// code: the server, the page and the browser extension share these rules.
// The 3D drawing itself is in web/bread/bread-3d.mjs.
export const KINDS = Object.freeze([
  ['bun', 'Hot cross bun'], ['loaf', 'Tin loaf'], ['toast', 'Toast'],
  ['croissant', 'Croissant'], ['baguette', 'Baguette'], ['brioche', 'Brioche'],
]);
export const TEXTURES = Object.freeze([
  ['soft', 'Soft'], ['crusty', 'Crusty'], ['seeded', 'Seeded'], ['glazed', 'Glazed'], ['floured', 'Floured'],
]);
export const COLORS = Object.freeze([
  ['#d9a05b', 'Golden'], ['#ecd3a2', 'Pale'], ['#b06a2c', 'Toasted'], ['#6b4426', 'Rye'],
  ['#9fbf73', 'Matcha'], ['#9b7cc4', 'Ube'], ['#e8a0a8', 'Strawberry'], ['#3d3a38', 'Charcoal'],
]);
export const ACCESSORIES = Object.freeze([
  ['none', 'None'], ['glasses', 'Glasses'], ['beret', 'Beret'], ['chef', 'Chef’s hat'], ['bow', 'Bow tie'],
]);
export const MOODS = Object.freeze(['idle', 'thinking', 'working', 'browsing', 'waiting', 'happy', 'sleeping', 'upset']);
export const MOOD_LABELS = Object.freeze({
  idle: 'Here', thinking: 'Thinking', working: 'Working on the laptop', browsing: 'Looking around the web',
  waiting: 'Waiting for you', happy: 'Done', sleeping: 'Asleep: the laptop is not reachable', upset: 'Something went wrong',
});
export const DEFAULT_LOOK = Object.freeze({ kind: 'bun', color: '#d9a05b', texture: 'soft', accessory: 'none' });

const pick = (list, value, fallback) => list.some(([id]) => id === value) ? value : fallback;
export function normalLook(look) {
  const value = look && typeof look === 'object' ? look : {};
  return {
    kind: pick(KINDS, value.kind, DEFAULT_LOOK.kind),
    color: typeof value.color === 'string' && /^#[0-9a-f]{6}$/i.test(value.color) ? value.color.toLowerCase() : DEFAULT_LOOK.color,
    texture: pick(TEXTURES, value.texture, DEFAULT_LOOK.texture),
    accessory: pick(ACCESSORIES, value.accessory, DEFAULT_LOOK.accessory),
  };
}

const browsingTool = /browser|web|fetch|search|url|page|tab/i;
// The bread's mood from what the app is doing. `finishedAt` is when work last
// stopped, so the bread can celebrate for a moment.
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
