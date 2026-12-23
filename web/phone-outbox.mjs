import { dataFolder } from '../app-host/src/names.mjs';
import { readFile, writeFile, rename, mkdir } from 'node:fs/promises';
import { join } from 'node:path';

// Scheduled jobs run in the Go supervisor, which records each delivered update
// in <state>/bag-of-noids/phone-outbox.json (cmd/bag-of-noids/phone_outbox.go)
// after applying the Notifications setting, quiet hours and mute rules. This
// watcher starts after existing entries on first use and records its position
// after each push attempt finishes.
export function watchPhoneOutbox({ stateRoot, userData, notify, interval = 5000, fromNow = false }) {
  const source = join(stateRoot, dataFolder(stateRoot), 'phone-outbox.json');
  const cursorFile = join(userData, 'phone-outbox-cursor.json');
  let cursor, inflight, stopped = false;

  async function readJSON(path) {
    try { return JSON.parse(await readFile(path, 'utf8')); }
    catch (error) { if (error.code === 'ENOENT' || error instanceof SyntaxError) return undefined; throw error; }
  }
  async function save({ seq, id }) {
    cursor = { seq, id };
    await mkdir(userData, { recursive: true, mode: 0o700 });
    const temporary = cursorFile + '.tmp';
    await writeFile(temporary, JSON.stringify({ version: 1, seq, id }), { mode: 0o600 });
    await rename(temporary, cursorFile);
  }

  // Overlapping calls share the pass in progress.
  function tick() {
    if (stopped) return Promise.resolve();
    return inflight ??= pass().finally(() => { inflight = undefined; });
  }

  async function pass() {
    try {
      if (cursor === undefined && !fromNow) {
        const saved = await readJSON(cursorFile);
        if (Number.isSafeInteger(saved?.seq)) cursor = saved;
      }
      const outbox = await readJSON(source);
      // No outbox yet: every update the supervisor writes from now on is new.
      if (outbox === undefined && cursor === undefined) { await save({ seq: 0 }); return; }
      if (outbox?.version !== 1 || !Array.isArray(outbox.items)) return;
      const items = outbox.items.filter(item => Number.isSafeInteger(item?.seq) && typeof item.id === 'string').sort((a, b) => a.seq - b.seq);
      const latest = items.at(-1) ?? { seq: 0 };
      if (cursor === undefined) { await save(latest); return; }
      // a recreated outbox can reuse the saved sequence before the next poll.
      const previous = items.find(item => item.seq === cursor.seq);
      if (latest.seq < cursor.seq || (previous && cursor.id && previous.id !== cursor.id)) cursor = { seq: 0 };
      else if (previous && !cursor.id) await save(previous); // upgrade sequence-only cursors
      for (const item of items) {
        if (stopped) return;
        if (item.seq <= cursor.seq) continue;
        await notify({ title: String(item.title || 'Scheduled update').slice(0, 120), body: String(item.body || 'Open Bag of Noids to see the update.').slice(0, 240), tag: 'update:' + item.id, notice: { kind: 'update', id: item.id } });
        await save(item);
      }
    } catch (error) {
      console.error('Could not read scheduled updates for paired phones: ' + error.message);
    }
  }

  const timer = setInterval(tick, interval);
  timer.unref?.();
  tick();
  return { tick, stop() { stopped = true; clearInterval(timer); return inflight; } };
}
