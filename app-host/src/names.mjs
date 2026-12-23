// The app was called Hot Cross Buns before it was Bag of Noids. A folder made
// under the old name stays in use, as in internal/names/names.go.
import { lstatSync } from "node:fs";
import { join } from "node:path";

const current = "bag-of-noids", former = "hot-cross-buns";
const title = "Bag of Noids", formerTitle = "Hot Cross Buns";

function pick(root, now, before) {
  try { if (lstatSync(join(root, before)).isDirectory()) return before; } catch {}
  return now;
}

export const dataFolder = root => pick(root, current, former);

// The folder under Application Support, or its like on other systems.
export const appFolder = root => pick(root, title, formerTitle);

// Settings made under the former prefix, for example by an installed
// background service, still count unless the current one is set.
export function adoptEnvironment(env = process.env) {
  const old = "HOT_CROSS_BUNS_";
  for (const [key, value] of Object.entries(env)) {
    if (key.startsWith(old)) env["BAG_OF_NOIDS_" + key.slice(old.length)] ??= value;
  }
  return env;
}

// Where the web app keeps its own files.
export function userDataFolder(env, home, platform = process.platform) {
  const root = platform === "darwin" ? join(home, "Library", "Application Support") :
    platform === "win32" ? env.APPDATA || home : env.XDG_CONFIG_HOME || join(home, ".config");
  return join(root, appFolder(root));
}
