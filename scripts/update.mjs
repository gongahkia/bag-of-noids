// Brings a source checkout up to date and restarts the background service if
// it is installed: `make update`. It refuses to run over local changes, only
// fast-forwards, and leaves chats, memory and settings where they are.
import { execFileSync } from "node:child_process";
import { existsSync } from "node:fs";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const run = (command, args, options = {}) => execFileSync(command, args, { cwd: root, encoding: "utf8", stdio: options.quiet ? ["ignore", "pipe", "pipe"] : "inherit" });

export function plan({ dirty, behind, serviceInstalled }) {
  if (dirty) return { ok: false, message: "This checkout has local changes. Commit or stash them, then run make update again." };
  const steps = [];
  if (behind) steps.push("pull");
  steps.push("build");
  if (serviceInstalled) steps.push("service");
  return { ok: true, steps };
}

async function main() {
  if (!existsSync(new URL("../.git", import.meta.url))) {
    console.error("This copy came from a release bundle. Download the newest bundle, unpack it in place of this folder, and run node web/service.mjs install if you use the background service.");
    process.exitCode = 1;
    return;
  }
  const dirty = run("git", ["status", "--porcelain", "--untracked-files=no"], { quiet: true }).trim() !== "";
  if (!dirty) run("git", ["fetch", "--quiet"], { quiet: true });
  let behind = false;
  try { behind = Number(run("git", ["rev-list", "--count", "HEAD..@{upstream}"], { quiet: true }).trim()) > 0; } catch {}
  const { serviceSpec } = await import("../web/service.mjs");
  const next = plan({ dirty, behind, serviceInstalled: existsSync(serviceSpec().file) });
  if (!next.ok) { console.error(next.message); process.exitCode = 1; return; }
  if (next.steps.includes("pull")) run("git", ["merge", "--ff-only", "@{upstream}"]);
  else console.log("Already up to date; rebuilding.");
  run("make", ["build"]);
  if (next.steps.includes("service")) {
    // Reinstalling records the current Node and restarts the service; open
    // windows offer a reload once they reconnect.
    run(process.execPath, ["web/service.mjs", "install"]);
  }
  console.log("Hot Cross Buns is up to date.");
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) main().catch(error => { console.error(error.message); process.exitCode = 1; });
