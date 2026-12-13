import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { sourceStages } from './audit.mjs';
import { revisions } from './revisions.mjs';

test('refresh diagnostics stay separate, with only the later reply changed for calibration', async t => {
  const root = await mkdtemp(join(tmpdir(), 'hcb-refresh-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  await assert.rejects(revisions(root, 'held-out', 'valid'), /development only/);
  const generate = name => revisions(join(root, name), 'development', name);
  const { cases } = await generate('valid');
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
});
