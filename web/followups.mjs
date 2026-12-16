// Follow-ups Hot Cross Buns raises in the main chat when you come back: what
// needs you, what is due now, what is blocked and which checks are delayed,
// read from the same local overview as the scheduled attention digest
// (`hot-cross-buns overview --json`; no model calls and no account reads).
// "Not now" hides the items shown until the next day; a new item is raised
// at once.
import { spawn } from 'node:child_process';
import { readFile, writeFile, rename, mkdir } from 'node:fs/promises';
import { dirname } from 'node:path';

// Reads the local overview through the app's own command line.
export function readOverview(host) {
  return new Promise((resolve, reject) => {
    const child = spawn(host.binary, ['overview', '--json'], { cwd: host.workspace,
      env: { ...host.env, HOT_CROSS_BUNS_STATE_DIR: host.backendStateRoot }, stdio: ['ignore', 'pipe', 'ignore'], windowsHide: true });
    let output = '', failed = false;
    const timer = setTimeout(() => { failed = true; child.kill(); }, 15000); timer.unref?.();
    child.stdout.on('data', chunk => { output += chunk; if (output.length > 1024 * 1024) { failed = true; child.kill(); } });
    child.on('error', error => { clearTimeout(timer); reject(error); });
    child.on('close', code => {
      clearTimeout(timer);
      if (code !== 0 || failed) return reject(new Error('The overview could not be read.'));
      try { resolve(JSON.parse(output)); } catch { reject(new Error('The overview could not be read.')); }
    });
  });
}

const SECTIONS = { needs: 'Needs you', next: 'Due now', blocked: 'Blocked', delayed: 'Delayed check' };
const QUIET = 20 * 60 * 60 * 1000, REFRESH = 10 * 60 * 1000, LIMIT = 4;

// The items to raise from an overview, most pressing first.
export function followupItems(overview, now = Date.now()) {
  const items = [];
  for (const id of ['needs', 'next', 'blocked', 'delayed']) {
    const section = (overview?.sections || []).find(value => value?.id === id);
    for (const item of section?.items || []) {
      if (typeof item?.id !== 'string' || typeof item.title !== 'string') continue;
      // "What happens next" counts only once it is due.
      if (id === 'next' && (!item.at || Date.parse(item.at) > now)) continue;
      items.push({ id: id + ':' + item.id, section: SECTIONS[id], kind: String(item.kind || ''),
        title: item.title.slice(0, 200), detail: String(item.detail || '').slice(0, 240) });
    }
  }
  return items;
}

export function followups({ read, file, now = () => Date.now(), changed = () => {} }) {
  let items = [], loadedAt = 0, loading, dismissed = new Map(), ready;
  const load = async () => {
    if (!file) return;
    try {
      const saved = JSON.parse(await readFile(file, 'utf8'));
      if (saved?.version === 1 && saved.dismissed && typeof saved.dismissed === 'object') {
        dismissed = new Map(Object.entries(saved.dismissed).filter(([, at]) => Number.isFinite(at)));
      }
    } catch {}
  };
  const save = async () => {
    if (!file) return;
    const kept = Object.fromEntries([...dismissed].filter(([, at]) => now() - at < QUIET));
    await mkdir(dirname(file), { recursive: true, mode: 0o700 });
    const temporary = file + '.' + process.pid + '.tmp';
    await writeFile(temporary, JSON.stringify({ version: 1, dismissed: kept }), { mode: 0o600 });
    await rename(temporary, file);
  };
  const visible = () => items.filter(item => !(now() - (dismissed.get(item.id) ?? -Infinity) < QUIET)).slice(0, LIMIT);
  return {
    // What the main chat shows now.
    current() { const shown = visible(); return shown.length ? { items: shown } : undefined; },
    // Reads the overview again unless it was read in the last ten minutes.
    async refresh(force = false) {
      ready ||= load();
      await ready;
      if (loading) return loading;
      if (!force && now() - loadedAt < REFRESH) return;
      loading = (async () => {
        try {
          const before = JSON.stringify(visible());
          items = followupItems(await read(), now());
          loadedAt = now();
          if (JSON.stringify(visible()) !== before) changed();
        } catch {
          loadedAt = now(); // a failing overview is retried later, not on every page load
        } finally { loading = undefined; }
      })();
      return loading;
    },
    async dismiss(ids) {
      ready ||= load();
      await ready;
      const shown = new Set(visible().map(item => item.id));
      for (const id of Array.isArray(ids) ? ids : []) if (shown.has(id)) dismissed.set(id, now());
      await save();
      changed();
    },
  };
}
