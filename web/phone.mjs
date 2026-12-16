// Phone access: a second loopback listener, meant to sit behind a private
// HTTPS proxy such as `tailscale serve`. Every request needs a paired-device
// cookie; pairing takes a short one-time code shown on the laptop.
import { createHash, randomBytes, randomInt, randomUUID, timingSafeEqual } from 'node:crypto';
import { mkdir, readFile, rename, writeFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';

export const PHONE_PORT = 4318;
const COOKIE = 'hcb_device';
const CODE_ALPHABET = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789';
const CODE_LIFETIME = 10 * 60 * 1000;
const CODE_ATTEMPTS = 5;
const MAX_DEVICES = 16;

const SHARE_PREFIX = 'hcbs_';
const hash = token => createHash('sha256').update(token).digest('hex');

function sameText(a, b) {
  const left = Buffer.from(String(a)), right = Buffer.from(String(b));
  return left.length === right.length && timingSafeEqual(left, right);
}

export function cookieValue(header, name = COOKIE) {
  for (const part of String(header || '').split(';')) {
    const [key, ...rest] = part.trim().split('=');
    if (key === name) return rest.join('=');
  }
  return '';
}

// An origin a phone may pair from: HTTPS anywhere (the private proxy), or
// plain HTTP on the loopback address for local testing.
export function pairableOrigin(origin) {
  try {
    const url = new URL(origin);
    if (url.origin !== origin) return false;
    // Plain HTTP only for loopback names; browsers resolve *.localhost to
    // loopback too (RFC 6761), which lets tests pose as a phone.
    return url.protocol === 'https:' || url.protocol === 'http:' && (['127.0.0.1', 'localhost', '[::1]'].includes(url.hostname) || url.hostname.endsWith('.localhost'));
  } catch { return false; }
}

export function phoneAccess(userData, { now = () => Date.now() } = {}) {
  const file = join(userData, 'phone-access.json');
  let pairing; // { code, expires, attempts }
  let queue = Promise.resolve();
  const locked = work => (queue = queue.then(work, work));

  async function load() {
    try {
      const value = JSON.parse(await readFile(file, 'utf8'));
      if (value?.version === 1 && Array.isArray(value.devices)) return { enabled: value.enabled === true, port: Number.isSafeInteger(value.port) ? value.port : PHONE_PORT, devices: value.devices };
    } catch (error) { if (error.code !== 'ENOENT') throw new Error('Saved phone access settings are unreadable.'); }
    return { enabled: false, port: PHONE_PORT, devices: [] };
  }
  async function save(value) {
    await mkdir(dirname(file), { recursive: true, mode: 0o700 });
    const temporary = file + '.' + randomUUID() + '.tmp';
    await writeFile(temporary, JSON.stringify({ version: 1, ...value }, null, 2), { mode: 0o600 });
    await rename(temporary, file);
  }
  const visible = value => ({ enabled: value.enabled, port: value.port,
    devices: value.devices.map(({ id, name, created, seen, push, share }) => ({ id, name, created, seen, notifications: !!push, sharing: !!share, ...(share?.used ? { shared: share.used } : {}) })),
    pairing: pairing && pairing.expires > now() ? { code: pairing.code, expires: pairing.expires } : undefined });

  return {
    status: () => locked(async () => visible(await load())),
    setEnabled: enabled => locked(async () => {
      const value = await load();
      value.enabled = enabled === true;
      if (!value.enabled) pairing = undefined;
      await save(value);
      return visible(value);
    }),
    startPairing: () => locked(async () => {
      const value = await load();
      if (!value.enabled) throw new Error('Turn on phone access first.');
      if (value.devices.length >= MAX_DEVICES) throw new Error('Remove a paired device before adding another.');
      let code = '';
      for (let i = 0; i < 8; i++) code += CODE_ALPHABET[randomInt(CODE_ALPHABET.length)];
      pairing = { code, expires: now() + CODE_LIFETIME, attempts: 0 };
      return visible(value);
    }),
    // Returns the new device token, or throws. The code is single use and
    // expires after ten minutes or five wrong tries.
    pair: (code, name, origin) => locked(async () => {
      const value = await load();
      if (!value.enabled || !pairing || pairing.expires <= now()) { pairing = undefined; throw new Error('Start pairing on your laptop, then enter the new code.'); }
      if (!pairableOrigin(origin)) throw new Error('Open Hot Cross Buns through your private HTTPS address to pair.');
      const typed = String(code || '').toUpperCase().replace(/[^A-Z0-9]/g, '');
      if (!sameText(typed, pairing.code)) {
        if (++pairing.attempts >= CODE_ATTEMPTS) pairing = undefined;
        throw new Error('That code is not right. Check the code on your laptop.');
      }
      pairing = undefined;
      const token = randomBytes(32).toString('base64url');
      const label = String(name || '').replace(/[\u0000-\u001f]/g, '').trim().slice(0, 60) || 'Phone';
      value.devices.push({ id: randomUUID(), name: label, origin, token: hash(token), created: new Date(now()).toISOString() });
      await save(value);
      return token;
    }),
    remove: id => locked(async () => {
      const value = await load();
      const before = value.devices.length;
      value.devices = value.devices.filter(device => device.id !== id);
      if (value.devices.length === before) throw new Error('This device is no longer paired.');
      await save(value);
      return visible(value);
    }),
    // The paired device for this request, or undefined.
    authorize: cookieHeader => locked(async () => {
      const token = cookieValue(cookieHeader);
      if (!token) return undefined;
      const value = await load();
      if (!value.enabled) return undefined;
      const digest = hash(token);
      const device = value.devices.find(item => sameText(item.token, digest));
      if (!device) return undefined;
      const today = new Date(now()).toISOString().slice(0, 10);
      if (!device.seen?.startsWith(today)) { device.seen = new Date(now()).toISOString(); await save(value); }
      return { id: device.id, name: device.name, origin: device.origin };
    }),
    // A share key lets an Apple Shortcut on a paired device add to the draft
    // (POST /api/share with "Authorization: Bearer <key>"). One per device; a
    // new key replaces the old. Only its hash is kept, and the key is returned
    // this once. It works for sharing only, never for the app itself.
    newShareKey: id => locked(async () => {
      const value = await load();
      if (!value.enabled) throw new Error('Turn on phone access first.');
      const device = value.devices.find(item => item.id === id);
      if (!device) throw new Error('This device is no longer paired.');
      const key = SHARE_PREFIX + randomBytes(32).toString('base64url');
      device.share = { token: hash(key), created: new Date(now()).toISOString() };
      await save(value);
      return key;
    }),
    stopSharing: id => locked(async () => {
      const value = await load();
      const device = value.devices.find(item => item.id === id);
      if (!device) throw new Error('This device is no longer paired.');
      delete device.share;
      await save(value);
      return visible(value);
    }),
    // The paired device whose share key this Authorization header carries.
    authorizeShare: header => locked(async () => {
      const key = /^Bearer (hcbs_[A-Za-z0-9_-]{43})$/.exec(String(header || ''))?.[1];
      if (!key) return undefined;
      const value = await load();
      if (!value.enabled) return undefined;
      const digest = hash(key);
      const device = value.devices.find(item => item.share && sameText(item.share.token, digest));
      if (!device) return undefined;
      device.share.used = new Date(now()).toISOString();
      await save(value);
      return { id: device.id, name: device.name };
    }),
    // Web Push subscriptions, one per paired device.
    setPush: (id, subscription) => locked(async () => {
      const value = await load();
      const device = value.devices.find(item => item.id === id);
      if (!device) throw new Error('This device is no longer paired.');
      if (subscription) device.push = subscription; else delete device.push;
      await save(value);
    }),
    pushTargets: () => locked(async () => {
      const value = await load();
      return value.enabled ? value.devices.filter(device => device.push).map(device => ({ id: device.id, subscription: device.push })) : [];
    }),
    cookie: (token, origin) => `${COOKIE}=${token}; HttpOnly; SameSite=Strict; Path=/; Max-Age=31536000` + (origin.startsWith('https:') ? '; Secure' : ''),
  };
}
