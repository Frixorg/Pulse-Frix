package httpx

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/telegram"
)

// The bot's face: its profile, its menu and the buttons under its messages.
//
// Anyone in a connected channel or group can press a button there, so those
// buttons only redraw their own message or answer the person who pressed, and
// only ever show what that chat already receives. A private chat gets the full
// menu.

const (
	// profileVersion is raised when the pictures or texts below change, so that
	// they are sent to Telegram again. Until then they are sent once per bot,
	// and whatever its owner changes in BotFather afterwards stays.
	profileVersion = "1"

	botShort = "Watches your servers. Tells you here when something breaks, and when it is fixed. pulse.frix.me"
	botLong  = "I keep an eye on your servers and tell you here when something breaks.\n\n" +
		"🚨 Alerts the moment something goes wrong\n" +
		"🟢 A note when it is back to normal\n" +
		"📊 Status reports when you want them\n" +
		"⚡ Your deploy routines, one tap away\n\n" +
		"Press Start to begin."

	pressInterval = 2 * time.Second
)

// setUpProfile gives the bot its commands on every start, and its picture and
// texts once.
func (t *telegramService) setUpProfile(ctx context.Context) {
	private := []telegram.Command{
		{Command: "menu", Description: "Everything I can do"},
		{Command: "status", Description: "How your servers are doing"},
		{Command: "alerts", Description: "What is firing right now"},
		{Command: "routines", Description: "Run a routine on a server"},
		{Command: "help", Description: "How this works"},
	}
	// Only a failure to reach Telegram is worth another try: a refusal, such as
	// a method an older Bot API server does not know, would be the same again.
	try := func(what string, fn func() error) bool {
		for {
			err := fn()
			var te *telegram.Error
			if err == nil {
				return true
			}
			wait := time.Minute
			if errors.As(err, &te) {
				if te.RetryAfter == 0 {
					t.s.logger.Warn("telegram: could not set the bot's "+what, "error", err)
					return te.Code != 401 && te.Code != 404
				}
				wait = te.RetryAfter
			}
			select {
			case <-ctx.Done():
				return false
			case <-time.After(wait):
			}
		}
	}
	if !try("commands", func() error { return t.client.SetPrivateCommands(ctx, private) }) ||
		!try("group commands", func() error { return t.client.SetCommands(ctx, private[1:3]) }) {
		return
	}
	var bot *telegram.Bot
	if !try("profile", func() (err error) { bot, err = t.identity(ctx); return err }) || bot == nil {
		return
	}
	key := fmt.Sprintf("telegram.profile.%d", bot.ID)
	if done, err := t.s.store.GetState(key); err != nil || done == profileVersion {
		return
	}
	try("picture", func() error { return t.client.SetProfilePhoto(ctx, telegram.Avatar) })
	try("description", func() error { return t.client.SetDescription(ctx, botLong, botShort) })
	if ctx.Err() != nil {
		return
	}
	if err := t.s.store.SetState(key, profileVersion); err != nil {
		t.s.logger.Warn("telegram: could not remember that the profile is set", "error", err)
	}
}

// --- buttons ---

// linkRow is one row with a button into the dashboard. Telegram refuses a
// message with a link it cannot open, so there is none without a public address.
func (s *Server) linkRow(label, path, style string) [][]telegram.Button {
	u, err := url.Parse(s.cfg.PublicURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || !strings.Contains(u.Hostname(), ".") {
		return nil
	}
	return [][]telegram.Button{{{Text: label, URL: strings.TrimRight(s.cfg.PublicURL, "/") + path, Style: style}}}
}

func menuRow() []telegram.Button { return []telegram.Button{button("‹ Menu", "m:home")} }

// alertRows go under an alert: a look at the server right now, and Pulse.
func (t *telegramService) alertRows(orgID, serverID string) [][]telegram.Button {
	var rows [][]telegram.Button
	servers, _ := t.s.store.ListServers(orgID)
	for _, srv := range servers {
		if srv.ServerID == serverID && len(srv.ID) <= 50 {
			rows = append(rows, []telegram.Button{button("📈 Right now", "m:now:"+srv.ID)})
		}
	}
	return joinRow(rows, t.s.linkRow("Open Pulse", "/app/alerts", ""))
}

func (t *telegramService) statusRows(private bool) [][]telegram.Button {
	rows := joinRow([][]telegram.Button{{button("🔄 Refresh", "m:status")}}, t.s.linkRow("Open Pulse", "/app", ""))
	if private {
		rows = append(rows, menuRow())
	}
	return rows
}

// joinRow puts more buttons next to the last row.
func joinRow(rows, more [][]telegram.Button) [][]telegram.Button {
	if len(rows) == 0 || len(more) == 0 {
		return append(rows, more...)
	}
	last := len(rows) - 1
	rows[last] = append(rows[last], more[0]...)
	return append(rows, more[1:]...)
}

// --- screens ---

// orgsFor lists the organisations a chat may hear about: those that post to it
// and, one on one, those the person may run routines for.
func (t *telegramService) orgsFor(chatID int64, private bool) []string {
	var out []string
	seen := map[string]bool{}
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, l := range t.linksTo(chatID) {
		add(l.OrgID)
	}
	if private {
		for _, o := range t.operators(chatID) {
			add(o.OrgID)
		}
	}
	return out
}

// hello greets somebody Pulse does not know yet.
func (t *telegramService) hello(ctx context.Context, chatID int64) {
	text := "👋 <b>Hi, I'm Pulse</b>\nI watch your servers and tell you here when something breaks.\n\n" +
		"🚨 Alerts the moment something goes wrong\n" +
		"🟢 A note when it is back to normal\n" +
		"📊 Status reports when you want them\n" +
		"⚡ Your deploy routines, one tap away"
	rows := append(t.s.linkRow("🔗 Connect to Pulse", "/app/alerts", telegram.Primary), []telegram.Button{button("How it works", "m:help")})
	if err := t.client.SendBanner(ctx, chatID, text, rows); err != nil {
		t.sayScreen(ctx, chatID, screen{text, rows})
	}
}

func (t *telegramService) helpScreen(orgs []string) screen {
	sc := screen{text: "💡 <b>How it works</b>\n\n" +
		"<b>Get alerts here</b>\nIn Pulse, open <b>Alerts</b> and choose <b>Connect Telegram</b>. It brings you back to me, and you pick a chat, group or channel.\n\n" +
		"<b>Run routines here</b>\nIn Pulse, open <b>Routines</b> and choose <b>Use from Telegram</b>. Only you can use them, and I ask before each run."}
	sc.rows = joinRow(t.s.linkRow("🚨 Alerts", "/app/alerts", ""), t.s.linkRow("⚡ Routines", "/app/routines", ""))
	if len(orgs) > 0 {
		sc.rows = append(sc.rows, menuRow())
	}
	return sc
}

func (t *telegramService) homeScreen(orgs []string, userID int64) screen {
	now := time.Now().UTC()
	servers, silent, firing := 0, 0, 0
	for _, org := range orgs {
		_ = t.s.evaluateAlerts(org)
		list, _ := t.s.store.ListServers(org)
		for _, srv := range list {
			servers++
			if now.Sub(srv.LastSeenAt) > serverStaleAfter {
				silent++
			}
		}
		firing += len(t.s.firingInstances(org))
	}
	head := "🟢 <b>All is well</b>"
	switch {
	case servers == 0:
		head = "⚪️ <b>No servers yet</b>"
	case firing > 0:
		head = "🚨 <b>" + count(firing, "alert is", "alerts are") + " firing</b>"
	case silent > 0:
		head = "🔴 <b>" + count(silent, "server is", "servers are") + " silent</b>"
	}
	sc := screen{text: head}
	if servers > 0 {
		sc.text += "\nWatching " + count(servers, "server", "servers")
	}
	sc.rows = [][]telegram.Button{{button("📊 Status", "m:status"), button("🚨 Alerts", "m:alerts")}}
	if len(t.operators(userID)) > 0 {
		sc.rows = append(sc.rows, []telegram.Button{button("⚡ Routines", "rt:home")})
	}
	sc.rows = append(sc.rows, joinRow([][]telegram.Button{{button("💡 Help", "m:help")}}, t.s.linkRow("Open Pulse", "/app", ""))...)
	return sc
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func (t *telegramService) statusScreen(orgs []string, private bool) screen {
	var parts []string
	for _, org := range orgs {
		_ = t.s.evaluateAlerts(org)
		parts = append(parts, t.s.statusMessage(org, time.Now().UTC()))
	}
	return screen{fit(parts), t.statusRows(private)}
}

func (t *telegramService) alertsScreen(orgs []string, private bool) screen {
	now := time.Now().UTC()
	var parts []string
	for _, org := range orgs {
		_ = t.s.evaluateAlerts(org)
		hosts := t.s.hostnames(org)
		for _, inst := range t.s.firingInstances(org) {
			icon, _ := severityWord(inst.Severity)
			parts = append(parts, fmt.Sprintf("%s <b>%s</b>\n%s, for %s", icon, html.EscapeString(inst.Name),
				html.EscapeString(hosts[inst.ServerID]), humanDuration(now.Sub(inst.StartedAt))))
		}
	}
	text := "🟢 <b>Nothing is firing</b>"
	if n := len(parts); n > 0 {
		if n > 20 {
			parts = append(parts[:20], fmt.Sprintf("…and %d more", n-20))
		}
		text = fit(append([]string{"🚨 <b>" + count(n, "alert is", "alerts are") + " firing</b>"}, parts...))
	}
	rows := joinRow([][]telegram.Button{{button("🔄 Refresh", "m:alerts")}}, t.s.linkRow("Open Pulse", "/app/alerts", ""))
	if private {
		rows = append(rows, menuRow())
	}
	return screen{text + "\n\n<i>" + now.Format("2 Jan, 15:04 UTC") + "</i>", rows}
}

// fit joins whole parts, as many as one message holds.
func fit(parts []string) string {
	var b strings.Builder
	for i, p := range parts {
		if i > 0 && b.Len()+len(p) > 3900 {
			b.WriteString("\n\n…")
			break
		}
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(p)
	}
	return b.String()
}

// --- presses ---

// redraw shows a screen in the message the button is on. A picture has no text
// to change, so its answer comes as a message of its own.
func (t *telegramService) redraw(ctx context.Context, c *telegram.Callback, sc screen) {
	if len(c.Message.Photo) > 0 {
		t.sayScreen(ctx, c.Message.Chat.ID, sc)
		return
	}
	if err := t.client.Edit(ctx, c.Message.Chat.ID, c.Message.ID, sc.text, sc.rows); err != nil {
		t.s.logger.Warn("telegram: could not update a message", "error", err)
	}
}

// mayPress slows down a chat that hammers a button.
func (t *telegramService) mayPress(chatID int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	for id, at := range t.pressed {
		if now.Sub(at) > pressInterval {
			delete(t.pressed, id)
		}
	}
	if _, recent := t.pressed[chatID]; recent {
		return false
	}
	t.pressed[chatID] = now
	return true
}

func (t *telegramService) onMenuButton(ctx context.Context, c *telegram.Callback) {
	if c.Message == nil {
		_ = t.client.AnswerCallback(ctx, c.ID, "This message is too old. Send /menu for a new one.")
		return
	}
	chatID := c.Message.Chat.ID
	private := chatID == c.From.ID
	action, arg, _ := strings.Cut(strings.TrimPrefix(c.Data, "m:"), ":")
	if private && action == "help" {
		_ = t.client.AnswerCallback(ctx, c.ID, "")
		t.redraw(ctx, c, t.helpScreen(t.orgsFor(chatID, true)))
		return
	}
	// Looked up on every press: an old button proves nothing.
	orgs := t.orgsFor(chatID, private)
	if len(orgs) == 0 {
		_ = t.client.AnswerCallback(ctx, c.ID, "This chat is not connected to Pulse any more.")
		return
	}
	if !t.mayPress(chatID) {
		_ = t.client.AnswerCallback(ctx, c.ID, "One moment…")
		return
	}
	if action == "now" {
		_ = t.client.Popup(ctx, c.ID, t.rightNow(orgs, arg))
		return
	}
	note := ""
	switch {
	case action == "status":
		note = "Up to date"
		t.redraw(ctx, c, t.statusScreen(orgs, private))
	case action == "alerts":
		note = "Up to date"
		t.redraw(ctx, c, t.alertsScreen(orgs, private))
	case action == "home" && private:
		t.redraw(ctx, c, t.homeScreen(orgs, chatID))
	}
	_ = t.client.AnswerCallback(ctx, c.ID, note)
}

// rightNow describes one server in a few words, as plain text.
func (t *telegramService) rightNow(orgs []string, serverID string) string {
	for _, org := range orgs {
		srv, err := t.s.store.GetServer(org, serverID)
		if err != nil {
			continue
		}
		return t.s.serverNow(org, srv, time.Now().UTC())
	}
	return "This server is no longer in Pulse."
}

func (s *Server) serverNow(orgID string, srv *model.Server, now time.Time) string {
	name := []rune(serverLabel(*srv))
	if len(name) > 40 {
		name = name[:40]
	}
	if silent := now.Sub(srv.LastSeenAt); silent > serverStaleAfter {
		return fmt.Sprintf("%s\n\nOffline, last heard from %s ago", string(name), humanDuration(silent))
	}
	text := string(name)
	if raw, err := s.store.GetMetrics(orgID, srv.ServerID); err == nil {
		text += "\n\n" + usageLine(raw)
	}
	if running, total := s.containerCount(orgID, srv.ID); total > 0 {
		text += fmt.Sprintf("\n%d of %d containers running", running, total)
	}
	if n := len(s.firingInstances(orgID)); n > 0 {
		text += "\n" + count(n, "alert", "alerts") + " firing"
	}
	return text
}
