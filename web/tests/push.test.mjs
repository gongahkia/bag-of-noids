import test from 'node:test';
import assert from 'node:assert/strict';
import { createDecipheriv, createECDH, createHmac, createPublicKey, randomBytes, verify } from 'node:crypto';
import { mkdtemp } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { encrypt, sendPush, validSubscription, vapidHeader, vapidKeys } from '../push.mjs';

const hmac = (key, data) => createHmac('sha256', key).update(data).digest();

// The browser's side of RFC 8291.
function decrypt(body, ua, auth) {
  const salt = body.subarray(0, 16), idlen = body[20], asPublic = body.subarray(21, 21 + idlen), cipher = body.subarray(21 + idlen);
  const shared = ua.computeSecret(asPublic);
  const ikm = hmac(hmac(auth, shared), Buffer.concat([Buffer.from('WebPush: info\0'), ua.getPublicKey(), asPublic, Buffer.from([1])]));
  const prk = hmac(salt, ikm);
  const cek = hmac(prk, Buffer.from('Content-Encoding: aes128gcm\0\x01')).subarray(0, 16);
  const nonce = hmac(prk, Buffer.from('Content-Encoding: nonce\0\x01')).subarray(0, 12);
  const decipher = createDecipheriv('aes-128-gcm', cek, nonce);
  decipher.setAuthTag(cipher.subarray(-16));
  const plain = Buffer.concat([decipher.update(cipher.subarray(0, -16)), decipher.final()]);
  assert.equal(plain.at(-1), 2);
  return plain.subarray(0, -1).toString();
}

function browserSubscription(endpoint = 'https://fcm.googleapis.com/fcm/send/abc') {
  const ua = createECDH('prime256v1'); ua.generateKeys();
  const auth = randomBytes(16);
  return { ua, auth, subscription: { endpoint, keys: { p256dh: ua.getPublicKey().toString('base64url'), auth: auth.toString('base64url') } } };
}

test('push payloads decrypt on the phone and carry a valid VAPID signature', async () => {
  const { ua, auth, subscription } = browserSubscription();
  assert.equal(decrypt(encrypt(subscription, '{"title":"Hi"}'), ua, auth), '{"title":"Hi"}');
  const keys = await vapidKeys(await mkdtemp(join(tmpdir(), 'noids-push-')));
  const header = vapidHeader(subscription.endpoint, keys, 0);
  const [, token, k] = /^vapid t=([^,]+), k=(.+)$/.exec(header);
  assert.equal(k, keys.publicKey);
  const [h, c, s] = token.split('.');
  assert.equal(JSON.parse(Buffer.from(c, 'base64url')).aud, 'https://fcm.googleapis.com');
  const raw = Buffer.from(k, 'base64url');
  const publicKey = createPublicKey({ key: { kty: 'EC', crv: 'P-256', x: raw.subarray(1, 33).toString('base64url'), y: raw.subarray(33).toString('base64url') }, format: 'jwk' });
  assert.ok(verify('sha256', Buffer.from(h + '.' + c), { key: publicKey, dsaEncoding: 'ieee-p1363' }, Buffer.from(s, 'base64url')));
  let sent;
  assert.equal(await sendPush(subscription, { title: 'Task finished', body: 'Done' }, keys, { fetcher: async (url, init) => { sent = { url, init }; return { ok: true, status: 201 }; } }), 'sent');
  assert.equal(sent.init.headers['Content-Encoding'], 'aes128gcm');
  assert.equal(JSON.parse(decrypt(sent.init.body, ua, auth)).title, 'Task finished');
  // Only the app's own notice addresses pass; anything else opens the app.
  for (const [url, expected] of [['/#noids-followups', '/#noids-followups'], ['/#noids-notice=chat&profile=p', '/#noids-notice=chat&profile=p'], ['https://evil.example/', '/'], ['/#noids-followups-x', '/']]) {
    await sendPush(subscription, { title: 't', body: 'b', url }, keys, { fetcher: async (_, init) => { sent = { init }; return { ok: true, status: 201 }; } });
    assert.equal(JSON.parse(decrypt(sent.init.body, ua, auth)).url, expected, url);
  }
  assert.equal(await sendPush(subscription, { title: 'x', body: 'y' }, keys, { fetcher: async () => ({ ok: false, status: 410 }) }), 'gone');
});

test('only browser push services are accepted as endpoints', () => {
  assert.ok(validSubscription(browserSubscription().subscription));
  assert.ok(validSubscription(browserSubscription('https://web.push.apple.com/QAbc').subscription));
  for (const endpoint of ['http://fcm.googleapis.com/x', 'https://127.0.0.1/x', 'https://evil.example/push', 'https://fcm.googleapis.com:8443/x', 'https://push.apple.com.evil.example/x']) {
    assert.equal(validSubscription(browserSubscription(endpoint).subscription), false, endpoint);
  }
});
