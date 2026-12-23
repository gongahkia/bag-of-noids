import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { adoptEnvironment, dataFolder, userDataFolder } from "../src/names.mjs";

test("folders made before the rename stay in use", t => {
  const root = mkdtempSync(join(tmpdir(), "noids-names-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  assert.equal(dataFolder(root), "bag-of-noids");
  assert.equal(userDataFolder({ XDG_CONFIG_HOME: root }, root, "linux"), join(root, "Bag of Noids"));
  mkdirSync(join(root, "hot-cross-buns")); mkdirSync(join(root, "Hot Cross Buns"));
  assert.equal(dataFolder(root), "hot-cross-buns");
  assert.equal(userDataFolder({ XDG_CONFIG_HOME: root }, root, "linux"), join(root, "Hot Cross Buns"));
});

test("former variables count unless the current one is set", () => {
  const env = adoptEnvironment({ HOT_CROSS_BUNS_A: "old", HOT_CROSS_BUNS_B: "old", BAG_OF_NOIDS_B: "new" });
  assert.equal(env.BAG_OF_NOIDS_A, "old");
  assert.equal(env.BAG_OF_NOIDS_B, "new");
});
