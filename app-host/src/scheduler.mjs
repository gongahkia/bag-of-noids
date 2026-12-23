import { dataFolder } from './names.mjs';
import { spawn } from "node:child_process";
import { closeSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { openLog } from "./logs.mjs";

const alive = pid => { try { process.kill(pid, 0); return true; } catch (error) { return error.code === "EPERM"; } };

// Keeps the job supervisor running while the app is open. It restarts after
// an exit with growing pauses, defers to a supervisor that already holds the
// profile lock (the login service), and reports whether scheduling is alive.
export class SchedulerKeeper {
  static backoff = [5_000, 15_000, 60_000, 300_000];
  static stalledAfter = 120_000;
  static checkEvery = 15_000;
  child;
  restarts = 0;
  lastExit = "";
  #stopping = false;
  #timer;
  #startedAt = 0;
  #cached;
  #cachedAt = 0;
  #watcher;
  constructor({ binary, cwd, env, stateRoot, logDir, spawner = spawn, now = Date.now }) {
    Object.assign(this, { binary, cwd, env, logDir, spawner, now });
    this.jobsRoot = join(stateRoot, dataFolder(stateRoot), "jobs");
  }
  get pid() { return this.child?.pid; }
  #lockOwner() {
    try {
      const pid = Number.parseInt(readFileSync(join(this.jobsRoot, "supervisor.lock"), "utf8").trim(), 10);
      return pid > 0 && pid !== this.child?.pid && alive(pid) ? pid : 0;
    } catch { return 0; }
  }
  #heartbeat() {
    try { return statSync(join(this.jobsRoot, "supervisor.heartbeat")).mtimeMs; } catch { return 0; }
  }
  #later(delay) {
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => this.start(), delay);
    this.#timer.unref?.();
  }
  start() {
    if (this.#stopping || this.child) return;
    if (this.#lockOwner()) { this.#later(SchedulerKeeper.checkEvery); return; }
    let log;
    try { log = openLog(this.logDir, "scheduler"); } catch {}
    const output = log ? log.fd : "ignore";
    const child = this.spawner(this.binary, ["job", "supervisor"], { cwd: this.cwd, env: this.env, stdio: ["ignore", output, output], windowsHide: true });
    if (log) closeSync(log.fd);
    this.child = child;
    this.#startedAt = this.now();
    child.on("error", error => { this.lastExit = error.message; });
    child.once("close", (code, signal) => {
      if (this.child !== child) return;
      this.child = undefined;
      this.#cached = undefined;
      if (this.#stopping) return;
      // A run that lasted ten minutes was healthy; start the pauses over.
      if (this.now() - this.#startedAt > 600_000) this.restarts = 0;
      this.lastExit = this.lastExit || (signal ? `stopped by ${signal}` : `exited with code ${code}`);
      const delay = SchedulerKeeper.backoff[Math.min(this.restarts, SchedulerKeeper.backoff.length - 1)];
      this.restarts++;
      this.#later(delay);
    });
  }
  // Cached briefly: the app asks on every state change, including while a
  // reply streams.
  status() {
    const now = this.now();
    if (this.#cached && now - this.#cachedAt < 5_000) return this.#cached;
    this.#cachedAt = now;
    return this.#cached = this.#read();
  }
  // Calls onChange when the notice changes without any other app change.
  watch(onChange, every = 30_000) {
    let last = this.status().notice;
    this.#watcher = setInterval(() => {
      const notice = this.status().notice;
      if (notice !== last) { last = notice; onChange(); }
    }, every);
    this.#watcher.unref?.();
  }
  #read() {
    const beat = this.#heartbeat(), now = this.now();
    const owner = this.child ? "app" : this.#lockOwner() ? "service" : "";
    const fresh = beat && now - beat < SchedulerKeeper.stalledAfter;
    // A new supervisor has not ticked yet; give it until the stall limit.
    const starting = owner === "app" && now - this.#startedAt < SchedulerKeeper.stalledAfter;
    const state = this.#stopping ? "off" : owner && (fresh || starting) ? "running" : owner ? "stalled" : "restarting";
    const notice = state === "stalled" ? "Scheduled tasks may be late: the scheduler has stopped responding." :
      state === "restarting" && this.restarts >= 2 ? "Scheduled tasks are paused: the scheduler stopped and Noids is restarting it." : "";
    return { state, owner, heartbeat: beat ? new Date(beat).toISOString() : "", restarts: this.restarts, lastExit: this.lastExit, notice };
  }
  // A supervisor that exits while the app closes must not be started again: it
  // would hold the profile lock against the next copy of the app.
  closing() {
    this.#stopping = true;
    clearTimeout(this.#timer);
    clearInterval(this.#watcher);
  }
  async stop() {
    this.closing();
    const child = this.child;
    if (!child || child.exitCode !== null || child.signalCode !== null) return;
    await new Promise(resolve => {
      const force = setTimeout(() => child.kill("SIGKILL"), 5000);
      child.once("close", () => { clearTimeout(force); resolve(); });
      child.kill("SIGTERM");
    });
  }
}
