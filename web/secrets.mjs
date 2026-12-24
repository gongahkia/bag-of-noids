// Secrets Noids keeps for itself (an optional ElevenLabs key, keys for
// connectors made in the chat) live in the macOS Keychain under the service
// "hot-cross-buns". Writes go to `security -i` on stdin, so a secret never
// appears in a process list, a log or a file. Tests pass a directory instead
// (NOIDS_TEST_SECRETS_DIR) and never touch the real Keychain.
import { testSecrets } from './test-secrets.mjs';
import { execFile, spawn } from 'node:child_process';
import { mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

const service = 'hot-cross-buns';
const validName = /^[a-z0-9][a-z0-9._-]{0,63}$/;
const quote = value => '"' + value.replaceAll('\\', '\\\\').replaceAll('"', '\\"') + '"';

function checkName(name) { if (!validName.test(name || '')) throw new Error('A secret name uses lowercase letters, digits, dots and dashes.'); }
function checkValue(value) {
  if (typeof value !== 'string' || !value.trim() || value.length > 8192 || /[\n\r\0]/.test(value)) throw new Error('Paste the key as one line.');
  return value.trim();
}

function keychain() {
  const security = (input, args = ['-i']) => new Promise((resolve, reject) => {
    const child = spawn('/usr/bin/security', args, { stdio: ['pipe', 'pipe', 'pipe'] });
    let out = '', err = '';
    child.stdout.on('data', chunk => { out += chunk; });
    child.stderr.on('data', chunk => { err += chunk; });
    child.on('error', reject);
    child.on('close', code => code === 0 ? resolve(out) : reject(Object.assign(new Error('The Keychain refused the change.'), { code, detail: err.slice(0, 200) })));
    child.stdin.end(input);
  });
  return {
    async get(name) {
      checkName(name);
      return new Promise(resolve => execFile('/usr/bin/security', ['find-generic-password', '-s', service, '-a', name, '-w'], { timeout: 10000 },
        (error, stdout) => resolve(error ? null : stdout.replace(/\n$/, '') || null)));
    },
    async set(name, value) {
      checkName(name); value = checkValue(value);
      await security('add-generic-password -U -s ' + quote(service) + ' -a ' + quote(name) + ' -l ' + quote('Bag of Noids: ' + name) + ' -w ' + quote(value) + '\n');
    },
    async remove(name) {
      checkName(name);
      await new Promise(resolve => execFile('/usr/bin/security', ['delete-generic-password', '-s', service, '-a', name], { timeout: 10000 }, () => resolve()));
    },
  };
}

function directory(root) {
  const path = name => { checkName(name); return join(root, name); };
  return {
    async get(name) { try { return (await readFile(path(name), 'utf8')) || null; } catch { return null; } },
    async set(name, value) { value = checkValue(value); await mkdir(root, { recursive: true, mode: 0o700 }); await writeFile(path(name), value, { mode: 0o600 }); },
    async remove(name) { await rm(path(name), { force: true }); },
  };
}

export function secretStore(env = process.env) {
  const pretend = testSecrets(env);
  if (pretend) return directory(pretend);
  if (process.platform !== 'darwin') {
    const unavailable = async () => { throw new Error('Saving keys needs the macOS Keychain.'); };
    return { get: async () => null, set: unavailable, remove: async () => {} };
  }
  return keychain();
}
