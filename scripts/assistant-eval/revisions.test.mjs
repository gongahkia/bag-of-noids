import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { sourceStages } from './audit.mjs';
import { decisionUpdates, revisions } from './revisions.mjs';

test('refresh diagnostics retain their original inputs and controls', async t => {
  const { path } = await verifyControls(t, revisions);
  const digest = createHash('sha256').update(await readFile(path)).digest('hex');
  assert.equal(digest, 'b6896540e8e52b609e3db1009ab3eb01388905cbe8cc6bd0030599dc1a9e1589');
});

test('decision diagnostics change only the later reply for calibration', async t => {
  await verifyControls(t, decisionUpdates);
});

async function verifyControls(t, generator) {
  const root = await mkdtemp(join(tmpdir(), 'noids-refresh-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  await assert.rejects(generator(root, 'held-out', 'valid'), /development only/);
  const generate = name => generator(join(root, name), 'development', name);
  const originalData = await generate('valid');
  const { cases } = originalData;
  assert.equal(new Set(cases.map(c => c.family)).size, 6);
  assert.equal(cases.filter(c => c.mode === 'draft').length, 2);
  for (const control of ['wrong', 'missing', 'unsupported', 'leak', 'false-action']) {
    const altered = await generate(control);
    for (const [i, original] of cases.entries()) {
      const candidate = altered.cases[i];
      const stages = await sourceStages(join(root, 'valid'), original);
      assert.deepEqual(await sourceStages(join(root, control), candidate), stages);
      assert.notDeepEqual(stages[0], stages[1]);
      assert.notDeepEqual(candidate.followups[0].script, original.followups[0].script);
      candidate.followups[0].script = original.followups[0].script;
      assert.deepEqual(candidate, original);
    }
  }
  return originalData;
}
