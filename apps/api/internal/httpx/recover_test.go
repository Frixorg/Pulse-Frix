package httpx

import (
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/config"
	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/store"
)

func TestRecoverLogin(t *testing.T) {
	st := store.NewMemory()
	hash, _ := auth.HashPassword("correct-horse-battery-9")
	first, owner, _ := st.SeedOrgOwner("Default", "me@example.com", hash)
	time.Sleep(time.Millisecond)
	second, _, _ := st.SeedOrgOwner("Default", "admin@example.com", hash)
	for org, id := range map[string]string{first.ID: "srv_a", second.ID: "srv_b"} {
		if err := st.EnsureServer(org, id, id, time.Now(), model.HealthHealthy); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Load()
	cfg.Mode = "local"
	srv := New(cfg, st, slog.New(slog.NewTextHandler(discard{}, nil)))

	email, password, joined, err := srv.RecoverLogin()
	if err != nil || email != "me@example.com" || joined != 1 {
		t.Fatalf("recover = %q, %d, %v", email, joined, err)
	}
	u, _ := st.GetUser(first.ID, owner.ID)
	if !auth.VerifyPassword(password, u.PasswordHash) {
		t.Error("the printed password does not sign in")
	}
	if list, _ := st.ListServers(first.ID); len(list) != 2 {
		t.Errorf("%d servers after recovery, want 2", len(list))
	}
	if _, _, err := st.FindLoginByEmail("admin@example.com"); err == nil {
		t.Error("the extra account is still there")
	}

	cfg.Mode = "cloud"
	if _, _, _, err := srv.RecoverLogin(); err == nil {
		t.Error("recovery ran on Pulse Cloud")
	}
}

func TestSessionCookieFollowsTheConnection(t *testing.T) {
	for _, c := range []struct {
		mode, header, value string
		secure              bool
	}{
		{"local", "Origin", "http://203.0.113.7:3210", false},
		{"local", "Origin", "https://pulse.example.com", true},
		{"local", "X-Forwarded-Proto", "https", true},
		{"cloud", "Origin", "http://203.0.113.7", true},
	} {
		cfg := config.Load()
		cfg.Env, cfg.Mode = "production", c.mode
		st := store.NewMemory()
		org, user, _ := st.SeedOrgOwner("Default", "me@example.com", "x")
		srv := New(cfg, st, slog.New(slog.NewTextHandler(discard{}, nil)))
		r := httptest.NewRequest("POST", "/", nil)
		r.Header.Set(c.header, c.value)
		rec := httptest.NewRecorder()
		if err := srv.issueSession(rec, r, org.ID, user.ID); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(rec.Header().Get("Set-Cookie"), "Secure"); got != c.secure {
			t.Errorf("%s %s=%s: Secure=%v, want %v", c.mode, c.header, c.value, got, c.secure)
		}
	}
}

// The agent beside a self-hosted API must be let in by the account made in the
// browser, not only by one seeded from the .env.
func TestSetupAdmitsTheLocalAgent(t *testing.T) {
	t.Setenv("PULSE_BOOTSTRAP_ENROLLMENT_TOKEN", "pst_local_test")
	cfg := config.Load()
	cfg.Mode, cfg.EnableSetupWizard = "local", true
	st := store.NewMemory()
	srv := New(cfg, st, slog.New(slog.NewTextHandler(discard{}, nil)))
	srv.AdmitLocalAgent() // start-up, before anyone has an account
	r := httptest.NewRequest("POST", "/api/v1/setup", strings.NewReader(`{"email":"me@example.com","password":"correct-horse-battery-9"}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, r)
	if rec.Code != 201 {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	if _, err := st.ConsumeEnrollmentToken(auth.HashToken("pst_local_test"), time.Now()); err != nil {
		t.Fatalf("the local agent would be refused: %v", err)
	}
	srv.AdmitLocalAgent() // a restart must not make a used token valid again
	if _, err := st.ConsumeEnrollmentToken(auth.HashToken("pst_local_test"), time.Now()); err == nil {
		t.Error("a used token was accepted twice")
	}
}
