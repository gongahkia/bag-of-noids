import { test } from "node:test";
import assert from "node:assert/strict";
import { googleOAuthFlags } from "./google-oauth-build.mjs";

test("distribution OAuth is optional, paired and cannot inject linker flags", () => {
  assert.deepEqual(googleOAuthFlags({}), []);
  const env = { BAG_OF_NOIDS_GOOGLE_DESKTOP_CLIENT_ID: "123-fixture.apps.googleusercontent.com", BAG_OF_NOIDS_GOOGLE_DESKTOP_CLIENT_SECRET: "fixture-only" };
  assert.equal(googleOAuthFlags(env).length, 2);
  for (const patch of [{ BAG_OF_NOIDS_GOOGLE_DESKTOP_CLIENT_SECRET: "" }, { BAG_OF_NOIDS_GOOGLE_DESKTOP_CLIENT_ID: "" }, { BAG_OF_NOIDS_GOOGLE_DESKTOP_CLIENT_SECRET: "x -X main.version=bad" }, { BAG_OF_NOIDS_GOOGLE_DESKTOP_CLIENT_ID: "https://example.com" }]) {
    assert.throws(() => googleOAuthFlags({ ...env, ...patch }), /Configure both/);
  }
});
