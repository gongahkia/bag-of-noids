// Web Push (RFC 8030) with aes128gcm payload encryption (RFC 8291) and VAPID
// (RFC 8292), using only node:crypto. Payloads are end-to-end encrypted for
// the phone; the push service only relays ciphertext.
import { createCipheriv, createECDH, createHmac, createPrivateKey, generateKeyPairSync, randomBytes, sign } from 'node:crypto';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';

const b64u = buffer => Buffer.from(buffer).toString('base64url');
const hmac = (key, data) => createHmac('sha256', key).update(data).digest();

// Push services the browsers use. Other endpoints are refused, so a paired
// device cannot make the laptop post to arbitrary addresses.
const PUSH_HOSTS = [/^fcm\.googleapis\.com$/, /^([a-z0-9-]+\.)*push\.apple\.com$/, /^([a-z0-9-]+\.)*push\.services\.mozilla\.com$/, /^([a-z0-9-]+\.)*notify\.windows\.com$/];

export function validSubscription(value) {
  try {
    const url = new URL(value?.endpoint);
    const p256dh = Buffer.from(value?.keys?.p256dh ?? '', 'base64url'), auth = Buffer.from(value?.keys?.auth ?? '', 'base64url');
    return url.protocol === 'https:' && !url.port && PUSH_HOSTS.some(pattern => pattern.test(url.hostname)) && value.endpoint.length < 2048
      && p256dh.length === 65 && p256dh[0] === 4 && auth.length === 16;
  } catch { return false; }
}

export async function vapidKeys(userData) {
  const file = join(userData, 'phone-push-key.json');
  try {
    const saved = JSON.parse(await readFile(file, 'utf8'));
    if (saved?.version === 1 && saved.jwk?.d) return keysFrom(saved.jwk);
  } catch (error) { if (error.code !== 'ENOENT' && !(error instanceof SyntaxError)) throw error; }
  const { privateKey } = generateKeyPairSync('ec', { namedCurve: 'prime256v1' });
  const jwk = privateKey.export({ format: 'jwk' });
  await mkdir(dirname(file), { recursive: true, mode: 0o700 });
  await writeFile(file, JSON.stringify({ version: 1, jwk }), { mode: 0o600 });
  return keysFrom(jwk);
}

function keysFrom(jwk) {
  const publicKey = Buffer.concat([Buffer.from([4]), Buffer.from(jwk.x, 'base64url'), Buffer.from(jwk.y, 'base64url')]);
  return { privateKey: createPrivateKey({ key: jwk, format: 'jwk' }), publicKey: b64u(publicKey) };
}

export function encrypt(subscription, payload, { salt = randomBytes(16) } = {}) {
  const ecdh = createECDH('prime256v1');
  ecdh.generateKeys();
  const uaPublic = Buffer.from(subscription.keys.p256dh, 'base64url');
  const authSecret = Buffer.from(subscription.keys.auth, 'base64url');
  const asPublic = ecdh.getPublicKey();
  const shared = ecdh.computeSecret(uaPublic);
  const prkKey = hmac(authSecret, shared);
  const ikm = hmac(prkKey, Buffer.concat([Buffer.from('WebPush: info\0'), uaPublic, asPublic, Buffer.from([1])]));
  const prk = hmac(salt, ikm);
  const cek = hmac(prk, Buffer.from('Content-Encoding: aes128gcm\0\x01')).subarray(0, 16);
  const nonce = hmac(prk, Buffer.from('Content-Encoding: nonce\0\x01')).subarray(0, 12);
  const cipher = createCipheriv('aes-128-gcm', cek, nonce);
  const body = Buffer.concat([cipher.update(Buffer.concat([Buffer.from(payload), Buffer.from([2])])), cipher.final(), cipher.getAuthTag()]);
  const header = Buffer.alloc(21);
  salt.copy(header, 0);
  header.writeUInt32BE(4096, 16);
  header[20] = asPublic.length;
  return Buffer.concat([header, asPublic, body]);
}

export function vapidHeader(endpoint, keys, now = Date.now()) {
  const audience = new URL(endpoint).origin;
  const unsigned = b64u(JSON.stringify({ typ: 'JWT', alg: 'ES256' })) + '.' +
    b64u(JSON.stringify({ aud: audience, exp: Math.floor(now / 1000) + 12 * 3600, sub: 'https://github.com/gongahkia/bag-of-noids' }));
  const signature = sign('sha256', Buffer.from(unsigned), { key: keys.privateKey, dsaEncoding: 'ieee-p1363' });
  return `vapid t=${unsigned}.${b64u(signature)}, k=${keys.publicKey}`;
}

// Where tapping a notification goes: the page with a #noids-notice address
// (the format laptop notifications use), naming the review, update or chat.
export function noticeURL(notice, profile) {
  const kinds = ['review', 'update', 'chat'];
  if (!notice || !kinds.includes(notice.kind) || typeof profile !== 'string') return '/';
  const values = new URLSearchParams({ 'noids-notice': notice.kind, profile });
  if (typeof notice.id === 'string') values.set('id', notice.id);
  if (typeof notice.chat === 'string') values.set('chat', notice.chat);
  return '/#' + values;
}

// Sends one notification. Resolves to 'sent', 'gone' (the subscription has
// expired and should be forgotten) or 'failed'.
export async function sendPush(subscription, message, keys, { fetcher = fetch } = {}) {
  if (!validSubscription(subscription)) return 'gone';
  const payload = JSON.stringify({ title: String(message.title).slice(0, 120), body: String(message.body).slice(0, 300), tag: message.tag,
    url: typeof message.url === 'string' && (message.url.startsWith('/#noids-notice=') || message.url === '/#noids-followups') ? message.url : '/', ...(message.action ? { action: message.action } : {}) });
  try {
    const response = await fetcher(subscription.endpoint, { method: 'POST', redirect: 'error', signal: AbortSignal.timeout(10000), headers: {
      'Content-Encoding': 'aes128gcm', 'Content-Type': 'application/octet-stream', TTL: '86400', Urgency: 'high',
      Authorization: vapidHeader(subscription.endpoint, keys) }, body: encrypt(subscription, payload) });
    if (response.status === 404 || response.status === 410) return 'gone';
    return response.ok ? 'sent' : 'failed';
  } catch { return 'failed'; }
}
