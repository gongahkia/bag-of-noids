// Answering a noid's questions in a real Chromium, on a phone and a laptop: tapping,
// picking several, typing another answer, a draft in the box, drawn noids, reloading,
// and the switch in Settings. Skipped unless NOIDS_BROWSER_EVAL_RUNTIME names the
// pinned Playwright runtime.
import assert from 'node:assert/strict';
import { join } from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { fixture } from './fixture.mjs';

const runtime = process.env.NOIDS_BROWSER_EVAL_RUNTIME;
const options = { skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 180000 };
const hill = '10 80, 50 10!, 90 80 / @ 42 58, 58 58';
const replies = {
  dinner: 'Sure.\n\n```ask\nWhat sounds good?\n- Soup\n- Salad\n- Curry\n```', pack: '```ask\nWhat should I pack?\n- [ ] Snacks\n- [ ] Water\n- [ ] A map\n```', dog: '```ask\nBringing the dog?\n- Yes\n- No\n```', plant: '```ask\nWhich plant?\n- Basil\n- Mint\n```',
};

async function open(t, viewport) {
  const { chromium } = await import(pathToFileURL(join(runtime, 'node_modules/playwright/index.mjs')));
  const said = [], drawn = [];
  const app = await fixture({ chatCount: 1, introductionStatus: 'skipped', drawAnswers: true, respond: (payload, { system, decision, routed }) => {
    if (system.includes('You draw a small character for each answer')) {
      const words = JSON.parse(payload.messages.findLast(item => item.role === 'user').content); drawn.push(words.question);
      return { role: 'assistant', content: JSON.stringify({ noids: words.answers.map((_, i) => ({ thing: 'a hill', line: '', points: hill, color: ['#9a5426', '#74961a', '#e0303a'][i] })) }) };
    }
    if (!decision) return;
    said.push(routed.message);
    return { role: 'assistant', content: JSON.stringify({ kind: 'reply', text: replies[Object.keys(replies).find(word => routed.message === 'Ask about ' + word)] || 'Noted: ' + routed.message }) };
  } });
  const browser = await chromium.launch({ channel: 'chromium', headless: true });
  t.after(async () => { await browser.close(); await app.close(); });
  const page = await (await browser.newContext(viewport)).newPage(), errors = [];
  page.on('pageerror', error => errors.push(error.message));
  const ready = () => page.waitForFunction(() => document.body.dataset.connection === 'connected' && !document.querySelector('#message').disabled, null, { timeout: 60000 });
  await page.goto(app.url); await ready();
  const card = page.locator('#transcript .info-card[data-kind=question]:not(.answered)');
  const write = text => page.locator('#composer').getByRole('textbox').first().fill(text);
  const ask = async word => { await write('Ask about ' + word); await page.locator('#send').click(); await card.waitFor({ timeout: 30000 }); };
  const heard = async text => { await page.getByText('Noted: ' + text, { exact: true }).waitFor({ timeout: 30000 }); assert.equal(said.filter(item => item === text).length, 1, text + ' was sent once'); };
  const answer = name => card.locator('button.ask-answer', { hasText: name });
  return { app, page, errors, said, drawn, card, write, ask, heard, answer, ready };
}

test('on a phone, answers are tapped, picked and typed, and each is sent once', options, async t => {
  const { page, errors, card, ask, heard, answer } = await open(t, { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  await ask('dog'); await answer('Yes').tap(); await heard('Yes');
  assert.equal(await page.locator('.ask-answer[aria-pressed=true]').textContent(), 'Yes');
  await ask('pack'); await answer('Snacks').tap(); await answer('A map').tap(); await answer('Something else').tap();
  const field = card.getByRole('textbox', { name: 'Type your answer' });
  const size = await field.evaluate(node => ({ font: parseFloat(getComputedStyle(node).fontSize), tall: node.closest('.ask-answer').getBoundingClientRect().height, wide: document.documentElement.scrollWidth <= innerWidth, focused: document.activeElement === node }));
  assert.ok(size.font >= 16, 'an iPhone does not zoom in'); assert.ok(size.tall >= 44, 'big enough to tap'); assert.ok(size.wide && size.focused);
  await field.fill('a kite'); await card.getByRole('button', { name: 'Send', exact: true }).tap(); await heard('Snacks, A map, a kite');
  assert.equal(await page.locator('#transcript .info-card[data-kind=question]:not(.answered)').count(), 0);
  assert.deepEqual(errors, []);
});

test('on a laptop, another answer can be typed, drafts are safe, and noids are drawn once', options, async t => {
  const { page, errors, said, drawn, card, write, ask, heard, answer, ready } = await open(t, { viewport: { width: 1280, height: 820 } });
  await ask('dinner');
  await page.waitForFunction(() => document.querySelector('.ask-answer')?.style.getPropertyValue('--noid') === '#9a5426', null, { timeout: 30000 });
  await answer('Something else').click(); await page.keyboard.type('Thai'); await page.keyboard.press('Escape');
  assert.equal(await card.getByRole('textbox').count(), 0, 'Escape puts the pill back');
  await answer('Something else').click(); assert.equal(await card.getByRole('button', { name: 'Send your answer' }).isDisabled(), true);
  await page.keyboard.type('Leftovers, please'); await page.keyboard.press('Enter'); await heard('Leftovers, please');

  // a draft in the box is never sent by tapping an answer.
  await ask('plant'); await write('half a thought'); const before = said.length; await answer('Mint').click();
  await page.waitForFunction(() => document.querySelector('#message').value === 'half a thought\n\nMint'); assert.equal(said.length, before);
  await page.locator('#send').click(); await page.getByText('Noted: half a thought').waitFor({ timeout: 30000 }); assert.equal(said.at(-1), 'half a thought\n\nMint');
  await page.waitForFunction(() => /^Send/.test(document.querySelector('#send').getAttribute('aria-label')) && !document.querySelector('.info-card[data-kind=question]:not(.answered)'), null, { timeout: 30000 });

  // after a reload the old questions keep their noids, closed, with nothing drawn again.
  const count = drawn.length; assert.deepEqual(drawn, ['What sounds good?', 'Which plant?']);
  await page.reload(); await ready();
  await page.waitForFunction(() => document.querySelector('.info-card.answered .ask-answer')?.style.getPropertyValue('--noid') === '#9a5426', null, { timeout: 30000 });
  assert.equal(drawn.length, count);

  await page.locator('#history [data-route="/settings"]').click();
  const box = page.getByRole('switch', { name: /Draw noids for answers/ });
  await page.waitForFunction(() => document.querySelector('.draw-answers input')?.disabled === false); assert.equal(await box.isChecked(), true);
  await box.click(); await page.getByText('Off. Answers get plain noids.').waitFor(); await page.locator('#close-detail').click();
  await ask('pack'); await page.waitForTimeout(1500); assert.equal(drawn.length, count, 'nothing is drawn while it is off');
  await answer('Water').click(); await card.getByRole('button', { name: 'Send', exact: true }).click(); await heard('Water');
  assert.deepEqual(errors, []);
});
