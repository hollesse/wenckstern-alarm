const { test, expect } = require('@playwright/test');
const apps = require('../apps');
const { mockPush } = require('../push-mock');

test('zeigt Ruhe, wenn alles verkauft ist', async ({ page }) => {
  await page.goto(apps.leer);
  await expect(page.getByText('Gerade nichts zu kaufen')).toBeVisible();
  await expect(page.locator('.offer')).toHaveCount(0);
  await expect(page.locator('.row')).toHaveCount(2);
  await expect(page.locator('.row').first()).toContainText('verkauft');
});

test('hebt ein freies Fahrzeug hervor und verlinkt das Angebot', async ({ page }) => {
  await page.goto(apps.frei);
  const offer = page.locator('.offer');
  await expect(offer).toHaveCount(1);
  await expect(offer).toContainText('Hot Rod Roadster');
  await expect(offer).toContainText('14.500,00 EUR');
  await expect(offer.getByRole('link', { name: 'Zum Angebot' })).toHaveAttribute('href', 'http://localhost:18100/fahrzeug-4.html');
  await expect(offer.locator('img')).toHaveJSProperty('complete', true);
  expect(await offer.locator('img').evaluate((i) => i.naturalWidth)).toBeGreaterThan(0);
});

test('Reservierte gelten nicht als zu kaufen', async ({ page }) => {
  await page.goto(apps.frei);
  await expect(page.locator('.row', { hasText: 'reserviert' })).toHaveCount(1);
});

test('meldet, wenn der Shop nicht lesbar ist', async ({ page }) => {
  await page.goto(apps.kaputt);
  await expect(page.getByRole('alert')).toContainText('Shop antwortet mit Status 503');
  await expect(page.getByText('Noch keine Daten')).toBeVisible();
});

test('schont den Shop bei wiederholtem Prüfen', async ({ page }) => {
  await page.goto(apps.leer);
  await page.getByRole('button', { name: 'Jetzt prüfen' }).click();
  await page.getByRole('button', { name: 'Jetzt prüfen' }).click();
  await expect(page.locator('.notice')).toHaveText('Gerade erst geprüft.');
});

test('Test-Push ohne Gerät sagt, was fehlt', async ({ page }) => {
  await page.goto(apps.leer);
  await page.getByRole('button', { name: 'Benachrichtigungen einstellen' }).click();
  await page.getByRole('button', { name: 'Test-Push' }).click();
  await expect(page.locator('.notice')).toContainText('kein Gerät hat Benachrichtigungen aktiviert');
});

test('Gerät auf der Startseite anmelden, in den Einstellungen abmelden', async ({ page }) => {
  const calls = await mockPush(page);
  await page.goto(apps.leer);
  const cta = page.locator('.push-cta');
  await cta.getByRole('button', { name: 'Benachrichtigungen aktivieren' }).click();
  await expect(cta).toBeHidden();
  await expect(page.getByRole('button', { name: 'Dieses Gerät abmelden' })).toBeHidden();
  expect(calls[0]).toMatchObject({ path: '/push/subscribe', body: { endpoint: 'https://push.example/geraet', keys: { p256dh: 'p', auth: 'a' } } });

  await page.getByRole('button', { name: 'Benachrichtigungen einstellen' }).click();
  await expect(page.getByRole('dialog')).toContainText('Dieses Gerät bekommt Alarme.');
  await page.getByRole('button', { name: 'Dieses Gerät abmelden' }).click();
  await expect(cta).toBeVisible();
  expect(calls.some((c) => c.path === '/push/unsubscribe')).toBe(true);
});

test('Einstellungen öffnen und schließen', async ({ page }) => {
  await page.goto(apps.leer);
  const bell = page.getByRole('button', { name: 'Benachrichtigungen einstellen' });
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeHidden();
  await bell.click();
  await expect(dialog).toBeVisible();
  await dialog.getByRole('button', { name: 'Schließen' }).click();
  await expect(dialog).toBeHidden();
  await bell.click();
  await page.mouse.click(5, 5);
  await expect(dialog).toBeHidden();
});

test('Service Worker zeigt eine Push-Nachricht an', async ({ page, context }) => {
  const cdp = await context.newCDPSession(page);
  const registered = new Promise((ok) => cdp.on('ServiceWorker.workerRegistrationUpdated', (e) => {
    const r = e.registrations.find((x) => x.scopeURL.startsWith(apps.leer));
    if (r) ok(r.registrationId);
  }));
  await cdp.send('ServiceWorker.enable');
  await page.goto(apps.leer);
  await page.evaluate(() => navigator.serviceWorker.ready);
  // Der kopflose Browser verbietet Mitteilungen, deshalb den letzten Schritt mitschneiden.
  const worker = context.serviceWorkers().find((w) => w.url().startsWith(apps.leer));
  await worker.evaluate(() => {
    self.shown = [];
    self.registration.showNotification = async (title, o) => { self.shown.push(`${title} | ${o.body} | ${o.data.url}`); };
  });
  await cdp.send('ServiceWorker.deliverPushMessage', {
    origin: apps.leer, registrationId: await registered,
    data: JSON.stringify({ title: 'Wenckstern: Gebrauchter zu kaufen', body: 'Hot Rod Roadster', tag: 'fahrzeug' }),
  });
  await expect.poll(() => worker.evaluate(() => self.shown)).toEqual(['Wenckstern: Gebrauchter zu kaufen | Hot Rod Roadster | /']);
});

test('ist als App installierbar', async ({ page, request }) => {
  await page.goto(apps.leer);
  const manifest = await (await request.get(apps.leer + '/manifest.webmanifest')).json();
  expect(manifest.display).toBe('standalone');
  for (const icon of manifest.icons) expect((await request.get(apps.leer + icon.src)).ok()).toBe(true);
});

for (const name of ['leer', 'frei', 'kaputt']) {
  for (const width of [320, 1280]) {
    test(`läuft nicht über: ${name} bei ${width}px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 800 });
      await page.goto(apps[name]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    });
  }
}

test('verwendet nur Klassen aus dem Designsystem', async ({ page, request }) => {
  const css = await (await request.get(apps.leer + '/ds.css')).text();
  for (const url of [apps.leer, apps.frei, apps.kaputt, apps.leer + '/designsystem.html']) {
    await page.goto(url);
    const used = await page.evaluate(() => [...new Set([...document.querySelectorAll('[class]')].flatMap((e) => [...e.classList]))]);
    // push-msg und push-btn sind nur Anker für app.js
    const missing = used.filter((c) => !c.startsWith('push-') && !css.includes('.' + c));
    expect(missing, url).toEqual([]);
  }
});
