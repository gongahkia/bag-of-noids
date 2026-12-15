import assert from "node:assert/strict";
import test from "node:test";
import { plan } from "./update.mjs";

test("update refuses local changes and only restarts an installed service", () => {
  assert.equal(plan({ dirty: true, behind: true, serviceInstalled: true }).ok, false);
  assert.deepEqual(plan({ dirty: false, behind: true, serviceInstalled: true }).steps, ["pull", "build", "service"]);
  assert.deepEqual(plan({ dirty: false, behind: false, serviceInstalled: false }).steps, ["build"]);
});
