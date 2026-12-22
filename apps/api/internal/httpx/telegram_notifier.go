package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/store"
	"github.com/frix-me/pulse/api/internal/telegram"
)

const (
	telegramTick    = 15 * time.Second
	telegramCodeTTL = 15 * time.Minute
	// serverStaleAfter is how long an agent may be silent before a status
	// report calls its server offline.
	serverStaleAfter = 5 * time.Minute
)

// telegramService owns the bot: it links chats, announces alerts and sends
// scheduled status reports.
//
// See telegram_link.go for how a chat is linked.
type telegramService struct {
	s      *Server
	client *telegram.Client // nil when TELEGRAM_BOT_TOKEN is not set

	mu       sync.Mutex
	bot      *telegram.Bot
	botErr   error
	botErrAt time.Time
	pending  map[string]*pendingLink    // orgID -> link in progress
	invites  map[string]*operatorInvite // code -> see telegram_routines.go
	added    map[int64][]addedChat      // Telegram user -> chats they added the bot to
	pressed  map[int64]time.Time        // chatID -> last button press
	replied  map[int64]time.Time        // chatID -> last hint, so it cannot be made to spam
	retryAt  map[int64]time.Time        // chatID -> do not send before

	editEvery time.Duration // how often a run's progress is redrawn
}

func newTelegramService(s *Server, client *telegram.Client) *telegramService {
	return &telegramService{
		s:         s,
		client:    client,
		pending:   map[string]*pendingLink{},
		invites:   map[string]*operatorInvite{},
		added:     map[int64][]addedChat{},
		pressed:   map[int64]time.Time{},
		replied:   map[int64]time.Time{},
		retryAt:   map[int64]time.Time{},
		editEvery: 2 * time.Second,
	}
}

// run blocks until ctx is cancelled.
func (t *telegramService) run(ctx context.Context) {
	if t.client == nil {
		return
	}
	go t.updateLoop(ctx)
	go t.setUpProfile(ctx)
	tick := time.NewTicker(telegramTick)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			t.deliverAll(ctx, time.Now().UTC())
		}
	}
}

// identity returns the bot's profile, caching success for good and failure
// briefly so a broken token does not cost a round trip per page load.
func (t *telegramService) identity(ctx context.Context) (*telegram.Bot, error) {
	t.mu.Lock()
	bot, err, at := t.bot, t.botErr, t.botErrAt
	t.mu.Unlock()
	if bot != nil {
		return bot, nil
	}
	if err != nil && time.Since(at) < 30*time.Second {
		return nil, err
	}
	bot, err = t.client.GetMe(ctx)
	t.mu.Lock()
	t.bot, t.botErr, t.botErrAt = bot, err, time.Now()
	t.mu.Unlock()
	return bot, err
}

// --- delivery ---

func (t *telegramService) deliverAll(ctx context.Context, now time.Time) {
	links, err := t.s.store.ListTelegramLinks()
	if err != nil {
		t.s.logger.Warn("telegram: could not list links", "error", err)
		return
	}
	for i := range links {
		if ctx.Err() != nil {
			return
		}
		t.mu.Lock()
		wait := now.Before(t.retryAt[links[i].ChatID])
		t.mu.Unlock()
		if !wait {
			t.deliver(ctx, &links[i], now)
		}
	}
}

// deliver announces what changed since the last pass and sends a status report
// if one is due. It compares against the alerts already announced rather than
// listening for transitions, because the dashboard polls the same evaluator and
// may be the one that observes a change first.
func (t *telegramService) deliver(ctx context.Context, l *model.TelegramLink, now time.Time) {
	if err := t.s.evaluateAlerts(l.OrgID); err != nil {
		return // no trustworthy answer; saying "resolved" now would be a lie
	}
	rules, err := t.s.store.ListAlerts(l.OrgID)
	if err != nil {
		return
	}
	ruleOn := map[string]bool{}
	for _, r := range rules {
		ruleOn[r.ID] = r.Enabled
	}
	firing, breaching := t.s.alertState(l.OrgID)
	hosts := t.s.hostnames(l.OrgID)

	insts := make([]model.AlertInstance, 0, len(firing))
	for _, inst := range firing {
		insts = append(insts, inst)
	}
	sort.Slice(insts, func(i, j int) bool { return insts[i].StartedAt.Before(insts[j].StartedAt) })

	for _, inst := range insts {
		if _, done := l.Notified[inst.DedupKey]; done || !l.Settings.AlertsEnabled ||
			alertSeverityRank(inst.Severity) < alertSeverityRank(l.Settings.MinSeverity) {
			continue
		}
		if t.send(ctx, l, firingMessage(inst, hosts[inst.ServerID]), t.alertRows(l.OrgID, inst.ServerID)) != nil {
			return
		}
		inst := inst
		t.update(l, func(cur *model.TelegramLink) {
			if cur.Notified == nil {
				cur.Notified = map[string]model.AlertInstance{}
			}
			cur.Notified[inst.DedupKey] = inst
		})
	}

	for key, inst := range l.Notified {
		// Still breaching but not firing is a restart: the "for N seconds" timer
		// is being served again. The alert has not recovered.
		if _, on := firing[key]; on || breaching[key] {
			continue
		}
		// A rule that was deleted or switched off did not recover either.
		if l.Settings.AlertsEnabled && l.Settings.NotifyRecovery && ruleOn[inst.AlertID] {
			if t.send(ctx, l, resolvedMessage(inst, hosts[inst.ServerID], now), t.alertRows(l.OrgID, inst.ServerID)) != nil {
				return
			}
		}
		key := key
		t.update(l, func(cur *model.TelegramLink) { delete(cur.Notified, key) })
	}

	if every := l.Settings.StatusEveryHours; every > 0 &&
		l.LastStatusAt.Before(lastStatusSlot(now, every, l.Settings.StatusMinuteUTC)) {
		if t.send(ctx, l, t.s.statusMessage(l.OrgID, now), t.statusRows(l.ChatType == "private")) == nil {
			t.update(l, func(cur *model.TelegramLink) { cur.LastStatusAt = now })
		}
	}
}

// update persists delivery state, unless the link has moved to another chat.
func (t *telegramService) update(l *model.TelegramLink, fn func(*model.TelegramLink)) {
	err := t.s.store.UpdateTelegramLink(l.OrgID, func(cur *model.TelegramLink) bool {
		if cur.ChatID != l.ChatID {
			return false
		}
		fn(cur)
		return true
	})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		t.s.logger.Warn("telegram: could not save delivery state", "error", err)
	}
}

// send posts one message and records the outcome on the link.
func (t *telegramService) send(ctx context.Context, l *model.TelegramLink, text string, rows [][]telegram.Button) error {
	_, err := t.client.Send(ctx, l.ChatID, text, rows)
	var te *telegram.Error
	if errors.As(err, &te) && te.MigrateTo != 0 {
		newID := te.MigrateTo
		t.update(l, func(cur *model.TelegramLink) { cur.ChatID = newID })
		l.ChatID = newID
		_, err = t.client.Send(ctx, l.ChatID, text, rows)
	}
	if err == nil {
		now := time.Now().UTC()
		t.update(l, func(cur *model.TelegramLink) { cur.LastSentAt, cur.LastError = &now, "" })
		t.mu.Lock()
		delete(t.retryAt, l.ChatID)
		t.mu.Unlock()
		return nil
	}

	wait := time.Minute
	te = nil
	if errors.As(err, &te) {
		if te.RetryAfter > 0 {
			wait = te.RetryAfter
		} else if te.Code == 400 || te.Code == 401 || te.Code == 403 {
			wait = 5 * time.Minute // removed from the chat: somebody has to fix it
		}
	}
	t.mu.Lock()
	t.retryAt[l.ChatID] = time.Now().Add(wait)
	t.mu.Unlock()
	msg := telegramErrorText(err)
	t.update(l, func(cur *model.TelegramLink) { cur.LastError = msg })
	t.s.logger.Warn("telegram: delivery failed", "org", l.OrgID, "error", err)
	return err
}

// telegramErrorText turns a Bot API failure into something an operator can act on.
func telegramErrorText(err error) string {
	var te *telegram.Error
	if !errors.As(err, &te) {
		return "Pulse could not reach Telegram. It will keep retrying."
	}
	switch {
	case te.Code == 401 || te.Code == 404:
		return "Telegram rejected the bot token. Check TELEGRAM_BOT_TOKEN on the API."
	case te.Code == 403 || strings.Contains(te.Description, "chat not found") || strings.Contains(te.Description, "rights"):
		return "The bot can no longer post in this chat. Add it back as an admin allowed to post messages."
	case te.Code == 429:
		return "Telegram is rate-limiting the bot. Pulse will retry shortly."
	}
	return "Telegram refused the message: " + te.Description
}

// lastStatusSlot is the most recent scheduled report time at or before now.
func lastStatusSlot(now time.Time, everyHours, minuteUTC int) time.Time {
	step := time.Duration(everyHours) * time.Hour
	slot := now.UTC().Truncate(24 * time.Hour).Add(time.Duration(minuteUTC) * time.Minute)
	for slot.After(now) {
		slot = slot.Add(-step)
	}
	for !slot.Add(step).After(now) {
		slot = slot.Add(step)
	}
	return slot
}

func alertSeverityRank(s model.Severity) int {
	switch s {
	case model.SevCritical:
		return 2
	case model.SevWarning:
		return 1
	}
	return 0
}

// --- messages ---

func (s *Server) hostnames(orgID string) map[string]string {
	out := map[string]string{}
	servers, _ := s.store.ListServers(orgID)
	for _, srv := range servers {
		out[srv.ServerID] = serverLabel(srv)
	}
	return out
}

var severityWords = map[model.Severity][2]string{
	model.SevCritical: {"🔴", "Critical"},
	model.SevWarning:  {"🟠", "Warning"},
}

func severityWord(sev model.Severity) (icon, word string) {
	if w, ok := severityWords[sev]; ok {
		return w[0], w[1]
	}
	return "🔵", "For your information"
}

func firingMessage(inst model.AlertInstance, host string) string {
	icon, word := severityWord(inst.Severity)
	return fmt.Sprintf("%s <b>%s</b>\n%s on <b>%s</b>\n\n<blockquote>%s</blockquote>\n🕒 Since %s",
		icon, html.EscapeString(inst.Name), word, html.EscapeString(host), html.EscapeString(inst.RootCause),
		inst.StartedAt.UTC().Format("2 Jan, 15:04 UTC"))
}

func resolvedMessage(inst model.AlertInstance, host string, now time.Time) string {
	return fmt.Sprintf("🟢 <b>%s</b>\nBack to normal on <b>%s</b>\n\n⏱ It lasted %s",
		html.EscapeString(inst.Name), html.EscapeString(host), humanDuration(now.Sub(inst.StartedAt)))
}

// statusMessage summarises every server from the latest data the agents sent.
func (s *Server) statusMessage(orgID string, now time.Time) string {
	var b strings.Builder
	b.WriteString("📊 <b>Server status</b>")
	servers, err := s.store.ListServers(orgID)
	if err != nil || len(servers) == 0 {
		b.WriteString("\n\nNo servers are connected yet.")
		return b.String()
	}
	// Telegram caps a message at 4096 characters.
	const maxServers = 15
	for i, srv := range servers {
		if i == maxServers {
			fmt.Fprintf(&b, "\n\n…and %d more", len(servers)-maxServers)
			break
		}
		name := []rune(serverLabel(srv))
		if len(name) > 60 {
			name = name[:60]
		}
		host := html.EscapeString(string(name))
		if silent := now.Sub(srv.LastSeenAt); silent > serverStaleAfter {
			fmt.Fprintf(&b, "\n\n🔴 <b>%s</b>\nOffline, last heard from %s ago", host, humanDuration(silent))
			continue
		}
		fmt.Fprintf(&b, "\n\n🟢 <b>%s</b>", host)
		if raw, err := s.store.GetMetrics(orgID, srv.ServerID); err == nil {
			if lines := usageBars(raw); lines != "" {
				b.WriteString("\n<pre>" + lines + "</pre>")
			}
		}
		if running, total := s.containerCount(orgID, srv.ID); total > 0 {
			fmt.Fprintf(&b, "\n📦 %d of %d containers running", running, total)
		}
	}
	switch n := len(s.firingInstances(orgID)); n {
	case 0:
		b.WriteString("\n\n✅ No alerts firing")
	case 1:
		b.WriteString("\n\n🚨 <b>1 alert firing</b>")
	default:
		fmt.Fprintf(&b, "\n\n🚨 <b>%d alerts firing</b>", n)
	}
	return b.String() + "\n<i>" + now.Format("2 Jan, 15:04 UTC") + "</i>"
}

func (s *Server) containerCount(orgID, serverID string) (running, total int) {
	snap, err := s.loadSnapshot(orgID, serverID)
	if err != nil {
		return 0, 0
	}
	for _, c := range s.resourcesOfType(snap, "docker_container") {
		total++
		if c.Status == "running" {
			running++
		}
	}
	return running, total
}

var usageNames = [][2]string{{"cpu", "CPU "}, {"memory", "RAM "}, {"disk", "Disk"}}

// usageBars draws one small bar per reading.
func usageBars(raw json.RawMessage) string {
	const width = 10
	var lines []string
	for _, m := range usageNames {
		if v, ok := metricValueFromSample(raw, m[0]); ok {
			full := int(max(0, min(100, v))/100*width + 0.5)
			lines = append(lines, fmt.Sprintf("%s %s%s %3.0f%%", m[1], strings.Repeat("▰", full), strings.Repeat("▱", width-full), v))
		}
	}
	return strings.Join(lines, "\n")
}

func usageLine(raw json.RawMessage) string {
	var parts []string
	for _, m := range usageNames {
		if v, ok := metricValueFromSample(raw, m[0]); ok {
			parts = append(parts, fmt.Sprintf("%s %.0f%%", strings.TrimSpace(m[1]), v))
		}
	}
	return strings.Join(parts, " · ")
}

func humanDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under a minute"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
}
