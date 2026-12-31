// Ersetzt den Push-Dienst des Browsers. Nachrichten verlassen so nie den Rechner.
exports.mockPush = async (page, { subscribed = false } = {}) => {
  const calls = [];
  await page.route('**/push/*subscribe', async (route) => {
    calls.push({ path: new URL(route.request().url()).pathname, body: route.request().postDataJSON() });
    await route.fulfill({ status: 204 });
  });
  await page.addInitScript((on) => {
    if (on && !sessionStorage.seeded) { sessionStorage.seeded = '1'; sessionStorage.sub = '1'; }
    Object.defineProperty(Notification, 'permission', { get: () => 'granted' });
    Notification.requestPermission = async () => 'granted';
    const sub = {
      endpoint: 'https://push.example/geraet', options: {},
      toJSON: () => ({ endpoint: 'https://push.example/geraet', keys: { p256dh: 'p', auth: 'a' } }),
      unsubscribe: async () => { delete sessionStorage.sub; return true; },
    };
    PushManager.prototype.getSubscription = async () => (sessionStorage.sub ? sub : null);
    PushManager.prototype.subscribe = async () => { sessionStorage.sub = '1'; return sub; };
  }, subscribed);
  return calls;
};
