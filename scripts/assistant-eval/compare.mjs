import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { audit } from './audit.mjs';

const read = async path => JSON.parse(await readFile(path, 'utf8'));

async function load(root) {
  const summary = await read(join(root, 'summary.json'));
  assert.equal(summary.mode, 'live');
  const checked = await audit(root, { requireContext: true, requireMeter: true });
  const verified = new Map(checked.map(row => [row.label, row]));
  const builds = new Set();
  for (const result of summary.results) {
    assert.match(result.label, /^[a-z]+-(12|3)-[123]$/);
    const report = await read(join(root, result.label, 'work', 'experiment.json'));
    assert.equal(report.trials.length, 1);
    assert.equal(report.model, summary.model);
    assert.equal(report.provider, 'codex-cli');
    assert.equal(report.split, summary.split);
    builds.add(report.harness);
    const [trial] = report.trials;
    assert.equal(result.passed, trial.status === 'passed');
    assert.equal(result.source, trial.case_sha256);
    assert.equal(result.id, trial.case_id);
    const check = verified.get(result.label);
    result.inputs = [...check.sources, trial.contract_sha256];
    result.external = trial.transaction?.external_actions?.state;
    result.delivery = trial.transaction?.delivery?.state;
    result.usage = trial.usage;
    if (result.passed) {
      assert.equal(result.external, 'none');
      assert.equal(result.delivery, 'not_attempted');
      assert.equal(trial.transaction.history.state, 'passed');
      assert.equal(trial.transaction.verification.state, 'passed');
    }
    result.strict = result.passed;
    result.passed = check.accepted;
    if (result.strict && !result.passed) result.category = 'audit';
  }
  assert.equal(builds.size, 1);
  return { ...summary, build: [...builds][0] };
}

export function score(rows) {
  const families = Object.groupBy(rows, row => row.family);
  const total = f => rows.reduce((sum, row) => sum + f(row), 0);
  const successes = rows.filter(r => r.passed).length;
  const tokens = total(row => row.tokens ?? 0);
  const unmetered = rows.filter(r => r.tokens == null || r.unknown > 0).length;
  const latency = rows.map(r => r.ms).sort((a, b) => a - b);
  const percentile = q => latency[Math.ceil(q * rows.length) - 1];
  const patterns = Object.fromEntries(Object.entries(families).map(([family, attempts]) => [
    family, attempts.map(r => r.passed ? '+' : r.category),
  ]));
  return {
    trials: rows.length, successes, strict: rows.filter(row => row.strict ?? row.passed).length,
    families: Object.keys(families).length,
    first: Object.values(families).filter(a => a[0].passed).length,
    consistent: Object.values(families).filter(a => a.every(r => r.passed)).length,
    requests: total(r => r.metrics.model_requests), retries: total(r => r.metrics.retries),
    interventions: total(r => r.metrics.interventions), toolFailures: total(r => r.metrics.tool_failures),
    reportedTokens: tokens, unmetered, unknownRequests: total(r => r.unknown),
    tokensPerSuccess: successes && !unmetered ? Math.round(tokens / successes) : null,
    totalMs: total(r => r.ms), p50Ms: percentile(.5), p95Ms: percentile(.95), patterns,
  };
}

export function compare(before, after) {
  for (const key of ['dataset', 'model', 'effort', 'withoutGoal', 'split', 'mode']) {
    assert.equal(before[key], after[key], 'Mismatch in ' + key);
  }
  const retained = before.split === 'held-out';
  const repeats = retained ? 3 : 1;
  const budgets = retained && !before.withoutGoal ? [12, 3] : [12];
  const alternating = [...before.results, ...after.results].some(row => row.position !== undefined);
  if (alternating) {
    for (const [i, row] of before.results.entries()) {
      assert.equal(after.results[i]?.label, row.label, 'Mismatched pair order');
      assert.equal(row.position, 1 + (i % 2), 'Bad primary position');
      assert.equal(after.results[i].position, 2 - (i % 2), 'Bad paired position');
    }
  }
  const families = [...new Set(before.results.map(row => row.family))].sort();
  assert.equal(families.length, retained ? 7 : 6, 'Missing families');
  const results = {};
  const inputs = new Map();
  for (const data of [before, after]) {
    const byLabel = new Map(data.results.map(r => [r.label, r]));
    assert.equal(byLabel.size, data.results.length, 'Repeated trial');
    assert.equal(byLabel.size, families.length * repeats * budgets.length, 'Missing trials');
    for (const budget of budgets) {
      const rows = [];
      for (const family of families) {
        for (let i = 1; i <= repeats; i++) {
          const label = [family, budget, i].join('-');
          const row = byLabel.get(label);
          assert.ok(row, 'Missing ' + label);
          assert.equal(row.family, family);
          assert.equal(row.budget, budget);
          const identity = [row.id, row.source, ...row.inputs];
          if (inputs.has(family)) assert.deepEqual(inputs.get(family), identity, 'Changed input for ' + label);
          inputs.set(family, identity);
          rows.push(row);
        }
      }
      const scores = results[budget] ??= {};
      scores[data === before ? 'before' : 'after'] = score(rows);
    }
  }
  return { builds: [before.build, after.build], hashes: [before.runtime, after.runtime],
    model: before.model, effort: before.effort, split: before.split, withoutGoal: before.withoutGoal, alternating, results };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  if (process.argv.length !== 4) throw new Error('Provide BEFORE_DIR AFTER_DIR');
  console.log(JSON.stringify(compare(await load(process.argv[2]), await load(process.argv[3])), null, 2));
}
