import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { build } from 'esbuild';
import { JSDOM } from 'jsdom';
import { hasAsk, parseAsk, pickedAnswers, plainAsk } from '../public/ask.mjs';
import { lastExchange } from '../public/transcript.mjs';
import { voiceText } from '../public/voice-reply.mjs';

const dom = new JSDOM('', { url: 'http://127.0.0.1:4317/' });
Object.assign(globalThis, { window: dom.window, document: dom.window.document, location: dom.window.location });
const vendor = name => fileURLToPath(new URL('../' + name + '-entry.mjs', import.meta.url));
const { outputFiles } = await build({
  stdin: { contents: 'export * from "./public/choices.mjs"; export { turn } from "./public/text.mjs";', resolveDir: fileURLToPath(new URL('..', import.meta.url)) },
  define: { PACKAGE_VERSION: '"test"' }, bundle: true, write: false, format: 'esm', platform: 'browser', external: ['/vendor/mermaid-entry.mjs'],
  plugins: [{ name: 'vendor', setup(b) { for (const name of ['math', 'icons']) b.onResolve({ filter: new RegExp('^/vendor/' + name + '-entry\\.mjs$') }, () => ({ path: vendor(name) })); b.onResolve({ filter: /^\/vendor\/render-deps\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../render-deps.mjs', import.meta.url)) })); } }],
});
const { drawQuestions, turn } = await import('data:text/javascript;base64,' + Buffer.from(outputFiles[0].contents).toString('base64'));
const one = 'Sure.\n\n```ask\nWhich day suits you?\n- Saturday\n- Sunday\n```', many = '```ask\nWhat should I pack?\n- [ ] Snacks\n- [ ] Water\n- [ ] A map\n```';
const reply = (text, id = 'a') => { const node = turn(text, false, 'Bag of Noids'); node.dataset.messageId = id; return node; };
const settle = () => new Promise(resolve => setTimeout(resolve, 0));
const answers = node => [...node.querySelectorAll('.ask-answer')];

test('a question is read from its block, and anything else stays text', () => {
  assert.deepEqual(parseAsk('Which day?\n- Saturday\n- Sunday'), { question: 'Which day?', options: ['Saturday', 'Sunday'], many: false });
  assert.equal(parseAsk('Pack?\n- [ ] Snacks\n- [ ] Water').many, true);
  for (const bad of ['Which day?', 'Which day?\n- Saturday', '- Saturday\n- Sunday', 'Q?\n- Same\n- Same', 'Q?\n' + '- x\n'.repeat(3), 'Q?\n' + [1, 2, 3, 4, 5, 6, 7].map(n => '- ' + n).join('\n')]) assert.equal(parseAsk(bad), undefined, bad);
  assert.equal(hasAsk(one), true); assert.equal(hasAsk('```js\nask\n```'), false);
  assert.deepEqual(pickedAnswers(parseAsk('Pack?\n- [ ] Snacks\n- [ ] Water\n- [ ] A map'), 'Snacks, A map'), ['Snacks', 'A map']);
  assert.deepEqual(pickedAnswers(parseAsk('Day?\n- Saturday\n- Sunday'), 'Saturday, but late'), []);
});

test('copied, spoken and quoted replies read as words', () => {
  assert.equal(plainAsk(one), 'Sure.\n\nWhich day suits you?\n- Saturday\n- Sunday'); assert.doesNotMatch(plainAsk(many), /\[|`/);
  assert.match(voiceText(one), /Which day suits you\?\s+Saturday\s+Sunday/); assert.doesNotMatch(voiceText(one), /Code is shown/);
});

test('one tap sends that answer once', async () => {
  const sent = [], node = reply(one); drawQuestions([node], { sent: new Map(), send: async text => { sent.push(text); return true; } });
  assert.equal(node.querySelector('.info-card-title').textContent, 'Which day suits you?'); assert.equal(node.querySelector('pre'), null);
  answers(node)[1].click(); answers(node)[0].click(); await settle();
  assert.deepEqual(sent, ['Sunday']); assert.equal(answers(node)[1].getAttribute('aria-pressed'), 'true'); assert.ok(answers(node).every(row => row.disabled));
});

test('several can be picked before sending, and an answer that did not go can be given again', async () => {
  const sent = []; let works = false; const node = reply(many); drawQuestions([node], { sent: new Map(), send: async text => { sent.push(text); return works; } });
  const send = [...node.querySelectorAll('button')].find(item => item.textContent === 'Send'); assert.equal(send.disabled, true);
  answers(node)[2].click(); answers(node)[0].click(); answers(node)[1].click(); answers(node)[1].click(); send.click(); await settle();
  assert.deepEqual(sent, ['Snacks, A map']); assert.equal(send.disabled, false); assert.equal(answers(node)[0].getAttribute('aria-pressed'), 'true');
  works = true; send.click(); await settle(); assert.equal(sent.length, 2); assert.equal(send.disabled, true);
});

test('only the newest unanswered question can be tapped', () => {
  const sent = [], old = reply(one, 'old'), said = turn('Saturday', true, 'You'), next = reply(many, 'next');
  drawQuestions([old, said, next], { sent: new Map(), send: async text => { sent.push(text); return true; } });
  assert.ok(answers(old).every(row => row.disabled)); assert.deepEqual(answers(old).map(row => row.getAttribute('aria-pressed')), ['true', 'false']); assert.ok(answers(next).every(row => !row.disabled));
  const typed = reply(one); drawQuestions([typed, turn('Neither, sorry', true, 'You')], { sent: new Map() });
  assert.ok(answers(typed).every(row => row.disabled && row.getAttribute('aria-pressed') === 'false'));
  const waiting = reply(one, 'w'); drawQuestions([waiting], { sent: new Map([['w', 'Sunday']]) }); assert.equal(answers(waiting)[1].getAttribute('aria-pressed'), 'true');
});

test('a block that is not a question, or markup inside one, is only text', () => {
  const bad = reply('```ask\nJust this\n```'); drawQuestions([bad], {}); assert.equal(bad.querySelector('.ask-answer'), null); assert.match(bad.textContent, /Just this/);
  const node = reply('```ask\nPick <img src=x onerror=alert(1)>\n- <b>One</b>\n- Two\n```'); drawQuestions([node], {});
  assert.equal(node.querySelector('.info-card img, .info-card b'), null); assert.equal(answers(node)[0].textContent, '<b>One</b>');
});

test('no next message is suggested over a question', () => {
  const state = text => ({ messages: [{ role: 'You', text: 'Hi', created_at: '2026-12-27T00:00:00Z' }, { role: 'Bag of Noids', text, created_at: '2026-12-27T00:00:01Z' }] });
  assert.equal(lastExchange(state(one)).key, ''); assert.notEqual(lastExchange(state('Done.')).key, '');
});
