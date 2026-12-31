<p align="center"><img src="web/icon-192.png" width="96" alt=""></p>
<h1 align="center">Wenckstern-Alarm</h1>
<p align="center">Push aufs Handy, sobald bei Wenckstern ein gebrauchter Hot Rod zu kaufen ist.</p>
<p align="center">
  <a href="https://github.com/hollesse/wenckstern-alarm/actions/workflows/build.yml"><img src="https://github.com/hollesse/wenckstern-alarm/actions/workflows/build.yml/badge.svg" alt="Build"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/Lizenz-MIT-b8420f" alt="MIT-Lizenz"></a>
</p>
<p align="center"><a href="https://hollesse.github.io/wenckstern-alarm/">Webseite</a> · <a href="#installieren">Installieren</a> · <a href="#entwickeln">Entwickeln</a></p>

<p align="center">
  <img src="site/img/angebot.png" width="260" alt="Ein Fahrzeug ist zu kaufen">
  &nbsp;&nbsp;
  <img src="site/img/ruhe.png" width="260" alt="Gerade nichts zu kaufen, dunkler Modus">
</p>

> *Self-hosted PWA that sends a web push when a used hot rod is for sale at Wenckstern, a German dealer. The interface is in German.*

## Was die App tut

- **Nachschauen:** Alle 10 Minuten liest sie die [Gebrauchtfahrzeuge](https://www.wenckstern-shop.com/hot-rods/gebrauchtfahrzeuge/) im Shop.
- **Melden:** Steht dort ein Fahrzeug ohne `VERKAUFT` oder `RESERVIERT`, kommt ein Push. Jedes Fahrzeug einmal, und wieder, wenn es erneut frei wird.
- **Nicht still ausfallen:** Ist der Shop 6 Stunden lang nicht lesbar, meldet sie auch das.

Ein einzelnes Go-Programm, keine Datenbank, kein Konto bei einem Push-Anbieter.

## Installieren

Du brauchst Docker und eine **HTTPS-Adresse**, sonst erlauben Browser keine Push-Nachrichten.

```yaml
services:
  wenckstern-alarm:
    image: ghcr.io/hollesse/wenckstern-alarm:main
    restart: unless-stopped
    environment:
      BASE_URL: https://alarm.example.org
    ports: ["127.0.0.1:8080:8080"]
    volumes: ["daten:/data"]
volumes:
  daten:
```

> [!WARNING]
> Die App hat keinen Login. Stell sie hinter ein VPN oder einen Proxy mit Anmeldung.

| Variable | Standard | Bedeutung |
| --- | --- | --- |
| `BASE_URL` | keiner | Deine HTTPS-Adresse. Sie geht als Absenderangabe an die Push-Dienste von Apple, Google und Co. |
| `POLL_INTERVAL` | `10m` | Abstand der Abfragen, mindestens `5m` |
| `SHOP_URL` | Gebrauchtfahrzeuge | Andere Kategorie des Shops |
| `PORT` | `8080` | Port des Webservers |
| `DATA_DIR` | `/data` | Ordner für Zustand und Schlüssel |

Sichere den Datenordner: Geht `vapid.json` verloren, müssen sich alle Geräte neu anmelden.

### Aufs Handy

1. Adresse öffnen, auf dem iPhone (ab iOS 16.4) in Safari.
2. Teilen → „Zum Home-Bildschirm“, auf Android „App installieren“.
3. Die App von dort starten, „Benachrichtigungen aktivieren“ antippen.
4. Oben rechts auf die Glocke tippen, dann „Test-Push“. Dort meldest du das Gerät auch wieder ab.

## Entwickeln

```sh
go test ./...                    # Logik
LIVE=1 go test -run Live -v .    # liest den echten Shop
DATA_DIR=./data go run .         # http://localhost:8080

cd e2e && npm ci && npx playwright install chromium
npm test                         # Oberfläche und Webseite im Browser
npm run screenshots              # Bilder in site/img neu erzeugen
```

Die Browser-Tests laufen gegen einen nachgebauten Shop mit gezeichneten Fahrzeugen, nie gegen das Original.

| Ort | Inhalt |
| --- | --- |
| `shop.go` | Liest die Shop-Seite |
| `state.go` | Merkt sich, was schon gemeldet ist |
| `web/` | Oberfläche. Bausteine in `ds.css`, Katalog unter `/designsystem.html` |
| `site/` | Webseite, `site/build.sh` baut sie nach `_site/` |
| `e2e/` | Playwright-Tests und Screenshots |
| `deploy/` | Deployment im Homelab des Autors, zum Selbstbetreiben nicht nötig |

## Rechtliches

Privates Projekt ohne Verbindung zur Wenckstern GmbH. Bitte lass den Abstand der Abfragen so, dass er den Shop nicht belastet.

[MIT-Lizenz](LICENSE)
