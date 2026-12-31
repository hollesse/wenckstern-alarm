const { test, expect } = require('@playwright/test');
const { site } = require('../apps');

for (const width of [320, 1280]) {
  test(`Webseite lädt vollständig bei ${width}px`, async ({ page }) => {
    const broken = [];
    page.on('response', (r) => { if (r.status() >= 400) broken.push(r.url()); });
    await page.setViewportSize({ width, height: 800 });
    await page.goto(site);
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    for (const img of await page.locator('img').all()) {
      await img.scrollIntoViewIfNeeded();
      await expect.poll(() => img.evaluate((i) => i.naturalWidth)).toBeGreaterThan(0);
    }
    expect(broken).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
  });
}

test('Webseite verwendet nur Klassen aus dem Designsystem', async ({ page, request }) => {
  const css = await (await request.get(site + 'ds.css')).text();
  await page.goto(site);
  const used = await page.evaluate(() => [...new Set([...document.querySelectorAll('[class]')].flatMap((e) => [...e.classList]))]);
  expect(used.filter((c) => !css.includes('.' + c))).toEqual([]);
});
