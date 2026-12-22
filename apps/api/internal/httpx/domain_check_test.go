package httpx

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/frix-me/pulse/api/internal/model"
)

func TestEmbeddable(t *testing.T) {
	const origin = "https://pulse.example.com"
	for _, c := range []struct {
		csp, xfo string
		want     bool
	}{
		{"", "", true},
		{"", "SAMEORIGIN", false},
		{"default-src 'self'", "", true},
		{"frame-ancestors 'none'", "", false},
		{"frame-ancestors 'self'", "", false},
		{"default-src 'self'; frame-ancestors 'self' https://pulse.example.com", "DENY", true},
		{"frame-ancestors *", "DENY", true},
	} {
		h := http.Header{}
		if c.csp != "" {
			h.Set("Content-Security-Policy", c.csp)
		}
		if c.xfo != "" {
			h.Set("X-Frame-Options", c.xfo)
		}
		if got := embeddable(h, origin); got != c.want {
			t.Errorf("embeddable(%q, %q) = %v", c.csp, c.xfo, got)
		}
	}
}

func TestSiteDescribe(t *testing.T) {
	base, _ := url.Parse("https://shop.example.com/en/")
	r := &siteCheck{}
	r.describe(`<html><head><title> Shop &amp;
		more </title><meta content='Best shop' name=description>
		<meta property="og:image" content="/share.png"><meta name="theme-color" content="red;x">
		<link rel="icon" href="/logo.svg"><link rel="shortcut icon" href="../fav.png"></head>`, base)
	if r.Title != "Shop & more" || r.Description != "Best shop" || r.ThemeColor != "" ||
		r.cover != "https://shop.example.com/share.png" || r.icon != "https://shop.example.com/fav.png" {
		t.Fatalf("%+v", r)
	}
}

// The endpoint must only ever reach domains the server itself publishes, and
// never a private address.
func TestDomainCheckScope(t *testing.T) {
	s, _, st, org := newTelegramTest(t)
	srv := &model.Server{ServerID: "srv1", Hostname: "h"}
	if err := st.UpsertServer(org, srv); err != nil {
		t.Fatal(err)
	}
	_ = st.SaveDiscovery(org, "srv1", json.RawMessage(`{"resources":[
		{"type":"nginx_vhost","id":"v","name":"shop.example.com *.example.com localhost","attributes":{}},
		{"type":"tls_certificate","id":"c","name":"example.com","health":"HEALTHY","attributes":{"dns_names":["example.com","*.example.com"],"days_left":40}}]}`))
	var asked []string
	guarded := s.sites.do
	s.sites.do = func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.Host)
		if r.URL.Hostname() == "localhost" {
			return guarded(r)
		}
		rec := httptest.NewRecorder()
		rec.Header().Set("Content-Type", "text/html")
		_, _ = rec.WriteString("<title>Shop</title>")
		return rec.Result(), nil
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	do := loginClient(t, ts.URL)

	code, body := do("GET", "/servers/"+srv.ID+"/domains/shop.example.com/check", "")
	if code != 200 || !strings.Contains(body, `"title":"Shop"`) || !strings.Contains(body, `"embeddable":true`) {
		t.Fatalf("%d %s", code, body)
	}
	if code, _ := do("GET", "/servers/"+srv.ID+"/domains/evil.example.org/check", ""); code != 404 {
		t.Fatalf("foreign domain: %d", code)
	}
	if len(asked) != 1 {
		t.Fatalf("requests made: %v", asked)
	}
	if code, body := do("GET", "/servers/"+srv.ID+"/domains/localhost/check", ""); code != 200 || !strings.Contains(body, `"reachable":false`) {
		t.Fatalf("private address: %d %s", code, body)
	}
	if _, body := do("GET", "/servers/"+srv.ID+"/domains", ""); !strings.Contains(body, `"tls_days_left":40`) {
		t.Fatalf("wildcard certificate not matched: %s", body)
	}
}

func TestRenameServer(t *testing.T) {
	s, fake, st, org := newTelegramTest(t)
	seedServer(t, st, org, "95")
	_ = st.CreateAlert(&model.Alert{ID: "a1", OrgID: org, Name: "CPU", Expr: "cpu > 80", Severity: model.SevCritical, Enabled: true})
	seedLink(t, st, org, model.TelegramSettings{AlertsEnabled: true, MinSeverity: model.SevInfo})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	do := loginClient(t, ts.URL)
	list, _ := st.ListServers(org)
	path := "/servers/" + list[0].ID

	if code, body := do("PATCH", path, `{"name":"  Main \n shop "}`); code != 200 || !strings.Contains(body, `"name":"Main shop"`) {
		t.Fatalf("%d %s", code, body)
	}
	if code, _ := do("PATCH", path, `{"name":"`+strings.Repeat("x", 61)+`"}`); code != 400 {
		t.Fatalf("long name accepted: %d", code)
	}
	if code, _ := do("PATCH", path, `{}`); code != 400 {
		t.Fatalf("missing name accepted: %d", code)
	}
	// The agent keeps reporting its hostname; the chosen name must survive.
	_ = st.EnsureServer(org, "srv1", "web2", list[0].LastSeenAt, model.HealthHealthy)
	s.telegram.deliverAll(context.Background(), list[0].LastSeenAt)
	got := fake.take()
	if len(got) != 1 || !strings.Contains(got[0], "Critical on <b>Main shop</b>") || !strings.Contains(got[0], "on Main shop") {
		t.Fatalf("alert does not use the name: %q", got)
	}
	if code, body := do("PATCH", path, `{"name":""}`); code != 200 || !strings.Contains(body, `"name":""`) {
		t.Fatalf("clear: %d %s", code, body)
	}
}
