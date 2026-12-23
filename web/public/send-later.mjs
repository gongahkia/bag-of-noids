// Phone only. Messages written while the laptop is asleep or unreachable wait
// here, in this browser's own storage, and are sent in order once the laptop
// answers. Each keeps the ID it was given when written, so a message the
// laptop already received is never sent twice. An unpaired phone deletes them.
const NAME = 'noids-send-later', STORE = 'messages';
export const OUTBOX_LIMIT = 20;

function open(idb) {
  return new Promise((resolve, reject) => {
    const request = idb.open(NAME, 1);
    request.onupgradeneeded = () => request.result.createObjectStore(STORE, { keyPath: 'id' });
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

export function sendLater({ idb = globalThis.indexedDB } = {}) {
  return {
    async list() {
      if (!idb) return [];
      const items = await transact(idb, 'readonly', store => store.getAll()).catch(() => []);
      return (items || []).sort((a, b) => a.at - b.at || a.order - b.order);
    },
    put(item) { return transact(idb, 'readwrite', store => store.put(item)); },
    remove(id) { return transact(idb, 'readwrite', store => store.delete(id)); },
    forget() { return idb ? new Promise(resolve => { const r = idb.deleteDatabase(NAME); r.onsuccess = r.onerror = r.onblocked = () => resolve(); }) : Promise.resolve(); },
  };
}

// A message the laptop already took: the chat's latest receipt names its ID.
// (Turns do not carry the ID, so a receipt is the only record of it.)
export function alreadySent(item, state) {
  return state?.uploadResult?.request_id === item.id && !state.uploadResult.error;
}

// Whether a waiting message can go out now: the laptop is connected, its chat
// is the one on screen (a chat's context: conversation:<id>, or the main
// chat's workspace before it has one), and that chat's draft holds nothing a
// plain message would disturb (attachments, a quote, a correction or a task
// reply).
export function readyToSend(item, { connected, context, draft, pending }) {
  if (!connected || item.state !== 'waiting' || item.context !== context) return false;
  if (!draft || pending) return false;
  return !draft.uploads?.length && !draft.correction && !draft.response_quote && !draft.reply_to_task_id && !draft.reply_to_update_id;
}

export function newItem({ text, context, title, now = Date.now(), order = 0, id = crypto.randomUUID() }) {
  return { id, text, context, title: String(title || 'Chat').slice(0, 120), at: now, order, state: 'waiting' };
}

// The chat a context names, for opening it from the phone.
export const contextConversation = context => /^conversation:(.+)$/.exec(context || '')?.[1];
