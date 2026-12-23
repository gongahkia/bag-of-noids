// How a noid looks and which mood it is in. Every noid is one line: a single
// stroke in one colour, moved by noid.mjs. That is the same for everyone and is
// not a setting. What differs is which line: one of noid-lines.mjs, or one drawn
// for the noid's job (cmd/bag-of-noids/work_noid_line.go). The noid over the chat
// becomes what the person names it or says it is, inside a circle.
import { LINES, linePoints, REASON_LENGTH } from './noid-lines.mjs';

export const NAME_LENGTH = 24, ABOUT_LENGTH = 200;
export const COLORS = Object.freeze([
  ['#1d3bd1', 'Cobalt'], ['#c4460b', 'Rust'], ['#0b7a4b', 'Fern'], ['#c2286e', 'Raspberry'], ['#0b7199', 'Lagoon'],
  ['#7a35c9', 'Iris'], ['#a65f00', 'Amber'], ['#8a4b20', 'Brown'], ['#c8202f', 'Red'], ['#5f6a0c', 'Olive'], ['#2b2a33', 'Ink'],
]);
const presets = new Map(LINES.map(line => [line.id, line]));
export const DEFAULT_LOOK = Object.freeze({ line: 'knot', color: '#1d3bd1', reason: presets.get('knot').reason, name: 'Bag of Noids' });

export function normalName(value) {
  const text = typeof value === 'string' ? value.replace(/[<>\p{C}]/gu, ' ').replace(/\s+/g, ' ').trim() : '';
  return [...text].slice(0, NAME_LENGTH).join('').trim() || DEFAULT_LOOK.name;
}
const hex = /^#[0-9a-f]{6}$/i;
const plain = (value, most) => typeof value === 'string' ? [...value.replace(/[<>\p{C}]/gu, ' ').replace(/\s+/g, ' ').trim()].slice(0, most).join('') : '';
// A look that can be drawn: a line of its own (`points`) or one from the list.
export function normalLook(look) {
  const value = look && typeof look === 'object' ? look : {}, own = linePoints(value.points) ? value.points : '';
  const preset = presets.get(value.line) || presets.get(DEFAULT_LOOK.line);
  return { ...(own ? { points: own, ...(value.round === true ? { round: true } : {}) } : { line: preset.id }), color: typeof value.color === 'string' && hex.test(value.color) ? value.color.toLowerCase() : DEFAULT_LOOK.color,
    reason: own ? plain(value.reason, REASON_LENGTH) : preset.reason, name: normalName(value.name), ...(plain(value.about, ABOUT_LENGTH) ? { about: plain(value.about, ABOUT_LENGTH) } : {}) };
}
export const pointsOf = look => look.points || presets.get(look.line).points;

export function hashText(text) {
  let hash = 2166136261;
  for (const character of String(text)) hash = Math.imul(hash ^ character.codePointAt(0), 16777619) >>> 0;
  return hash;
}
// A short, stable name for how a look is drawn (for icon files); the noid's
// name is not drawn, so it is left out.
export function lookKey(look) {
  const value = normalLook(look);
  return [value.line || 'own', value.color.slice(1), hashText(pointsOf(value) + value.color + (value.round ? 'o' : '')).toString(36)].join('-');
}

// The same look every time for the same words: a task keeps its noid across
// reloads and screens without anything being saved. It gets a line that stands
// for no job, so a list of tasks never shows an envelope for a train ticket.
const PLAIN = LINES.filter(line => line.plain);
export function lookFor(seed) {
  const hash = hashText(seed);
  return normalLook({ line: PLAIN[hash % PLAIN.length].id, color: COLORS[(hash >>> 8) % COLORS.length][0] });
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
