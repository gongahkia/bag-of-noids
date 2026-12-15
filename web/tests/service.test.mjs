import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { SERVICE_LABEL, SYSTEMD_UNIT, WINDOWS_TASK, install, remove, serviceFile, serviceSpec, stableNode, status } from "../service.mjs";

const env = { PATH: "/opt/agents/bin:/usr/bin", CODEX_HOME: "/x/codex & co", SECRET_TOKEN: "never-copied" };

test("each platform's service keeps the user's PATH and never copies unrelated secrets", () => {
  for (const platform of ["darwin", "linux", "win32"]) {
    const spec = serviceSpec({ env, platform, home: "/home/u", node: "/usr/bin/node" });
    const file = serviceFile(spec);
    assert.match(file, /opt\/agents\/bin/, platform);
    assert.match(file, /HOT_CROSS_BUNS_WEB_SERVICE/, platform);
    assert.doesNotMatch(file, /never-copied/, platform);
    assert.match(file, /main\.mjs/, platform);
  }
  const mac = serviceFile(serviceSpec({ env, platform: "darwin", home: "/Users/u", node: "/usr/bin/node" }));
  assert.match(mac, /<string>\/x\/codex &amp; co<\/string>/);
  assert.match(mac, /<key>RunAtLoad<\/key><true\/>/);
  const linux = serviceFile(serviceSpec({ env, platform: "linux", home: "/home/u", node: "/usr/bin/node" }));
  assert.match(linux, /Restart=on-failure/);
  assert.match(linux, /WantedBy=default\.target/);
  assert.match(serviceFile(serviceSpec({ env, platform: "win32", home: "C:\\Users\\u", node: "C:\\node.exe" })), /goto run/);
});

test("install writes a private service file and starts it; remove stops and deletes it", async () => {
  const home = mkdtempSync(join(tmpdir(), "hcb-service-"));
  for (const platform of ["darwin", "linux", "win32"]) {
    const spec = serviceSpec({ env: { PATH: "/usr/bin", HOT_CROSS_BUNS_WEB_USER_DATA: join(home, platform, "data"), APPDATA: join(home, "appdata"), XDG_CONFIG_HOME: join(home, platform, "config"), HOT_CROSS_BUNS_WEB_PORT: "9" }, platform, home: join(home, platform), node: "/usr/bin/node" });
    const calls = [];
    const runner = (command, args) => { calls.push([command, ...args].join(" ")); return ""; };
    install(spec, { runner });
    assert.equal(readFileSync(spec.file, "utf8"), serviceFile(spec));
    const started = { darwin: "launchctl bootstrap", linux: "systemctl --user enable --now " + SYSTEMD_UNIT, win32: "schtasks /Create /F /SC ONLOGON" };
    assert.ok(calls.some(call => call.startsWith(started[platform])), platform + ": " + calls.join(" | "));
    const value = await status(spec, { fetcher: async () => ({ ok: false }) });
    assert.deepEqual([value.installed, value.current, value.running], [true, true, false]);
    calls.length = 0;
    remove(spec, { runner });
    assert.equal(existsSync(spec.file), false);
    const stopped = { darwin: "launchctl bootout", linux: "systemctl --user disable --now", win32: "schtasks /Delete /F /TN " + WINDOWS_TASK };
    assert.ok(calls.some(call => call.startsWith(stopped[platform])), platform + ": " + calls.join(" | "));
  }
  assert.equal(SERVICE_LABEL, "com.hot-cross-buns.web");
});

test("Settings can turn running in the background on and off", { timeout: 45000 }, async () => {
  const { fixture } = await import("./fixture.mjs");
  const app = await fixture();
  const call = async body => {
    const response = await fetch(app.url + "/api/action", { method: "POST", headers: { "Content-Type": "application/json", Origin: app.url }, body: JSON.stringify({ op: "background-service", ...body }) });
    return [response.status, await response.json()];
  };
  try {
    assert.deepEqual((await call({ action: "status" }))[1].installed, false);
    assert.equal((await call({ action: "install" }))[1].installed, true);
    assert.equal((await call({ action: "status" }))[1].installed, true);
    assert.equal((await call({ action: "remove" }))[1].installed, false);
    assert.equal((await call({ action: "delete-everything" }))[0], 400);
  } finally { await app.close(); }
});

test("the service uses a stable Node link that follows upgrades when one points at the same Node", () => {
  const links = { "/opt/homebrew/bin/node": "/opt/homebrew/Cellar/node/24.1.0/bin/node", "/opt/homebrew/Cellar/node/24.1.0/bin/node": "/opt/homebrew/Cellar/node/24.1.0/bin/node",
    "/Users/u/.nvm/versions/node/v22.0.0/bin/node": "/Users/u/.nvm/versions/node/v22.0.0/bin/node" };
  const real = path => { if (!(path in links)) throw new Error("missing"); return links[path]; };
  assert.equal(stableNode("/opt/homebrew/Cellar/node/24.1.0/bin/node", { platform: "darwin", real }), "/opt/homebrew/bin/node");
  assert.equal(stableNode("/Users/u/.nvm/versions/node/v22.0.0/bin/node", { platform: "darwin", real }), "/Users/u/.nvm/versions/node/v22.0.0/bin/node", "a different Node on the stable link is never substituted");
  assert.equal(stableNode("C:\\node.exe", { platform: "win32", real }), "C:\\node.exe");
});
