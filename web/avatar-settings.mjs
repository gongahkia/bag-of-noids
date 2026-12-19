// The bread's look (kind, colour, texture and extras), saved once on the
// laptop so the desktop page, a paired phone and the browser extension all
// show the same bread. Stored in <web user data>/avatar.json.
//
// The app's icons (Home Screen, browser tab, phone notifications) are the
// bread too. A page that can draw it uploads PNGs for the current look
// (avatar-<size>.png beside avatar.json); until then the bundled icons are
// served.
import { readFile, writeFile, rename, mkdir } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { DEFAULT_LOOK, lookKey, normalLook, KINDS, TEXTURES, COLORS, EXTRAS, LIMB_COLORS, NAME_LENGTH } from './public/bread-look.mjs';

export { lookKey };
export const ICON_SIZES = Object.freeze([512, 192, 32]);
// The look every bread had before the redesign; someone who never changed it
// gets the new default (the 🍞 loaf) instead of keeping the old bun.
const OLD_DEFAULT = JSON.stringify({ kind: 'bun', color: '#d9a05b', texture: 'soft', accessory: 'none' });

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

// Everything the bread can be drawn with, for the model (the bread topic of
// the in-chat settings tool, work_app_bread.go), which picks the look itself.
export function breadOptions() {
  const list = rows => rows.map(([id, label]) => ({ id, label }));
  return { kinds: list(KINDS), textures: list(TEXTURES), colors: list(COLORS), limbs: list(LIMB_COLORS),
    extras: Object.fromEntries(Object.entries(EXTRAS).map(([slot, rows]) => [slot, list(rows)])),
    default: { ...DEFAULT_LOOK }, name_length: NAME_LENGTH };
}

export function avatarSettings(file) {
  let look = { ...DEFAULT_LOOK }, icon = { for: '', version: 0 }, ready;
  const iconFile = size => join(dirname(file), `avatar-${size}.png`);
  const persist = () => file ? writeAtomic(file, JSON.stringify({ version: 2, look, icon })) : Promise.resolve();
  const load = async () => {
    if (!file) return;
    try {
      const saved = JSON.parse(await readFile(file, 'utf8'));
      if (saved?.version === 1) look = normalLook(JSON.stringify(saved.look) === OLD_DEFAULT ? DEFAULT_LOOK : saved.look);
      if (saved?.version === 2) look = normalLook(saved.look);
      if (typeof saved?.icon?.for === 'string' && Number.isSafeInteger(saved.icon.version)) icon = { for: saved.icon.for.slice(0, 80), version: saved.icon.version };
    } catch {}
  };
  return {
    ready() { return ready ||= load().then(() => file ? writeAtomic(join(dirname(file), 'bread-options.json'), JSON.stringify(breadOptions())) : undefined).catch(() => {}); },
    file,
    // The model saved a new look to the file: read it again, and say whether
    // the bread changed.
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
      if (key !== lookKey(look)) throw Object.assign(new Error('Your bread changed. Its icon will be drawn again.'), { status: 409 });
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
