// Restored copies (Settings → Data & backups → Restored copies). main.mjs
// restarts the app on the copy's own folder and keeps that choice, so the copy
// is still open after the computer restarts, until the person goes back.
//
// Only a folder the restore itself made can be opened: its receipt must name
// that folder. Its noid, follow-ups and paired phones live in the copy, but the
// Keychain and the workspace are shared with the usual chats, which is why
// main.mjs offers no factory reset there.
import { execFile } from 'node:child_process';
import { copyFile, mkdir, readFile, realpath, rename, rm, writeFile } from 'node:fs/promises';
import { isAbsolute, join, parse } from 'node:path';
import { promisify } from 'node:util';
import { dataFolder } from '../app-host/src/names.mjs';

const choice = userData => join(userData, 'opened-copy.json');

export async function restoredCopy(path) {
  if (typeof path !== 'string' || !isAbsolute(path)) throw new Error('Choose a restored copy.');
  try {
    const root = await realpath(path);
    const receipt = JSON.parse(await readFile(join(root, dataFolder(root), 'data-control', 'restored.json'), 'utf8'));
    if (await realpath(receipt.Plan.Target) === root) return root;
  } catch {}
  throw new Error('That restored copy is no longer there.');
}

// Where a copy keeps everything, as options for startWeb.
export const copyProfile = (root, env) => ({ root, userData: join(root, 'app'),
  env: { ...env, BAG_OF_NOIDS_STATE_DIR: root, BAG_OF_NOIDS_CONFIG_DIR: join(root, 'config') } });

// The copy left open last time; a deleted one falls back to the usual chats.
export async function openedCopy(userData) {
  let root;
  try { root = JSON.parse(await readFile(choice(userData), 'utf8')).root; } catch (error) { if (error.code === 'ENOENT') return; }
  try { return await restoredCopy(root); } catch { await rm(choice(userData), { force: true }); }
}

// Opening it is the go-ahead to chat in it; its scheduled runs stay off.
export async function openCopy({ path, userData, binary, env }) {
  const root = await restoredCopy(path), profile = copyProfile(root, env);
  await promisify(execFile)(binary, ['data', 'use-copy'], { env: { ...profile.env, BAG_OF_NOIDS_INTERNAL_COMMANDS: '1' }, cwd: parse(root).root, timeout: 60000, windowsHide: true });
  await mkdir(profile.userData, { recursive: true, mode: 0o700 });
  await copyFile(join(userData, 'avatar.json'), join(profile.userData, 'avatar.json'), 1).catch(() => {}); // 1: keep the copy's own noid once it has one
  await mkdir(userData, { recursive: true, mode: 0o700 });
  await writeFile(choice(userData) + '.tmp', JSON.stringify({ root }), { mode: 0o600 });
  await rename(choice(userData) + '.tmp', choice(userData));
  return root;
}
export const leaveCopy = userData => rm(choice(userData), { force: true });
