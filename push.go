package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// Device is one browser/PWA that allowed notifications.
type Device struct {
	Endpoint string    `json:"endpoint"`
	P256dh   string    `json:"p256dh"`
	Auth     string    `json:"auth"`
	Label    string    `json:"label,omitempty"`
	Created  time.Time `json:"created"`
	LastOK   time.Time `json:"last_ok,omitzero"`
}

type VAPID struct {
	Public  string `json:"public"`
	Private string `json:"private"`
}

// loadOrCreateVAPID keeps the key pair in the data volume. If the file is
// lost, every device has to allow notifications again.
func loadOrCreateVAPID(dir string) (VAPID, error) {
	p := filepath.Join(dir, "vapid.json")
	var v VAPID
	if b, err := os.ReadFile(p); err == nil {
		if err := json.Unmarshal(b, &v); err != nil || v.Public == "" || v.Private == "" {
			return v, fmt.Errorf("%s ist kaputt", p)
		}
		return v, nil
	} else if !os.IsNotExist(err) {
		return v, err
	}
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return v, err
	}
	v = VAPID{Public: pub, Private: priv}
	b, _ := json.MarshalIndent(v, "", "  ")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return v, err
	}
	return v, os.WriteFile(p, b, 0o600)
}

type Pusher struct {
	VAPID   VAPID
	Subject string // https URL or mailto address, sent to the push services
	HTTP    *http.Client
}

type PushMessage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	Tag   string `json:"tag,omitempty"`
}

// ErrGone means the push service forgot the subscription; drop the device.
type ErrGone struct{ Status int }

func (e ErrGone) Error() string { return fmt.Sprintf("Abo ungültig (%d)", e.Status) }

func (p *Pusher) Send(ctx context.Context, d Device, m PushMessage, urgent bool) error {
	payload, _ := json.Marshal(m)
	urg := webpush.UrgencyNormal
	if urgent {
		urg = webpush.UrgencyHigh
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: d.Endpoint,
		Keys:     webpush.Keys{P256dh: d.P256dh, Auth: d.Auth},
	}, &webpush.Options{
		HTTPClient:      p.HTTP,
		Subscriber:      p.Subject,
		TTL:             6 * 3600,
		Urgency:         urg,
		VAPIDPublicKey:  p.VAPID.Public,
		VAPIDPrivateKey: p.VAPID.Private,
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrGone{resp.StatusCode}
	case resp.StatusCode >= 300:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Push-Dienst antwortet %d: %s", resp.StatusCode, truncate(string(b), 200))
	}
	return nil
}
