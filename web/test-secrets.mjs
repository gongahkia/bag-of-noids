// Where a test keeps its secrets, or undefined in the real app. Under
// `node --test` it is never undefined, so a test that forgets to name a folder
// gets an empty one of its own instead of the person's Keychain.
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

let standIn;
export function testSecrets(env = process.env) {
  if (env.NOIDS_TEST_SECRETS_DIR) return env.NOIDS_TEST_SECRETS_DIR;
  if (process.env.NODE_TEST_CONTEXT) return standIn ||= mkdtempSync(join(tmpdir(), 'noids-test-secrets-'));
}
