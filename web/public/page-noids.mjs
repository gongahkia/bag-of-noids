import { noidIcon } from './noid.mjs';

// The noid each settings page and kind of row is drawn as: a colour, then one of
// the shapes in noid-shapes.mjs or a drawing of its own. A page keeps the same
// noid wherever it is named. Listed in docs/NOIDS.md.
const looks = {
  // pages
  models: ['#2456e6', '20 20!, 80 20!, 80 80!, 20 80! / 32 6!, 42 6!, 42 94!, 32 94! / 58 6!, 68 6!, 68 94!, 58 94! / 6 32!, 94 32!, 94 42!, 6 42! / 6 58!, 94 58!, 94 68!, 6 68! / @ 38 50, 62 50'],
  noids: ['#0f8fc0', 'o 50 38 31 31 / o 22 74 18 18 / o 78 74 18 18 / 24 60!, 76 60!, 76 80!, 24 80! / @ 37 37, 63 37'],
  details: ['#ee5a24', '6 18!, 94 18!, 94 84!, 6 84! / ~ 64 38, 84 38 / ~ 64 51, 84 51 / ~ 18 70, 84 70 / @ 24 44, 46 44'],
  voice: ['#8447e0', '50 4, 70 13, 73 36, 70 58, 50 67, 30 58, 27 36, 30 13 / 44 62!, 56 62!, 56 84!, 44 84! / 26 81!, 74 81!, 74 94!, 26 94! / ~ 33 50, 67 50 / @ 39 31, 61 31'],
  memory: ['#e0337f', 'o 36 27 18 17 / o 64 27 18 17 / o 22 50 17 19 / o 78 50 17 19 / o 36 74 19 17 / 45 12, 64 13, 82 46, 74 82, 50 88, 26 82, 18 46, 36 13 / ~ 50 14, 50 32 / ~ 50 67, 50 85 / @ 36 49, 64 49'],
  skills: ['#74961a', 'book'],
  scheduled: ['#e0303a', 'clock'],
  connections: ['#129a50', '24 34!, 76 34!, 76 62, 62 78, 38 78, 24 62 / 32 8!, 42 8!, 42 38!, 32 38! / 58 8!, 68 8!, 68 38!, 58 38! / 44 74!, 56 74!, 56 96!, 44 96! / @ 39 54, 61 54'],
  search: ['#0f8fc0', 'magnifier'],
  friends: ['#e0337f', 'bubble'],
  laptops: ['#3a3848', '14 13!, 86 13!, 86 70!, 14 70! / 3 70!, 97 70!, 90 88!, 10 88! / ~ 9 73, 91 73 / @ 37 42, 63 42'],
  plugins: ['#e8960c', '10 30!, 74 30!, 74 94!, 10 94! / o 42 19 13 13 / o 84 62 13 13 / ~ 32 80, 42 84, 52 80 / @ 30 58, 54 58'],
  permissions: ['#129a50', 'shield'],
  browser: ['#2456e6', 'o 50 50 44 44 / ~ 8 38, 92 38 / ~ 8 64, 92 64 / @ 36 51, 64 51'],
  secure: ['#8447e0', '12 42!, 88 42!, 88 94!, 12 94! / 24 44!, 24 24, 36 8, 50 5, 64 8, 76 24, 76 44!, 62 44!, 62 26, 50 19, 38 26, 38 44! / ~ 50 78, 50 86 / @ 36 63, 64 63'],
  devices: ['#ee5a24', '26 5!, 74 5!, 74 95!, 26 95! / ~ 42 14, 58 14 / ~ 40 85, 60 85 / @ 38 46, 62 46'],
  usage: ['#74961a', 'chart'],
  data: ['#9a5426', '8 12!, 92 12!, 92 38!, 8 38! / 14 36!, 86 36!, 86 92!, 14 92! / ~ 10 37, 90 37 / ~ 40 51, 60 51 / @ 36 68, 64 68'],
  delete: ['#e0303a', '18 28!, 82 28!, 75 95!, 25 95! / 10 15!, 90 15!, 90 29!, 10 29! / 38 5!, 62 5!, 62 17!, 38 17! / ~ 20 30, 80 30 / @ 38 58, 62 58'],
  reset: ['#e0303a', '50 4, 74 24, 88 58, 76 86, 50 95, 24 86, 12 58, 26 24 / ~ 14 68!, 28 78!, 40 68!, 52 78!, 64 68!, 76 78!, 87 66! / @ 37 48, 63 48'],
  // kinds of row
  watch: ['#0f8fc0', '4 50!, 24 26, 50 17, 76 26, 96 50!, 76 74, 50 83, 24 74 / @ 36 50, 64 50'],
  tick: ['#129a50', 'check'],
  never: ['#e0303a', '32 6!, 68 6!, 94 32!, 94 68!, 68 94!, 32 94!, 6 68!, 6 32! / ~ 28 72, 72 72 / @ 36 44, 64 44'],
  folder: ['#e8960c', '5 18!, 37 18!, 47 30!, 95 30!, 95 86!, 5 86! / ~ 7 42, 93 42 / @ 36 63, 64 63'],
  add: ['#129a50', '34 6!, 66 6!, 66 34!, 94 34!, 94 66!, 66 66!, 66 94!, 34 94!, 34 66!, 6 66!, 6 34!, 34 34! / @ 38 50, 62 50'],
  drive: ['#3a3848', 'o 50 22 40 15 / 10 22!, 90 22!, 90 78!, 10 78! / o 50 78 40 15 / ~ 12 28, 30 36, 50 38, 70 36, 88 28 / ~ 12 76, 30 83, 50 85, 70 83, 88 76 / @ 36 58, 64 58'],
  server: ['#8447e0', 'brackets'],
  computer: ['#8447e0', '7 10!, 93 10!, 93 68!, 7 68! / 42 66!, 58 66!, 58 86!, 42 86! / 26 82!, 74 82!, 74 93!, 26 93! / @ 35 39, 65 39'],
  accounts: ['#ee5a24', 'envelope'],
  chats: ['#0f8fc0', 'bubble'],
  backup: ['#2456e6', '34 5!, 66 5!, 66 40!, 88 40!, 50 76!, 12 40!, 34 40! / 8 80!, 92 80!, 92 95!, 8 95! / @ 39 38, 61 38'],
  restore: ['#74961a', '34 74!, 66 74!, 66 40!, 88 40!, 50 4!, 12 40!, 34 40! / 8 80!, 92 80!, 92 95!, 8 95! / @ 39 42, 61 42'],
  window: ['#2456e6', '10 14!, 90 14!, 90 86!, 10 86! / ~ 12 31, 88 31 / @ 35 59, 65 59'],
  camera: ['#e0337f', '6 28!, 94 28!, 94 86!, 6 86! / 32 14!, 68 14!, 74 30!, 26 30! / ~ o 50 57 25 24 / @ 40 57, 60 57'],
  next: ['#129a50', '16 6!, 94 50!, 16 94! / @ 32 50, 56 50'],
  stop: ['#e0303a', '12 12!, 88 12!, 88 88!, 12 88! / @ 36 50, 64 50'],
  limit: ['#e8960c', '6 74!, 10 46, 26 24, 50 16, 74 24, 90 46, 94 74! / ~ 50 60, 68 34 / @ 32 56, 72 60'],
  bell: ['#e8960c', 'bell'],
  power: ['#129a50', '62 3!, 16 56!, 44 56!, 36 97!, 84 40!, 56 40! / @ 42 48, 60 48'],
  report: ['#3a3848', '17 5!, 62 5!, 84 27!, 84 95!, 17 95! / ~ 62 7!, 62 27!, 82 27! / ~ 32 73, 69 73 / ~ 32 84, 56 84 / @ 36 49, 64 49'],
  idea: ['#2456e6', 'bulb'],
  question: ['#8447e0', '14 40!, 14 26, 28 8, 50 4, 74 9, 88 28, 86 48, 74 60, 62 66!, 62 74!, 40 74!, 40 54, 56 46, 62 36, 58 28, 50 26, 42 30, 40 40! / o 51 89 12 9 / @ 36 17, 62 17'], // the same one that asks (choices.mjs)
  heart: ['#e0303a', 'heart'],
  learn: ['#74961a', 'plant'],
  earlier: ['#8447e0', 'o 50 45 40 38 / 18 62!, 12 95!, 46 78! / ~ 50 57!, 50 69!, 61 74! / @ 35 39, 65 39'],
  tidy: ['#ee5a24', 'pen'],
  cloud: ['#0f8fc0', 'cloud'],
  sync: ['#129a50', 'plane'],
  setting: ['#3a3848', '41 4!, 59 4!, 62 18!, 76 12!, 88 24!, 82 38!, 96 41!, 96 59!, 82 62!, 88 76!, 76 88!, 62 82!, 59 96!, 41 96!, 38 82!, 24 88!, 12 76!, 18 62!, 4 59!, 4 41!, 18 38!, 12 24!, 24 12!, 38 18! / @ 37 50, 63 50'],
  task: ['#129a50', '14 16!, 86 16!, 86 95!, 14 95! / 36 5!, 64 5!, 64 22!, 36 22! / ~ 35 74!, 46 84!, 67 65! / @ 35 45, 65 45'],
  other: ['#3a3848', 'pebble'],
};
// The noid beside a page's title. Pages about one noid, skill or plugin show their own.
const titles = { 'Settings': 'setting', 'Models': 'models', 'Noids': 'noids', 'Memory & privacy settings': 'memory', 'Skills': 'skills', 'Connections': 'connections', 'Web search': 'search',
  'Friends’ bags': 'friends', 'Your laptops': 'laptops', 'Plugins': 'plugins', 'Permissions': 'permissions', 'Browser': 'browser', 'Browser sharing': 'browser', 'Secure Store': 'secure', 'Devices': 'devices',
  'Usage': 'usage', 'Data & backups': 'data', 'Workspace': 'folder', 'Working folder': 'folder' };
export const titleNoid = title => Object.hasOwn(titles, title) ? pageNoid(titles[title]) : undefined;
export const pageNoids = Object.freeze(Object.keys(looks));
export function pageNoid(name, options) {
  const [color, drawing] = looks[name];
  return noidIcon(/^[a-z]+$/.test(drawing) ? { line: drawing, color } : { points: drawing, color }, options);
}
// A page with nothing on it yet: its noid asleep over one line.
export function emptyPage(name, text, className = '') {
  const node = document.createElement('p'); node.className = ('hint pane-empty ' + className).trim();
  node.append(pageNoid(name, { mood: 'sleeping' }), text);
  return node;
}
// Above something that cannot be undone: its noid, worried.
export function worriedNoid(name) {
  const node = document.createElement('div'); node.className = 'worried-noid'; node.append(pageNoid(name, { mood: 'upset' }));
  return node;
}
// The menu's buttons say which noid they show with data-noid.
export function decorateNoids(root = document) {
  for (const node of root.querySelectorAll('[data-noid]')) node.prepend(pageNoid(node.dataset.noid));
}
