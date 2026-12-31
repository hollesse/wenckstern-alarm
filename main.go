package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

// failureAfter: this long without a successful read, the app reports itself.
const failureAfter = 6 * time.Hour

type App struct {
	shop     *Shop
	push     *Pusher
	interval time.Duration
	path     string

	pollMu    sync.Mutex // one poll at a time
	mu        sync.Mutex // guards everything below
	state     *State
	lastCheck time.Time
	lastError string
	pushError string
	pollNow   chan struct{}
	tmpl      *template.Template
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	interval, err := time.ParseDuration(env("POLL_INTERVAL", "10m"))
	if err != nil || interval < 5*time.Minute {
		slog.Warn("POLL_INTERVAL ungültig oder unter 5m, nehme 10m", "value", os.Getenv("POLL_INTERVAL"))
		interval = 10 * time.Minute
	}
	dir := env("DATA_DIR", "/data")
	state, err := loadState(filepath.Join(dir, "state.json"))
	if err != nil {
		slog.Error("Zustand nicht lesbar", "err", err)
		os.Exit(1)
	}
	vapid, err := loadOrCreateVAPID(dir)
	if err != nil {
		slog.Error("VAPID-Schlüssel nicht verfügbar", "err", err)
		os.Exit(1)
	}
	baseURL := strings.TrimRight(env("BASE_URL", ""), "/")
	if !strings.HasPrefix(baseURL, "https://") {
		slog.Warn("BASE_URL fehlt oder ist keine https-Adresse, manche Push-Dienste lehnen Nachrichten dann ab", "value", baseURL)
		baseURL = "https://localhost"
	}
	httpc := &http.Client{Timeout: 30 * time.Second}
	app := newApp(
		&Shop{URL: env("SHOP_URL", "https://www.wenckstern-shop.com/hot-rods/gebrauchtfahrzeuge/"), HTTP: httpc},
		&Pusher{VAPID: vapid, Subject: baseURL, HTTP: httpc},
		state, filepath.Join(dir, "state.json"), interval)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go app.loop(ctx)

	srv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: app.routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	slog.Info("wenckstern-alarm läuft", "addr", srv.Addr, "interval", interval.String(), "devices", len(state.Devices))
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("HTTP-Server", "err", err)
		os.Exit(1)
	}
}

func newApp(shop *Shop, push *Pusher, state *State, path string, interval time.Duration) *App {
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
	return &App{
		shop: shop, push: push, state: state, path: path, interval: interval,
		pollNow: make(chan struct{}, 1),
		tmpl:    template.Must(template.New("index.html").Funcs(funcs).ParseFS(webFS, "web/index.html")),
	}
}

func (a *App) loop(ctx context.Context) {
	t := time.NewTicker(a.interval)
	defer t.Stop()
	for {
		a.poll(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-a.pollNow:
		}
	}
}

func (a *App) poll(ctx context.Context, now time.Time) {
	a.pollMu.Lock()
	defer a.pollMu.Unlock()

	vehicles, err := a.shop.Vehicles(ctx)
	if ctx.Err() != nil {
		return
	}
	a.mu.Lock()
	a.lastCheck = now
	if err != nil {
		slog.Error("Abfrage fehlgeschlagen", "err", err)
		a.lastError = err.Error()
		if a.state.FailingSince.IsZero() {
			a.state.FailingSince = now
		}
		report := !a.state.FailureSent && now.Sub(a.state.FailingSince) >= failureAfter
		a.save()
		a.mu.Unlock()
		if report {
			a.reportFailure(ctx, err)
		}
		return
	}
	a.lastError, a.pushError = "", ""
	a.state.FailingSince, a.state.FailureSent = time.Time{}, false
	fresh := a.state.Update(vehicles, now)
	a.save()
	a.mu.Unlock()
	slog.Info("Abfrage", "vehicles", len(vehicles), "fresh", len(fresh))
	if len(fresh) == 0 {
		return
	}

	msg := PushMessage{Title: "Wenckstern: Gebrauchter zu kaufen", URL: "/", Tag: "fahrzeug"}
	if len(fresh) > 1 {
		msg.Title = fmt.Sprintf("Wenckstern: %d Gebrauchte zu kaufen", len(fresh))
	}
	var lines []string
	for _, v := range fresh {
		lines = append(lines, v.String())
	}
	msg.Body = truncate(strings.Join(lines, "\n"), 800)
	if _, err := a.broadcast(ctx, msg, true); err != nil {
		a.mu.Lock()
		if errors.Is(err, errNoDevices) {
			slog.Info("Treffer wartet auf ein Gerät")
		} else {
			slog.Error("Benachrichtigung fehlgeschlagen", "err", err)
			a.pushError = "Benachrichtigung fehlgeschlagen: " + err.Error()
		}
		// forget the announcement so the next poll tries again
		for _, v := range fresh {
			delete(a.state.Announced, v.ID)
		}
		a.save()
		a.mu.Unlock()
	}
}

func (a *App) reportFailure(ctx context.Context, cause error) {
	_, err := a.broadcast(ctx, PushMessage{
		Title: "Wenckstern-Alarm ist gestört",
		Body:  "Seit über 6 Stunden keine Fahrzeuge gelesen: " + truncate(cause.Error(), 200),
		URL:   "/", Tag: "stoerung",
	}, false)
	if err != nil {
		slog.Error("Störungsmeldung fehlgeschlagen", "err", err)
		return
	}
	a.mu.Lock()
	a.state.FailureSent = true
	a.save()
	a.mu.Unlock()
}

// save needs a.mu.
func (a *App) save() error {
	err := saveState(a.path, a.state)
	if err != nil {
		slog.Error("Zustand nicht gespeichert", "err", err)
	}
	return err
}

var errNoDevices = errors.New("kein Gerät hat Benachrichtigungen aktiviert")

// broadcast sends to every device. It fails if no device got the message,
// so the caller can retry on the next poll.
func (a *App) broadcast(ctx context.Context, m PushMessage, urgent bool) (int, error) {
	a.mu.Lock()
	devices := make([]Device, 0, len(a.state.Devices))
	for _, d := range a.state.Devices {
		devices = append(devices, *d)
	}
	a.mu.Unlock()
	if len(devices) == 0 {
		return 0, errNoDevices
	}
	ok, gone := map[string]bool{}, map[string]bool{}
	var lastErr error
	for _, d := range devices {
		err := a.push.Send(ctx, d, m, urgent)
		var g ErrGone
		switch {
		case err == nil:
			ok[d.Endpoint] = true
		case errors.As(err, &g):
			gone[d.Endpoint] = true
			slog.Info("Gerät abgemeldet, Abo ungültig", "label", d.Label)
		default:
			lastErr = err
			slog.Error("Push fehlgeschlagen", "label", d.Label, "err", err)
		}
	}
	now := time.Now()
	a.mu.Lock()
	a.state.Devices = slices.DeleteFunc(a.state.Devices, func(d *Device) bool { return gone[d.Endpoint] })
	for _, d := range a.state.Devices {
		if ok[d.Endpoint] {
			d.LastOK = now
		}
	}
	a.save()
	a.mu.Unlock()
	if len(ok) == 0 {
		if lastErr == nil {
			lastErr = errors.New("kein Gerät mehr angemeldet, bitte Benachrichtigungen neu aktivieren")
		}
		return 0, lastErr
	}
	return len(ok), nil
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.index)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("POST /check", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		recent := time.Since(a.lastCheck) < 30*time.Second
		a.mu.Unlock()
		if recent {
			redirect(w, r, "Gerade erst geprüft.")
			return
		}
		a.poll(context.WithoutCancel(r.Context()), time.Now())
		redirect(w, r, "Geprüft.")
	})
	mux.HandleFunc("POST /test", func(w http.ResponseWriter, r *http.Request) {
		n, err := a.broadcast(r.Context(), PushMessage{Title: "Wenckstern-Alarm: Test", Body: "Wenn du das liest, kommen Alarme an.", URL: "/", Tag: "test"}, false)
		if err != nil {
			redirect(w, r, "Test fehlgeschlagen: "+err.Error())
			return
		}
		redirect(w, r, fmt.Sprintf("Test-Nachricht an %d Gerät(e) gesendet.", n))
	})
	mux.HandleFunc("POST /push/subscribe", a.subscribe)
	mux.HandleFunc("POST /push/unsubscribe", a.unsubscribe)
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	static := noCache(http.FileServerFS(sub))
	for _, f := range []string{"/sw.js", "/app.js", "/ds.css", "/icons.svg", "/designsystem.html", "/manifest.webmanifest",
		"/icon.svg", "/icon-192.png", "/icon-512.png", "/icon-maskable-512.png", "/apple-touch-icon.png"} {
		mux.Handle("GET "+f, static)
	}
	return http.NewCrossOriginProtection().Handler(mux)
}

// noCache makes the PWA pick up new versions quickly.
func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

func redirect(w http.ResponseWriter, r *http.Request, msg string) {
	http.Redirect(w, r, "/?msg="+url.QueryEscape(msg), http.StatusSeeOther)
}

func (a *App) index(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var free, rest []Vehicle
	for _, v := range a.state.Vehicles {
		if v.Status == StatusForSale {
			free = append(free, v)
		} else {
			rest = append(rest, v)
		}
	}
	data := map[string]any{
		"Free": free, "Rest": rest,
		"LastCheck": a.lastCheck, "LastOK": a.state.LastOK, "LastHit": a.state.LastHit,
		"LastError": a.lastError, "PushError": a.pushError,
		"Interval": durLabel(a.interval), "Devices": a.state.Devices,
		"VAPIDKey": a.push.VAPID.Public, "ShopURL": a.shop.URL,
		"Msg": r.URL.Query().Get("msg"),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := a.tmpl.Execute(w, data); err != nil {
		slog.Error("Template", "err", err)
	}
}

func (a *App) subscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		Label string `json:"label"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil ||
		!strings.HasPrefix(in.Endpoint, "https://") || in.Keys.P256dh == "" || in.Keys.Auth == "" {
		http.Error(w, "Abo unvollständig", http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	found := false
	for _, d := range a.state.Devices {
		if d.Endpoint == in.Endpoint {
			d.P256dh, d.Auth, d.Label = in.Keys.P256dh, in.Keys.Auth, truncate(in.Label, 80)
			found = true
		}
	}
	if !found {
		a.state.Devices = append(a.state.Devices, &Device{
			Endpoint: in.Endpoint, P256dh: in.Keys.P256dh, Auth: in.Keys.Auth,
			Label: truncate(in.Label, 80), Created: time.Now(),
		})
	}
	err := a.save()
	a.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !found {
		// deliver hits that waited for a device
		select {
		case a.pollNow <- struct{}{}:
		default:
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) unsubscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		http.Error(w, "unlesbar", http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	a.state.Devices = slices.DeleteFunc(a.state.Devices, func(d *Device) bool { return d.Endpoint == in.Endpoint })
	err := a.save()
	a.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var funcs = template.FuncMap{
	"ago": func(t time.Time) string {
		if t.IsZero() {
			return "noch nie"
		}
		d := time.Since(t)
		switch {
		case d < time.Minute:
			return "gerade eben"
		case d < time.Hour:
			return fmt.Sprintf("vor %d min", int(d.Minutes()))
		case d < 48*time.Hour:
			return fmt.Sprintf("vor %d h", int(d.Hours()))
		}
		return fmt.Sprintf("vor %d Tagen", int(d.Hours()/24))
	},
}

func durLabel(d time.Duration) string {
	if d%time.Hour == 0 {
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf("%d min", int(d.Minutes()))
}
