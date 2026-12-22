package httpx

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/config"
	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/release"
	"github.com/frix-me/pulse/api/internal/store"

	"log/slog"
)

func updatesFor(t *testing.T, mode, feed string) updatesView {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+release.Path {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, feed)
	}))
	defer upstream.Close()
	t.Setenv("PULSE_UPDATE_BASE", upstream.URL)
	st := store.NewMemory()
	hash, _ := auth.HashPassword("correct-horse-battery-9")
	org, _, _ := st.SeedOrgOwner("Default", "me@example.com", hash)
	for id, snap := range map[string]string{
		"srv_host":   `{"agent_version":"` + release.Current() + `","beside_api":true}`,
		"srv_remote": `{"agent_version":"` + release.Current() + `"}`,
		"srv_old":    `{}`,
	} {
		_ = st.EnsureServer(org.ID, id, id, time.Now(), model.HealthHealthy)
		_ = st.SaveDiscovery(org.ID, id, json.RawMessage(snap))
	}
	cfg := config.Load()
	cfg.Env, cfg.Mode = "development", mode
	ts := httptest.NewServer(New(cfg, st, slog.New(slog.NewTextHandler(discard{}, nil))).Handler())
	defer ts.Close()
	resp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"email":"me@example.com","password":"correct-horse-battery-9"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	req, _ := http.NewRequest("GET", ts.URL+"/api/v1/updates", nil)
	for _, c := range resp.Cookies() {
		req.AddCookie(c)
	}
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var v updatesView
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil || resp.StatusCode != 200 {
		t.Fatalf("updates: %d %v", resp.StatusCode, err)
	}
	return v
}

func TestUpdates(t *testing.T) {
	const feed = `[{"version":"99.0.0","date":"x","changes":["new"]}]`
	outdated := func(v updatesView) (n int, host bool) {
		for _, s := range v.Servers {
			if s.Outdated {
				n++
				host = host || s.HostsPulse
			}
		}
		return
	}
	// Self-hosted: the host follows the newest release, other servers this API.
	v := updatesFor(t, "local", feed)
	if n, host := outdated(v); v.Latest != "99.0.0" || len(v.News) != 1 || n != 2 || !host {
		t.Errorf("self-hosted: latest %s, %d outdated, host %v", v.Latest, n, host)
	}
	// Cloud: only the agent that is older than this API, whatever is on main.
	v = updatesFor(t, "cloud", feed)
	if n, host := outdated(v); v.Latest != release.Current() || n != 1 || host {
		t.Errorf("cloud: latest %s, %d outdated, host %v", v.Latest, n, host)
	}
	if v = updatesFor(t, "local", "broken"); v.CheckError == "" || v.Latest != release.Current() {
		t.Errorf("a broken release list must be reported and ignored: %+v", v)
	}
}

func TestUpdateScriptIsValidShell(t *testing.T) {
	cfg := config.Load()
	cfg.UpdateTarball = "http://x/it's.tgz"
	s := New(cfg, store.NewMemory(), slog.New(slog.NewTextHandler(discard{}, nil)))
	for _, script := range []string{s.updateScript(), s.updateCommand()} {
		if out, err := exec.Command("sh", "-n", "-c", script).CombinedOutput(); err != nil {
			t.Errorf("%v: %s\n%s", err, out, script)
		}
	}
}
