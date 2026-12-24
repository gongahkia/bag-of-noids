// Installs whisper.cpp, the free program that runs the Whisper models on this
// computer, through Homebrew. It runs only when someone presses Install Whisper
// on the laptop, and the fixed command takes nothing from the page.
import { spawn } from 'node:child_process';
import { access } from 'node:fs/promises';
import { constants } from 'node:fs';
import { delimiter, join } from 'node:path';

const folders = ['/opt/homebrew/bin', '/usr/local/bin', '/home/linuxbrew/.linuxbrew/bin'];

export function whisperInstaller({ env = process.env, start = spawn, find } = {}) {
  find ||= async () => {
    for (const folder of [...(env.PATH || '').split(delimiter), ...folders]) {
      if (!folder) continue;
      const path = join(folder, 'brew');
      try { await access(path, constants.X_OK); return path; } catch {}
    }
  };
  let installing = false, issue = '';
  const status = async () => ({ available: !!await find(), installing, issue });
  return {
    status,
    async install() {
      if (installing) return status();
      installing = true; issue = '';
      const brew = await find();
      if (!brew) { installing = false; throw new Error('Whisper needs Homebrew, which is not on this computer.'); }
      let last = '';
      const child = start(brew, ['install', 'whisper-cpp'], { env: { ...env, NONINTERACTIVE: '1', HOMEBREW_NO_ENV_HINTS: '1' }, stdio: ['ignore', 'ignore', 'pipe'] });
      const done = message => { installing = false; issue = message; };
      child.stderr?.on('data', data => { last = String(data).trim().split('\n').at(-1).slice(0, 200) || last; });
      child.on('error', error => done('Whisper could not be installed. ' + error.message));
      child.on('close', code => { if (installing) done(code === 0 ? '' : 'Whisper could not be installed.' + (last ? ' Homebrew said: ' + last : '')); });
      return status();
    },
  };
}
