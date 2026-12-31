package main

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tile mirrors the markup of the real shop, reduced to what matters.
func tile(id, title, desc string) string {
	return fmt.Sprintf(`<div class="product-container has-gallery" data-index="productlist_%[1]s"><form class="product-tile">
<span title="%[2]s" class="product-hover-main-image product-image"><a href="/x-%[1]s.html"><img src="images/a%%20b/%[1]s.jpg"></a></span>
<span class="manufacturer-logo"><img src="images/logo.jpg"></span>
<div class="title"><a href="https://shop.test/x-%[1]s.html" class="product-url ">
  %[2]s
</a></div><div class="description hidden-grid"><strong>%[3]s</strong></div>
<div class="price"><span class="current-price-container">ab 13.999,00 EUR </span></div>
<input type="hidden" name="products_id" value="%[1]s" /></form></div>`, id, title, desc)
}

const soldDesc = `Erstzulassung: 08.2022<br /><span style="color:#e74c3c;">VERKAUFT</span>`

type fixture struct {
	app    *App
	pages  map[string]string // page number -> tiles
	status int
	pushes int
	pushRC int
}

func setup(t *testing.T) *fixture {
	f := &fixture{pages: map[string]string{}, status: 200, pushRC: 201}
	shop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("page")
		if p == "" {
			p = "1"
		}
		w.WriteHeader(f.status)
		fmt.Fprintf(w, `<html><head><base href="http://%s/"></head><body>%s`, r.Host, f.pages[p])
		if p == "1" && f.pages["2"] != "" {
			fmt.Fprintf(w, `<ul class="pagination"><li><a href="http://%s/kat/?page=2">2</a></li></ul>`, r.Host)
		}
	}))
	t.Cleanup(shop.Close)
	push := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.pushes++
		w.WriteHeader(f.pushRC)
	}))
	t.Cleanup(push.Close)
	dir := t.TempDir()
	vapid, err := loadOrCreateVAPID(dir)
	if err != nil {
		t.Fatal(err)
	}
	k, _ := ecdh.P256().GenerateKey(rand.Reader)
	b64 := base64.RawURLEncoding.EncodeToString
	state := &State{Devices: []*Device{{Endpoint: push.URL, P256dh: b64(k.PublicKey().Bytes()), Auth: b64(make([]byte, 16))}}}
	f.app = newApp(&Shop{URL: shop.URL + "/kat/", HTTP: shop.Client()},
		&Pusher{VAPID: vapid, Subject: "https://alarm.test", HTTP: push.Client()},
		state, filepath.Join(dir, "state.json"), 10*time.Minute)
	return f
}

func (f *fixture) poll(t *testing.T, at time.Time, want int, why string) {
	t.Helper()
	before := f.pushes
	f.app.poll(context.Background(), at)
	if got := f.pushes - before; got != want {
		t.Fatalf("%s: %d Pushes, erwartet %d (Fehler: %q)", why, got, want, f.app.lastError)
	}
}

func TestLifecycle(t *testing.T) {
	f := setup(t)
	now := time.Now()
	sold := tile("1", "Roadster *VERKAUFT*", soldDesc)
	f.pages["1"] = sold
	f.poll(t, now, 0, "nur Verkaufte")

	f.pages["1"] = sold + tile("2", "Pick Up", "Erstzulassung: 01.2024")
	f.poll(t, now, 1, "neues Fahrzeug")
	f.poll(t, now, 0, "schon gemeldet")

	// survives a restart
	st, err := loadState(f.app.path)
	if err != nil {
		t.Fatal(err)
	}
	f.app.state = st
	f.poll(t, now, 0, "nach Neustart")

	f.pages["1"] = sold
	f.poll(t, now, 0, "kurz verschwunden")
	f.pages["1"] = sold + tile("2", "Pick Up", "")
	f.poll(t, now.Add(time.Hour), 0, "kurze Lücke ist kein neues Fahrzeug")
	f.poll(t, now.Add(48*time.Hour), 1, "nach langer Abwesenheit wieder neu")

	f.pages["1"] = tile("1", "Roadster", "") + tile("2", "Pick Up *RESERVIERT*", "")
	f.poll(t, now.Add(49*time.Hour), 1, "Verkaufter wieder frei")
	f.pages["1"] = tile("1", "Roadster", "") + tile("2", "Pick Up", "")
	f.poll(t, now.Add(50*time.Hour), 1, "Reservierter wieder frei")
}

func TestSecondPage(t *testing.T) {
	f := setup(t)
	f.pages["1"] = tile("1", "Roadster *VERKAUFT*", soldDesc)
	f.pages["2"] = tile("2", "Pick Up", "")
	f.poll(t, time.Now(), 1, "Treffer auf Seite 2")
}

func TestPushRetry(t *testing.T) {
	f := setup(t)
	f.pages["1"] = tile("2", "Pick Up", "")
	f.pushRC = 500
	f.poll(t, time.Now(), 1, "Push schlägt fehl")
	f.pushRC = 201
	f.poll(t, time.Now(), 1, "zweiter Versuch")
	f.poll(t, time.Now(), 0, "danach Ruhe")
}

func TestFailureReportedOnce(t *testing.T) {
	for name, brk := range map[string]func(*fixture){
		"Serverfehler": func(f *fixture) { f.status = 503 },
		"leere Seite":  func(f *fixture) { f.pages["1"] = "" },
		"Umbau":        func(f *fixture) { f.pages["1"] = `<div class="product-container"><b>neu</b></div>` },
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			now := time.Now()
			brk(f)
			f.poll(t, now, 0, "erster Fehler")
			f.poll(t, now.Add(7*time.Hour), 1, "Störung nach 6 h")
			f.poll(t, now.Add(8*time.Hour), 0, "nur einmal")
			f.status, f.pages["1"] = 200, tile("1", "Roadster *VERKAUFT*", soldDesc)
			f.poll(t, now.Add(9*time.Hour), 0, "erholt")
			if f.app.lastError != "" || f.app.state.FailureSent {
				t.Fatal("Störung nicht zurückgesetzt")
			}
		})
	}
}

func TestStatusAndCleaning(t *testing.T) {
	for _, c := range []struct {
		title, desc, name string
		want              Status
	}{
		{"Roadster *VERKAUFT*", "", "Roadster", StatusSold},
		{"Roadster - verkauft", "", "Roadster - verkauft", StatusSold},
		{"Roadster", "EZ 2022 VERKAUFT", "Roadster", StatusSold},
		{"Roadster", "Verkauft wird ein Roadster", "Roadster", StatusForSale},
		{"Roadster zu verkaufen", "", "Roadster zu verkaufen", StatusForSale},
		{"Roadster *Reserviert*", "", "Roadster", StatusReserved},
	} {
		if got := statusOf(c.title, c.desc); got != c.want {
			t.Errorf("%q / %q: %s, erwartet %s", c.title, c.desc, got, c.want)
		}
		if got := cleanStatus(c.title); got != c.name {
			t.Errorf("Name %q, erwartet %q", got, c.name)
		}
	}
}

func TestIndex(t *testing.T) {
	f := setup(t)
	f.pages["1"] = tile("1", "Roadster *VERKAUFT*", soldDesc) + tile("2", "Pick Up", "")
	f.poll(t, time.Now(), 1, "Treffer")
	rec := httptest.NewRecorder()
	f.app.routes().ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body := rec.Body.String()
	for _, want := range []string{"Zu kaufen", "Pick Up", "/images/a%20b/2.jpg", "Nicht zu haben", "Erstzulassung: 08.2022", "</html>"} {
		if !strings.Contains(body, want) {
			t.Errorf("fehlt: %q", want)
		}
	}
}

// LIVE=1 go test -run Live -v reads the real shop.
func TestLive(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("LIVE nicht gesetzt")
	}
	for _, u := range []string{"https://www.wenckstern-shop.com/hot-rods/gebrauchtfahrzeuge/", "https://www.wenckstern-shop.com/hot-rods/"} {
		vs, err := (&Shop{URL: u, HTTP: http.DefaultClient}).Vehicles(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		n := map[Status]int{}
		for _, v := range vs {
			n[v.Status]++
		}
		t.Logf("%s: %d Fahrzeuge %v, erstes: %+v", u, len(vs), n, vs[0])
	}
}
