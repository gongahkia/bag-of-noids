// Phone only. Keeps the last state the phone saw, in this browser's own
// storage, so a sleeping laptop shows it read-only instead of a failed page.
// An unpaired phone deletes it.
const NAME = 'noids-offline', STORE = 'state', KEY = 'last', LIMIT = 4 * 1024 * 1024;

function open(idb) {
  return new Promise((resolve, reject) => {
    const request = idb.open(NAME, 1);
    request.onupgradeneeded = () => request.result.createObjectStore(STORE);
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}
async function transact(idb, mode, run) {
  const db = await open(idb);
  try {
    return await new Promise((resolve, reject) => {
      const tx = db.transaction(STORE, mode), request = run(tx.objectStore(STORE));
      tx.oncomplete = () => resolve(request?.result);
      tx.onerror = tx.onabort = () => reject(tx.error);
    });
  } finally { db.close(); }
}

export function offlineStore({ idb = globalThis.indexedDB, now = Date.now } = {}) {
  let timer, latest;
  const save = async () => {
    timer = undefined;
    const text = JSON.stringify(latest);
    if (!idb || text.length > LIMIT) return;
    await transact(idb, 'readwrite', store => store.put({ at: now(), text }, KEY)).catch(() => {});
  };
  return {
    // At most one write every few seconds while state streams in.
    remember(snapshot, delay = 3000) { latest = snapshot; timer ||= setTimeout(save, delay); },
    async load() {
      if (!idb) return;
      const value = await transact(idb, 'readonly', store => store.get(KEY)).catch(() => undefined);
      if (!value?.text) return;
      try { return { at: value.at, snapshot: JSON.parse(value.text) }; } catch { return; }
    },
    forget() { clearTimeout(timer); timer = undefined; latest = undefined; return idb ? new Promise(resolve => { const r = idb.deleteDatabase(NAME); r.onsuccess = r.onerror = r.onblocked = () => resolve(); }) : Promise.resolve(); },
  };
}

// 'unpaired' (the laptop answered and refused this phone), 'reachable' or
// 'unreachable' (asleep, offline or restarting).
export async function laptopState(fetcher = globalThis.fetch) {
  try {
    // Any answer means the laptop is up; an unpaired phone gets 401. A sleeping
    // laptop behind a private network often hangs instead of refusing.
    const response = await fetcher('/api/offline-probe', { cache: 'no-store', credentials: 'same-origin', signal: AbortSignal.timeout(5000) });
    return response.status === 401 ? 'unpaired' : 'reachable';
  } catch { return 'unreachable'; }
}

export function savedAt(at, locale) {
  const date = new Date(at), today = new Date().toDateString() === date.toDateString();
  return date.toLocaleString(locale, today ? { hour: 'numeric', minute: '2-digit' } : { weekday: 'short', hour: 'numeric', minute: '2-digit' });
}
