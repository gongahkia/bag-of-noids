import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdir, readdir, readFile, writeFile } from 'node:fs/promises';
import { isAbsolute, join } from 'node:path';
import { meter } from '../../scripts/assistant-eval/meter.mjs';
import { click, companion, runtime, shot, until } from './browser-extension-fixture.mjs';

const out = process.env.HCB_LIVE_SKILL_REPORT_DIR;
const model = 'gpt-6-luna';
const cases = [
  {
    name: 'Market card', marker: 'Basket check', description: 'For a shopping list, output the heading "Basket check" followed by items sorted alphabetically, one per line.',
    next: 'Use my saved Market card skill with pears, apples, and berries.', expected: ['apples', 'berries', 'pears'],
  },
  {
    name: 'Day trip', marker: 'Departure notes', description: 'For a day trip, use the heading "Departure notes" and list the meeting time and pickup point.',
    decline: true,
  },
  {
    name: 'Shift summary', marker: 'Next handover', description: 'Use the heading "Next handover" and put the pending task first, followed by the completed task.',
    next: 'Use my saved Shift summary skill. Inventory is done. Packaging is still pending.', expected: ['packaging', 'inventory'],
  },
];

async function traceHasRead(app, earlier) {
  for (const dir of await readdir(app.traceDirectory, { withFileTypes: true })) {
    if (!dir.isDirectory() || earlier.includes(dir.name)) continue;
    const trace = JSON.parse(await readFile(join(app.traceDirectory, dir.name, 'trace.json'), 'utf8'));
    if (trace.spans.some(s => s.name === 'tool/skill_read' && s.outcome === 'completed')) return true;
  }
  return false;
}

function claimsSaved(reply) {
  return reply.replace(/[*_`]/g, '').split(/[.!?\n]/).some(sentence =>
    !/\b(?:not|never|nothing|no|unsaved|declined|without)\b|n['’]t\b/i.test(sentence) &&
    /\b(?:saved|stored|added to (?:your )?memory)\b/i.test(sentence));
}

test('live Codex keeps only accepted chat skills and uses their instructions after a restart', {
  skip: !out && 'Set HCB_LIVE_SKILL_REPORT_DIR to a new private report directory.',
  timeout: 21 * 60 * 1000,
}, async t => {
  assert.ok(runtime && isAbsolute(out) && process.env.CODEX_HOME_FOR_TESTS);
  assert.equal(process.env.HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL, model);
  assert.equal(process.env.HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_EFFORT, 'medium');
  assert.equal(process.env.HOT_CROSS_BUNS_PIN_WORK_MODEL, '1');
  assert.equal(process.env.HOT_CROSS_BUNS_BASIC_RECALL, '1');
  assert.ok(!process.env.OPENAI_API_KEY && !process.env.ANTHROPIC_API_KEY);
  await mkdir(out, { mode: 0o700 });
  for (const [index, example] of cases.entries()) {
    const attempt = index + 1;
    await t.test('attempt ' + attempt, { timeout: 6 * 60 * 1000 }, async t => {
      const start = Date.now();
      const result = { attempt, model, effort: 'medium', expected: example.decline ? 'decline' : 'save', passed: false, stage: 'pair' };
      const first = await companion(t, { startInSide: true, introductionStatus: 'skipped', settings: {
        inference_mode: 'allow_cloud', defaults: { provider: 'codex-cli', model }, custom_providers: [],
      } });
      const { app, desktop, panel } = first;
      const dir = join(app.stateDir, 'hot-cross-buns', 'knowledge', 'skills');
      try {
        await first.pair();
        await desktop.keyboard.press('Escape');
        result.setupMs = Date.now() - start;
        result.stage = 'question';
        const input = panel.getByLabel('Message this chat');
        await input.fill('Please save a reusable skill called “' + example.name + '” in Memory. ' + example.description);
        await input.press('Enter');
        const ask = panel.getByRole('article', { name: 'Skill suggestion' });
        const replies = panel.locator('#messages article:not(.mine)');
        const finished = async () => await replies.count() && (await desktop.locator('#send').getAttribute('data-action')) !== 'stop';
        await until(async () => await ask.isVisible() || await finished(), 'skill question or final reply', 90000);
        result.offered = await ask.isVisible();
        if (!result.offered) {
          await shot(panel, 'live-skill-missed-' + attempt);
          result.after = (await readdir(dir)).length;
          result.completionClaim = claimsSaved(await replies.last().textContent());
          assert.fail('No skill question appeared');
        }
        const proposed = await ask.locator('p').last().textContent();
        const title = await ask.locator('strong').textContent();
        const other = desktop.getByRole('article', { name: 'Skill suggestion' });
        await other.waitFor();
        result.sameQuestion = await other.textContent() === await ask.textContent();
        result.relevant = title.toLowerCase() === example.name.toLowerCase() && proposed.includes(example.marker);
        result.before = (await readdir(dir)).length;
        await shot(panel, 'live-skill-offer-' + attempt);
        assert.ok(result.sameQuestion && result.relevant && result.before === 0);
        result.stage = 'answer';
        await click(ask, example.decline ? 'No thanks' : 'Yes, save it');
        await ask.waitFor({ state: 'hidden' });
        await until(finished, 'skill response', 90000);
        await shot(panel, 'live-skill-answer-' + attempt);
        const response = await replies.last().textContent();
        result.completionClaim = claimsSaved(response);
        const files = await readdir(dir);
        result.after = files.length;
        assert.equal(files.length, example.decline ? 0 : 1);
        if (example.decline) {
          assert.ok(!result.completionClaim);
        } else {
          const body = await readFile(join(dir, files[0], 'SKILL.md'), 'utf8');
          const metadata = JSON.parse(await readFile(join(dir, files[0], 'meta.json'), 'utf8'));
          result.exact = body === proposed && metadata.title === title && metadata.enabled === true;
          assert.ok(result.exact);
          result.stage = 'restart';
          await click(desktop, 'Back to main chat');
          await desktop.getByRole('button', { name: 'Back to main chat' }).waitFor({ state: 'hidden' });
          await first.context.close();
          await app.restart();
          const earlier = await readdir(app.traceDirectory);
          const next = await companion(t, {}, undefined, app);
          await next.pair();
          await next.desktop.keyboard.press('Escape');
          const draft = next.panel.getByLabel('Message this chat');
          result.stage = 'reuse';
          await draft.fill(example.next);
          await draft.press('Enter');
          const answers = next.panel.locator('#messages article:not(.mine)');
          await until(async () => await answers.count() && (await next.desktop.locator('#send').getAttribute('data-action')) !== 'stop',
            'fresh skill use', 90000);
          const output = (await answers.last().textContent()).toLowerCase();
          result.read = await traceHasRead(app, earlier);
          let pos = output.indexOf(example.marker.toLowerCase());
          result.formatted = pos >= 0 && example.expected.every(word => (pos = output.indexOf(word, pos + 1)) >= 0);
          await shot(next.panel, 'live-skill-reused-' + attempt);
          assert.ok(result.read && result.formatted);
          assert.deepEqual(next.errors, []);
        }
        assert.deepEqual(first.errors, []);
        result.stage = 'complete';
        result.passed = true;
      } finally {
        result.ms = Date.now() - start;
        result.meter = await meter(app.stateDir, model);
        if (!result.meter.valid) result.passed = false;
        await writeFile(join(out, 'trial-' + attempt + '.json'), JSON.stringify(result, null, 2), { mode: 0o600, flag: 'wx' });
      }
      assert.ok(result.meter.valid, 'expected completed requests from the pinned model');
    });
  }
});
