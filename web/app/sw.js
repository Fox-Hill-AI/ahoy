// Runs when Ahoy is closed: it shows a notification for a call or a message.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', e => e.waitUntil(self.clients.claim()));

self.addEventListener('push', e => {
  let m = {};
  try { m = e.data.json(); } catch { /* shown as plain news below */ }
  const ring = m.kind === 'ring';
  e.waitUntil(self.registration.showNotification(m.title || 'Ahoy', {
    body: m.body || (ring ? 'Tap to answer' : ''),
    tag: ring ? 'call-' + m.call : m.kind || 'news',
    renotify: ring,
    requireInteraction: ring,
    icon: 'img/icon-192.png',
    badge: 'img/badge.png',
    vibrate: ring ? [400, 200, 400, 1000, 400, 200, 400] : [200],
    data: m,
  }));
});

self.addEventListener('notificationclick', e => {
  e.notification.close();
  e.waitUntil((async () => {
    const to = e.notification.data?.kind === 'message' ? './#messages' : './';
    for (const c of await self.clients.matchAll({ type: 'window', includeUncontrolled: true })) { await c.focus(); return; }
    await self.clients.openWindow(to);
  })());
});
