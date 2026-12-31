# Wenckstern-Alarm

PWA, die per Web Push meldet, sobald bei Wenckstern ein Gebrauchter zum Kauf bereitsteht.
Läuft im Homelab unter https://wenckstern-alarm.jtoepfer.de. Aufbau wie `hetzner-alarm`.

## So funktioniert es

- Alle 10 Minuten (`POLL_INTERVAL`, mindestens `5m`) liest die App die
  [Gebrauchtfahrzeuge](https://www.wenckstern-shop.com/hot-rods/gebrauchtfahrzeuge/) samt Folgeseiten.
- Der Shop markiert Fahrzeuge mit `*VERKAUFT*` oder `RESERVIERT` in Titel oder Beschreibung.
  Alles ohne Markierung gilt als zu kaufen. Im Zweifel meldet die App lieber einmal zu viel.
- Jedes Fahrzeug wird einmal gemeldet. Wird ein verkauftes oder reserviertes wieder frei, oder war
  eines über 24 Stunden von der Seite verschwunden, wird es erneut gemeldet.
- Kommt bei keinem Gerät etwas an, versucht die App es bei der nächsten Abfrage noch einmal.
- Liest die App 6 Stunden lang keine Fahrzeuge (Shop weg, leer oder umgebaut), meldet sie die Störung einmal per Push.
- Fahrzeuge und Geräte liegen in `/data/state.json`, die VAPID-Schlüssel in `/data/vapid.json`.
  Geht die Schlüsseldatei verloren, müssen sich alle Geräte neu anmelden.

## Oberfläche

Bausteine stehen in `web/ds.css`, der Katalog unter `/designsystem.html`. Symbole: `web/icons.svg`.

## Lokal

```sh
go test ./...
LIVE=1 go test -run Live -v .   # liest den echten Shop
DATA_DIR=./data go run .        # http://localhost:8080
```

`SHOP_URL` stellt eine andere Kategorie ein, zum Ausprobieren etwa `https://www.wenckstern-shop.com/hot-rods/`.
