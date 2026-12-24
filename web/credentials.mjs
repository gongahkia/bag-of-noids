// Saved sign-ins for browser use (Settings › Secure Store). Everything stays
// on this laptop, in the macOS Keychain under the service
// "hot-cross-buns-passwords": one item "index" lists each site and username,
// and one item per sign-in holds its password. Nothing is written to the
// profile's files. Writes go to `security -i` on stdin, so a password never
// appears in a process list or a log. Tests pass a directory instead
// (NOIDS_TEST_SECRETS_DIR) and never touch the real Keychain.
//
// The page only ever sees sites and masked usernames (`list`), or one full
// username while its details are open (`details`). The password leaves this
// module only through `signInFor`, which the browser link hands straight to
// the extension's page code on the exact saved site, over HTTPS, after the
// person approved that sign-in.
import { testSecrets } from './test-secrets.mjs';
import { execFile, spawn } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { isIP } from 'node:net';
import { mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

const service = 'hot-cross-buns-passwords';
const maxEntries = 200;
const fail = (message, status = 400) => { throw Object.assign(new Error(message), { status }); };
const quote = value => '"' + value.replaceAll('\\', '\\\\').replaceAll('"', '\\"') + '"';
const validAccount = /^(?:index|pw-[a-f0-9-]{36})$/;

// The registrable name a person saved, e.g. "shopee.sg" from
// "https://www.shopee.sg/login". Unicode names become their xn-- form, so a
// lookalike never equals the saved name.
export function siteName(input) {
  if (typeof input !== 'string' || !input.trim() || input.length > 512) fail('Enter the site, such as shopee.sg.');
  const raw = input.trim();
  let url;
  try { url = new URL(/^[a-z][a-z0-9+.-]*:\/\//i.test(raw) ? raw : 'https://' + raw); } catch { fail('Enter the site, such as shopee.sg.'); }
  if (!['https:', 'http:'].includes(url.protocol) || url.username || url.password || url.port) fail('Enter the site, such as shopee.sg.');
  const host = url.hostname.toLowerCase().replace(/\.$/, '').replace(/^www\./, '');
  if (!host || isIP(host.replace(/^\[|\]$/g, '')) || !host.includes('.') || host.length > 253 ||
      !/^[a-z0-9.-]+$/.test(host) || host.split('.').some(part => !part || part.length > 63 || part.startsWith('-') || part.endsWith('-'))) {
    fail('Enter the site, such as shopee.sg.');
  }
  return host;
}

// A page host belongs to a saved site when it is that site or one of its
// subdomains: "accounts.shopee.sg" for "shopee.sg", never "shopee.sg.example"
// or "myshopee.sg".
export function hostMatches(host, site) {
  host = String(host || '').toLowerCase().replace(/\.$/, '');
  return !!site && (host === site || host.endsWith('.' + site));
}

// "gabriel10@gmail.com" → "g***10@g***.com"; "gabriel" → "g***el".
export function maskUsername(name) {
  const value = String(name || '');
  if (!value) return '';
  const part = text => text.length <= 3 ? text[0] + '***' : text[0] + '***' + text.slice(-2);
  const at = value.lastIndexOf('@');
  if (at > 0 && at < value.length - 1) {
    const domain = value.slice(at + 1), dot = domain.lastIndexOf('.');
    return part(value.slice(0, at)) + '@' + (dot > 0 ? domain[0] + '***' + domain.slice(dot) : domain[0] + '***');
  }
  return part(value);
}

function checkUsername(value) {
  if (typeof value !== 'string' || value.length > 320 || /[\n\r\0]/.test(value)) fail('Enter the username or email as one line.');
  return value.trim();
}
function checkPassword(value) {
  if (typeof value !== 'string' || !value || value.length > 4096 || /[\n\r\0]/.test(value)) fail('Enter the password as one line.');
  return value;
}

// `security -w` prints anything but plain ASCII as hex, so values are kept
// as base64 of their UTF-8 text.
const decode = text => /^[A-Za-z0-9+/]+={0,2}$/.test(text) ? Buffer.from(text, 'base64').toString('utf8') || null : null;

function keychain() {
  const security = input => new Promise((resolve, reject) => {
    const child = spawn('/usr/bin/security', ['-i'], { stdio: ['pipe', 'ignore', 'ignore'] });
    child.on('error', () => reject(new Error('The Keychain refused the change.')));
    child.on('close', code => code === 0 ? resolve() : reject(new Error('The Keychain refused the change.')));
    child.stdin.end(input);
  });
  return {
    get: account => new Promise(resolve => execFile('/usr/bin/security', ['find-generic-password', '-s', service, '-a', account, '-w'],
      { timeout: 10000, maxBuffer: 256 * 1024 }, (error, stdout) => resolve(error ? null : decode(stdout.trim())))),
    set: (account, value) => security('add-generic-password -U -s ' + quote(service) + ' -a ' + quote(account) +
      ' -l ' + quote('Bag of Noids sign-in') + ' -w ' + quote(Buffer.from(value, 'utf8').toString('base64')) + '\n'),
    remove: account => new Promise(resolve => execFile('/usr/bin/security', ['delete-generic-password', '-s', service, '-a', account], { timeout: 10000 }, () => resolve())),
  };
}

function directory(root) {
  const path = account => join(root, account);
  return {
    async get(account) { try { return (await readFile(path(account), 'utf8')) || null; } catch { return null; } },
    async set(account, value) { await mkdir(root, { recursive: true, mode: 0o700 }); await writeFile(path(account), value, { mode: 0o600 }); },
    async remove(account) { await rm(path(account), { force: true }); },
  };
}

function backendFor(env) {
  const pretend = testSecrets(env);
  if (pretend) return directory(join(pretend, 'passwords'));
  if (process.platform !== 'darwin') {
    const unavailable = async () => fail('Saving passwords needs the macOS Keychain.', 409);
    return { get: async () => null, set: unavailable, remove: async () => {} };
  }
  return keychain();
}

export function credentialStore(env = process.env, { backend = backendFor(env) } = {}) {
  const vault = {
    get: account => { if (!validAccount.test(account)) fail('Unknown sign-in.'); return backend.get(account); },
    set: (account, value) => { if (!validAccount.test(account)) fail('Unknown sign-in.'); return backend.set(account, value); },
    remove: account => { if (!validAccount.test(account)) fail('Unknown sign-in.'); return backend.remove(account); },
  };
  // Sites and usernames, never passwords, kept in memory once read so a
  // review can name the account without waiting on the Keychain.
  let entries, loading, queue = Promise.resolve();
  async function load() {
    if (entries) return entries;
    loading ??= (async () => {
      let parsed = [];
      try { parsed = JSON.parse(await vault.get('index') || '[]'); } catch { parsed = []; }
      entries = (Array.isArray(parsed) ? parsed : []).filter(item => item && /^[a-f0-9-]{36}$/.test(item.id) &&
        typeof item.site === 'string' && typeof item.username === 'string').slice(0, maxEntries);
      return entries;
    })().finally(() => { loading = undefined; });
    return loading;
  }
  // One change at a time, so two quick saves cannot lose each other.
  const change = work => { const next = queue.then(async () => work(await load())); queue = next.catch(() => {}); return next; };
  const saveIndex = list => vault.set('index', JSON.stringify(list.map(({ id, site, username, updated }) => ({ id, site, username, updated }))));
  const view = item => ({ id: item.id, site: item.site, username: maskUsername(item.username) });
  const find = (list, id) => list.find(item => item.id === id) || fail('This sign-in was removed.', 404);
  const best = (list, host) => list.filter(item => hostMatches(host, item.site)).sort((a, b) => b.site.length - a.site.length)[0];

  return {
    load,
    async list() { return { credentials: (await load()).map(view).sort((a, b) => a.site.localeCompare(b.site)) }; },
    // The full username for the details screen. Never the password.
    async details(id) { const item = find(await load(), id); return { id: item.id, site: item.site, username: item.username }; },
    async add(body) {
      const site = siteName(body?.site), username = checkUsername(body?.username ?? ''), password = checkPassword(body?.password);
      return change(async list => {
        if (list.some(item => item.site === site)) fail('A password for ' + site + ' is already saved. Open it to change it.', 409);
        if (list.length >= maxEntries) fail('Remove a saved sign-in before adding another.', 409);
        const item = { id: randomUUID(), site, username, updated: Date.now() };
        await vault.set('pw-' + item.id, password);
        const next = [...list, item];
        try { await saveIndex(next); } catch (error) { await vault.remove('pw-' + item.id); throw error; }
        entries = next;
        return view(item);
      });
    },
    async update(id, body) {
      const site = siteName(body?.site), username = checkUsername(body?.username ?? '');
      const password = body?.password === undefined || body.password === '' ? undefined : checkPassword(body.password);
      return change(async list => {
        const item = find(list, id);
        if (list.some(other => other !== item && other.site === site)) fail('A password for ' + site + ' is already saved.', 409);
        if (password !== undefined) await vault.set('pw-' + id, password);
        const next = list.map(other => other === item ? { ...item, site, username, updated: Date.now() } : other);
        await saveIndex(next);
        entries = next;
        return view(next.find(other => other.id === id));
      });
    },
    async remove(id) {
      return change(async list => {
        find(list, id);
        const next = list.filter(item => item.id !== id);
        await saveIndex(next);
        entries = next;
        await vault.remove('pw-' + id);
        return {};
      });
    },
    // For a browser review: which saved account would sign in on this
    // origin, masked. Synchronous; undefined until the index has been read.
    accountFor(origin) {
      let url;
      try { url = new URL(origin); } catch { return undefined; }
      if (url.protocol !== 'https:' || url.username || url.password || !entries) return undefined;
      const item = best(entries, url.hostname);
      return item && { site: item.site, username: maskUsername(item.username) };
    },
    // The sign-in for an HTTPS origin, for the extension's page code only.
    async signInFor(origin) {
      let url;
      try { url = new URL(origin); } catch { return null; }
      if (url.protocol !== 'https:' || url.username || url.password) return null;
      const item = best(await load(), url.hostname);
      if (!item) return null;
      const password = await vault.get('pw-' + item.id);
      return password ? { site: item.site, username: item.username, password } : null;
    },
  };
}
