import { closeSync, mkdirSync, openSync, renameSync, statSync, writeSync } from "node:fs";
import { join } from "node:path";

// Local diagnostic logs, one file per process kind. A file over maxBytes is
// moved to name.1.log when opened, so each kind keeps at most two files.
export const logLimit = 1024 * 1024;

export function openLog(dir, name, maxBytes = logLimit) {
  mkdirSync(dir, { recursive: true, mode: 0o700 });
  const path = join(dir, `${name}.log`);
  try { if (statSync(path).size > maxBytes) renameSync(path, join(dir, `${name}.1.log`)); } catch {}
  return { path, fd: openSync(path, "a", 0o600) };
}

// An appender for output that arrives in chunks. It rotates when the file
// passes maxBytes and never throws: losing a log line must not stop a chat.
export function appender(dir, name, maxBytes = logLimit) {
  let log, written = 0;
  const open = () => { try { log = openLog(dir, name, maxBytes); written = statSync(log.path).size; } catch { log = undefined; } };
  return {
    write(text) {
      if (!log) open();
      if (!log) return;
      try {
        if (written > maxBytes) { closeSync(log.fd); open(); if (!log) return; }
        written += writeSync(log.fd, text);
      } catch {}
    },
    close() { if (log) try { closeSync(log.fd); } catch {} log = undefined; },
  };
}

export const stamp = (text, now = new Date()) => text.split(/\r?\n/).filter(Boolean).map(line => `${now.toISOString()} ${line}\n`).join("");
