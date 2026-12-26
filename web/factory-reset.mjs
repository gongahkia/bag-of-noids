// Factory reset (Settings → Data): permanently deletes everything Bag of
// Noids keeps on this computer, then main.mjs starts it again, fresh, like a
// first run.
//
// The runtime goes first (`bag-of-noids factory-reset --yes`): it deletes
// every chat, memory, scheduled task, connection and setting, and the
// connection keys in the Keychain, and refuses, deleting nothing, while other
// work uses the profile or background checks run. Only then does this clear
// what the web app keeps itself: its keys and saved passwords in the Keychain
// and its own folder (the noid, drafts, follow-ups, phone pairing, logs and
// the default workspace). Sign-ins of Codex, Claude Code and other agent tools
// live in their own folders and stay. Tests use NOIDS_TEST_SECRETS_DIR and never
// touch the real Keychain.
import { testSecrets } from './test-secrets.mjs';
import { dataFolder } from '../app-host/src/names.mjs';
import { execFile } from 'node:child_process';
import { readdir, rm } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join, parse, resolve, sep } from 'node:path';
import { backendStateDirectory, stateDirectory } from '../app-host/src/platform.mjs';

// The web app's own Keychain services (secrets.mjs, credentials.mjs).
const services = ['hot-cross-buns', 'hot-cross-buns-passwords'];

function run(binary, args, options) {
  return new Promise((resolvePromise, reject) => {
    execFile(binary, args, { ...options, timeout: 120000, maxBuffer: 1024 * 1024, windowsHide: true }, (error, stdout, stderr) => {
      if (error) reject(new Error(String(stderr).trim().split('\n').pop() || 'The reset could not finish; nothing more was deleted.'));
      else resolvePromise(stdout);
    });
  });
}

async function clearFiles(directory) {
  let entries;
  try { entries = await readdir(directory, { withFileTypes: true }); } catch (error) { if (error.code === 'ENOENT') return; throw error; }
  for (const entry of entries) if (entry.isFile()) await rm(join(directory, entry.name), { force: true });
}

// Each call deletes one item of the service; stop when none is left.
async function clearKeychain(service) {
  for (let count = 0; count < 10000; count++) {
    const gone = await new Promise(done => execFile('/usr/bin/security', ['delete-generic-password', '-s', service], { timeout: 10000 }, error => done(!!error)));
    if (gone) return;
  }
  throw new Error('Could not clear the saved keys.');
}

// The folder must be Bag of Noids' own: never the disk, the home folder or
// a folder that holds it.
export function ownFolder(folder, home = homedir()) {
  const root = resolve(folder), user = resolve(home);
  return root !== parse(root).root && root !== user && !(user + sep).startsWith(root + sep);
}

export async function factoryReset({ binary, workspace, userData, env = process.env, platform = process.platform }) {
  const root = resolve(userData);
  if (!ownFolder(root, env.HOME || homedir())) throw new Error('The data folder is not Bag of Noids’ own, so nothing was deleted.');
  const backendRoot = backendStateDirectory(env, workspace, platform);
  await run(binary, ['factory-reset', '--yes'], { env: { ...env, BAG_OF_NOIDS_INTERNAL_COMMANDS: '1', BAG_OF_NOIDS_STATE_DIR: backendRoot }, cwd: parse(root).root });
  // Uploads and file versions use the launch-relative profile when it differs.
  const uploadsRoot = stateDirectory(env, platform);
  if (resolve(uploadsRoot) !== resolve(backendRoot)) {
    for (const name of ['uploads', 'files']) await rm(join(uploadsRoot, dataFolder(uploadsRoot), name), { recursive: true, force: true });
  }
  const pretend = testSecrets(env);
  if (pretend) {
    await clearFiles(pretend);
    await clearFiles(join(pretend, 'passwords'));
  } else if (platform === 'darwin') {
    for (const service of services) await clearKeychain(service);
  }
  let entries = [];
  try { entries = await readdir(root); } catch (error) { if (error.code !== 'ENOENT') throw error; }
  for (const name of entries) await rm(join(root, name), { recursive: true, force: true });
}
