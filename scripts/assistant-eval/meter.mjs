import { readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';

// Read all days in one disposable profile, even when a trial crosses midnight.
// Reports contain counts, never request IDs, account data or the prompt.
export async function meter(state, model, expected = {}) {
  const root = join(state, 'hot-cross-buns', 'usage', 'days');
  const charges = [];
  try {
    for (const file of await readdir(root, { withFileTypes: true })) {
      if (!/^\d{4}-\d\d-\d\d\.json$/.test(file.name)) continue;
      if (!file.isFile()) throw new Error('Invalid usage file');
      const day = JSON.parse(await readFile(join(root, file.name), 'utf8'));
      if (day.Date + '.json' !== file.name) throw new Error('Invalid usage date');
      charges.push(...Object.values(day.Charges));
    }
  } catch (err) {
    if (err.code !== 'ENOENT') throw err;
    return checkCharges([], model, expected);
  }
  return checkCharges(charges, model, expected);
}

export function checkCharges(charges, model, expected = {}) {
  const count = predicate => charges.filter(predicate).length;
  const pending = c => !Date.parse(c.FinishedAt) || c.FinishedAt.startsWith('0001-');
  const unknown = c => c.Estimated !== false || pending(c) || !Number.isSafeInteger(c.Tokens) || c.Tokens <= 0;
  const result = {
    requests: charges.length, wrongProvider: count(c => c.Provider !== 'codex-cli/' + model),
    failures: count(c => c.Failed !== false), estimated: count(c => c.Estimated), pending: count(pending),
    unknown: count(unknown), tokens: charges.reduce((n, c) => n + (unknown(c) ? 0 : c.Tokens), 0),
  };
  result.valid = !!result.requests && !result.wrongProvider && !result.failures && !result.unknown &&
    (expected.requests === undefined || result.requests === expected.requests) &&
    (expected.tokens === undefined || result.tokens === expected.tokens);
  return result;
}
