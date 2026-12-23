// The noid's look (shape, colours, finish, eyes and way of moving), saved once on the
// laptop so the desktop page, a paired phone and the browser extension all
// show the same noid. Stored in <web user data>/avatar.json.
//
// The app's icons (Home Screen, browser tab, phone notifications) are the
// noid too. A page that can draw it uploads PNGs for the current look
// (avatar-<size>.png beside avatar.json); until then the bundled icons are
// served.
import { readFile, writeFile, rename, mkdir } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { CHOICES, COLORS, DEFAULT_LOOK, lookKey, NAME_LENGTH, normalLook } from './public/noid-look.mjs';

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

// Everything the noid can be drawn with, for the model (the look topic of the
// in-chat settings tool, work_app_look.go), which picks the look itself.
export function lookOptions() {
  const list = rows => rows.map(([id, label]) => ({ id, label }));
  return { choices: Object.fromEntries(Object.entries(CHOICES).map(([field, rows]) => [field, list(rows)])),
    colors: COLORS.map(([color, label, accent]) => ({ id: color, label, goes_with: accent })), default: { ...DEFAULT_LOOK }, name_length: NAME_LENGTH };
}
// Before the app was renamed the character was a bread. A name the person gave
// it is kept; the rest starts as the default noid.
const fromBread = look => normalLook({ name: look?.name === 'Hot Cross Buns' ? undefined : look?.name });

export function avatarSettings(file) {
  let look = { ...DEFAULT_LOOK }, icon = { for: '', version: 0 }, ready;
  const iconFile = size => join(dirname(file), `avatar-${size}.png`);
  const persist = () => file ? writeAtomic(file, JSON.stringify({ version: 3, look, icon })) : Promise.resolve();
  const load = async () => {
    if (!file) return;
    try {
      const saved = JSON.parse(await readFile(file, 'utf8'));
      if (saved?.version === 1 || saved?.version === 2) look = fromBread(saved.look);
      if (saved?.version === 3) look = normalLook(saved.look);
      if (typeof saved?.icon?.for === 'string' && Number.isSafeInteger(saved.icon.version)) icon = { for: saved.icon.for.slice(0, 80), version: saved.icon.version };
    } catch {}
  };
  return {
    ready() { return ready ||= load().then(() => file ? writeAtomic(join(dirname(file), 'look-options.json'), JSON.stringify(lookOptions())) : undefined).catch(() => {}); },
    file,
    // The model saved a new look to the file: read it again, and say whether
    // the noid changed.
    async reload() {
      await (ready ||= load());
      const before = lookKey(look) + '\n' + look.name;
      await load();
      return before !== lookKey(look) + '\n' + look.name;
    },
    current() { return look; },
    // What the page needs to know: whether the icons show this look, and a
    // version to put in icon addresses so browsers fetch new ones.
    icon() { return { current: !!file && icon.for === lookKey(look), want: lookKey(look), version: icon.version }; },
    async set(next) {
      await (ready ||= load());
      look = normalLook(next);
      await persist();
      return look;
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
