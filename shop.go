package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

type Status string

const (
	StatusForSale  Status = "frei"
	StatusReserved Status = "reserviert"
	StatusSold     Status = "verkauft"
)

// Vehicle is one tile of the shop's category page.
type Vehicle struct {
	ID          string `json:"id"` // products_id of the shop, stays the same when the title changes
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Price       string `json:"price,omitempty"`
	URL         string `json:"url"`
	Image       string `json:"image,omitempty"`
	Status      Status `json:"status"`
}

func (v Vehicle) String() string {
	parts := []string{v.Name}
	if v.Price != "" {
		parts = append(parts, v.Price)
	}
	if v.Description != "" {
		parts = append(parts, v.Description)
	}
	return truncate(strings.Join(parts, " · "), 200)
}

type Shop struct {
	URL  string
	HTTP *http.Client
}

const maxPages = 10

var errNoVehicles = errors.New("keine Fahrzeuge auf der Seite gefunden, sie ist leer oder wurde umgebaut")

// Vehicles reads the category including all following pages.
func (s *Shop) Vehicles(ctx context.Context) ([]Vehicle, error) {
	var out []Vehicle
	seen := map[string]bool{}
	next := s.URL
	for page := 1; next != ""; page++ {
		if page > maxPages {
			return nil, fmt.Errorf("mehr als %d Seiten in der Kategorie", maxPages)
		}
		doc, base, err := s.fetch(ctx, next)
		if err != nil {
			return nil, err
		}
		vs, err := parseVehicles(doc, base)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			if !seen[v.ID] {
				seen[v.ID] = true
				out = append(out, v)
			}
		}
		next = nextPage(doc, base, page)
	}
	if len(out) == 0 {
		return nil, errNoVehicles
	}
	return out, nil
}

func (s *Shop) fetch(ctx context.Context, u string) (*html.Node, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "wenckstern-alarm/1.0")
	req.Header.Set("Accept-Language", "de")
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("Shop nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("Shop antwortet mit Status %d", resp.StatusCode)
	}
	doc, err := html.Parse(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("Shop-Seite unlesbar: %w", err)
	}
	base := resp.Request.URL
	// the shop writes relative image paths against <base href>
	if b := find(doc, func(n *html.Node) bool { return n.Data == "base" && attr(n, "href") != "" }); b != nil {
		if r, err := base.Parse(attr(b, "href")); err == nil {
			base = r
		}
	}
	return doc, base, nil
}

func parseVehicles(doc *html.Node, base *url.URL) ([]Vehicle, error) {
	var out []Vehicle
	for _, tile := range findAll(doc, byClass("product-container")) {
		link := find(tile, byClass("product-url"))
		id := ""
		if in := find(tile, func(n *html.Node) bool { return n.Data == "input" && attr(n, "name") == "products_id" }); in != nil {
			id = attr(in, "value")
		} else {
			id = strings.TrimPrefix(attr(tile, "data-index"), "productlist_")
		}
		if link == nil || id == "" || text(link) == "" {
			// better a visible error than a silently missing vehicle
			return nil, errors.New("Fahrzeug-Kachel nicht lesbar, die Shop-Seite wurde wohl umgebaut")
		}
		title, desc := text(link), text(find(tile, byClass("description")))
		v := Vehicle{
			ID:          id,
			Name:        cleanStatus(title),
			Description: cleanStatus(desc),
			Price:       text(find(tile, byClass("current-price-container"))),
			URL:         resolve(base, attr(link, "href")),
			Status:      statusOf(title, desc),
		}
		if box := find(tile, byClass("product-image")); box != nil {
			if img := find(box, func(n *html.Node) bool { return n.Data == "img" }); img != nil {
				v.Image = resolve(base, attr(img, "src"))
			}
		}
		out = append(out, v)
	}
	return out, nil
}

var (
	titleSold     = regexp.MustCompile(`(?i)\b(verkauft|sold)\b`)
	titleReserved = regexp.MustCompile(`(?i)\breserviert\b`)
	marker        = regexp.MustCompile(`\*?\s*\b(VERKAUFT|RESERVIERT|SOLD)\b\s*\*?|(?i:\*\s*(verkauft|reserviert|sold)\s*\*)`)
)

// statusOf reads the marker. In the description only capitals count: a sentence
// like "Verkauft wird ein …" must not hide a vehicle. A false alarm is cheaper
// than a missed car.
func statusOf(title, desc string) Status {
	switch {
	case titleSold.MatchString(title), strings.Contains(desc, "VERKAUFT"):
		return StatusSold
	case titleReserved.MatchString(title), strings.Contains(desc, "RESERVIERT"):
		return StatusReserved
	}
	return StatusForSale
}

func cleanStatus(s string) string {
	return strings.Trim(strings.Join(strings.Fields(marker.ReplaceAllString(s, " ")), " "), " -–|")
}

// nextPage finds the link to page+1 in the pagination.
func nextPage(doc *html.Node, base *url.URL, page int) string {
	for _, p := range findAll(doc, byClass("pagination")) {
		for _, a := range findAll(p, func(n *html.Node) bool { return n.Data == "a" }) {
			u, err := base.Parse(attr(a, "href"))
			if err == nil && u.Host == base.Host && u.Query().Get("page") == strconv.Itoa(page+1) {
				return u.String()
			}
		}
	}
	return ""
}

// --- small HTML helpers ---

func byClass(c string) func(*html.Node) bool {
	return func(n *html.Node) bool {
		for _, f := range strings.Fields(attr(n, "class")) {
			if f == c {
				return true
			}
		}
		return false
	}
}

func attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}

func find(n *html.Node, ok func(*html.Node) bool) *html.Node {
	if all := findAll(n, ok); len(all) > 0 {
		return all[0]
	}
	return nil
}

func findAll(n *html.Node, ok func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	for d := range n.Descendants() {
		if d.Type == html.ElementNode && ok(d) {
			out = append(out, d)
		}
	}
	return out
}

func text(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		} else if d.Data == "br" {
			b.WriteString(" ")
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func resolve(base *url.URL, ref string) string {
	if ref == "" {
		return ""
	}
	u, err := base.Parse(ref)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return u.String()
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
