// Anmeldung dieses Geräts für Push-Nachrichten.
(function () {
  const box = document.getElementById('push');
  const key = box.dataset.vapid;
  const isIOS = /iPhone|iPad|iPod/.test(navigator.userAgent) ||
    (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
  const standalone = window.matchMedia('(display-mode: standalone)').matches || navigator.standalone === true;

  function label() {
    const ua = navigator.userAgent;
    const dev = /iPhone/.test(ua) ? 'iPhone' : /iPad/.test(ua) || isIOS ? 'iPad' : /Android/.test(ua) ? 'Android'
      : /Mac/.test(ua) ? 'Mac' : /Windows/.test(ua) ? 'Windows' : /Linux/.test(ua) ? 'Linux' : 'Gerät';
    const br = /Edg\//.test(ua) ? 'Edge' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome'
      : /Safari\//.test(ua) ? 'Safari' : '';
    return standalone ? dev + ' (App)' : (dev + ' ' + br).trim();
  }

  function b64ToBytes(s) {
    const pad = '='.repeat((4 - (s.length % 4)) % 4);
    const raw = atob((s + pad).replace(/-/g, '+').replace(/_/g, '/'));
    return Uint8Array.from(raw, (c) => c.charCodeAt(0));
  }

  function render(state, text) {
    const msg = box.querySelector('.push-msg');
    const btn = box.querySelector('.push-btn');
    msg.textContent = text;
    box.dataset.state = state;
    btn.hidden = !(state === 'off' || state === 'on');
    btn.textContent = state === 'on' ? 'Dieses Gerät abmelden' : 'Benachrichtigungen aktivieren';
    btn.className = 'btn push-btn' + (state === 'off' ? ' btn--primary' : '');
  }

  async function post(path, body) {
    const r = await fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    if (!r.ok) throw new Error(await r.text());
  }

  async function sameKey(sub) {
    const k = sub.options && sub.options.applicationServerKey;
    if (!k) return true;
    const a = new Uint8Array(k), b = b64ToBytes(key);
    return a.length === b.length && a.every((v, i) => v === b[i]);
  }

  async function refresh() {
    if (!('serviceWorker' in navigator) || !('PushManager' in window) || !('Notification' in window)) {
      if (isIOS && !standalone) {
        render('ios', 'Auf iPhone und iPad gehen Benachrichtigungen nur aus der installierten App: In Safari auf Teilen tippen, dann „Zum Home-Bildschirm“, und die App von dort öffnen.');
      } else {
        render('none', 'Dieser Browser kann keine Push-Nachrichten empfangen.');
      }
      return;
    }
    const reg = await navigator.serviceWorker.ready;
    const sub = await reg.pushManager.getSubscription();
    if (Notification.permission === 'denied') {
      render('denied', 'Benachrichtigungen sind für diese Seite blockiert. Erlaube sie in den Einstellungen des Browsers bzw. des Handys und lade die Seite neu.');
      return;
    }
    if (sub && await sameKey(sub)) {
      // Abo bei jedem Öffnen abgleichen, falls der Server es verworfen hat.
      post('/push/subscribe', { ...sub.toJSON(), label: label() }).catch(() => {});
      render('on', 'Dieses Gerät bekommt Alarme.');
    } else {
      render('off', isIOS ? 'Tippe auf den Knopf und erlaube Mitteilungen.' : 'Dieses Gerät bekommt noch keine Alarme.');
    }
  }

  async function toggle() {
    const btn = box.querySelector('.push-btn');
    btn.disabled = true;
    try {
      const reg = await navigator.serviceWorker.ready;
      let sub = await reg.pushManager.getSubscription();
      if (box.dataset.state === 'on' && sub) {
        await post('/push/unsubscribe', { endpoint: sub.endpoint });
        await sub.unsubscribe();
      } else {
        const perm = await Notification.requestPermission();
        if (perm !== 'granted') { await refresh(); return; }
        if (sub && !(await sameKey(sub))) { await sub.unsubscribe(); sub = null; }
        sub = sub || await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: b64ToBytes(key) });
        await post('/push/subscribe', { ...sub.toJSON(), label: label() });
      }
      location.reload();
    } catch (err) {
      render('error', 'Hat nicht geklappt: ' + err.message);
    } finally {
      btn.disabled = false;
    }
  }

  box.querySelector('.push-btn').addEventListener('click', toggle);
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register('/sw.js').catch((e) => render('error', 'Service Worker fehlt: ' + e.message));
  }
  refresh().catch((e) => render('error', e.message));
})();
