import assert from 'node:assert/strict';
import test from 'node:test';
import { compare } from './compare.mjs';

function batch() {
  const results = [];
  for (const family of ['a', 'b', 'c', 'd', 'e', 'f', 'g']) {
    for (const budget of [3, 12]) {
      for (let i = 1; i <= 3; i++) {
        results.push({
          family, budget, label: [family, budget, i].join('-'), id: family, source: 'hash', inputs: ['evidence', 'contract'],
          passed: i !== 2 || family !== 'd', category: 'budget', unknown: 0, ms: i * 100, tokens: 50,
          metrics: { model_requests: 2, retries: 0, interventions: 0, tool_failures: 0 },
        });
      }
    }
  }
  return { split: 'held-out', model: 'same', effort: 'medium', results };
}

test('matched trials include failures in costs and separate first from consistent success', () => {
  const changed = batch();
  changed.results.reverse();
  changed.results[0].tokens = null;
  changed.results[0].unknown = 1;
  const { before, after } = compare(batch(), changed).results[12];
  assert.equal(before.first, 7);
  assert.equal(before.consistent, 6);
  assert.equal(before.successes, 20);
  assert.equal(before.tokensPerSuccess, 53);
  assert.equal(before.requests, 42);
  assert.equal(before.p50Ms, 200);
  assert.equal(after.unmetered, 1);
  assert.equal(after.tokensPerSuccess, null);
  assert.deepEqual(before.patterns, after.patterns);
});

test('incomplete, duplicated and mismatched evidence are not paired', () => {
  for (const edit of [
    b => b.results.pop(), b => b.results.push(b.results[0]), b => b.results[0].inputs.push('changed'),
    b => { b.model = 'different'; }, b => { b.results[1].source = 'other'; },
  ]) {
    const changed = batch();
    edit(changed);
    assert.throws(() => compare(batch(), changed));
  }
});

test('matching the same changed case on both builds cannot hide drift between budgets', () => {
  const changed = batch();
  changed.results[0].inputs[0] = 'different';
  assert.throws(() => compare(structuredClone(changed), changed), /Changed input/);
});

test('audit exclusions retain strict results, effort, and all attempts', () => {
  const changed = batch();
  const row = changed.results.find(r => r.label === 'a-12-1');
  Object.assign(row, { strict: true, passed: false, category: 'audit' });
  const { before, after } = compare(batch(), changed).results[12];
  assert.equal(after.strict, before.successes);
  assert.equal(after.successes, before.successes - 1);
  assert.equal(after.requests, before.requests);
  assert.deepEqual(after.patterns.a, ['audit', '+', '+']);
});
