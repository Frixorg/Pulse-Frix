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
	edits   []string
	answers []string
	uploads []string
	calls   []string
	rows    string         // the buttons under the newest message or edit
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
		f.sent = append(f.sent, f.read(r))
		reply(map[string]any{"message_id": 7})
	case strings.HasSuffix(r.URL.Path, "/editMessageText"):
		f.edits = append(f.edits, f.read(r))
		reply(true)
	case strings.HasSuffix(r.URL.Path, "/answerCallbackQuery"):
		f.answers = append(f.answers, f.read(r))
		reply(true)
	case strings.HasSuffix(r.URL.Path, "/sendPhoto"):
		if f.fail != nil {
			_ = json.NewEncoder(w).Encode(f.fail)
			return
		}
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			_ = r.ParseMultipartForm(1 << 20)
			f.uploads = append(f.uploads, "sendPhoto")
			f.sent, f.rows = append(f.sent, r.FormValue("caption")), r.FormValue("reply_markup")
		} else {
			f.sent = append(f.sent, f.read(r))
		}
		reply(map[string]any{"message_id": 7, "photo": []map[string]any{{"file_id": "small"}, {"file_id": "big"}}})
	case strings.HasSuffix(r.URL.Path, "/setMyProfilePhoto"):
		_ = r.ParseMultipartForm(1 << 20)
		file, _, err := r.FormFile("avatar")
		if err == nil && strings.Contains(r.FormValue("photo"), "attach://avatar") {
			head := make([]byte, 3)
			_, _ = file.Read(head)
			if string(head) == "\xff\xd8\xff" {
				f.uploads = append(f.uploads, "avatar")
			}
		}
		reply(true)
	default:
		f.calls = append(f.calls, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		reply(true)
	}
}

func (f *fakeTelegram) read(r *http.Request) string {
	var m struct {
		Text string          `json:"text"`
		Cap  string          `json:"caption"`
		Rows json.RawMessage `json:"reply_markup"`
	}
	_ = json.NewDecoder(r.Body).Decode(&m)
	if !strings.HasSuffix(r.URL.Path, "/answerCallbackQuery") {
		f.rows = string(m.Rows)
	}
	return m.Text + m.Cap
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
	if len(got) != 1 || !strings.Contains(got[0], "Hot &amp; bothered") || !strings.Contains(got[0], "Critical") || !strings.Contains(got[0], "web&lt;1&gt;") {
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
	if got := fake.take(); len(got) != 1 || !strings.Contains(got[0], "Back to normal") {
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

func has(msgs []string, want string) bool {
	return strings.Contains(strings.Join(msgs, "\n--\n"), want)
}

func joined(user, chat int64, canPost bool) telegram.Update {
	return telegram.Update{Membership: &telegram.MemberUpdate{
		Chat: telegram.Chat{ID: chat, Type: "channel", Title: "Status"}, From: telegram.User{ID: user},
		New: telegram.Member{Status: "administrator", CanPostMessages: canPost}}}
}

func dm(user int64, text string) telegram.Update {
	return telegram.Update{Message: &telegram.Message{
		Chat: telegram.Chat{ID: user, Type: "private", FirstName: "Ann"}, From: &telegram.User{ID: user, FirstName: "Ann"}, Text: text}}
}

// Adding the bot to a channel must never be met with silence.
func TestTelegramGuidesAfterBeingAdded(t *testing.T) {
	s, fake, st, org := newTelegramTest(t)
	ctx, tg := context.Background(), s.telegram
	tg.handleUpdate(ctx, joined(7, -50, true))
	if got := fake.take(); len(got) != 1 || !strings.Contains(got[0], "One step left") {
		t.Fatalf("no guidance in the channel: %q", got)
	}
	// The person then opens the bot from Pulse, and picks that channel.
	p, _ := tg.startLink(org, "owner@example.com")
	tg.handleUpdate(ctx, dm(7, "/start "+p.Code))
	if got := fake.take(); !has(got, "Where should I send") {
		t.Fatalf("bot did not ask where: %q", got)
	}
	if v := tg.pendingFor(org); v == nil || v.UserName != "Ann" {
		t.Fatalf("dashboard cannot see the bot was opened: %+v", v)
	}
	// Somebody else pressing a button gets nothing.
	tg.handleUpdate(ctx, telegram.Update{Callback: &telegram.Callback{From: telegram.User{ID: 8}, Data: "use:-50"}})
	if _, err := st.GetTelegramLink(org); err == nil {
		t.Fatal("a stranger connected the chat")
	}
	tg.handleUpdate(ctx, telegram.Update{Callback: &telegram.Callback{From: telegram.User{ID: 7}, Data: "use:-50"}})
	if l, err := st.GetTelegramLink(org); err != nil || l.ChatID != -50 || l.ChatTitle != "Status" {
		t.Fatalf("not connected: %+v %v", l, err)
	}
	if got := fake.take(); !has(got, "Connected to Pulse") || !has(got, "no alert rules yet") || !has(got, "Server status") {
		t.Fatalf("welcome incomplete: %q", got)
	}
}

func TestTelegramConnectsOnJoin(t *testing.T) {
	s, fake, st, org := newTelegramTest(t)
	ctx, tg := context.Background(), s.telegram
	p, _ := tg.startLink(org, "owner@example.com")
	tg.handleUpdate(ctx, dm(7, "/start "+p.Code))
	fake.take()

	tg.handleUpdate(ctx, joined(9, -60, true)) // a different person's channel
	if _, err := st.GetTelegramLink(org); err == nil {
		t.Fatal("connected somebody else's channel")
	}
	fake.take()
	tg.handleUpdate(ctx, joined(7, -61, false))
	if got := fake.take(); !has(got, "not allowed to post") {
		t.Fatalf("missing permission was not explained: %q", got)
	}
	tg.handleUpdate(ctx, joined(7, -61, true))
	if l, err := st.GetTelegramLink(org); err != nil || l.ChatID != -61 {
		t.Fatalf("not connected after permission was granted: %v", err)
	}
	fake.take()

	// Connected channels are left alone, and removal is reported.
	tg.handleUpdate(ctx, telegram.Update{ChannelPost: &telegram.Message{Chat: telegram.Chat{ID: -61, Type: "channel"}, Text: "PULSE-OLD and chatter"}})
	if got := fake.take(); len(got) != 0 {
		t.Fatalf("talked over a connected channel: %q", got)
	}
	gone := joined(7, -61, false)
	gone.Membership.New.Status = "kicked"
	tg.handleUpdate(ctx, gone)
	if l, _ := st.GetTelegramLink(org); !strings.Contains(l.LastError, "removed") {
		t.Fatalf("removal not reported: %+v", l)
	}
}

func TestTelegramExpiredCodeGetsAnAnswer(t *testing.T) {
	s, fake, _, _ := newTelegramTest(t)
	post := telegram.Update{ChannelPost: &telegram.Message{Chat: telegram.Chat{ID: -5, Type: "channel"}, Text: "PULSE-GONE"}}
	s.telegram.handleUpdate(context.Background(), post)
	s.telegram.handleUpdate(context.Background(), post)
	if got := fake.take(); len(got) != 1 || !strings.Contains(got[0], "no longer works") {
		t.Fatalf("want one answer, got %q", got)
	}
	post.ChannelPost.Text = "just talking"
	post.ChannelPost.Chat.ID = -6
	s.telegram.handleUpdate(context.Background(), post)
	if got := fake.take(); len(got) != 0 {
		t.Fatalf("answered ordinary chatter: %q", got)
	}
}

// The profile is set once: what the owner changes in BotFather later stays.
func TestTelegramProfileOnce(t *testing.T) {
	s, fake, _, _ := newTelegramTest(t)
	s.telegram.setUpProfile(context.Background())
	if len(fake.uploads) != 1 || !has(fake.calls, "setMyDescription") || !has(fake.calls, "setMyShortDescription") {
		t.Fatalf("profile not set: %q %q", fake.uploads, fake.calls)
	}
	s.telegram.setUpProfile(context.Background())
	if len(fake.uploads) != 1 {
		t.Fatalf("picture sent again")
	}
	if n := len([]rune(botShort)); n > 120 {
		t.Errorf("short description has %d characters", n)
	}
	if n := len([]rune(botLong)); n > 512 {
		t.Errorf("description has %d characters", n)
	}
}

func TestTelegramHelloAndMenu(t *testing.T) {
	s, fake, st, org := newTelegramTest(t)
	s.cfg.PublicURL = "https://pulse.example.com"
	ctx, tg := context.Background(), s.telegram
	tg.handleUpdate(ctx, dm(7, "/start"))
	if got := fake.take(); !has(got, "Hi, I'm Pulse") || len(fake.uploads) != 1 || !strings.Contains(fake.rows, "https://pulse.example.com/app/alerts") {
		t.Fatalf("hello: %q %v %s", got, fake.uploads, fake.rows)
	}
	// The second banner reuses the picture Telegram already has.
	tg.handleUpdate(ctx, dm(8, "/start"))
	if got := fake.take(); !has(got, "Hi, I'm Pulse") || len(fake.uploads) != 1 {
		t.Fatalf("second hello: %q %v", got, fake.uploads)
	}
	click := func(from, chat int64, data string) {
		tg.pressed = map[int64]time.Time{}
		tg.handleUpdate(ctx, telegram.Update{Callback: &telegram.Callback{ID: "1", From: telegram.User{ID: from}, Data: data,
			Message: &telegram.Message{ID: 7, Chat: telegram.Chat{ID: chat}}}})
	}
	// Nobody sees anything about a server from a chat that is not connected.
	click(7, 7, "m:status")
	if len(fake.edits) != 0 || !has(fake.answers, "not connected") {
		t.Fatalf("stranger: %q %q", fake.edits, fake.answers)
	}

	seedServer(t, st, org, "95")
	seedLink(t, st, org, model.TelegramSettings{})
	servers, _ := st.ListServers(org)
	fake.answers = nil
	click(9, -100, "m:now:"+servers[0].ID)
	if !has(fake.answers, "CPU 95%") || len(fake.take()) != 0 {
		t.Fatalf("a look at the server: %q", fake.answers)
	}
	click(9, -100, "m:status")
	if !has(fake.edits, "Server status") || len(fake.take()) != 0 {
		t.Fatalf("refresh must redraw, not post: %q", fake.edits)
	}
	fake.edits = nil
	click(9, -100, "m:home")
	if len(fake.edits) != 0 {
		t.Fatalf("the menu is for private chats: %q", fake.edits)
	}
}

func TestTelegramNoButtonsWithoutPublicAddress(t *testing.T) {
	s, _, _, _ := newTelegramTest(t)
	for _, u := range []string{"", "http://localhost:3000", "pulse.example.com"} {
		if s.cfg.PublicURL = u; s.linkRow("x", "/", "") != nil {
			t.Errorf("%q would make Telegram refuse the message", u)
		}
	}
}
