// Shows Web Push notifications from the laptop and opens the app when one is
// tapped. On a paired phone it also keeps a copy of the page's own files
// (never /api/ data), fetched fresh when the laptop answers, so the app can
// open and show its last saved state while the laptop sleeps.
const SHELL = 'noids-shell-v1';
// The copy kept under the app's former name must not be opened again.
const FORMER_SHELL = 'hcb-shell-v1';

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', event => event.waitUntil(Promise.all([self.clients.claim(), caches.delete(FORMER_SHELL)])));

// Sharing from another app (the manifest's share_target) posts here. The
// share is kept in this browser's own storage, never sent anywhere, and the
// app opens at #hcb-share, where the page adds it to the chat's draft
// (public/share-inbox.mjs reads the same store).
const SHARE_LIMIT = { files: 12, bytes: 24 * 1024 * 1024 };
function keepShare(value) {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open('hcb-share', 1);
    request.onupgradeneeded = () => request.result.createObjectStore('pending');
    request.onerror = () => reject(request.error);
    request.onsuccess = () => {
      const db = request.result, tx = db.transaction('pending', 'readwrite');
      tx.objectStore('pending').put(value, 'share');
      tx.oncomplete = () => { db.close(); resolve(); };
      tx.onerror = tx.onabort = () => { db.close(); reject(tx.error); };
    };
  });
}
async function receiveShare(request) {
  try {
    const form = await request.formData();
    const text = name => String(form.get(name) || '').slice(0, 16 * 1024);
    let bytes = 0;
    const files = [];
    for (const file of form.getAll('files')) {
      if (!(file instanceof File) || files.length >= SHARE_LIMIT.files || bytes + file.size > SHARE_LIMIT.bytes) continue;
      bytes += file.size;
      files.push({ name: file.name, type: file.type, blob: file });
    }
    await keepShare({ at: Date.now(), title: text('title'), text: text('text'), url: text('url'), files });
  } catch {}
  return Response.redirect('/#hcb-share', 303);
}

self.addEventListener('fetch', event => {
  const request = event.request, url = new URL(request.url);
  if (request.method === 'POST' && url.origin === self.location.origin && url.pathname === '/share') {
    event.respondWith(receiveShare(request));
    return;
  }
  if (request.method !== 'GET' || url.origin !== self.location.origin || url.pathname.startsWith('/api/') ||
      url.pathname.startsWith('/events/') || url.pathname === '/sw.js' || url.pathname.startsWith('/pair')) return;
  event.respondWith((async () => {
    try {
      // A sleeping laptop behind a private network can hang rather than
      // refuse, so a page load waits at most a few seconds before the copy.
      const response = await (request.mode === 'navigate'
        ? Promise.race([fetch(request), new Promise((_, reject) => setTimeout(() => reject(new Error('timeout')), 6000))])
        : fetch(request));
      // Only plain successful pages and files are kept. A redirect to pairing
      // or a refusal passes through and is never replaced by the copy.
      if (response.ok && response.type === 'basic' && !response.redirected) {
        const copy = response.clone();
        event.waitUntil(caches.open(SHELL).then(cache => cache.put(request.mode === 'navigate' ? '/' : request, copy)).catch(() => {}));
      }
      return response;
    } catch (error) {
      const kept = await caches.match(request.mode === 'navigate' ? '/' : request);
      if (kept) return kept;
      throw error;
    }
  })());
});

self.addEventListener('message', event => {
  if (event.data?.type === 'forget') event.waitUntil(caches.delete(SHELL));
  // The page lists the files it loaded before this worker took control.
  if (event.data?.type === 'keep' && Array.isArray(event.data.urls)) event.waitUntil((async () => {
    const cache = await caches.open(SHELL);
    for (const href of event.data.urls.slice(0, 200)) {
      const url = new URL(href, self.location.origin);
      if (url.origin !== self.location.origin || url.pathname.startsWith('/api/') || url.pathname.startsWith('/events/') || url.pathname.startsWith('/pair')) continue;
      try { const response = await fetch(url, { credentials: 'same-origin' }); if (response.ok && !response.redirected) await cache.put(url.pathname === '/' ? '/' : url, response); } catch {}
    }
  })());
});

// Only this app's own addresses are opened from a notification.
const ownPath = value => typeof value === 'string' && /^\/(#noids-notice=[\w.:%&=+-]{1,600}|#noids-followups)?$/.test(value) ? value : '/';
const buttons = { review: [{ action: 'review', title: 'Review' }], open: [{ action: 'open', title: 'Open chat' }] };

self.addEventListener('push', event => {
  let message = {};
  try { message = event.data ? event.data.json() : {}; } catch {}
  event.waitUntil((async () => {
    const windows = await clients.matchAll({ type: 'window', includeUncontrolled: true });
    if (windows.some(client => client.visibilityState === 'visible' && client.focused)) return;
    await self.registration.showNotification(message.title || 'Bag of Noids', {
      body: message.body || 'Open Bag of Noids to see what changed.', tag: message.tag, icon: '/icon-192.png', badge: '/icon-192.png',
      data: { url: ownPath(message.url) },
      // Shown where the phone supports notification buttons (Android Chrome).
      ...(buttons[message.action] ? { actions: buttons[message.action] } : {}),
    });
  })());
});
// A tap, or its button, opens the chat (and review) the notification is
// about: an open window is brought forward and told where to go.
self.addEventListener('notificationclick', event => {
  event.notification.close();
  const url = ownPath(event.notification.data?.url);
  event.waitUntil((async () => {
    const windows = await clients.matchAll({ type: 'window', includeUncontrolled: true });
    const open = windows.find(client => new URL(client.url).origin === self.location.origin);
    if (open) {
      await open.focus();
      // The page opens #noids-notice addresses itself (see openNotice).
      open.postMessage({ type: 'open', url });
      return;
    }
    return clients.openWindow(url);
  })());
});
