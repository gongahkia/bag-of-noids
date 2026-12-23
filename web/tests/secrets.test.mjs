import assert from 'node:assert/strict';
import test from 'node:test';
import { mkdtemp, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { secretStore } from '../secrets.mjs';

test('secrets in tests go to a private folder, never the Keychain', async t => {
  const root = await mkdtemp(join(tmpdir(), 'noids-secrets-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  const store = secretStore({ NOIDS_TEST_SECRETS_DIR: root });
  assert.equal(await store.get('elevenlabs'), null);
  await store.set('elevenlabs', '  synthetic-key  ');
  assert.equal(await store.get('elevenlabs'), 'synthetic-key');
  await assert.rejects(store.set('elevenlabs', 'two\nlines'), /one line/);
  await assert.rejects(store.set('../escape', 'x'), /secret name/);
  await store.remove('elevenlabs');
  assert.equal(await store.get('elevenlabs'), null);
});
