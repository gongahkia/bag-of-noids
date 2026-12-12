import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, mkdir, readFile, writeFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { watchPhoneOutbox } from '../phone-outbox.mjs';

test('scheduled updates reach the phone once, across restarts and a recreated outbox', async () => {
  const root = await mkdtemp(join(tmpdir(), 'hcb-phone-outbox-'));
  try {
    const stateRoot = join(root, 'state'), userData = join(root, 'app');
    await mkdir(join(stateRoot, 'hot-cross-buns'), { recursive: true });
    const write = (items, next) => writeFile(join(stateRoot, 'hot-cross-buns', 'phone-outbox.json'), JSON.stringify({ version: 1, next, items }));
    const item = (seq, id) => ({ seq, id, title: 'Job ' + id, body: 'Done ' + id });
    const sent = [];
    const start = () => watchPhoneOutbox({ stateRoot, userData, notify: message => { sent.push(message); }, interval: 60000 });

    const empty = join(root, 'empty');
    const first = watchPhoneOutbox({ stateRoot: empty, userData: join(root, 'app-empty'), notify: message => { sent.push(message); }, interval: 60000 });
    await first.tick();
    await mkdir(join(empty, 'hot-cross-buns'), { recursive: true });
    await writeFile(join(empty, 'hot-cross-buns', 'phone-outbox.json'), JSON.stringify({ version: 1, next: 2, items: [item(1, 'first')] }));
    await first.tick();
    first.stop();
    assert.deepEqual(sent.splice(0).map(m => m.tag), ['update:first'], 'the first update after a fresh start is pushed');

    await write([item(1, 'old')], 2);
    let watcher = start();
    await watcher.tick();
    assert.deepEqual(sent, [], 'updates from before the first start are not pushed');

    await write([item(1, 'old'), item(2, 'a'), item(3, 'b')], 4);
    await watcher.tick(); await watcher.tick();
    assert.deepEqual(sent.map(m => m.tag), ['update:a', 'update:b']);
    assert.equal(sent[0].title, 'Job a');
    watcher.stop();

    watcher = start();
    await watcher.tick();
    assert.equal(sent.length, 2, 'a restart does not repeat updates');
    await write([item(1, 'old'), item(2, 'a'), item(3, 'b'), item(4, 'c')], 5);
    await watcher.tick();
    assert.deepEqual(sent.map(m => m.tag).slice(2), ['update:c'], 'updates written while stopped are delivered after restart');

    await write([item(1, 'fresh')], 2);
    await watcher.tick();
    assert.equal(sent.at(-1).tag, 'update:fresh', 'a recreated outbox is read from the start');
    watcher.stop();

    sent.length = 0;
    await write([item(1, 'replacement')], 2);
    watcher = start();
    await watcher.tick();
    await write([item(1, 'new'), item(2, 'newer')], 3);
    await watcher.tick();
    await watcher.tick();
    assert.deepEqual(sent.map(m => m.tag), ['update:replacement', 'update:new', 'update:newer'],
      'a recreated outbox can reach or pass the saved sequence between polls');
    watcher.stop();
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('a sequence-only cursor upgrades without replaying an earlier update', async t => {
  const root = await mkdtemp(join(tmpdir(), 'hcb-phone-outbox-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  await mkdir(join(root, 'hot-cross-buns'));
  const cursor = join(root, 'phone-outbox-cursor.json');
  await writeFile(cursor, JSON.stringify({ version: 1, seq: 1 }));
  await writeFile(join(root, 'hot-cross-buns', 'phone-outbox.json'), JSON.stringify({
    version: 1, next: 2, items: [{ seq: 1, id: 'known', body: 'private text' }],
  }));
  const sent = [];
  const watcher = watchPhoneOutbox({ stateRoot: root, userData: root, notify: message => sent.push(message) });
  await watcher.tick();
  await watcher.stop();
  assert.deepEqual(sent, []);
  assert.deepEqual(JSON.parse(await readFile(cursor, 'utf8')), { version: 1, seq: 1, id: 'known' });
});

test('shutdown finishes the current push and leaves the rest of the batch for restart', async t => {
  const root = await mkdtemp(join(tmpdir(), 'hcb-phone-outbox-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  await mkdir(join(root, 'hot-cross-buns'));
  const start = notify => watchPhoneOutbox({ stateRoot: root, userData: root, notify });
  const sent = [], started = Promise.withResolvers(), release = Promise.withResolvers();
  const watcher = start(message => { sent.push(message.tag); started.resolve(); return release.promise; });
  await watcher.tick();
  await writeFile(join(root, 'hot-cross-buns', 'phone-outbox.json'), JSON.stringify({
    version: 1, next: 3, items: [{ seq: 1, id: 'first' }, { seq: 2, id: 'second' }],
  }));
  const pending = watcher.tick();
  await started.promise;
  assert.equal(watcher.tick(), pending, 'overlapping polls share the same delivery');
  const stopped = watcher.stop();
  release.resolve();
  await stopped;
  assert.deepEqual(sent, ['update:first']);
  const restarted = start(message => sent.push(message.tag));
  await restarted.tick();
  await restarted.stop();
  assert.deepEqual(sent, ['update:first', 'update:second']);
});
