// Erzeugt die Bilder für README und Webseite: npm run screenshots
const { test, expect } = require('@playwright/test');
const path = require('path');
const apps = require('../apps');
const { mockPush } = require('../push-mock');

const img = (name) => path.join(__dirname, '..', '..', 'site', 'img', name);

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 390, height: 780 }, deviceScaleFactor: 2 });

for (const [name, app, scheme] of [['angebot', 'frei', 'light'], ['ruhe', 'leer', 'dark']]) {
  test(name, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await mockPush(page, { subscribed: true });
    await page.goto(apps[app], { waitUntil: 'networkidle' });
    await expect(page.locator('.push-bell use')).toHaveAttribute('href', '/icons.svg#bell');
    await page.screenshot({ path: img(name + '.png') });
  });
}

// Vorschaubild für geteilte Links. Läuft nach den Bildern oben, die Seite zeigt sie an.
test('vorschau', async ({ page }) => {
  await page.route('**/wenckstern-alarm/img/*.png', (r) => r.fulfill({ path: img(path.basename(r.request().url())) }));
  await page.setViewportSize({ width: 1200, height: 630 });
  await page.emulateMedia({ colorScheme: 'light' });
  await page.goto(apps.site, { waitUntil: 'networkidle' });
  await page.screenshot({ path: img('vorschau.png'), scale: 'css' });
});
