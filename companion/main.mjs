import { resolve } from 'node:path';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { backendStateDirectory } from '../app-host/src/platform.mjs';
import { adoptEnvironment } from '../app-host/src/names.mjs';
import { createCompanion } from './server.mjs';

const [binaryPath, workspacePath, tokenFile, port = '7341'] = process.argv.slice(2);
if (!binaryPath || !workspacePath || !tokenFile || !/^\d+$/.test(port) || Number(port) > 65535) {
  throw new Error('Usage: node companion/main.mjs RUNTIME WORKSPACE TOKEN_FILE [PORT]');
}
const binary = resolve(binaryPath), workspace = resolve(workspacePath);
const env = adoptEnvironment();
const companion = createCompanion({ binary, workspace, tokenFile: resolve(tokenFile), env, origin: env.BAG_OF_NOIDS_COMPANION_ORIGIN });
const address = await companion.listen(Number(port));
console.log(`Bag of Noids companion listening on 127.0.0.1:${address.port}. Client disconnects leave work running.`);

let child, retry, closing;
function startScheduler() {
  // The native supervisor claims this profile before executing any job. A
  // desktop service may already own it; retry so the companion can take over
  // when that service exits. Only stop the process this companion launched.
  const scheduler = spawn(binary, ['job', 'supervisor'], {
    cwd: workspace,
    env: { ...env, BAG_OF_NOIDS_INTERNAL_COMMANDS: '1', BAG_OF_NOIDS_STATE_DIR: backendStateDirectory(env, workspace) },
    stdio: ['ignore', 'inherit', 'inherit'],
    windowsHide: true,
  });
  child = scheduler;
  scheduler.on('error', () => {});
  scheduler.once('close', () => {
    child = undefined;
    if (!closing) retry = setTimeout(startScheduler, 30000);
  });
}
if (env.BAG_OF_NOIDS_COMPANION_RUN_SCHEDULER === '1') startScheduler();

async function close() {
  clearTimeout(retry);
  if (!child) return companion.close();
  const exited = new Promise(resolve => child.once('close', resolve));
  child.kill('SIGTERM');
  await Promise.all([companion.close(), exited]);
}
for (const signal of ['SIGTERM', 'SIGINT']) process.once(signal, () => {
  closing ??= close().catch(error => { console.error(error.message); process.exitCode = 1; });
});
