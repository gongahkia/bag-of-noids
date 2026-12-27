// The noids drawn for the answers to a question (cmd/bag-of-noids/answer_noids.go).
// Each question is drawn once and kept, so it looks the same after a reload. The file
// has only drawings: a question is known by its hash, never by its words.
import { createHash } from 'node:crypto';
import { mkdir, readFile, rename, writeFile } from 'node:fs/promises';
import { dirname } from 'node:path';
import { parseAsk } from './public/ask.mjs';
import { normalLook } from './public/noid-look.mjs';
import { readDrawing } from './public/noid-shapes.mjs';

const MOST = 200, AT_ONCE = 3;
const usable = noid => noid?.color && (noid.line || readDrawing(noid.points)) ? (({ line, points, color }) => ({ ...(points ? { points } : { line }), color }))(normalLook(noid)) : null;

export function answerNoids(file, draw) {
  const drawn = new Map(), waiting = new Map(); let ready, saving = Promise.resolve();
  const load = async () => {
    try { for (const [key, noids] of Object.entries(JSON.parse(await readFile(file, 'utf8')).drawn)) if (Array.isArray(noids)) drawn.set(key, noids.map(usable)); } catch {} // none yet
  };
  const save = () => file && (saving = saving.then(async () => {
    await mkdir(dirname(file), { recursive: true, mode: 0o700 });
    await writeFile(file + '.tmp', JSON.stringify({ version: 1, drawn: Object.fromEntries(drawn) }), { mode: 0o600 }); await rename(file + '.tmp', file);
  }).catch(() => {})); // it is only drawn again
  // With `fresh` false only a drawing it already has is given.
  return async (source, fresh) => {
    const ask = parseAsk(source); if (!ask) return [];
    await (ready ||= file ? load() : Promise.resolve());
    const key = createHash('sha256').update(JSON.stringify([ask.question, ask.options])).digest('hex').slice(0, 32);
    if (drawn.has(key)) return drawn.get(key);
    // every open window asks about the same question; the model answers once.
    if (waiting.has(key)) return waiting.get(key);
    if (!fresh || waiting.size >= AT_ONCE) return [];
    const work = draw({ question: ask.question, answers: ask.options }).then(({ noids } = {}) => {
      if (!Array.isArray(noids) || noids.length !== ask.options.length) return []; // switched off
      drawn.set(key, noids.map(usable)); while (drawn.size > MOST) drawn.delete(drawn.keys().next().value);
      save(); return drawn.get(key);
    }).catch(() => []).finally(() => waiting.delete(key));
    waiting.set(key, work); return work;
  };
}
