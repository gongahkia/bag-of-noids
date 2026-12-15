// Always-on Hot Cross Buns: install the local web host as a per-user service so
// chat, scheduled work and notifications keep running after the browser tab
// closes. The service runs only while this computer is on and the user is
// signed in. It listens on 127.0.0.1 only, exactly like `make run`.
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

export const SERVICE_LABEL = "com.hot-cross-buns.web";
export const SYSTEMD_UNIT = "hot-cross-buns-web.service";
export const WINDOWS_TASK = "Hot Cross Buns";

// Environment a background service would otherwise lose. PATH matters most:
// login services start with a minimal PATH, so the Codex, Pi and other agent
// CLIs the user installed would not be found.
const CARRIED = ["PATH", "HOT_CROSS_BUNS_CONFIG_DIR", "HOT_CROSS_BUNS_WEB_USER_DATA", "HOT_CROSS_BUNS_WEB_WORKSPACE",
  "HOT_CROSS_BUNS_WEB_PORT", "XDG_CONFIG_HOME", "CODEX_HOME", "HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_MODEL",
  "HOT_CROSS_BUNS_CODEX_ORCHESTRATOR_EFFORT"];

// Node's own path is often a versioned folder (Homebrew's Cellar, nvm, Volta)
// that an upgrade deletes, which would stop the service for good. Prefer a
// stable link that points at the same Node today and follows upgrades.
const STABLE_NODES = { darwin: ["/opt/homebrew/bin/node", "/usr/local/bin/node"], linux: ["/home/linuxbrew/.linuxbrew/bin/node", "/usr/local/bin/node", "/usr/bin/node"] };
export function stableNode(node, { platform = process.platform, real = realpathSync } = {}) {
  let target;
  try { target = real(node); } catch { return node; }
  for (const candidate of STABLE_NODES[platform] || []) {
    if (candidate === node) return node;
    try { if (real(candidate) === target) return candidate; } catch {}
  }
  return node;
}

export function serviceSpec({ env = process.env, platform = process.platform, home = homedir(), node = stableNode(process.execPath) } = {}) {
  const main = fileURLToPath(new URL("./main.mjs", import.meta.url));
  const root = resolve(dirname(main), "..");
  const userData = env.HOT_CROSS_BUNS_WEB_USER_DATA ||
    (platform === "darwin" ? join(home, "Library", "Application Support", "Hot Cross Buns") :
      join(platform === "win32" ? env.APPDATA || home : env.XDG_CONFIG_HOME || join(home, ".config"), "Hot Cross Buns"));
  const environment = Object.fromEntries(CARRIED.filter(key => env[key]).map(key => [key, env[key]]));
  environment.HOT_CROSS_BUNS_WEB_SERVICE = "1";
  const port = Number(env.HOT_CROSS_BUNS_WEB_PORT ?? 4317);
  // systemd keeps the log in the user journal; the others write a file.
  const log = platform === "linux" ? "journalctl --user -u " + SYSTEMD_UNIT : join(userData, "logs", "service.log");
  const file = platform === "darwin" ? join(home, "Library", "LaunchAgents", SERVICE_LABEL + ".plist") :
    platform === "win32" ? join(userData, "service", "hot-cross-buns-web.cmd") :
      join(env.XDG_CONFIG_HOME || join(home, ".config"), "systemd", "user", SYSTEMD_UNIT);
  return { platform, node, main, root, userData, environment, port, log, file, url: "http://127.0.0.1:" + port };
}

const xml = value => String(value).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&apos;");

export function launchAgentPlist(spec) {
  const env = Object.entries(spec.environment).map(([k, v]) => `<key>${xml(k)}</key><string>${xml(v)}</string>`).join("");
  return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>${SERVICE_LABEL}</string>
<key>ProgramArguments</key><array><string>${xml(spec.node)}</string><string>${xml(spec.main)}</string></array>
<key>WorkingDirectory</key><string>${xml(spec.root)}</string>
<key>EnvironmentVariables</key><dict>${env}</dict>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
<key>ThrottleInterval</key><integer>10</integer>
<key>ProcessType</key><string>Interactive</string>
<key>StandardOutPath</key><string>${xml(spec.log)}</string>
<key>StandardErrorPath</key><string>${xml(spec.log)}</string>
</dict></plist>
`;
}

// systemd quoting: wrap in double quotes and escape backslash, quote and %.
const unitQuote = value => '"' + String(value).replace(/\\/g, "\\\\").replace(/"/g, '\\"').replace(/%/g, "%%") + '"';

export function systemdUnit(spec) {
  const env = Object.entries(spec.environment).map(([k, v]) => "Environment=" + unitQuote(k + "=" + v)).join("\n");
  return `[Unit]
Description=Hot Cross Buns local assistant
After=network-online.target

[Service]
Type=simple
WorkingDirectory=${unitQuote(spec.root)}
ExecStart=${unitQuote(spec.node)} ${unitQuote(spec.main)}
${env}
Restart=on-failure
RestartSec=10

[Install]
WantedBy=default.target
`;
}

// Windows: a scheduled task at logon runs this wrapper, which restores the
// environment the task scheduler does not carry and restarts after a crash.
export function windowsScript(spec) {
  const cmdValue = value => String(value).replace(/%/g, "%%").replace(/"/g, "");
  const env = Object.entries(spec.environment).map(([k, v]) => `set "${k}=${cmdValue(v)}"`).join("\r\n");
  return `@echo off\r\n${env}\r\ncd /d "${cmdValue(spec.root)}"\r\n:run\r\n"${cmdValue(spec.node)}" "${cmdValue(spec.main)}" >> "${cmdValue(spec.log)}" 2>&1\r\nif errorlevel 1 (timeout /t 10 /nobreak >nul & goto run)\r\n`;
}

export function serviceFile(spec) {
  return spec.platform === "darwin" ? launchAgentPlist(spec) : spec.platform === "win32" ? windowsScript(spec) : systemdUnit(spec);
}

function run(command, args, { allowFailure = false } = {}) {
  try {
    return execFileSync(command, args, { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] });
  } catch (error) {
    if (allowFailure) return "";
    throw new Error(`${command} ${args.join(" ")} failed: ${(error.stderr || error.message || "").toString().trim()}`);
  }
}

// launchd's per-user domain. process.getuid is missing on Windows, where the
// macOS service file is only rendered in tests.
const launchDomain = () => "gui/" + (process.getuid?.() ?? 0);

export function install(spec, { runner = run } = {}) {
  mkdirSync(dirname(spec.file), { recursive: true, mode: 0o700 });
  if (spec.platform !== "linux") mkdirSync(dirname(spec.log), { recursive: true, mode: 0o700 });
  writeFileSync(spec.file, serviceFile(spec), { mode: 0o600 });
  if (spec.platform === "darwin") {
    const domain = launchDomain();
    runner("launchctl", ["bootout", domain + "/" + SERVICE_LABEL], { allowFailure: true });
    runner("launchctl", ["bootstrap", domain, spec.file]);
  } else if (spec.platform === "win32") {
    runner("schtasks", ["/Create", "/F", "/SC", "ONLOGON", "/RL", "LIMITED", "/TN", WINDOWS_TASK, "/TR", `"${spec.file}"`]);
    runner("schtasks", ["/Run", "/TN", WINDOWS_TASK], { allowFailure: true });
  } else {
    runner("systemctl", ["--user", "daemon-reload"]);
    runner("systemctl", ["--user", "enable", "--now", SYSTEMD_UNIT]);
  }
}

export function remove(spec, { runner = run } = {}) {
  if (spec.platform === "darwin") runner("launchctl", ["bootout", launchDomain() + "/" + SERVICE_LABEL], { allowFailure: true });
  else if (spec.platform === "win32") {
    runner("schtasks", ["/End", "/TN", WINDOWS_TASK], { allowFailure: true });
    runner("schtasks", ["/Delete", "/F", "/TN", WINDOWS_TASK], { allowFailure: true });
  } else runner("systemctl", ["--user", "disable", "--now", SYSTEMD_UNIT], { allowFailure: true });
  rmSync(spec.file, { force: true });
  if (spec.platform === "linux") runner("systemctl", ["--user", "daemon-reload"], { allowFailure: true });
}

export async function status(spec, { fetcher = fetch } = {}) {
  const installed = existsSync(spec.file);
  let running = false;
  try {
    const response = await fetcher(spec.url + "/", { signal: AbortSignal.timeout(2000) });
    running = response.ok;
  } catch {}
  const current = installed && readFileSync(spec.file, "utf8") === serviceFile(spec);
  return { installed, current, running, url: spec.url, file: spec.file, log: spec.log, node: spec.node };
}

async function main(argv) {
  const command = argv[0];
  const spec = serviceSpec();
  if (command === "print") {
    process.stdout.write(serviceFile(spec));
    return;
  }
  if (command === "install") {
    install(spec);
    console.log(`Hot Cross Buns now runs in the background while you are signed in.\n  open: ${spec.url}\n  service: ${spec.file}\n  log: ${spec.log}\nTo stop it: make service-remove`);
    return;
  }
  if (command === "remove") {
    remove(spec);
    console.log("Hot Cross Buns no longer runs in the background. Start it with make run when you want it.");
    return;
  }
  if (command === "status") {
    const value = await status(spec);
    console.log(value.running ? `Running at ${value.url}` : "Not running");
    console.log(value.installed ? (value.current ? "Installed to start at sign-in" : "Installed, but from an older checkout or settings: run make service-install again") : "Not installed as a background service");
    console.log("Log: " + value.log);
    return;
  }
  throw new Error("Usage: node web/service.mjs install|remove|status|print");
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main(process.argv.slice(2)).catch(error => {
    console.error(error.message);
    process.exitCode = 1;
  });
}
