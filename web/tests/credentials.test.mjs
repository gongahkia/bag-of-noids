// Secure Store with synthetic sign-ins in a private test folder. Never the
// Keychain, never a real account.
import assert from 'node:assert/strict';
import test from 'node:test';
import { mkdtemp, readdir, readFile, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { credentialStore, hostMatches, maskUsername, siteName } from '../credentials.mjs';

const password = 'Synthetic-Pass-7Qx!';

async function store(t) {
  const root = await mkdtemp(join(tmpdir(), 'noids-credentials-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  return { root, store: credentialStore({ NOIDS_TEST_SECRETS_DIR: root }) };
}

test('a site is saved by its name and matches only itself and its subdomains', () => {
  assert.equal(siteName('https://www.Shop.Example.test/login?next=1'), 'shop.example.test');
  assert.equal(siteName('shop.example.test'), 'shop.example.test');
  assert.equal(siteName('exаmple.test'), 'xn--exmple-4nf.test'); // Cyrillic "а" stays distinct
  for (const bad of ['', 'localhost', '127.0.0.1', 'https://user:pw@shop.example.test', 'ftp://shop.example.test', 'shop.example.test:8443']) {
    assert.throws(() => siteName(bad), /Enter the site/, bad);
  }
  assert.ok(hostMatches('shop.example.test', 'shop.example.test'));
  assert.ok(hostMatches('accounts.shop.example.test', 'shop.example.test'));
  for (const lookalike of ['shop.example.test.evil.test', 'myshop.example.test', 'xn--shp-example-test.test', 'example.test']) {
    assert.ok(!hostMatches(lookalike, 'shop.example.test'), lookalike);
  }
});

test('usernames are masked the way the list shows them', () => {
  assert.equal(maskUsername('gabriel10@gmail.com'), 'g***10@g***.com');
  assert.equal(maskUsername('gong@gmail.com'), 'g***ng@g***.com');
  assert.equal(maskUsername('fixture-user'), 'f***er');
  assert.equal(maskUsername('ab'), 'a***');
  assert.equal(maskUsername(''), '');
});

test('sign-ins can be added, listed masked, edited and removed without the password coming back', async t => {
  const { root, store: saved } = await store(t);
  const added = await saved.add({ site: 'https://shop.example.test/login', username: 'casey.fixture@example.test', password });
  assert.deepEqual(added, { id: added.id, site: 'shop.example.test', username: 'c***re@e***.test' });
  await assert.rejects(saved.add({ site: 'shop.example.test', username: 'other', password }), /already saved/);
  await assert.rejects(saved.add({ site: 'other.example.test', username: 'x', password: 'two\nlines' }), /one line/);

  const listed = await saved.list();
  assert.deepEqual(listed.credentials, [{ id: added.id, site: 'shop.example.test', username: 'c***re@e***.test' }]);
  assert.deepEqual(await saved.details(added.id), { id: added.id, site: 'shop.example.test', username: 'casey.fixture@example.test' });
  for (const reply of [added, listed, await saved.details(added.id)]) assert.doesNotMatch(JSON.stringify(reply), /Synthetic-Pass/);

  // Only the password item holds the password; the index holds names only.
  const files = await readdir(join(root, 'passwords'));
  assert.deepEqual(files.sort(), ['index', 'pw-' + added.id]);
  assert.doesNotMatch(await readFile(join(root, 'passwords', 'index'), 'utf8'), /Synthetic-Pass/);

  // An edit without a password keeps the saved one.
  await saved.update(added.id, { site: 'shop.example.test', username: 'casey2@example.test', password: '' });
  assert.equal((await saved.signInFor('https://shop.example.test')).password, password);
  await saved.update(added.id, { site: 'shop.example.test', username: 'casey2@example.test', password: 'Changed-Pass-2' });
  assert.deepEqual(await saved.signInFor('https://accounts.shop.example.test'), { site: 'shop.example.test', username: 'casey2@example.test', password: 'Changed-Pass-2' });

  // Fresh store, same folder: the index is read back from the vault.
  const reopened = credentialStore({ NOIDS_TEST_SECRETS_DIR: root });
  assert.equal(reopened.accountFor('https://shop.example.test'), undefined);
  await reopened.load();
  assert.deepEqual(reopened.accountFor('https://shop.example.test'), { site: 'shop.example.test', username: 'c***y2@e***.test' });

  await saved.remove(added.id);
  assert.deepEqual((await saved.list()).credentials, []);
  assert.deepEqual(await readdir(join(root, 'passwords')), ['index']);
  await assert.rejects(saved.details(added.id), /removed/);
});

test('a sign-in is offered only over HTTPS on the saved site, preferring the closest saved name', async t => {
  const { store: saved } = await store(t);
  await saved.add({ site: 'example.test', username: 'parent', password: 'Parent-Pass-1' });
  await saved.add({ site: 'seller.example.test', username: 'seller', password: 'Seller-Pass-1' });
  assert.equal((await saved.signInFor('https://example.test')).username, 'parent');
  assert.equal((await saved.signInFor('https://www.example.test')).username, 'parent');
  assert.equal((await saved.signInFor('https://seller.example.test')).username, 'seller');
  assert.equal((await saved.signInFor('https://eu.seller.example.test')).username, 'seller');
  for (const origin of ['http://example.test', 'https://example.test.evil.test', 'https://notexample.test', 'https://user:pw@example.test', 'not a url']) {
    assert.equal(await saved.signInFor(origin), null, origin);
    assert.equal(saved.accountFor(origin), undefined, origin);
  }
});
