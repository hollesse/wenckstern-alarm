const { defineConfig, devices } = require('@playwright/test');
const path = require('path');
const apps = require('./apps');

const root = path.join(__dirname, '..');
const app = (name) => ({
  // ein frisches Datenverzeichnis pro Lauf, damit kein alter Zustand stört
  command: `rm -rf e2e/.tmp/${name} && mkdir -p e2e/.tmp/${name} && go build -o e2e/.tmp/${name}/app . && exec e2e/.tmp/${name}/app`,
  cwd: root,
  url: apps[name] + '/healthz',
  timeout: 120_000,
  env: {
    PORT: new URL(apps[name]).port, DATA_DIR: path.join(__dirname, '.tmp', name),
    SHOP_URL: `http://localhost:18100/${name}/`, BASE_URL: 'https://alarm.example',
  },
});

module.exports = defineConfig({
  testDir: './tests',
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: 'list',
  use: { ...devices['Pixel 7'], locale: 'de-DE', timezoneId: 'Europe/Berlin', permissions: ['notifications'] },
  webServer: [{ command: '../site/build.sh && node shop.js', url: 'http://localhost:18100/' }, app('leer'), app('frei'), app('kaputt')],
  projects: [
    { name: 'e2e', testMatch: /.*\.spec\.js/ },
    { name: 'screenshots', testMatch: /screenshots\.js/ },
  ],
});
