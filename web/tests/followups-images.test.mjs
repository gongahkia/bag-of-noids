// Pictures on follow-up cards: catalog logos, and https pictures this
// server fetches and checks itself (followup-images.mjs). No real network:
// the lookup and request are stand-ins.
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { mkdtemp, readdir, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { PassThrough } from 'node:stream';
import test from 'node:test';
import brandCatalog from '../../internal/branding/catalog.json' with { type: 'json' };
import { followupImages, imageType, publicAddress, remoteAddress, MAX_IMAGE_BYTES } from '../followup-images.mjs';
import { followupItems, followups } from '../followups.mjs';

const PNG = Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), Buffer.alloc(64, 1)]);

// A stand-in for https.request: answers with the given status, headers and body
// after running the lookup it was handed, as Node does before connecting.
function fakeRequest({ status = 200, type = 'image/png', body = PNG, seen = [] } = {}) {
  return (url, options, respond) => {
    const outgoing = new EventEmitter();
    outgoing.destroy = error => { outgoing.destroyed = true; outgoing.emit('error', error); outgoing.emit('close'); };
    outgoing.end = () => {
      seen.push({ url: String(url), headers: options.headers });
      options.lookup(url.hostname, {}, error => {
        if (error) return outgoing.destroy(error);
        const response = new PassThrough();
        Object.assign(response, { statusCode: status, headers: { 'content-type': type } });
        respond(response);
        response.end(body);
        outgoing.emit('close');
      });
    };
    return outgoing;
  };
}
const publicLookup = (host, options, callback) => callback(null, [{ address: '93.184.216.34', family: 4 }]);

test('only public https addresses on the usual port are fetched', () => {
  assert.ok(remoteAddress('https://example.com/logo.png'));
  for (const bad of ['http://example.com/a.png', 'https://u:p@example.com/a.png', 'https://example.com:8443/a.png', 'https://127.0.0.1/a.png',
    'https://[::1]/a.png', 'https://10.1.2.3/a.png', 'https://169.254.169.254/latest', 'javascript:alert(1)', 'brand:nvidia', 42]) {
    assert.equal(remoteAddress(bad), undefined, String(bad));
  }
  assert.equal(publicAddress('93.184.216.34'), true);
  for (const address of ['127.0.0.1', '10.0.0.1', '192.168.1.1', '172.20.0.1', '100.64.0.1', '::1', 'fd00::1', 'fe80::1', '::ffff:127.0.0.1']) {
    assert.equal(publicAddress(address), false, address);
  }
  assert.equal(imageType(PNG), 'image/png');
  assert.equal(imageType(Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"/>')), '');
});

test('a catalog logo is served from this app; a fetched picture is kept and served from here', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'noids-followup-images-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const seen = [];
  const images = followupImages({ dir, brands: brandCatalog, lookup: publicLookup, request: fakeRequest({ seen }) });
  assert.equal(await images.resolve('brand:nvidia'), '/brands/nvidia-color.png');
  assert.equal(await images.resolve('brand:nope'), undefined);
  const src = await images.resolve('https://example.com/logo.png');
  assert.match(src, /^\/api\/followup-image\/[0-9a-f]{64}$/);
  assert.equal(seen.length, 1);
  assert.equal(seen[0].headers.cookie, undefined);
  assert.equal(seen[0].headers.referer, undefined);
  // Kept: asked again, it is not fetched again.
  assert.equal(await images.resolve('https://example.com/logo.png'), src);
  assert.equal(seen.length, 1);
  const kept = await images.read(src.split('/').pop());
  assert.equal(kept.type, 'image/png');
  assert.deepEqual(kept.data, PNG);
  assert.equal(await images.read('../../etc/passwd'), undefined);
  assert.deepEqual((await readdir(dir)).length, 1);
});

test('private addresses, wrong types, SVG, large or failing pictures leave the card without one', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'noids-followup-images-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const privateLookup = (host, options, callback) => callback(null, [{ address: '93.184.216.34', family: 4 }, { address: '127.0.0.1', family: 4 }]);
  const cases = [
    [privateLookup, fakeRequest()],
    [publicLookup, fakeRequest({ type: 'text/html', body: Buffer.from('<html>') })],
    [publicLookup, fakeRequest({ type: 'image/svg+xml', body: Buffer.from('<svg/>') })],
    [publicLookup, fakeRequest({ body: Buffer.from('not really a png') })],
    [publicLookup, fakeRequest({ body: Buffer.concat([PNG, Buffer.alloc(MAX_IMAGE_BYTES)]) })],
    [publicLookup, fakeRequest({ status: 302 })],
  ];
  for (const [index, [lookup, request]] of cases.entries()) {
    const images = followupImages({ dir, brands: brandCatalog, lookup, request });
    assert.equal(await images.resolve('https://example.com/' + index + '.png'), undefined, 'case ' + index);
  }
  assert.deepEqual((await readdir(dir)).filter(name => !name.endsWith('.tmp')), []);
  // A failed address is not tried again straight away.
  let tries = 0;
  const images = followupImages({ dir, lookup: publicLookup, request: (...args) => { tries++; return fakeRequest({ status: 404 })(...args); } });
  await images.resolve('https://example.com/missing.png');
  await images.resolve('https://example.com/missing.png');
  assert.equal(tries, 1);
});

test('follow-ups carry a same-origin picture, or none, never the reference itself', async () => {
  const overview = { sections: [{ id: 'needs', items: [
    { id: 'inbox-1', kind: 'inbox', title: 'Check NVIDIA stock next week', detail: 'Unread · **up 3%**', image: 'brand:nvidia' },
    { id: 'inbox-2', kind: 'inbox', title: 'Coffee restock', detail: 'Back', image: 'https://example.com/beans.png' },
    { id: 'inbox-3', kind: 'inbox', title: 'Plain', detail: 'Nothing', image: 'https://example.com/broken.png' },
    { id: 'inbox-4', kind: 'inbox', title: 'Odd', detail: 'x', image: { src: 'https://evil.example/' } },
  ] }] };
  assert.equal(followupItems(overview)[0].image, 'brand:nvidia');
  assert.equal(followupItems(overview)[3].image, undefined);
  const images = { resolve: async reference => reference === 'brand:nvidia' ? '/brands/nvidia-color.png' : reference.endsWith('beans.png') ? '/api/followup-image/' + 'a'.repeat(64) : undefined };
  const raised = followups({ read: async () => overview, images });
  await raised.refresh(true);
  const shown = raised.current().items;
  assert.deepEqual(shown.map(item => item.image), ['/brands/nvidia-color.png', '/api/followup-image/' + 'a'.repeat(64), undefined, undefined]);
  assert.ok(!JSON.stringify(shown).includes('example.com'));
  // Without a resolver, items simply have no picture.
  const plain = followups({ read: async () => overview });
  await plain.refresh(true);
  assert.ok(plain.current().items.every(item => !('image' in item)));
});
