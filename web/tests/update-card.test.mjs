import mathjaxPackage from "mathjax-full/package.json" with { type: "json" };
import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { JSDOM } from "jsdom";
import { fileURLToPath } from "node:url";
import { transcriptItems } from '../public/transcript.mjs';

const dom = new JSDOM("", { url: "http://127.0.0.1:4317/" });
globalThis.window = dom.window;
globalThis.document = dom.window.document;
globalThis.location = dom.window.location;
const vendor = { "math-entry": "../math-entry.mjs", "render-deps": "../render-deps.mjs", "icons-entry": "../icons-entry.mjs" };
const { outputFiles } = await build({
  stdin: { contents: 'export * from "./public/update-card.mjs";', resolveDir: fileURLToPath(new URL("..", import.meta.url)) },
  define: { PACKAGE_VERSION: JSON.stringify(mathjaxPackage.version) },
  bundle: true, write: false, format: "esm", platform: "browser", external: ["/vendor/mermaid-entry.mjs"],
  plugins: [{ name: "local-browser-dependencies", setup(builder) {
    builder.onResolve({ filter: /^\/vendor\/(math-entry|render-deps|icons-entry)\.mjs$/ }, args => ({ path: fileURLToPath(new URL(vendor[args.path.slice(8, -4)], import.meta.url)) }));
  } }],
});
const { updateCard, quietCard, visibleSummary } = await import("data:text/javascript;base64," + Buffer.from(outputFiles[0].contents).toString("base64"));
const buttons = node => [...node.querySelectorAll('button')].filter(button => !button.closest('.response-copy') && button.textContent);
const tick = () => new Promise(resolve => setTimeout(resolve, 0));

test('a reminder is only its words, once', () => {
  const reminder = { id: 'r1', job_id: 'job-1', reminder: true, status: 'completed', title: 'Water the basil', summary: 'Reminder: Water the basil.' };
  const card = updateCard(reminder, { rate() {}, openEvidence() {} });
  assert.equal(buttons(card).length, 0);
  assert.equal(card.textContent.match(/Water the basil/g).length, 1);
  assert.match(updateCard({ ...reminder, summary: 'Water the basil, but not the mint.' }).textContent, /not the mint/);
});

test('an alert shows what changed, the next step, evidence and inline feedback', async () => {
  const update = { id: 'update-1', job_id: 'job-chat-1', title: 'Harbor grant deadline watch', status: 'completed', can_rate: true, rating: '', rating_version: 3, version: 1,
    summary: 'Portal maintenance from 12:00 SGT on 21 Dec makes noon the effective cutoff [evidence: local-abc-1, local-def-2].', next_step: 'Submit before 12:00 SGT on 21 Dec.' };
  const rated = [], opened = [];
  const card = updateCard(update, { rate: async rating => rated.push(rating), openEvidence: async () => opened.push(update.id) });
  assert.match(card.textContent, /noon the effective cutoff\./);
  assert.doesNotMatch(card.textContent, /local-abc|\[evidence/);
  assert.match(card.querySelector('.update-next').textContent, /^Next step: Submit before 12:00 SGT/);
  assert.equal(card.querySelector('dialog'), null);
  const labels = buttons(card).map(button => button.textContent);
  assert.deepEqual(labels, ['See what it did', 'Useful', 'Not needed', 'Wrong']);
  buttons(card)[0].click(); await tick();
  assert.deepEqual(opened, ['update-1']);
  buttons(card).find(button => button.textContent === 'Not needed').click(); await tick();
  assert.deepEqual(rated, ['noise']);

  const current = updateCard({ ...update, rating: 'noise' }, { rate: async rating => rated.push(rating) });
  const pressed = buttons(current).find(button => button.getAttribute('aria-pressed') === 'true');
  assert.equal(pressed.textContent, 'Not needed');
  pressed.click(); await tick();
  assert.equal(rated.at(-1), 'clear');

  const failing = updateCard(update, { rate: async () => { throw new Error('This update changed; review it again.'); } });
  buttons(failing).find(button => button.textContent === 'Useful').click(); await tick(); await tick();
  assert.equal(failing.querySelector('.update-status').textContent, 'This update changed; review it again.');
  assert.ok(buttons(failing).every(button => !button.disabled));

  const unfinished = updateCard({ ...update, status: 'failed', can_rate: false }, { rate: async () => {} });
  assert.match(unfinished.textContent, /does not confirm that nothing changed/);
  assert.equal(unfinished.querySelector('.update-rating'), null);
});

test('a quiet run can be confirmed, corrected with a note, and cleared inline', async () => {
  const quiet = { attempt: 'attempt-1', job_id: 'job-chat-1', title: 'Harbor grant deadline watch', at: '2026-12-17T01:01:00Z', summary: 'Nothing material changed [evidence: local-x-1].', rationale: 'Finance sign-off is still pending.', revision: 'a'.repeat(64) };
  const reviews = [];
  const card = quietCard(quiet, { review: async (verdict, note) => reviews.push([verdict, note]) });
  assert.match(card.querySelector('h3').textContent, /stayed quiet/);
  assert.doesNotMatch(card.textContent, /local-x-1/);
  assert.equal(card.querySelector('dialog'), null);
  const form = card.querySelector('.quiet-missed');
  assert.equal(form.hidden, true);
  buttons(card).find(button => button.textContent === 'Missed something').click();
  assert.equal(form.hidden, false);
  buttons(form).find(button => button.textContent === 'Save').click(); await tick();
  assert.equal(reviews.length, 0);
  assert.match(card.querySelector('.update-status').textContent, /Describe the change/);
  form.querySelector('textarea').value = 'Portal maintenance moves the cutoff to 12:00 SGT.';
  buttons(form).find(button => button.textContent === 'Save').click(); await tick();
  assert.deepEqual(reviews.at(-1), ['missed', 'Portal maintenance moves the cutoff to 12:00 SGT.']);
  buttons(card).find(button => button.textContent === 'Correctly quiet').click(); await tick();
  assert.deepEqual(reviews.at(-1), ['correct', undefined]);

  const marked = quietCard({ ...quiet, verdict: 'missed', note: 'Noon cutoff' }, { review: async verdict => reviews.push([verdict]) });
  assert.match(marked.querySelector('.update-verdict').textContent, /missed a change.*Noon cutoff/);
  assert.equal(marked.querySelector('textarea').value, 'Noon cutoff');
  buttons(marked).find(button => button.textContent === 'Clear feedback').click(); await tick();
  assert.deepEqual(reviews.at(-1), ['clear']);
});

test('quiet runs take their place in the chat timeline', () => {
  const work = { created_at: '2026-12-14T01:00:00Z' }, update = { created_at: '2026-12-14T01:02:00Z' }, quiet = { at: '2026-12-15T01:01:00Z' };
  assert.deepEqual(transcriptItems([work], [], [update], [quiet]).map(item => item.type), ['message', 'update', 'quiet']);
  assert.equal(visibleSummary('A [evidence: one] and B [Evidence: two].'), 'A and B.');
});
