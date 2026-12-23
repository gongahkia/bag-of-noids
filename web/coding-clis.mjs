// Which coding subscriptions this computer is signed in to: Codex (ChatGPT
// plan), Claude Code (Claude plan) and Pi. Detection reads only status, never
// tokens. "Sign in" starts the tool's own sign-in, which opens the browser
// (Codex) or a Terminal window (Claude Code, Pi); Noids never sees a password.
import { dataFolder } from '../app-host/src/names.mjs';
import { execFile, spawn } from 'node:child_process';
import { access, readFile, writeFile, mkdir } from 'node:fs/promises';
import { constants } from 'node:fs';
import { delimiter, join } from 'node:path';
import { homedir } from 'node:os';

export const codingTools = [
  { kind: 'codex', name: 'Codex', plan: 'ChatGPT plan', binary: 'codex' },
  { kind: 'claude', name: 'Claude Code', plan: 'Claude plan', binary: 'claude' },
  { kind: 'pi', name: 'Pi', plan: 'its own sign-in', binary: 'pi' },
];

function defaults(env) {
  const home = env.HOME || homedir();
  return {
    home,
    async find(binary) {
      const folders = [...(env.PATH || '').split(delimiter), join(home, '.local/bin'), '/opt/homebrew/bin', '/usr/local/bin'];
      for (const folder of folders) {
        if (!folder) continue;
        const path = join(folder, binary);
        try { await access(path, constants.X_OK); return path; } catch {}
      }
      return null;
    },
    run: (file, args) => new Promise(resolve => execFile(file, args, { timeout: 15000, env: { ...env, NO_COLOR: '1' } },
      (error, stdout, stderr) => resolve({ code: error ? (typeof error.code === 'number' ? error.code : 1) : 0, out: String(stdout) + String(stderr) }))),
    start(file, args) {
      const child = spawn(file, args, { detached: true, stdio: 'ignore', env });
      child.on('error', () => {});
      child.unref();
    },
    async terminal(command, folder) {
      await mkdir(folder, { recursive: true, mode: 0o700 });
      const script = join(folder, 'sign-in.command');
      await writeFile(script, '#!/bin/sh\n' + command + '\n', { mode: 0o700 });
      this.start('/usr/bin/open', ['-a', 'Terminal', script]);
    },
  };
}

async function signedIn(tool, path, system) {
  if (tool.kind === 'codex') {
    const { code, out } = await system.run(path, ['login', 'status']);
    return code === 0 && /logged in/i.test(out) && !/not logged in/i.test(out);
  }
  if (tool.kind === 'claude') {
    const { code, out } = await system.run(path, ['auth', 'status']);
    if (code !== 0) return false;
    try { const value = JSON.parse(out); return value.loggedIn === true || value.logged_in === true; } catch { return /logged in|signed in/i.test(out) && !/not (logged|signed) in/i.test(out); }
  }
  try {
    const value = JSON.parse(await readFile(join(system.home, '.pi/agent/auth.json'), 'utf8'));
    return !!value && typeof value === 'object' && Object.keys(value).length > 0;
  } catch { return false; }
}

export function codingClis({ env = process.env, system, scratch } = {}) {
  system = { ...defaults(env), ...system };
  const starting = new Map();
  return {
    async list() {
      return Promise.all(codingTools.map(async tool => {
        const path = await system.find(tool.binary);
        const signed = path ? await signedIn(tool, path, system).catch(() => false) : false;
        const since = starting.get(tool.kind);
        return { kind: tool.kind, name: tool.name, plan: tool.plan, installed: !!path, signed_in: signed,
          signing_in: !signed && !!since && Date.now() - since < 10 * 60 * 1000 };
      }));
    },
    async signIn(kind) {
      const tool = codingTools.find(item => item.kind === kind);
      if (!tool) throw new Error('Choose Codex, Claude Code or Pi.');
      const path = await system.find(tool.binary);
      if (!path) throw new Error(tool.name + ' is not installed on this computer.');
      starting.set(kind, Date.now());
      if (kind === 'codex') system.start(path, ['login']);
      else await system.terminal(kind === 'claude' ? `"${path}" auth login` : `"${path}"`, scratch || join(system.home, '.local/share', dataFolder(join(system.home, '.local/share')), 'sign-in'));
      return { started: true, how: kind === 'codex' ? 'Finish signing in in the browser window that opened.' : 'Finish signing in in the Terminal window that opened' + (kind === 'pi' ? ' (type /login).' : '.') };
    },
  };
}
