// The noid over the chat, saved once on the laptop so the desktop page, a paired
// phone and the browser extension all show the same one. The person gives it a
// name and may say what it is; the backend draws it as that
// (cmd/bag-of-noids/work_noid_line.go). Stored in <web user data>/avatar.json.
//
// The app's icons (Home Screen, browser tab, phone notifications) are the
// noid too. A page that can draw it uploads PNGs for the current look
// (avatar-<size>.png beside avatar.json); until then the bundled icons are
// served.
import { readFile, writeFile, rename, mkdir } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { ABOUT_LENGTH, COLORS, DEFAULT_LOOK, lookKey, NAME_LENGTH, normalLook, normalName } from './public/noid-look.mjs';
import { LINES, MOST_POINTS, POINTS_LENGTH, REASON_LENGTH } from './public/noid-lines.mjs';

export { lookKey };
export const ICON_SIZES = Object.freeze([512, 192, 32]);
// A PNG of exactly size × size pixels, at most 512 KB.
export function validIcon(bytes, size) {
  if (!Buffer.isBuffer(bytes) || bytes.length < 33 || bytes.length > 512 * 1024) return false;
  if (!bytes.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]))) return false;
  if (bytes.toString('latin1', 12, 16) !== 'IHDR') return false;
  return bytes.readUInt32BE(16) === size && bytes.readUInt32BE(20) === size;
}

async function writeAtomic(file, data, mode = 0o600) {
  await mkdir(dirname(file), { recursive: true, mode: 0o700 });
  const temporary = file + '.' + process.pid + '.tmp';
  await writeFile(temporary, data, { mode });
  await rename(temporary, file);
}

// What the backend needs to give a noid its line (work_noid_line.go): the lines
// there are, the colours, and the limits on a new one.
export function lookOptions() {
  return { lines: LINES.map(line => ({ ...line })), colors: COLORS.map(([id, label]) => ({ id, label })), most_points: MOST_POINTS, points_length: POINTS_LENGTH, reason_length: REASON_LENGTH, name_length: NAME_LENGTH, about_length: ABOUT_LENGTH };
}
// Before the app was renamed the character was a bread with a name of its own.
const named = look => {
  const name = normalName(look?.name === 'Hot Cross Buns' ? undefined : look?.name);
  return normalLook(look?.points ? { ...look, name } : { name, about: look?.about });
};
// What its drawing is made from: what the person said it is, or else its name.
const subject = look => look.about || (look.name === DEFAULT_LOOK.name ? '' : look.name);

// `draw({ name, about })` asks the backend for { points, color, reason }.
export function avatarSettings(file, { draw, changed = () => {} } = {}) {
  let look = { ...DEFAULT_LOOK }, drawn = '', drawing = '', failed = false, icon = { for: '', version: 0 }, ready;
  const iconFile = size => join(dirname(file), `avatar-${size}.png`);
  const persist = () => file ? writeAtomic(file, JSON.stringify({ version: 4, look, drawn, icon })) : Promise.resolve();
  const load = async () => {
    if (!file) return;
    try {
      const saved = JSON.parse(await readFile(file, 'utf8'));
      look = named(saved?.look);
      // Before version 4 the app put a circle round the drawing, which was made
      // without an outline of its own: it is drawn again.
      drawn = look.points && saved.version >= 4 && typeof saved.drawn === 'string' ? saved.drawn : '';
      if (typeof saved?.icon?.for === 'string' && Number.isSafeInteger(saved.icon.version)) icon = { for: saved.icon.for.slice(0, 80), version: saved.icon.version };
    } catch {}
  };
  return {
    ready() { return ready ||= load().then(() => file ? writeAtomic(join(dirname(file), 'look-options.json'), JSON.stringify(lookOptions())) : undefined).catch(() => {}); },
    file,
    // The model saved a new name to the file: read it again, and say whether it
    // changed.
    async reload() {
      await (ready ||= load());
      const words = () => [lookKey(look), look.name, look.about].join('\n'), before = words();
      await load();
      return before !== words();
    },
    current() { return look; },
    // What the page needs to know: whether the icons show this look, and a
    // version to put in icon addresses so browsers fetch new ones.
    icon() { return { current: !!file && icon.for === lookKey(look), want: lookKey(look), version: icon.version }; },
    async set(next) {
      await (ready ||= load());
      // The drawing it has stays until there is a new one.
      look = named({ ...look, name: next?.name, about: next?.about });
      await persist();
      return look;
    },
    status() { return drawing ? 'drawing' : failed ? 'failed' : ''; },
    // Draws the noid as what it is now called or said to be, unless it already
    // is. It takes some seconds; `changed` is told when it starts and ends.
    async redraw() {
      await (ready ||= load());
      const wanted = subject(look);
      if (wanted === drawn && !drawing || wanted && wanted === drawing) return;
      failed = false;
      if (!wanted) { drawing = ''; look = normalLook({ name: look.name }); drawn = ''; await persist(); changed(); return; }
      if (!draw) return;
      drawing = wanted; changed();
      try {
        const line = await draw({ name: look.name, about: look.about || '' });
        // Something else was asked for meanwhile.
        if (drawing !== wanted || subject(look) !== wanted) return;
        look = named({ ...look, points: line.points, color: line.color, reason: line.reason });
        if (!look.points) throw new Error('The drawing could not be read.');
        drawn = wanted; await persist();
      } catch { if (drawing === wanted) failed = true; }
      finally { if (drawing === wanted) drawing = ''; changed(); }
    },
    async setIcons(key, images) {
      await (ready ||= load());
      if (!file) throw Object.assign(new Error('Icons are not kept for this app.'), { status: 409 });
      if (key !== lookKey(look)) throw Object.assign(new Error('Your noid changed. Its icon will be drawn again.'), { status: 409 });
      const decoded = {};
      for (const size of ICON_SIZES) {
        const value = images?.[size];
        const bytes = typeof value === 'string' && value.length < 720 * 1024 ? Buffer.from(value, 'base64') : undefined;
        if (!validIcon(bytes, size)) throw Object.assign(new Error('The icon images were not valid.'), { status: 400 });
        decoded[size] = bytes;
      }
      for (const size of ICON_SIZES) await writeAtomic(iconFile(size), decoded[size], 0o644);
      icon = { for: key, version: icon.version + 1 };
      await persist();
      return this.icon();
    },
    // The saved icon at that size, or undefined to use the bundled one.
    async iconBytes(size) {
      await (ready ||= load());
      if (!file || !icon.for || !ICON_SIZES.includes(size)) return undefined;
      try { return await readFile(iconFile(size)); } catch { return undefined; }
    },
  };
}
