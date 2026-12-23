// Sharing into the draft from an Apple Shortcut on a paired phone, with a
// per-device share key. Synthetic profile and phone only.
import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { phoneAccess } from '../phone.mjs';

test('a share key is stored only as a hash, replaced by a new one, and stops with its device', async () => {
  const userData = await mkdtemp(join(tmpdir(), 'hcb-share-'));
  try {
    const phone = phoneAccess(userData);
    await phone.setEnabled(true);
    const { pairing } = await phone.startPairing();
    await phone.pair(pairing.code, 'Test phone', 'https://laptop.example.ts.net');
    const [device] = (await phone.status()).devices;
    assert.equal(device.sharing, false);
    const key = await phone.newShareKey(device.id);
    assert.match(key, /^hcbs_[A-Za-z0-9_-]{43}$/);
    assert.equal((await readFile(join(userData, 'phone-access.json'), 'utf8')).includes(key), false, 'only the hash is saved');
    assert.equal((await phone.authorizeShare('Bearer ' + key)).id, device.id);
    for (const header of [key, 'Bearer ' + key + 'x', 'Bearer hcbs_' + 'a'.repeat(43), 'Basic ' + key, '', undefined]) {
      assert.equal(await phone.authorizeShare(header), undefined, String(header));
    }
    assert.equal(await phone.authorize('noids_phone=' + key), undefined, 'the share key is not a sign-in');
    const status = await phone.status();
    assert.equal(status.devices[0].sharing, true);
    assert.ok(status.devices[0].shared);
    assert.equal(JSON.stringify(status).includes(key), false);
    const second = await phone.newShareKey(device.id);
    assert.equal(await phone.authorizeShare('Bearer ' + key), undefined, 'a new key replaces the old');
    assert.ok(await phone.authorizeShare('Bearer ' + second));
    await phone.setEnabled(false);
    assert.equal(await phone.authorizeShare('Bearer ' + second), undefined, 'not while phone access is off');
    await phone.setEnabled(true);
    await phone.stopSharing(device.id);
    assert.equal(await phone.authorizeShare('Bearer ' + second), undefined);
    const third = await phone.newShareKey(device.id);
    await phone.remove(device.id);
    assert.equal(await phone.authorizeShare('Bearer ' + third), undefined);
  } finally { await rm(userData, { recursive: true, force: true }); }
});

async function events(url) {
  const abort = new AbortController(), response = await fetch(url + '/api/events', { signal: abort.signal });
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = '';
  return { close: () => abort.abort(), async until(predicate) {
    const timer = setTimeout(() => abort.abort(), 15000);
    try {
      for (;;) {
        const end = buffer.indexOf('\n\n');
        if (end >= 0) {
          const block = buffer.slice(0, end); buffer = buffer.slice(end + 2);
          const name = /^event: (.+)$/m.exec(block)?.[1] || 'message', data = /^data: (.*)$/m.exec(block)?.[1];
          if (data !== undefined) { const value = JSON.parse(data); if (predicate(value, name)) return value; }
        } else { const part = await reader.read(); if (part.done) throw Error('Stream closed'); buffer += part.value; }
      }
    } finally { clearTimeout(timer); }
  } };
}

test('a Shortcut adds text, a link or a photo to the open draft, and its key opens nothing else', { timeout: 90000 }, async () => {
  const { fixture } = await import('./fixture.mjs');
  const app = await fixture({ chatCount: 1 });
  let live;
  try {
    const local = body => fetch(app.url + '/api/action', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: app.url }, body: JSON.stringify({ op: 'phone-access', ...body }) }).then(async r => ({ status: r.status, value: await r.json() }));
    const action = body => fetch(app.url + '/api/action', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: app.url }, body: JSON.stringify(body) }).then(r => r.json());
    await local({ action: 'on' });
    const phoneUrl = app.phoneUrl;
    const { value: { pairing } } = await local({ action: 'pair' });
    const paired = await fetch(phoneUrl + '/api/pair', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: phoneUrl }, body: JSON.stringify({ code: pairing.code, name: 'Test phone' }) });
    const cookie = paired.headers.get('set-cookie').split(';')[0];
    const { value: { devices: [device] } } = await local({ action: 'status' });
    const share = (body, type = 'application/json', key, query = '') => fetch(phoneUrl + '/api/share' + query, { method: 'POST',
      headers: { 'Content-Type': type, ...(key ? { Authorization: 'Bearer ' + key } : {}) }, body: typeof body === 'string' || body instanceof Uint8Array ? body : JSON.stringify(body) });

    assert.equal((await share({ text: 'hi' })).status, 401, 'no key');
    assert.equal((await fetch(phoneUrl + '/api/share', { method: 'POST', headers: { 'Content-Type': 'application/json', Cookie: cookie, Origin: phoneUrl }, body: '{"text":"hi"}' })).status, 401, 'the phone cookie is not a share key');
    assert.equal((await local({ action: 'share-key' })).status, 400);
    const made = await local({ action: 'share-key', id: device.id });
    assert.equal(made.status, 200);
    const key = made.value.share_key;
    assert.match(key, /^hcbs_/);
    assert.equal(made.value.share_device, device.id);
    assert.equal(JSON.stringify((await local({ action: 'status' })).value).includes(key), false, 'shown once');
    // The key opens nothing but sharing, on either listener.
    for (const path of ['/', '/api/events', '/api/action']) {
      const response = await fetch(phoneUrl + path, { method: path === '/api/action' ? 'POST' : 'GET', redirect: 'manual', headers: { Authorization: 'Bearer ' + key, 'Content-Type': 'application/json', Origin: phoneUrl }, body: path === '/api/action' ? '{"op":"review-queue"}' : undefined });
      assert.ok([303, 401].includes(response.status), path + ' ' + response.status);
    }
    const onLaptop = (await fetch(app.url + '/api/share', { method: 'POST', headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + key }, body: '{"text":"x"}' })).status;
    assert.ok([403, 404].includes(onLaptop), 'not on the laptop listener: ' + onLaptop);

    live = await events(app.url);
    const { context } = await live.until(value => value.context);
    await action({ op: 'save', context, text: 'Already typed' });
    const sent = await share({ text: '  Read this later  ', url: 'https://example.com/article' }, 'application/json', key);
    assert.equal(sent.status, 200);
    const reply = await sent.json();
    assert.equal(reply.added, 'text');
    assert.equal(typeof reply.chat, 'string');
    const captured = await live.until((value, name) => name === 'capture');
    assert.deepEqual(captured, { context, text: 'Read this later\nhttps://example.com/article' });
    assert.equal((await action({ op: 'draft', context })).text, 'Already typed\n\nRead this later\nhttps://example.com/article');
    assert.equal((await share('A plain note', 'text/plain; charset=utf-8', key)).status, 200);
    assert.match((await action({ op: 'draft', context })).text, /article\n\nA plain note$/);
    assert.equal((await share({ url: 'javascript:alert(1)' }, 'application/json', key)).status, 400);
    assert.equal((await share({ text: '   ' }, 'application/json', key)).status, 400);
    assert.equal((await share('<x/>', 'application/xml-ish thing', key)).status, 415);

    const png = Uint8Array.from(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64'));
    const photo = await share(png, 'image/png', key, '?name=' + encodeURIComponent('Receipt.png'));
    assert.equal(photo.status, 200, await photo.clone().text());
    assert.equal((await photo.json()).added, 'file');
    const uploads = (await action({ op: 'draft', context })).uploads;
    assert.equal(uploads.length, 1);
    assert.equal(uploads[0].name, 'Receipt.png');

    assert.equal((await local({ action: 'stop-sharing', id: device.id })).status, 200);
    assert.equal((await share({ text: 'late' }, 'application/json', key)).status, 401);
    assert.equal((await local({ action: 'status' })).value.devices[0].sharing, false);
  } finally { live?.close(); await app.close(); }
});
