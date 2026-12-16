// Something shared to Hot Cross Buns from another app on the phone (the
// Share sheet). The service worker (sw.js) receives the share, keeps it in
// this browser's own storage and opens the app at #hcb-share; the page then
// takes it from here and puts it into the chat's draft. Nothing is sent to
// the laptop until the page attaches it, and a share that could not be
// added stays here until it is.
const NAME = 'hcb-share', STORE = 'pending', KEY = 'share';
export const SHARE_HASH = '#hcb-share';

function open(idb) {
  return new Promise((resolve, reject) => {
    const request = idb.open(NAME, 1);
    request.onupgradeneeded = () => request.result.createObjectStore(STORE);
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}
async function run(idb, mode, action) {
  const db = await open(idb);
  try {
    return await new Promise((resolve, reject) => {
      const tx = db.transaction(STORE, mode), request = action(tx.objectStore(STORE));
      tx.oncomplete = () => resolve(request?.result);
      tx.onerror = tx.onabort = () => reject(tx.error);
    });
  } finally { db.close(); }
}

// The text to put in the draft: title, text and link, without repeating one
// that already contains another (apps often send the link inside the text).
export function shareText({ title = '', text = '', url = '' } = {}) {
  const parts = [];
  for (const part of [title, text, url].map(value => String(value || '').trim()).filter(Boolean)) {
    if (!parts.some(kept => kept.includes(part))) parts.push(part);
  }
  return parts.join('\n');
}

export function shareInbox({ idb = globalThis.indexedDB } = {}) {
  return {
    async peek() {
      if (!idb) return;
      const value = await run(idb, 'readonly', store => store.get(KEY)).catch(() => undefined);
      if (!value || typeof value !== 'object') return;
      const files = (Array.isArray(value.files) ? value.files : []).filter(item => item?.blob instanceof Blob)
        .map(item => new File([item.blob], String(item.name || 'Shared file'), { type: item.type || item.blob.type || '' }));
      return { at: value.at, text: shareText(value), files };
    },
    clear() { return idb ? run(idb, 'readwrite', store => store.delete(KEY)).catch(() => {}) : Promise.resolve(); },
    // Used by tests; sw.js writes the same shape.
    put(value) { return run(idb, 'readwrite', store => store.put(value, KEY)); },
  };
}
