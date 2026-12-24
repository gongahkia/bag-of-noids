// Small soft 3D pictures for approval cards, drawn here so that a card never
// fetches anything from the site it is asking about. The safety check picks
// one by name from what the step is about (pictures in
// internal/workrun/second_check.go lists the same names); with no pick, the
// kind of request has a plain one of its own.
const CREAM = ['#fffaf0', '#f3e6d0', '#d9c3a2', '#b89c76'], TEAL = ['#8fd0c6', '#4a9a90', '#2f7168', '#235650'], CORAL = ['#ffb59d', '#ee7f63', '#c85a42', '#973f2d'],
  SUN = ['#ffe39a', '#f4bd4a', '#d3932a', '#9f6c1a'], SKY = ['#b7d9f7', '#6fa8dc', '#457db2', '#305a83'], LEAF = ['#bfe0a5', '#83b667', '#5b8d43', '#41672f'], PLUM = ['#d7c1ee', '#a487cc', '#7a5da5', '#58427a'], STONE = ['#eceae4', '#c9c5bb', '#9d988c', '#757167'];
const round = (x, y, w, h, r) => `M${x + r} ${y}h${w - 2 * r}a${r} ${r} 0 0 1 ${r} ${r}v${h - 2 * r}a${r} ${r} 0 0 1 ${-r} ${r}h${2 * r - w}a${r} ${r} 0 0 1 ${-r} ${-r}v${2 * r - h}a${r} ${r} 0 0 1 ${r} ${-r}Z`;
const ball = (x, y, r) => `M${x - r} ${y}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0Z`;
// Each part is [outline, colours] for a solid piece, or [line, colour, width] drawn on top.
const PICTURES = {
  tooth: [[round(47, 5, 8, 56, 4), TEAL, 'rotate(30 52 34)'], [round(40, 7, 9, 15, 2.5), CREAM, 'rotate(30 52 34)'], ['M28 21c-4.500-3.500-9.500-5.900-14.400-4.500-6.800 1.900-9.600 8.600-8.300 16 1 5.900 3.500 8.900 4.600 15 1.100 6.600 2 13.600 6.800 13.600 5.600 0 4.200-14.200 11.300-14.200s5.700 14.200 11.300 14.200c4.800 0 5.700-7 6.800-13.600 1.100-6.100 3.600-9.100 4.600-15 1.300-7.400-1.500-14.100-8.300-16C37.500 15.100 32.500 17.500 28 21Z', CREAM]],
  web: [[ball(33, 34, 26), SKY], ['M20 20c8-6 16-3 15 4s-9 4-11 10-8 2-9-3 0-8 5-11ZM38 36c7-3 14 0 13 6s-8 12-12 10 1-6-2-9-2-5 1-7Z', '#83b667', 0]],
  search: [[round(42, 38, 10, 26, 5), CORAL, 'rotate(-42 47 44)'], [ball(28, 28, 22), SKY], [ball(28, 28, 14), '#f4faff', 0]],
  browser: [[round(7, 12, 52, 44, 7), STONE], [round(12, 24, 42, 27, 3), '#ffffff', 0], ['M15 18h.1M22 18h.1M29 18h.1', '#ee7f63', 4], ['M32 30l16 8-7 2.500-3 7Z', TEAL]],
  folder: [['M8 20a5 5 0 0 1 5-5h12l6 6h22a5 5 0 0 1 5 5v5H8Z', ['#f4bd4a', '#d3932a', '#b57c20', '#9f6c1a']], [round(6, 26, 54, 32, 6), SUN]],
  file: [[round(14, 7, 38, 52, 6), CREAM], ['M22 21h22M22 30h22M22 39h22M22 48h13', '#b99b72', 3]],
  mail: [[round(6, 15, 54, 39, 7), CREAM], ['M10 21l19 15.500a6 6 0 0 0 8 0L56 21', '#b99b72', 3], [ball(55, 16, 7), CORAL]],
  chat: [['M14 10h36a9 9 0 0 1 9 9v18a9 9 0 0 1-9 9H32L19 58V46h-5a9 9 0 0 1-9-9V19a9 9 0 0 1 9-9Z', TEAL], ['M21 28h.1M32 28h.1M43 28h.1', '#ffffff', 5.5]],
  calendar: [[round(9, 12, 48, 47, 8), CREAM], ['M17 12h32a8 8 0 0 1 8 8v7H9v-7a8 8 0 0 1 8-8Z', CORAL], [round(19, 6, 6, 12, 3), STONE], [round(41, 6, 6, 12, 3), STONE], ['M20 37h.1M33 37h.1M46 37h.1M20 48h.1M33 48h.1', '#b99b72', 5.5]],
  shopping: [['M23 24v-5a10 10 0 0 1 20 0v5', '#9f6c1a', 4], ['M12 22h42l4 33a5 5 0 0 1-5 5H13a5 5 0 0 1-5-5Z', CORAL], ['M24 32a9 9 0 0 0 18 0', '#ffffff', 3.5]],
  money: [[ball(38, 38, 20), SUN], [ball(26, 27, 20), SUN], ['M32 21c-3-4-12-3-12 1.500s12 3 12 8-9 6-12.500 1.500M26 15v24', '#9f6c1a', 3]],
  travel: [[round(24, 8, 18, 16, 5), STONE], [round(8, 18, 50, 38, 8), SKY], [round(18, 18, 6, 38, 2), CREAM], [round(42, 18, 6, 38, 2), CREAM], [ball(18, 59, 4), STONE], [ball(48, 59, 4), STONE]],
  food: [[ball(33, 36, 24), CREAM], [ball(33, 36, 15), CORAL], [ball(29, 32, 4), LEAF], [ball(39, 38, 4), LEAF]],
  health: [['M33 58C15 46 6 36 6 25a14 14 0 0 1 27-6 14 14 0 0 1 27 6c0 11-9 21-27 33Z', CORAL], ['M33 26v18M24 35h18', '#ffffff', 5]],
  home: [[round(14, 28, 38, 31, 5), CREAM], ['M30 8.500a5 5 0 0 1 6 0L60 28a4 4 0 0 1-2.500 7h-49A4 4 0 0 1 6 28Z', CORAL], [round(27, 40, 12, 19, 3), TEAL]],
  book: [[round(10, 8, 46, 51, 6), PLUM], [round(18, 8, 38, 45, 3), ['#fffaf0', '#f3e6d0', '#e6d5ba', '#b89c76']], ['M26 21h21M26 30h21M26 39h13', '#b99b72', 3]],
  music: [['M22 14 52 8v9L22 23Z', PLUM], [round(20, 13, 5, 38, 2.5), PLUM], [round(48, 8, 5, 36, 2.5), PLUM], [ball(17, 51, 9), PLUM], [ball(45, 45, 9), PLUM]],
  picture: [[round(6, 11, 54, 46, 7), CREAM], [round(12, 17, 42, 34, 3), '#b7d9f7', 0], ['M12 45l12-13 9 9 8-7 13 13v1a3 3 0 0 1-3 3H15a3 3 0 0 1-3-3Z', '#83b667', 0], [ball(43, 26, 4.5), SUN]],
  terminal: [[round(6, 10, 54, 47, 8), ['#77808f', '#4a5160', '#30363f', '#1f242b']], ['M17 25l9 8-9 8M32 42h14', '#bfe0a5', 4.5]],
  plugin: [['M12 22h11a8 8 0 1 1 15 0h12a4 4 0 0 1 4 4v9a8 8 0 1 1 0 15v5a4 4 0 0 1-4 4H12a4 4 0 0 1-4-4V26a4 4 0 0 1 4-4Z', LEAF]],
  key: [[round(27, 28, 33, 9, 4), SUN], [round(43, 33, 6, 12, 2), SUN], [round(53, 33, 6, 10, 2), SUN], [ball(20, 32, 15), SUN], [ball(18, 32, 5), '#fffaf0', 0]],
  settings: [[round(6, 14, 54, 14, 7), STONE], [round(6, 38, 54, 14, 7), STONE], [ball(43, 21, 9), TEAL], [ball(22, 45, 9), CORAL]],
  memory: [[round(12, 7, 42, 52, 7), PLUM], [round(20, 17, 26, 16, 3), CREAM], ['M36 7h10v18l-5-4.500-5 4.500Z', CORAL]],
};
const KINDS = { file_access: 'folder', schedule_change: 'calendar', mcp_call: 'plugin', extension_call: 'plugin', browser: 'browser', web_access: 'search', connected_read: 'web', command: 'terminal', app_change: 'settings', action: 'mail', desktop: 'browser' };
export const clayNames = Object.keys(PICTURES);
export const clayName = ({ picture, kind } = {}) => Object.hasOwn(PICTURES, picture ?? '') ? picture : KINDS[kind] || 'web';

let made = 0;
export function clayIcon(name, doc = document) {
  const id = 'clay' + ++made, defs = [], body = [];
  PICTURES[name].forEach(([d, paint, extra], i) => {
    if (typeof paint === 'string') { body.push(extra ? `<path d="${d}" fill="none" stroke="${paint}" stroke-width="${extra}" stroke-linecap="round" stroke-linejoin="round"/>` : `<path d="${d}" fill="${paint}"/>`); return; }
    const [light, mid, dark, side] = paint, at = id + '-' + i;
    defs.push(`<linearGradient id="${at}" x1=".15" y1="0" x2=".8" y2="1"><stop offset="0" stop-color="${light}"/><stop offset=".5" stop-color="${mid}"/><stop offset="1" stop-color="${dark}"/></linearGradient><clipPath id="${at}c"><path d="${d}"/></clipPath>`);
    // its side shows below and to the right; the face has a soft lit edge and a soft shaded one.
    body.push(`<g${extra ? ` transform="${extra}"` : ''}><path d="${d}" transform="translate(2.200 2)" fill="${side}"/><path d="${d}" fill="url(#${at})"/><g clip-path="url(#${at}c)" fill="none" filter="url(#${id}b)"><path d="${d}" transform="translate(-1.800 -1.800)" stroke="${side}" stroke-width="4" opacity=".4"/><path d="${d}" transform="translate(1.600 1.800)" stroke="#fff" stroke-width="2.600" opacity=".75"/></g></g>`);
  });
  const holder = doc.createElement('span'); holder.className = 'clay-icon'; holder.setAttribute('aria-hidden', 'true');
  holder.innerHTML = `<svg viewBox="0 0 68 68"><defs>${defs.join('')}<filter id="${id}b" x="-20%" y="-20%" width="140%" height="140%"><feGaussianBlur stdDeviation="1.300"/></filter></defs>${body.join('')}</svg>`;
  return holder;
}
