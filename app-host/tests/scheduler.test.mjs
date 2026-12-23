import { test } from "node:test";
import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import { mkdtemp, mkdir, rm, writeFile, readFile, utimes } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { SchedulerKeeper } from "../src/scheduler.mjs";
import { appender, openLog } from "../src/logs.mjs";
import { closeSync } from "node:fs";

class Child extends EventEmitter {
  static next = 50_000;
  pid = Child.next++; exitCode = null; signalCode = null;
  kill(signal) { this.signalCode = signal; this.emit("close", null, signal); }
  exit(code) { this.exitCode = code; this.emit("close", code, null); }
}

async function setup(t) {
  const root = await mkdtemp(join(tmpdir(), "noids-scheduler-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  const jobs = join(root, "state", "bag-of-noids", "jobs");
  await mkdir(jobs, { recursive: true });
  const children = [];
  let clock = 1_000_000;
  const keeper = new SchedulerKeeper({ binary: "/bin/noids", cwd: root, env: {}, stateRoot: join(root, "state"), logDir: join(root, "logs"),
    spawner: (binary, args, options) => { const child = new Child(); child.args = args; child.options = options; children.push(child); return child; },
    now: () => clock });
  t.after(() => keeper.stop());
  return { root, jobs, keeper, children, tick: ms => { clock += ms; }, at: () => clock };
}

test("the scheduler restarts after an exit with growing pauses and logs to a file", async t => {
  const { keeper, children, tick, root } = await setup(t);
  t.mock.timers.enable({ apis: ["setTimeout"] });
  keeper.start();
  assert.equal(children.length, 1);
  assert.deepEqual(children[0].args, ["job", "supervisor"]);
  assert.equal(typeof children[0].options.stdio[1], "number", "output goes to a log file");
  children[0].exit(1);
  assert.equal(keeper.status().state, "restarting");
  t.mock.timers.tick(SchedulerKeeper.backoff[0]);
  assert.equal(children.length, 2);
  children[1].exit(1);
  t.mock.timers.tick(SchedulerKeeper.backoff[0]);
  assert.equal(children.length, 2, "the second pause is longer");
  t.mock.timers.tick(SchedulerKeeper.backoff[1]);
  assert.equal(children.length, 3);
  children[2].exit(1);
  tick(10_000);
  assert.match(keeper.status().notice, /Scheduled tasks are paused/);
  assert.equal(keeper.status().lastExit, "exited with code 1");
  await readFile(join(root, "logs", "scheduler.log"));
});

test("a supervisor that already holds the lock is left in charge", async t => {
  const { keeper, children, jobs } = await setup(t);
  await writeFile(join(jobs, "supervisor.lock"), String(process.pid) + "\n");
  await writeFile(join(jobs, "supervisor.heartbeat"), new Date().toISOString());
  keeper.start();
  assert.equal(children.length, 0);
  assert.deepEqual([keeper.status().state, keeper.status().owner], ["running", "service"]);
});

test("a missing heartbeat is reported as stalled once the start grace has passed", async t => {
  const { keeper, children, jobs, tick, at } = await setup(t);
  keeper.start();
  assert.equal(keeper.status().state, "running", "a new supervisor gets time for its first tick");
  tick(SchedulerKeeper.stalledAfter + 6_000);
  assert.equal(keeper.status().state, "stalled");
  assert.match(keeper.status().notice, /stopped responding/);
  const beat = join(jobs, "supervisor.heartbeat");
  await writeFile(beat, "");
  await utimes(beat, at() / 1000, at() / 1000);
  tick(6_000);
  assert.equal(keeper.status().state, "running");
  assert.equal(keeper.status().notice, "");
  assert.equal(children.length, 1);
});

test("stopping the app stops its own scheduler and does not restart it", async t => {
  const { keeper, children } = await setup(t);
  keeper.start();
  await keeper.stop();
  assert.equal(children[0].signalCode, "SIGTERM");
  keeper.start();
  assert.equal(children.length, 1);
  assert.equal(keeper.status().state, "off");
});

test("logs rotate past their limit and keep one older file", async t => {
  const root = await mkdtemp(join(tmpdir(), "noids-logs-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  const log = appender(root, "chat", 64);
  for (let i = 0; i < 10; i++) log.write("x".repeat(20) + "\n");
  log.close();
  assert.ok((await readFile(join(root, "chat.1.log"), "utf8")).length > 64);
  assert.ok((await readFile(join(root, "chat.log"), "utf8")).length <= 64 + 21);
  const { fd } = openLog(root, "chat", 1);
  closeSync(fd);
  assert.equal(await readFile(join(root, "chat.log"), "utf8"), "", "opening an oversized log starts a new file");
});

test("a scheduler that exits while the app is closing is not started again", async t => {
  const { keeper, children } = await setup(t);
  t.mock.timers.enable({ apis: ["setTimeout"] });
  keeper.start();
  keeper.closing();
  children[0].exit(0);
  t.mock.timers.tick(SchedulerKeeper.backoff.at(-1));
  assert.equal(children.length, 1);
});
