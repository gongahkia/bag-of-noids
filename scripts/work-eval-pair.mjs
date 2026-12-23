import { spawn } from 'node:child_process';
import { mkdir, readFile } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseArgs } from 'node:util';

const { values, positionals } = parseArgs({
  allowPositionals: true,
  options: {
    provider: { type: 'string' },
    model: { type: 'string' },
    'report-dir': { type: 'string' },
    'max-model-requests': { type: 'string' },
    'timeout-seconds': { type: 'string' },
    attempts: { type: 'string', default: '1' },
    case: { type: 'string', multiple: true },
    first: { type: 'string', default: 'default' },
  },
});
const [dataset] = positionals;
const positive = value => /^[1-9]\d*$/.test(value || '') && Number.isSafeInteger(Number(value));
if (positionals.length !== 1 || !values.provider || !values.model || !values['report-dir'] ||
    !['default', 'open'].includes(values.first) ||
    !['max-model-requests', 'timeout-seconds', 'attempts'].every(key => positive(values[key]))) {
  throw new Error('Select a dataset, provider, model, new report directory, max model requests and timeout for each arm.');
}
const directory = resolve(values['report-dir']);
await mkdir(directory, { mode: 0o700 });
const binary = fileURLToPath(new URL('../runtime/bag-of-noids-runtime' + (process.platform === 'win32' ? '.exe' : ''), import.meta.url));
const options = ['--live', '--split', 'all', '--provider', values.provider, '--model', values.model,
  '--max-model-requests', values['max-model-requests'], '--timeout-seconds', values['timeout-seconds'],
  '--attempts', values.attempts, ...(values.case || []).flatMap(selected => ['--case', selected])];

function run(args) {
  return new Promise((resolve, reject) => {
    const child = spawn(binary, ['work', 'eval', ...args], {
      stdio: 'inherit',
      env: { ...process.env, BAG_OF_NOIDS_INTERNAL_COMMANDS: '1' },
    });
    child.once('error', reject);
    child.once('close', (code, signal) => {
      if (signal) reject(new Error('Work evaluation interrupted by ' + signal));
      else resolve(code);
    });
  });
}

const reports = {}, outcomes = [];
for (const arm of values.first === 'open' ? ['open', 'default'] : ['default', 'open']) {
  const destination = join(directory, arm);
  outcomes.push(await run(['run', resolve(dataset), ...options, '--id', 'paired-' + arm, '--report-dir', destination,
    ...(arm === 'open' ? ['--agent-loop'] : [])]));
  const path = join(destination, 'experiment.json');
  const report = JSON.parse(await readFile(path, 'utf8'));
  reports[arm] = path;
  const accessFailure = report.trials.some(trial => trial.spans?.some(span => {
    const diagnostic = span.provider_diagnostic;
    return diagnostic && ([401, 403].includes(diagnostic.status) || diagnostic.code === 'insufficient_quota');
  }));
  if (accessFailure) {
    console.error('Provider access blocked the comparison. Inspect the retained report before retrying.');
    process.exitCode = 1;
    break;
  }
}
if (reports.default && reports.open) {
  const comparison = await run(['compare', reports.default, reports.open]);
  process.exitCode = comparison || Number(outcomes.some(status => status !== 0));
}
