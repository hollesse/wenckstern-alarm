// Nachgebauter Shop für Tests und Screenshots. Er liefert dieselbe HTML-Struktur
// wie das Original, aber eigene Zeichnungen statt der Fotos des Händlers.
const fs = require('fs');
const http = require('http');
const nodePath = require('path');

const car = (paint, bg) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 450">
<rect width="800" height="450" fill="${bg}"/><rect y="345" width="800" height="105" fill="#000" opacity=".14"/>
<g transform="translate(-20 -165) scale(1.56)">
<path d="M412 210V160M438 226V160" stroke="#1f1c18" stroke-width="7"/><path d="M392 150L462 138Q472 137 470 147L468 156Q467 163 459 164L398 170Q388 171 388 161Q388 151 392 150Z" fill="#1f1c18"/>
<path d="M258 206L284 158" stroke="#1f1c18" stroke-width="9" stroke-linecap="round"/>
<path d="M114 324H92Q83 324 81 315L63 236Q59 216 80 212L230 184Q240 182 244 192Q251 212 270 212H318Q333 212 337 192Q340 176 356 178Q446 190 478 314Q480 326 468 326H444A60 60 0 0 0 324 326H210A48 48 0 0 0 114 324Z" fill="${paint}"/><path d="M63 236Q59 216 80 212L88 211L108 324H92Q83 324 81 315Z" fill="#c9c2b6"/><path d="M75 226l20 90M84 222l18 94" stroke="#1f1c18" stroke-width="4"/>
    <path d="M92 232C124 218 164 220 208 208C190 220 184 226 188 232C216 230 250 234 296 226C266 240 252 246 254 252C276 252 296 256 320 256C284 268 246 270 212 268C188 262 128 260 104 286Z" fill="#f0a030"/>
<circle cx="104" cy="224" r="18" fill="#1f1c18"/><circle cx="100" cy="224" r="10" fill="#ffe2a6"/>
<g fill="#1f1c18"><circle cx="162" cy="332" r="41"/><circle cx="384" cy="322" r="52"/></g>
<g fill="#e9e5de"><circle cx="162" cy="332" r="18"/><circle cx="384" cy="322" r="24"/></g>
<g fill="#1f1c18"><circle cx="162" cy="332" r="7"/><circle cx="384" cy="322" r="10"/></g></g></svg>`;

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
