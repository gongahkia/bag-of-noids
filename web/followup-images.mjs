// Pictures for follow-up cards (Go `inbox.ImageRef`, `OverviewItem.Image`).
// A follow-up may name a logo from the app's own brand catalog
// ("brand:nvidia") or an https picture a scheduled check found. The page
// never loads such an address itself: this server fetches it once, with no
// cookies, referrer or redirects, only from public addresses, and keeps it
// only when it is a PNG, JPEG, GIF or WebP of at most 512 KB. The page then
// loads the kept copy from this server (/api/followup-image/<sha256>). When
// any of that fails the card simply shows no picture.
import { createHash } from 'node:crypto';
import { lookup as dnsLookup } from 'node:dns';
import { mkdir, readFile, rename, writeFile } from 'node:fs/promises';
import { request as httpsRequest } from 'node:https';
import { isIP, BlockList } from 'node:net';
import { join } from 'node:path';

export const MAX_IMAGE_BYTES = 512 * 1024;
const TIMEOUT = 8000, RETRY_AFTER = 6 * 60 * 60 * 1000;
const NAME = /^[0-9a-f]{64}$/;

// Addresses a picture may never come from: this computer, its networks and
// other special ranges, so an address in a result cannot reach local services.
const blocked = new BlockList();
for (const [address, prefix] of [['0.0.0.0', 8], ['10.0.0.0', 8], ['100.64.0.0', 10], ['127.0.0.0', 8], ['169.254.0.0', 16], ['172.16.0.0', 12], ['192.0.0.0', 24],
  ['192.0.2.0', 24], ['192.88.99.0', 24], ['192.168.0.0', 16], ['198.18.0.0', 15], ['198.51.100.0', 24], ['203.0.113.0', 24], ['224.0.0.0', 4], ['240.0.0.0', 4]]) blocked.addSubnet(address, prefix, 'ipv4');
for (const [address, prefix] of [['::', 128], ['::1', 128], ['64:ff9b::', 96], ['100::', 64], ['2001::', 32], ['2001:db8::', 32], ['fc00::', 7], ['fe80::', 10], ['ff00::', 8]]) blocked.addSubnet(address, prefix, 'ipv6');
export function publicAddress(address) {
  // IPv4 written as IPv6 (::ffff:127.0.0.1) is judged as the IPv4 address.
  const mapped = /^::ffff:(\d+\.\d+\.\d+\.\d+)$/i.exec(address)?.[1];
  if (mapped) return publicAddress(mapped);
  if (/^::ffff:/i.test(address)) return false;
  const family = isIP(address);
  return family !== 0 && !blocked.check(address, family === 4 ? 'ipv4' : 'ipv6');
}

// The picture's type from its first bytes; the server's own claim is not enough.
export function imageType(data) {
  if (data.length >= 8 && data.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]))) return 'image/png';
  if (data.length >= 3 && data[0] === 0xff && data[1] === 0xd8 && data[2] === 0xff) return 'image/jpeg';
  if (data.length >= 6 && /^GIF8[79]a$/.test(data.subarray(0, 6).toString('latin1'))) return 'image/gif';
  if (data.length >= 12 && data.subarray(0, 4).toString('latin1') === 'RIFF' && data.subarray(8, 12).toString('latin1') === 'WEBP') return 'image/webp';
  return '';
}

// Only https on the usual port, without credentials, as Go's ImageRef keeps them.
export function remoteAddress(reference) {
  if (typeof reference !== 'string' || reference.length > 512) return;
  let url;
  try { url = new URL(reference); } catch { return; }
  if (url.protocol !== 'https:' || url.username || url.password || url.hash || (url.port && url.port !== '443')) return;
  if (isIP(url.hostname.replace(/^\[|\]$/g, '')) && !publicAddress(url.hostname.replace(/^\[|\]$/g, ''))) return;
  return url;
}

// Resolves the name, refusing it if any address is not public, and connects
// to the address it checked (no second lookup in between).
function safeLookup(lookup) {
  return (hostname, options, callback) => {
    lookup(hostname, { all: true, verbatim: true }, (error, addresses) => {
      if (error) return callback(error);
      if (!addresses.length || addresses.some(entry => !publicAddress(entry.address))) return callback(Object.assign(new Error('That picture is not on a public address.'), { code: 'ENoidsADDRESS' }));
      if (options?.all) return callback(null, addresses);
      callback(null, addresses[0].address, addresses[0].family);
    });
  };
}

function download(url, { lookup, request }) {
  return new Promise((resolve, reject) => {
    const outgoing = request(url, { method: 'GET', lookup: safeLookup(lookup), timeout: TIMEOUT, maxHeaderSize: 16384,
      headers: { accept: 'image/png,image/jpeg,image/gif,image/webp', 'user-agent': 'BagOfNoids-image/1', 'accept-encoding': 'identity' } }, response => {
      const length = Number(response.headers['content-length']);
      const type = String(response.headers['content-type'] || '').split(';')[0].trim().toLowerCase();
      if (response.statusCode !== 200 || !['image/png', 'image/jpeg', 'image/gif', 'image/webp'].includes(type) || length > MAX_IMAGE_BYTES) {
        response.resume(); return reject(new Error('That address did not return a small picture.'));
      }
      const chunks = []; let size = 0;
      response.on('data', chunk => { size += chunk.length; if (size > MAX_IMAGE_BYTES) { outgoing.destroy(new Error('That picture is too large.')); return; } chunks.push(chunk); });
      response.on('end', () => resolve(Buffer.concat(chunks)));
      response.on('error', reject);
    });
    const deadline = setTimeout(() => outgoing.destroy(new Error('That picture took too long.')), TIMEOUT * 2); deadline.unref?.();
    outgoing.on('timeout', () => outgoing.destroy(new Error('That picture took too long.')));
    outgoing.on('close', () => clearTimeout(deadline));
    outgoing.on('error', reject);
    outgoing.end();
  });
}

export function followupImages({ dir, brands = [], lookup = dnsLookup, request = httpsRequest, now = () => Date.now() } = {}) {
  const files = new Map(brands.map(brand => [brand.id, brand.file]));
  const failed = new Map(), pending = new Map();
  const name = url => createHash('sha256').update(url).digest('hex');
  const kept = async key => { try { const data = await readFile(join(dir, key)); return imageType(data) ? data : undefined; } catch {} };
  const fetchOnce = async (url, key) => {
    const data = await download(url, { lookup, request });
    if (!imageType(data)) throw new Error('That address did not return a picture.');
    await mkdir(dir, { recursive: true, mode: 0o700 });
    const temporary = join(dir, key + '.' + process.pid + '.tmp');
    await writeFile(temporary, data, { mode: 0o600 });
    await rename(temporary, join(dir, key));
  };
  return {
    // The same-origin address of a follow-up's picture, or undefined.
    async resolve(reference) {
      if (typeof reference !== 'string') return;
      if (reference.startsWith('brand:')) { const file = files.get(reference.slice(6)); return file ? '/brands/' + file : undefined; }
      const url = remoteAddress(reference);
      if (!url || !dir) return;
      const key = name(url.href), src = '/api/followup-image/' + key;
      if (await kept(key)) return src;
      if (now() - (failed.get(key) ?? -Infinity) < RETRY_AFTER) return;
      if (!pending.has(key)) pending.set(key, fetchOnce(url, key).then(() => true, () => { failed.set(key, now()); return false; }).finally(() => pending.delete(key)));
      return await pending.get(key) ? src : undefined;
    },
    // A kept picture by its name, for GET /api/followup-image/<name>.
    async read(key) {
      if (!dir || !NAME.test(key)) return;
      const data = await kept(key);
      return data && { data, type: imageType(data) };
    },
  };
}
