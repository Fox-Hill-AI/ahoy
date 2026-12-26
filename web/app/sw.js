// Runs when Ahoy is closed: it shows a notification for a call or a message.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', e => e.waitUntil(self.clients.claim()));

self.addEventListener('push', e => {
  let m = {};
  try { m = e.data.json(); } catch { /* shown as plain news below */ }
  e.waitUntil(show(m));
});

async function show(m) {
  const ring = m.kind === 'ring', stop = m.kind === 'stop';
  // The news of how a call went takes the place of "is calling", without a sound.
  await self.registration.showNotification(m.title || 'Ahoy', {
    body: m.body || (ring ? 'Tap to answer' : ''),
    tag: m.call ? 'call-' + m.call : m.kind || 'news',
    renotify: ring,
    silent: stop,
    requireInteraction: ring,
    icon: 'img/icon-192.png',
    badge: 'img/badge.png',
    ...(stop ? {} : { vibrate: ring ? [400, 200, 400, 1000, 400, 200, 400] : [200] }), // a silent one may not name a vibration
    data: m,
  });
}

self.addEventListener('notificationclick', e => {
  e.notification.close();
  e.waitUntil((async () => {
    const at = e.notification.data?.at || '';
    for (const c of await self.clients.matchAll({ type: 'window', includeUncontrolled: true })) {
      await c.focus();
      if (at) c.postMessage({ at });
      return;
    }
    await self.clients.openWindow(at ? './#' + at : './');
  })());
});
