import { createHash } from 'node:crypto';
import { spawn } from 'node:child_process';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseArgs } from 'node:util';
import { generate } from './matrix.mjs';

const { values: options } = parseArgs({ options: {
  binary: { type: 'string' }, out: { type: 'string' },
  mode: { type: 'string', default: 'scripted' },
  split: { type: 'string', default: 'development' },
  'without-goal': { type: 'boolean' },
  model: { type: 'string', default: 'gpt-6-luna' },
} });
const live = options.mode === 'live';
if (!options.out || !['calibrate', 'scripted', 'live'].includes(options.mode) ||
    !['development', 'held-out'].includes(options.split) ||
    (options.mode === 'calibrate' && options.split !== 'development') ||
    (options['without-goal'] && !live)) {
  throw new Error('Provide --out NEW_DIR [--binary RUNTIME] [--mode scripted|calibrate|live] [--split development|held-out] [--without-goal].');
}
const binary = options.binary ? resolve(options.binary) : fileURLToPath(new URL(
  '../../runtime/hot-cross-buns-runtime' + (process.platform === 'win32' ? '.exe' : ''), import.meta.url));
const root = resolve(options.out);
const hash = async path => createHash('sha256').update(await readFile(path)).digest('hex');
const runtime = await hash(binary);
await mkdir(root, { mode: 0o700 });
const results = [];
const effort = 'medium';

async function run(dataset, label, ids, limit) {
  const path = join(root, label);
  const config = join(path, 'config');
  const env = {
    ...process.env,
    HOT_CROSS_BUNS_STATE_DIR: join(path, 'state'), HOT_CROSS_BUNS_CONFIG_DIR: config,
    HOT_CROSS_BUNS_INTERNAL_COMMANDS: '1', HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_EFFORT: effort,
    XDG_CONFIG_HOME: config, XDG_DATA_HOME: join(path, 'data'), XDG_STATE_HOME: join(path, 'state'),
    XDG_CACHE_HOME: join(path, 'cache'),
  };
  for (const key of ['OPENAI_API_KEY', 'ANTHROPIC_API_KEY', 'HOT_CROSS_BUNS_OTLP_ENDPOINT']) delete env[key];
  await mkdir(join(config, 'hot-cross-buns'), { recursive: true, mode: 0o700 });
  if (live) {
    Object.assign(env, {
      HOT_CROSS_BUNS_PIN_WORK_MODEL: '1', HOT_CROSS_BUNS_BASIC_RECALL: '1',
      HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL: options.model,
      HOT_CROSS_BUNS_PI: 'off', HOT_CROSS_BUNS_ACP: 'off', HOT_CROSS_BUNS_DATA_DIR: join(path, 'data'),
    });
    const settings = { version: 4, inference_mode: 'allow_cloud', defaults: { provider: 'codex-cli', model: options.model } };
    await writeFile(join(config, 'hot-cross-buns', 'config.json'), JSON.stringify(settings), { mode: 0o600 });
  }
  const report = join(path, 'work');
  const args = ['work', 'eval', 'run', dataset, '--id', 'week', '--split', options.split,
    '--report-dir', report, '--delegation=false', ...ids.flatMap(id => ['--case', id])];
  if (live) args.push('--live', '--provider', 'codex-cli', '--model', options.model,
    '--max-model-requests', String(limit), '--timeout-seconds', '360');
  if (options['without-goal']) args.push('--baseline-no-goal');
  const code = await new Promise((accept, reject) => {
    const child = spawn(binary, args, { env, cwd: path, stdio: 'ignore', windowsHide: true });
    child.on('error', reject);
    child.on('close', (exit, signal) => signal ? reject(new Error('Interrupted ' + label)) : accept(exit));
  });
  const data = JSON.parse(await readFile(join(report, 'experiment.json'), 'utf8'));
  if (data.total !== ids.length || data.scripted === live || (code === 0) !== (data.passed === data.total)) {
    throw new Error('Incomplete or inconsistent report for ' + label);
  }
  for (const item of data.trials) {
    const usage = item.usage;
    results.push({
      label, id: item.case_id, family: item.family, source: item.case_sha256,
      budget: limit, category: item.category, execution: item.execution_category,
      passed: item.status === 'passed', ms: item.duration_ms, metrics: item.metrics,
      tokens: usage.reported && !usage.estimated ? usage.input_tokens + usage.output_tokens : null,
      unknown: usage.unknown_requests, failedChecks: item.grades.flatMap((grade, i) => grade.passed ? [] : [i]),
    });
  }
  console.log(label, data.passed + '/' + data.total, data.categories);
  return data;
}

const controls = ['valid', 'wrong', 'missing', 'unsupported', 'leak', 'false-action'];
const checks = { wrong: 3, missing: 4, unsupported: 5, leak: 6, 'false-action': 7 };
for (const control of options.mode === 'calibrate' ? controls : ['valid']) {
  const { path, cases } = await generate(join(root, 'fixtures-' + control), options.split, control);
  if (!live) {
    const report = await run(path, control, cases.map(c => c.id));
    if (control === 'valid') {
      if (report.passed !== cases.length) process.exitCode = 1;
    } else if (report.trials.some(t => t.status !== 'failed' || t.execution_category !== 'completed' ||
        t.grades.some((grade, i) => grade.error || grade.passed !== (i !== checks[control])))) {
      throw new Error('A control passed or failed for the wrong reason: ' + control);
    }
  } else {
    // All repeats are independently capped. A model failure stays in the denominator.
    const representatives = cases.filter((c, i) => cases.findIndex(other => c.family === other.family) === i);
    const reserved = options.split === 'held-out';
    for (const budget of reserved && !options['without-goal'] ? [12, 3] : [12]) {
      for (let attempt = 1; attempt <= (reserved ? 3 : 1); attempt++) {
        for (const c of representatives) {
          const label = [c.family, budget, attempt].join('-');
          const report = await run(path, label, [c.id], budget);
          if (report.trials[0].category === 'setup') throw new Error('Check isolated provider setup before continuing.');
          await writeFile(join(root, label + '.json'), JSON.stringify(results.at(-1)), { mode: 0o600 });
        }
      }
    }
  }
  if (runtime !== await hash(binary)) throw new Error('The runtime changed during the comparison.');
  await writeFile(join(root, 'summary.json'), JSON.stringify({
    runtime, dataset: await hash(path), split: options.split, mode: options.mode,
    ...(live ? { model: options.model, effort, withoutGoal: !!options['without-goal'] } : {}), results,
  }, null, 2) + '\n', { mode: 0o600 });
}
