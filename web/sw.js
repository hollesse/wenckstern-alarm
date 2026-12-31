// Service Worker: zeigt Push-Nachrichten an und öffnet die App beim Antippen.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (e) => e.waitUntil(self.clients.claim()));

self.addEventListener('push', (e) => {
  let d = {};
  try { d = e.data ? e.data.json() : {}; } catch { d = { body: e.data && e.data.text() }; }
  e.waitUntil(self.registration.showNotification(d.title || 'Wenckstern-Alarm', {
    body: d.body || '',
    tag: d.tag || undefined,
    renotify: !!d.tag,
    icon: '/icon-192.png',
    badge: '/icon-192.png',
    data: { url: d.url || '/' },
  }));
});

self.addEventListener('notificationclick', (e) => {
  e.notification.close();
  const url = new URL(e.notification.data?.url || '/', self.location.origin).href;
  e.waitUntil((async () => {
    const all = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
    for (const c of all) {
      if (c.url.startsWith(self.location.origin)) {
        await c.focus();
        return c.navigate(url).catch(() => {});
      }
    }
    return self.clients.openWindow(url);
  })());
});

// Erneuert ein vom Browser ausgetauschtes Abo, ohne dass jemand die App öffnen muss.
self.addEventListener('pushsubscriptionchange', (e) => {
  e.waitUntil((async () => {
    const opts = e.oldSubscription?.options;
    if (!opts) return;
    const sub = e.newSubscription || await self.registration.pushManager.subscribe(opts);
    if (e.oldSubscription) {
      await fetch('/push/unsubscribe', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ endpoint: e.oldSubscription.endpoint }) });
    }
    await fetch('/push/subscribe', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ...sub.toJSON(), label: 'erneuert' }) });
  })());
});
