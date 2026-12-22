package httpx

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/config"
	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/store"
	"github.com/frix-me/pulse/api/internal/telegram"
)

// fakeTelegram is a Bot API that records messages and replays queued updates.
type fakeTelegram struct {
	mu      sync.Mutex
	sent    []string
	updates []map[string]any
	fail    map[string]any // sendMessage answers with this when set
}

func (f *fakeTelegram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reply := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": v}) }
	switch {
	case strings.HasSuffix(r.URL.Path, "/getMe"):
		reply(map[string]any{"id": 1, "first_name": "Pulse", "username": "test_bot"})
	case strings.HasSuffix(r.URL.Path, "/getUpdates"):
		out := f.updates
		f.updates = nil
		if out == nil {
			out = []map[string]any{}
			time.Sleep(5 * time.Millisecond)
		}
		reply(out)
	case strings.HasSuffix(r.URL.Path, "/sendMessage"):
		if f.fail != nil {
			_ = json.NewEncoder(w).Encode(f.fail)
			return
		}
		var m struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&m)
		f.sent = append(f.sent, m.Text)
		reply(map[string]any{})
	}
}

func (f *fakeTelegram) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.sent
	f.sent = nil
	return out
}

func newTelegramTest(t *testing.T) (*Server, *fakeTelegram, *store.Memory, string) {
	t.Helper()
	fake := &fakeTelegram{}
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)
	st := store.NewMemory()
	hash, _ := auth.HashPassword("supersecret123")
	org, _, err := st.SeedOrgOwner("Test", "owner@example.com", hash)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	cfg.Env, cfg.TelegramBotToken, cfg.TelegramAPIURL = "development", "1:TOKEN", ts.URL
	return New(cfg, st, slog.New(slog.NewTextHandler(discard{}, nil))), fake, st, org.ID
}

func seedServer(t *testing.T, st *store.Memory, orgID string, cpu string) {
	t.Helper()
	now := time.Now().UTC()
	if err := st.UpsertServer(orgID, &model.Server{ServerID: "srv1", Hostname: "web<1>", Status: model.HealthHealthy, LastSeenAt: now}); err != nil {
		t.Fatal(err)
	}
	setCPU(st, orgID, cpu)
}

func setCPU(st *store.Memory, orgID, cpu string) {
	_ = st.SaveMetrics(orgID, "srv1", json.RawMessage(`{"cpu_percent":`+cpu+`,"mem_total_bytes":100,"mem_used_bytes":40}`))
}

func seedLink(t *testing.T, st *store.Memory, orgID string, set model.TelegramSettings) {
	t.Helper()
	if err := st.SaveTelegramLink(&model.TelegramLink{OrgID: orgID, ChatID: -100, ChatTitle: "ops", LastStatusAt: time.Now().UTC(), Settings: set}); err != nil {
		t.Fatal(err)
	}
}

func TestTelegramAlertLifecycle(t *testing.T) {
	s, fake, st, org := newTelegramTest(t)
	seedServer(t, st, org, "95")
	_ = st.CreateAlert(&model.Alert{ID: "a1", OrgID: org, Name: "Hot & bothered", Expr: "cpu > 80", Severity: model.SevCritical, Enabled: true})
	seedLink(t, st, org, model.TelegramSettings{AlertsEnabled: true, MinSeverity: model.SevInfo, NotifyRecovery: true})
	ctx := context.Background()

	s.telegram.deliverAll(ctx, time.Now().UTC())
	got := fake.take()
	if len(got) != 1 || !strings.Contains(got[0], "CRITICAL · Hot &amp; bothered") || !strings.Contains(got[0], "web&lt;1&gt;") {
		t.Fatalf("firing message wrong: %q", got)
	}
	s.telegram.deliverAll(ctx, time.Now().UTC())
	if got := fake.take(); len(got) != 0 {
		t.Fatalf("alert announced twice: %q", got)
	}
	// The dashboard sees the recovery first; the chat must still hear about it.
	setCPU(st, org, "10")
	_ = s.evaluateAlerts(org)
	s.telegram.deliverAll(ctx, time.Now().UTC())
	if got := fake.take(); len(got) != 1 || !strings.Contains(got[0], "RESOLVED") {
		t.Fatalf("want one recovery, got %q", got)
	}
}

// After a restart the in-memory timers are empty, so a rule with a delay is
// breaching but not yet firing. That is neither a recovery nor a new alert.
func TestTelegramRestartIsSilent(t *testing.T) {
	s, fake, st, org := newTelegramTest(t)
	seedServer(t, st, org, "95")
	rule := &model.Alert{ID: "a1", OrgID: org, Name: "CPU", Expr: "cpu > 80", Severity: model.SevWarning, Enabled: true}
	_ = st.CreateAlert(rule)
	seedLink(t, st, org, model.TelegramSettings{AlertsEnabled: true, MinSeverity: model.SevInfo, NotifyRecovery: true})
	ctx := context.Background()
	s.telegram.deliverAll(ctx, time.Now().UTC())
	fake.take()

	delayed := *rule
	delayed.ForSeconds = 3600
	_ = st.UpdateAlert(org, &delayed)
	restarted := New(s.cfg, st, s.logger)
	restarted.telegram.deliverAll(ctx, time.Now().UTC())
	if got := fake.take(); len(got) != 0 {
		t.Fatalf("restart must be silent, got %q", got)
	}

	// Switching a rule off is not a recovery.
	delayed.Enabled = false
	_ = st.UpdateAlert(org, &delayed)
	restarted.telegram.deliverAll(ctx, time.Now().UTC())
	if got := fake.take(); len(got) != 0 {
		t.Fatalf("disabling a rule must be silent, got %q", got)
	}
	if l, _ := st.GetTelegramLink(org); len(l.Notified) != 0 {
		t.Fatal("disabled rule is still tracked as announced")
	}
}

func TestTelegramSeverityFilterAndFailure(t *testing.T) {
	s, fake, st, org := newTelegramTest(t)
	seedServer(t, st, org, "95")
	_ = st.CreateAlert(&model.Alert{ID: "a1", OrgID: org, Name: "CPU", Expr: "cpu > 80", Severity: model.SevWarning, Enabled: true})
	seedLink(t, st, org, model.TelegramSettings{AlertsEnabled: true, MinSeverity: model.SevCritical})
	ctx, now := context.Background(), time.Now().UTC()
	s.telegram.deliverAll(ctx, now)
	if got := fake.take(); len(got) != 0 {
		t.Fatalf("warning passed a critical-only filter: %q", got)
	}

	_ = st.UpdateTelegramLink(org, func(l *model.TelegramLink) bool { l.Settings.MinSeverity = model.SevInfo; return true })
	fake.fail = map[string]any{"ok": false, "error_code": 403, "description": "Forbidden: bot was kicked"}
	s.telegram.deliverAll(ctx, now)
	l, _ := st.GetTelegramLink(org)
	if l.LastError == "" || len(l.Notified) != 0 {
		t.Fatalf("failed delivery must be recorded and retried: %+v", l)
	}
	fake.fail = nil
	s.telegram.deliverAll(ctx, now) // still backing off
	if got := fake.take(); len(got) != 0 {
		t.Fatal("did not back off after a refusal")
	}
	s.telegram.deliverAll(ctx, now.Add(10*time.Minute))
	if got := fake.take(); len(got) != 1 {
		t.Fatalf("alert was not retried: %q", got)
	}
}

func TestTelegramStatusSchedule(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2030, 1, 2, h, m, 0, 0, time.UTC) }
	for _, c := range []struct {
		now         time.Time
		every, anch int
		want        time.Time
	}{
		{at(10, 0), 24, 5*60 + 30, at(5, 30)},
		{at(5, 0), 24, 5*60 + 30, at(5, 30).Add(-24 * time.Hour)},
		{at(5, 30), 24, 5*60 + 30, at(5, 30)},
		{at(23, 0), 6, 5*60 + 30, at(17, 30)},
		{at(1, 0), 6, 5*60 + 30, at(23, 30).Add(-24 * time.Hour)},
	} {
		if got := lastStatusSlot(c.now, c.every, c.anch); !got.Equal(c.want) {
			t.Errorf("slot(%s, %dh, %d) = %s, want %s", c.now, c.every, c.anch, got, c.want)
		}
	}

	s, fake, st, org := newTelegramTest(t)
	seedServer(t, st, org, "12")
	now := time.Now().UTC()
	seedLink(t, st, org, model.TelegramSettings{StatusEveryHours: 1, StatusMinuteUTC: now.Minute()})
	s.telegram.deliverAll(context.Background(), now)
	if got := fake.take(); len(got) != 0 {
		t.Fatalf("report sent before its slot: %q", got)
	}
	later := now.Add(61 * time.Minute)
	s.telegram.deliverAll(context.Background(), later)
	s.telegram.deliverAll(context.Background(), later)
	if got := fake.take(); len(got) != 1 || !strings.Contains(got[0], "Offline") {
		t.Fatalf("want exactly one report naming the silent server, got %q", got)
	}
}

func loginClient(t *testing.T, base string) func(method, path, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(base+"/api/v1/auth/login", "application/json",
		strings.NewReader(`{"email":"owner@example.com","password":"supersecret123"}`))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("login failed: %v %v", err, resp)
	}
	resp.Body.Close()
	cookie := resp.Cookies()[0]
	return func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, base+"/api/v1"+path, strings.NewReader(body))
		req.AddCookie(cookie)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
}

func TestTelegramLinkFlow(t *testing.T) {
	s, fake, st, org := newTelegramTest(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.RunBackground(ctx)
	do := loginClient(t, ts.URL)

	code, body := do("POST", "/integrations/telegram/link", "")
	var v telegramView
	if json.Unmarshal([]byte(body), &v); code != 201 || v.Pending == nil {
		t.Fatalf("link start: %d %s", code, body)
	}
	if strings.Contains(body, "1:TOKEN") {
		t.Fatal("bot token leaked to the dashboard")
	}
	post := func(id int, chat int64, text string) {
		fake.mu.Lock()
		fake.updates = append(fake.updates, map[string]any{"update_id": id, "channel_post": map[string]any{
			"chat": map[string]any{"id": chat, "type": "channel", "title": "Ops"}, "text": text}})
		fake.mu.Unlock()
	}
	post(1, -7, "PULSE-WRONGCODE")
	post(2, -42, v.Pending.Code)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if l, err := st.GetTelegramLink(org); err == nil {
			if l.ChatID != -42 {
				t.Fatalf("linked the wrong chat: %d", l.ChatID)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("chat was never linked")
		}
		time.Sleep(10 * time.Millisecond)
	}

	if code, body = do("PATCH", "/integrations/telegram", `{"alerts_enabled":true,"min_severity":"WARNING","notify_recovery":false,"status_every_hours":5,"status_minute_utc":0}`); code != 400 {
		t.Fatalf("bad interval accepted: %d %s", code, body)
	}
	if code, body = do("PATCH", "/integrations/telegram", `{"alerts_enabled":true,"min_severity":"WARNING","notify_recovery":false,"status_every_hours":6,"status_minute_utc":330}`); code != 200 || !strings.Contains(body, `"status_minute_utc":330`) {
		t.Fatalf("settings: %d %s", code, body)
	}
	if code, body = do("POST", "/integrations/telegram/send", `{"kind":"status"}`); code != 200 {
		t.Fatalf("send: %d %s", code, body)
	}
	if code, _ = do("DELETE", "/integrations/telegram", ""); code != 200 {
		t.Fatalf("disconnect: %d", code)
	}
}

func TestTelegramErrorsNeverCarryTheToken(t *testing.T) {
	c := telegram.New("http://127.0.0.1:1", "1:SECRETTOKEN")
	if _, err := c.GetMe(context.Background()); err == nil || strings.Contains(err.Error(), "SECRETTOKEN") {
		t.Fatalf("token leaked or no error: %v", err)
	}
}
