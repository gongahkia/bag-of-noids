import { homedir } from "node:os";
import { existsSync } from "node:fs";
import { spawn } from "node:child_process";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { startWeb } from "./server.mjs";
import { desktopNotify } from "./notifications.mjs";
import { factoryReset } from "./factory-reset.mjs";

try { process.loadEnvFile(fileURLToPath(new URL('../.env', import.meta.url))); }
catch (error) { if (error.code !== 'ENOENT') throw new Error('Cannot load the local application environment.'); }
const env = process.env;
const home = homedir();
const userData = env.HOT_CROSS_BUNS_WEB_USER_DATA || env.HOT_CROSS_BUNS_TERMINAL_USER_DATA || env.HOT_CROSS_BUNS_DESKTOP_USER_DATA ||
  (process.platform === "darwin" ? join(home, "Library", "Application Support", "Hot Cross Buns") :
    join(process.platform === "win32" ? env.APPDATA || home : env.XDG_CONFIG_HOME || join(home, ".config"), "Hot Cross Buns"));
const binary = env.HOT_CROSS_BUNS_WEB_BINARY || fileURLToPath(new URL("../runtime/" +
  (process.platform === "win32" ? "hot-cross-buns-runtime.exe" : "hot-cross-buns-runtime"), import.meta.url));
const workspace = resolve(env.HOT_CROSS_BUNS_WEB_WORKSPACE || env.HOT_CROSS_BUNS_TERMINAL_WORKSPACE || env.HOT_CROSS_BUNS_DESKTOP_WORKSPACE || join(userData, "workspace"));
const port = Number(env.HOT_CROSS_BUNS_WEB_PORT ?? 4317);

if (!Number.isInteger(port) || port < 0 || port > 65535) throw new Error("Choose a valid local port.");
const notifier = join(resolve(binary, '..'), 'HCBNotifications.app', 'Contents', 'MacOS', 'hcb-notifications');
const notifications = process.platform === 'darwin' && existsSync(notifier) ? {
  executable: notifier,
  launch: {
    node: process.execPath, workspace, userData: resolve(userData), binary: resolve(binary),
    environment: Object.fromEntries(['PATH', 'HOT_CROSS_BUNS_CONFIG_DIR', 'XDG_CONFIG_HOME', 'CODEX_HOME',
      'HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL', 'HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_EFFORT'].filter(key => env[key]).map(key => [key, env[key]])),
  },
} : undefined;
let app, resetResult, resetting = false;
// A factory reset stops this server, deletes everything (factory-reset.mjs)
// and starts a fresh one on the same port; the page learns how it went once.
const startOptions = () => ({ binary, workspace, userData, notifications, desktopNotify, startScheduler: true, env,
  factoryReset: () => void reset().catch(error => { console.error(error.message); process.exit(1); }),
  resetResult: () => { const value = resetResult; resetResult = undefined; return value; } });
async function reset() {
  if (resetting) return;
  resetting = true;
  const bound = Number(new URL(app.url).port);
  await app.close();
  try { await factoryReset({ binary, workspace, userData, env }); resetResult = { ok: true }; }
  catch (error) { resetResult = { ok: false, error: error.message }; console.error("Factory reset stopped:", error.message); }
  for (let attempt = 0; ; attempt++) {
    try { app = await startWeb(startOptions(), bound); break; }
    catch (error) { if (error?.code !== "EADDRINUSE" || attempt >= 40) throw error; await new Promise(done => setTimeout(done, 250)); }
  }
  resetting = false;
  console.log("Hot Cross Buns · " + app.url);
}
try {
  app = await startWeb(startOptions(), port);
} catch (error) {
  if (error?.code !== "EADDRINUSE") throw error;
  // The background service (make service-install) or another window already
  // owns this port. Point the user at it instead of failing obscurely.
  console.error(`Hot Cross Buns is already running at http://127.0.0.1:${port}. Open that address, or stop the background service with make service-remove.`);
  process.exit(1);
}
console.log("Hot Cross Buns · " + app.url);
let voicePopup;
if (process.platform === 'darwin' && process.argv.includes('--voice-popup')) {
  const executable = fileURLToPath(new URL('../runtime/HCBVoice.app/Contents/MacOS/hcb-voice-popup', import.meta.url));
  voicePopup = spawn(executable, [app.url, env.HOT_CROSS_BUNS_VOICE_SHORTCUT || 'cmd+shift+space'], {
    env: { HOME: home, TMPDIR: env.TMPDIR || '/tmp' }, stdio: ['pipe', 'ignore', 'inherit'],
  });
  voicePopup.on('error', () => console.error('Could not start the global voice popup. Start it with make run-voice.'));
}
let stopping = false;
for (const signal of ["SIGINT", "SIGTERM"]) process.on(signal, () => {
  if (stopping) return;
  stopping = true;
  voicePopup?.stdin.end();
  void app.close().catch(error => { console.error(error.message); process.exitCode = 1; });
});
