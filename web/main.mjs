import { homedir } from "node:os";
import { existsSync } from "node:fs";
import { spawn } from "node:child_process";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { startWeb } from "./server.mjs";
import { desktopNotify } from "./notifications.mjs";
import { adoptEnvironment, userDataFolder } from "../app-host/src/names.mjs";
import { factoryReset } from "./factory-reset.mjs";

try { process.loadEnvFile(fileURLToPath(new URL('../.env', import.meta.url))); }
catch (error) { if (error.code !== 'ENOENT') throw new Error('Cannot load the local application environment.'); }
const env = adoptEnvironment();
const home = homedir();
const userData = env.BAG_OF_NOIDS_WEB_USER_DATA || env.BAG_OF_NOIDS_TERMINAL_USER_DATA || env.BAG_OF_NOIDS_DESKTOP_USER_DATA || userDataFolder(env, home);
const binary = env.BAG_OF_NOIDS_WEB_BINARY || fileURLToPath(new URL("../runtime/" +
  (process.platform === "win32" ? "bag-of-noids-runtime.exe" : "bag-of-noids-runtime"), import.meta.url));
const workspace = resolve(env.BAG_OF_NOIDS_WEB_WORKSPACE || env.BAG_OF_NOIDS_TERMINAL_WORKSPACE || env.BAG_OF_NOIDS_DESKTOP_WORKSPACE || join(userData, "workspace"));
const port = Number(env.BAG_OF_NOIDS_WEB_PORT ?? 4317);

if (!Number.isInteger(port) || port < 0 || port > 65535) throw new Error("Choose a valid local port.");
const notifier = join(resolve(binary, '..'), 'NoidsNotifications.app', 'Contents', 'MacOS', 'noids-notifications');
const notifications = process.platform === 'darwin' && existsSync(notifier) ? {
  executable: notifier,
  launch: {
    node: process.execPath, workspace, userData: resolve(userData), binary: resolve(binary),
    environment: Object.fromEntries(['PATH', 'BAG_OF_NOIDS_CONFIG_DIR', 'XDG_CONFIG_HOME', 'CODEX_HOME',
      'BAG_OF_NOIDS_CODEX_ORCHESTRATOR_MODEL', 'BAG_OF_NOIDS_CODEX_ORCHESTRATOR_EFFORT'].filter(key => env[key]).map(key => [key, env[key]])),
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
  console.log("Bag of Noids · " + app.url);
}
try {
  app = await startWeb(startOptions(), port);
} catch (error) {
  if (error?.code !== "EADDRINUSE") throw error;
  // The background service (make service-install) or another window already
  // owns this port. Point the user at it instead of failing obscurely.
  console.error(`Bag of Noids is already running at http://127.0.0.1:${port}. Open that address, or stop the background service with make service-remove.`);
  process.exit(1);
}
console.log("Bag of Noids · " + app.url);
let voicePopup;
if (process.platform === 'darwin' && process.argv.includes('--voice-popup')) {
  const executable = fileURLToPath(new URL('../runtime/NoidsVoice.app/Contents/MacOS/noids-voice-popup', import.meta.url));
  voicePopup = spawn(executable, [app.url, env.BAG_OF_NOIDS_VOICE_SHORTCUT || 'cmd+shift+space'], {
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
