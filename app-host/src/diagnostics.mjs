import { open, readdir, stat } from "node:fs/promises";
import { arch, platform, release, totalmem } from "node:os";
import { join } from "node:path";

// Patterns for credentials that commonly appear in error output. The file
// is saved locally for the person to read before choosing to share it.
const secrets = [
  /\b(sk|pk|rk)-[A-Za-z0-9_-]{12,}/g, /\bgh[pousr]_[A-Za-z0-9]{20,}/g, /\bxox[abpr]-[A-Za-z0-9-]{10,}/g,
  /\bAIza[0-9A-Za-z_-]{30,}/g, /\bya29\.[0-9A-Za-z_-]{20,}/g, /\b(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{12,}/gi,
  /\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{5,}/g,
  /((?:api[_-]?key|token|secret|password|authorization)["']?\s*[:=]\s*["']?)[^\s"',;]{6,}/gi,
];

export function redact(text) {
  let out = text;
  for (const pattern of secrets) out = out.replace(pattern, (match, prefix) => (typeof prefix === "string" && /[:=]/.test(prefix) ? prefix : "") + "[redacted]");
  return out;
}

async function tail(path, bytes) {
  const handle = await open(path, "r");
  try {
    const { size } = await handle.stat();
    const length = Math.min(size, bytes), buffer = Buffer.alloc(length);
    await handle.read(buffer, 0, length, size - length);
    const text = buffer.toString("utf8");
    return length < size ? text.slice(text.indexOf("\n") + 1) : text;
  } finally { await handle.close(); }
}

// A plain-text report of this computer and the app's recent logs.
export async function diagnostics({ logDir, snapshot = {}, now = new Date() }) {
  const lines = [
    "Hot Cross Buns diagnostics", `Saved: ${now.toISOString()}`,
    "This file stays on your computer. Read it before sharing; common token formats are masked, but logs can mention file names and errors.", "",
    `System: ${platform()} ${release()} ${arch()}, Node ${process.version}`,
    `Memory: ${Math.round(totalmem() / 2 ** 30)} GB in this computer; the app window uses ${Math.round(process.memoryUsage.rss() / 2 ** 20)} MiB`,
    `Chat: ${snapshot.connection || "unknown"}${snapshot.error ? " · " + snapshot.error : ""}`,
    `Chats working: ${snapshot.allChatsBusy ? "yes" : "no"}`,
  ];
  const scheduler = snapshot.scheduler;
  if (scheduler) lines.push(`Scheduler: ${scheduler.state}${scheduler.owner ? " (" + scheduler.owner + ")" : ""}, last heartbeat ${scheduler.heartbeat || "none"}, restarts ${scheduler.restarts}${scheduler.lastExit ? ", last exit " + scheduler.lastExit : ""}`);
  let names = [];
  try { names = (await readdir(logDir)).filter(name => name.endsWith(".log")).sort(); } catch {}
  for (const name of names) {
    const path = join(logDir, name);
    try {
      const info = await stat(path);
      lines.push("", `== ${name} (${info.size} bytes, updated ${info.mtime.toISOString()}) ==`, await tail(path, 64 * 1024));
    } catch {}
  }
  if (!names.length) lines.push("", "No logs yet.");
  return redact(lines.join("\n")) + "\n";
}
