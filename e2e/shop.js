// Nachgebauter Shop für Tests und Screenshots. Er liefert dieselbe HTML-Struktur
// wie das Original, aber eigene Zeichnungen statt der Fotos des Händlers.
const fs = require('fs');
const http = require('http');
const nodePath = require('path');

const car = (paint, bg) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 450">
<rect width="800" height="450" fill="${bg}"/><rect y="345" width="800" height="105" fill="#000" opacity=".14"/>
<path d="M150 335L128 190q-2-22 18-22l238 20q18 50 66 50h58q22-68 92-68 54 0 62 60l10 105z" fill="${paint}"/>
<path d="M150 335L128 190q-2-22 18-22l22 2 18 165z" fill="#fff" opacity=".85"/>
<path d="M215 215h130M212 240h130M209 265h130" stroke="#000" stroke-opacity=".3" stroke-width="8" stroke-linecap="round"/>
<path d="M378 190l44-88" stroke="#2a2622" stroke-width="11" stroke-linecap="round"/>
<path d="M432 206l36-30" stroke="#2a2622" stroke-width="9" stroke-linecap="round"/><ellipse cx="470" cy="174" rx="8" ry="25" fill="#2a2622" transform="rotate(38 470 174)"/>
<circle cx="122" cy="222" r="26" fill="#ffd27a" stroke="#2a2622" stroke-width="7"/>
<g fill="#1f1c18"><circle cx="222" cy="330" r="66"/><circle cx="596" cy="306" r="92"/></g>
<g fill="#e9e5de"><circle cx="222" cy="330" r="31"/><circle cx="596" cy="306" r="45"/></g>
<g fill="#1f1c18"><circle cx="222" cy="330" r="10"/><circle cx="596" cy="306" r="14"/></g></svg>`;

const images = {
  rot: car('#a8231c', '#e9ddcf'), blau: car('#24507a', '#dbe3e6'),
  gruen: car('#2f5d45', '#e3e4d6'), schwarz: car('#3a3733', '#dcd8d2'),
};

const tile = (v) => `<div class="product-container has-gallery" data-index="productlist_${v.id}"><form class="product-tile">
<figure class="image"><span class="product-hover-main-image product-image"><a href="/fahrzeug-${v.id}.html"><img src="images/${v.bild}.svg" alt=""></a></span></figure>
<div class="title"><a href="/fahrzeug-${v.id}.html" class="product-url ">${v.titel}</a></div>
<div class="description hidden-grid"><strong>Erstzulassung: ${v.ez}</strong></div>
<div class="price"><span class="current-price-container">${v.preis} EUR</span></div>
<input type="hidden" name="products_id" value="${v.id}"></form></div>`;

const sold = [
  { id: 1, titel: 'Hot Rod Roadster *VERKAUFT*', ez: '08.2022', preis: 'ab 13.999,00', bild: 'schwarz' },
  { id: 2, titel: 'Hot Rod Pick Up *VERKAUFT*', ez: '07.2018', preis: 'ab 11.999,00', bild: 'blau' },
];
const reserved = { id: 3, titel: 'Hot Rod Roadster *RESERVIERT*', ez: '05.2019', preis: '12.499,00', bild: 'gruen' };
const free = { id: 4, titel: 'Hot Rod Roadster', ez: '04.2023', preis: '14.500,00', bild: 'rot' };

const pages = { '/leer/': [...sold], '/frei/': [free, reserved, ...sold] };

const siteDir = nodePath.join(__dirname, '..', '_site');
const types = { '.html': 'text/html; charset=utf-8', '.css': 'text/css', '.svg': 'image/svg+xml', '.png': 'image/png' };

http.createServer((req, res) => {
  const path = new URL(req.url, 'http://x').pathname;
  const img = path.match(/^\/images\/(\w+)\.svg$/);
  if (img && images[img[1]]) {
    res.setHeader('Content-Type', 'image/svg+xml');
    return res.end(images[img[1]]);
  }
  if (path === '/') return res.end('ok');
  // Die Webseite liegt wie bei GitHub Pages in einem Unterordner.
  if (path.startsWith('/wenckstern-alarm/')) {
    const file = nodePath.join(siteDir, path.slice('/wenckstern-alarm/'.length) || 'index.html');
    if (!file.startsWith(siteDir) || !fs.existsSync(file)) { res.statusCode = 404; return res.end(); }
    res.setHeader('Content-Type', types[nodePath.extname(file)] || 'application/octet-stream');
    return res.end(fs.readFileSync(file));
  }
  if (!pages[path]) { res.statusCode = 503; return res.end('kaputt'); }
  res.setHeader('Content-Type', 'text/html; charset=utf-8');
  res.end(`<!doctype html><html><head><base href="http://${req.headers.host}/"></head><body>${pages[path].map(tile).join('')}</body></html>`);
}).listen(18100);
