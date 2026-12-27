import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { answerNoids } from '../answer-noids.mjs';

const ask = 'Which plant?\n- Basil\n- Mint', hill = '10 80, 50 10!, 90 80 / @ 42 58, 58 58';
test('a question is drawn once, kept without its words, and only for a question', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'noids-answers-')); t.after(() => rm(dir, { recursive: true, force: true }));
  const file = join(dir, 'answer-noids.json'); let calls = 0;
  const draw = async words => { calls++; assert.deepEqual(words, { question: 'Which plant?', answers: ['Basil', 'Mint'] }); return { noids: [{ points: hill, color: '#129a50' }, { points: 'nonsense', color: '#129a50' }] }; };
  const looks = answerNoids(file, draw);
  assert.deepEqual(await looks(ask, false), []); assert.equal(calls, 0);
  const [one, two] = await Promise.all([looks(ask, true), looks(ask, true)]);
  assert.equal(calls, 1); assert.deepEqual(one, two); assert.deepEqual(one, [{ points: hill, color: '#129a50' }, null]);
  assert.deepEqual(await looks('Not a question', true), []);
  await new Promise(resolve => setTimeout(resolve, 100));
  assert.doesNotMatch(await readFile(file, 'utf8'), /Basil|plant/);
  assert.deepEqual(await answerNoids(file, () => assert.fail('drawn again'))(ask, true), one);
});
test('nothing is kept when it is switched off or fails, so it can be drawn later', async () => {
  const replies = [{ noids: [] }, null, { noids: [{ points: hill, color: '#129a50' }, { line: 'clock', color: '#2456e6' }] }];
  const looks = answerNoids(undefined, async () => { const next = replies.shift(); if (!next) throw Error('offline'); return next; });
  assert.deepEqual(await looks(ask, true), []); assert.deepEqual(await looks(ask, true), []); assert.equal((await looks(ask, true)).length, 2);
});
