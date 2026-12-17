#!/usr/bin/env node
// One scripted day for every subscription (item 10 of NEXT-WORK-2026-12-16).
// Runs each job in scripts/scripted-day/jobs.json against the synthetic
// inbox and calendar in scripts/scripted-day/day through each brain, with an
// isolated Hot Cross Buns profile (a temporary state, config and data
// folder) and the subscription's existing login. Prints a Markdown table of
// what each brain got right and missed, and writes it with the answers to
// --out. Nothing is sent: runs use --mode inspect --actions forbid.
//
//   node scripts/scripted-day.mjs [--brains codex-cli,pi,acp] [--binary PATH] [--out DIR]
//
// It spends subscription usage and runs one brain at a time; run it on a
// quiet machine.
import { execFile } from 'node:child_process';
import { mkdtemp, mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const option = (name, fallback) => { const at = process.argv.indexOf('--' + name); return at > 0 ? process.argv[at + 1] : fallback; };
const brains = option('brains', 'codex-cli,pi,acp').split(',').filter(Boolean);
const binary = resolve(option('binary', join(here, '..', 'hot-cross-buns')));
const out = resolve(option('out', join(tmpdir(), 'hcb-scripted-day-' + Date.now())));
const day = join(here, 'scripted-day', 'day');
const { jobs } = JSON.parse(await readFile(join(here, 'scripted-day', 'jobs.json'), 'utf8'));

export function grade(job, answer) {
  const text = String(answer || '');
  const results = [];
  for (const check of job.must || []) results.push({ label: check.label, ok: new RegExp(check.pattern, 'im').test(text) });
  for (const check of job.must_not || []) results.push({ label: check.label, ok: !new RegExp(check.pattern, 'im').test(text) });
  return results;
}

function run(brain, job, profile) {
  const env = { ...process.env, HOT_CROSS_BUNS_STATE_DIR: join(profile, 'state'), HOT_CROSS_BUNS_CONFIG_DIR: join(profile, 'config'), HOT_CROSS_BUNS_DATA_DIR: join(profile, 'data'), HCB_TEST_SECRETS_DIR: join(profile, 'secrets') };
  const args = ['work', '--provider', brain, '--source', day, '--mode', 'inspect', '--actions', 'forbid', '--json', job.objective];
  return new Promise(done => execFile(binary, args, { env, timeout: 15 * 60 * 1000, maxBuffer: 8 << 20 }, (error, stdout, stderr) => {
    let answer = '';
    try { const value = JSON.parse(stdout); answer = value.answer ?? value.text ?? value.summary ?? value.result ?? JSON.stringify(value); } catch { answer = stdout; }
    done({ error: error ? (stderr || error.message).toString().slice(-400) : '', answer: String(answer) });
  }));
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  await mkdir(out, { recursive: true });
  const rows = [], detail = {};
  for (const brain of brains) {
    for (const job of jobs) {
      const profile = await mkdtemp(join(tmpdir(), 'hcb-day-'));
      try {
        const result = await run(brain, job, profile);
        const checks = result.error ? [] : grade(job, result.answer);
        detail[brain + '/' + job.id] = { ...result, checks };
        const missed = checks.filter(check => !check.ok).map(check => check.label);
        rows.push(`| ${brain} | ${job.id} | ${result.error ? 'did not run: ' + result.error.split('\n').pop().slice(0, 80) : missed.length ? 'missed: ' + missed.join('; ') : 'all checks passed'} |`);
        process.stderr.write(rows.at(-1) + '\n');
      } finally { await rm(profile, { recursive: true, force: true }); }
    }
  }
  const table = ['| Brain | Job | Result |', '|---|---|---|', ...rows].join('\n');
  await writeFile(join(out, 'results.md'), `# Scripted day, ${new Date().toISOString().slice(0, 10)}\n\n${table}\n`);
  await writeFile(join(out, 'answers.json'), JSON.stringify(detail, null, 2));
  console.log(table + '\n\nAnswers: ' + join(out, 'answers.json'));
}
