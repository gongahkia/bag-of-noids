// The bread's look (kind, colour, texture, accessory), saved once on the
// laptop so the desktop page, a paired phone and the browser extension all
// show the same bread. Stored in <web user data>/avatar.json.
import { readFile, writeFile, rename, mkdir } from 'node:fs/promises';
import { dirname } from 'node:path';
import { DEFAULT_LOOK, normalLook } from './public/bread-look.mjs';

export function avatarSettings(file) {
  let look = { ...DEFAULT_LOOK }, ready;
  const load = async () => {
    if (!file) return;
    try {
      const saved = JSON.parse(await readFile(file, 'utf8'));
      if (saved?.version === 1) look = normalLook(saved.look);
    } catch {}
  };
  return {
    ready() { return ready ||= load(); },
    current() { return look; },
    async set(next) {
      await (ready ||= load());
      look = normalLook(next);
      if (file) {
        await mkdir(dirname(file), { recursive: true, mode: 0o700 });
        const temporary = file + '.' + process.pid + '.tmp';
        await writeFile(temporary, JSON.stringify({ version: 1, look }), { mode: 0o600 });
        await rename(temporary, file);
      }
      return look;
    },
  };
}
