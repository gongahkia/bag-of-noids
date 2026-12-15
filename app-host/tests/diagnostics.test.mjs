import assert from "node:assert/strict";
import test from "node:test";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { diagnostics, redact } from "../src/diagnostics.mjs";

test("diagnostics collect recent logs and mask common token formats", async () => {
  const dir = await mkdtemp(join(tmpdir(), "hcb-diag-"));
  try {
    const key = "sk-" + "fixture0123456789abcdef";
    await writeFile(join(dir, "chat.log"), "x".repeat(70 * 1024) + "\nlast line failed with " + key + "\napi_key=fixturesecretvalue\n");
    await writeFile(join(dir, "notes.txt"), "not a log");
    const text = await diagnostics({ logDir: dir, snapshot: { connection: "closed", error: "Hot Cross Buns exited (2).", scheduler: { state: "stalled", owner: "app", heartbeat: "2026-12-15T00:00:00Z", restarts: 2 } }, now: new Date("2026-12-15T01:00:00Z") });
    assert.match(text, /Chat: closed · Hot Cross Buns exited/);
    assert.match(text, /Scheduler: stalled \(app\).*restarts 2/);
    assert.match(text, /== chat\.log/);
    assert.match(text, /last line failed with \[redacted\]/);
    assert.match(text, /api_key=\[redacted\]/);
    assert.doesNotMatch(text, /fixture0123456789|fixturesecretvalue|notes\.txt/);
    assert.ok(text.length < 70 * 1024, "only the end of each log is included");
  } finally { await rm(dir, { recursive: true, force: true }); }
});

test("redaction keeps ordinary text", () => {
  assert.equal(redact("Bearer abcdefghijklmnopqrstu and plain words"), "[redacted] and plain words");
  assert.equal(redact("token: short"), "token: short");
});
