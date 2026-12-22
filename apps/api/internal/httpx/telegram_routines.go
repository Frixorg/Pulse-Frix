package httpx

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/telegram"
)

// Running routines from the bot.
//
// Being in a connected channel proves nothing about a person, so routines work
// only in a private chat, and only for a Telegram account that its owner linked
// from their signed-in dashboard. Every press looks up who is asking and what
// they may do at that moment; a button is never proof of anything.

const (
	operatorCode = "RUN-"
	// confirmTTL is how long a "Run now" button works. Telegram keeps presses
	// for a bot that is offline, and a deploy must not start hours later.
	confirmTTL = 5 * time.Minute
)

type operatorInvite struct {
	Code    string
	OrgID   string
	UserID  string
	Actor   string
	Expires time.Time
}

func (t *telegramService) invite(orgID, userID, actor string) (*operatorInvite, error) {
	b := make([]byte, 15)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	inv := &operatorInvite{
		Code: operatorCode + base32.StdEncoding.EncodeToString(b), OrgID: orgID, UserID: userID, Actor: actor,
		Expires: time.Now().Add(telegramCodeTTL).UTC(),
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for code, old := range t.invites {
		if time.Now().After(old.Expires) || (old.OrgID == orgID && old.UserID == userID) {
			delete(t.invites, code)
		}
	}
	t.invites[inv.Code] = inv
	return inv, nil
}

func (t *telegramService) takeInvite(code string) *operatorInvite {
	t.mu.Lock()
	defer t.mu.Unlock()
	inv := t.invites[code]
	delete(t.invites, code)
	if inv == nil || time.Now().After(inv.Expires) {
		return nil
	}
	return inv
}

func (t *telegramService) publishCommands(ctx context.Context) {
	for ctx.Err() == nil {
		err := t.client.SetPrivateCommands(ctx, []telegram.Command{
			{Command: "routines", Description: "Run a routine on one of your servers"},
			{Command: "status", Description: "Latest numbers from your servers"},
		})
		var te *telegram.Error
		if err == nil || errors.As(err, &te) {
			return // done, or refused: a bad token is reported elsewhere
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Minute):
		}
	}
}

// operators returns the Pulse accounts this Telegram user may run routines for
// right now.
func (t *telegramService) operators(telegramID int64) []model.TelegramOperator {
	all, err := t.s.store.FindTelegramOperators(telegramID)
	if err != nil {
		return nil
	}
	var out []model.TelegramOperator
	for _, o := range all {
		if t.s.mayRun(o.OrgID, o.UserID) {
			out = append(out, o)
		}
	}
	return out
}

// onOperatorMessage handles what a person says to the bot in private about
// routines. It reports whether the message was for it.
func (t *telegramService) onOperatorMessage(ctx context.Context, m *telegram.Message, text string) bool {
	if m.Chat.ID != m.From.ID {
		return false
	}
	command, arg, _ := strings.Cut(text, " ")
	command, _, _ = strings.Cut(command, "@")
	arg = strings.TrimSpace(arg)
	if command == "/START" && strings.HasPrefix(arg, operatorCode) {
		inv := t.takeInvite(arg)
		if inv == nil || !t.s.mayRun(inv.OrgID, inv.UserID) {
			if t.mayHint(m.Chat.ID) {
				t.say(ctx, m.Chat.ID, "That link has expired or was already used. Get a new one in Pulse, under <b>Routines</b>."+
					t.s.dashboardLink("Open routines", "/app/routines"))
			}
			return true
		}
		name := m.From.FirstName
		if name == "" {
			name = "Telegram user"
		}
		err := t.s.store.SaveTelegramOperator(&model.TelegramOperator{
			OrgID: inv.OrgID, UserID: inv.UserID, TelegramID: m.From.ID, Name: name, Actor: inv.Actor, CreatedAt: time.Now().UTC(),
		})
		if err != nil {
			t.s.logger.Error("telegram: could not link operator", "error", err)
			t.say(ctx, m.Chat.ID, "Something went wrong on my side. Please try again.")
			return true
		}
		t.s.audit.Record(inv.OrgID, inv.Actor, "telegram.operator.link", "success", "", map[string]any{"telegram_id": m.From.ID, "name": name})
		t.say(ctx, m.Chat.ID, "✅ <b>Linked to "+html.EscapeString(inv.Actor)+"</b>\n\nYou can now run routines from here. Send /routines any time.")
		t.sendMenu(ctx, m.From.ID)
		return true
	}
	// "/start" alone is what opening the bot from a menu sends.
	menu := command == "/ROUTINES" || command == "/RUN" || (command == "/START" && arg == "")
	if !menu {
		return false
	}
	if len(t.operators(m.From.ID)) == 0 {
		if command == "/START" {
			return false
		}
		if t.mayHint(m.Chat.ID) {
			t.say(ctx, m.Chat.ID, "To run routines from here, link your Telegram first: open Pulse, go to <b>Routines</b> and choose <b>Use from Telegram</b>."+
				t.s.dashboardLink("Open routines", "/app/routines"))
		}
		return true
	}
	t.sendMenu(ctx, m.From.ID)
	return true
}

// screen is one state of the bot's menu message.
type screen struct {
	text string
	rows [][]telegram.Button
}

func button(text, data string) telegram.Button { return telegram.Button{Text: text, Data: data} }

func (t *telegramService) sendMenu(ctx context.Context, userID int64) {
	sc := t.serversScreen(t.operators(userID))
	if _, err := t.client.Send(ctx, userID, sc.text, sc.rows); err != nil {
		t.s.logger.Warn("telegram: could not reply", "error", err)
	}
}

type botServer struct {
	srv      model.Server
	routines []model.Routine
}

// botServers lists the servers with at least one routine meant for the bot.
func (t *telegramService) botServers(ops []model.TelegramOperator) []botServer {
	var out []botServer
	seen := map[string]bool{}
	for _, o := range ops {
		if seen[o.OrgID] {
			continue
		}
		seen[o.OrgID] = true
		servers, _ := t.s.store.ListServers(o.OrgID)
		for _, srv := range servers {
			all, _ := t.s.store.ListRoutines(o.OrgID, srv.ID)
			var on []model.Routine
			for _, r := range all {
				if r.Telegram {
					on = append(on, r)
				}
			}
			if len(on) > 0 {
				out = append(out, botServer{srv, on})
			}
		}
	}
	return out
}

func (t *telegramService) serversScreen(ops []model.TelegramOperator) screen {
	servers := t.botServers(ops)
	switch len(servers) {
	case 0:
		return screen{text: "<b>No routines yet</b>\nCreate one in Pulse and leave <b>Allow from Telegram</b> on. It shows up here." +
			t.s.dashboardLink("Open routines", "/app/routines")}
	case 1:
		return t.routinesScreen(servers[0], false)
	}
	sc := screen{text: "🖥 <b>Which server?</b>"}
	for i, b := range servers {
		if i == 40 {
			break
		}
		sc.rows = append(sc.rows, []telegram.Button{button(fmt.Sprintf("%s · %d", serverLabel(b.srv), len(b.routines)), "rt:s:"+b.srv.ID)})
	}
	return sc
}

func (t *telegramService) routinesScreen(b botServer, back bool) screen {
	sc := screen{text: "🖥 <b>" + html.EscapeString(serverLabel(b.srv)) + "</b>\nWhat should I run?"}
	for _, r := range b.routines {
		sc.rows = append(sc.rows, []telegram.Button{button("⚡ "+r.Name, "rt:r:"+r.ID)})
	}
	if back {
		sc.rows = append(sc.rows, []telegram.Button{button("‹ Servers", "rt:home")})
	}
	return sc
}

func (t *telegramService) confirmScreen(r *model.Routine, now time.Time) screen {
	dir := r.Dir
	if dir == "" || dir == "~" {
		dir = "home folder"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "⚡ <b>%s</b>\n🖥 %s\n📁 %s\n", html.EscapeString(r.Name), html.EscapeString(t.serverName(r.OrgID, r.ServerID)), html.EscapeString(dir))
	for i, s := range r.Steps {
		fmt.Fprintf(&b, "\n%d. %s", i+1, masked(s.Name))
	}
	b.WriteString("\n\nRun it now?")
	return screen{text: b.String(), rows: [][]telegram.Button{
		{button("▶️ Run now", "rt:go:"+r.ID+":"+strconv.FormatInt(now.Unix(), 36))},
		{button("‹ Back", "rt:s:"+r.ServerID)},
	}}
}

func (t *telegramService) serverName(orgID, serverID string) string {
	if srv, err := t.s.store.GetServer(orgID, serverID); err == nil {
		return serverLabel(*srv)
	}
	return "server"
}

func (t *telegramService) onRoutineButton(ctx context.Context, c *telegram.Callback) {
	note := ""
	defer func() { _ = t.client.AnswerCallback(ctx, c.ID, note) }()
	if c.Message == nil || c.Message.Chat.ID != c.From.ID {
		return // only ever used in a private chat
	}
	ops := t.operators(c.From.ID)
	if len(ops) == 0 {
		note = "Your Pulse account can't run routines any more."
		return
	}
	show := func(sc screen) {
		if err := t.client.Edit(ctx, c.Message.Chat.ID, c.Message.ID, sc.text, sc.rows); err != nil {
			t.s.logger.Warn("telegram: could not update the menu", "error", err)
		}
	}
	parts := strings.Split(strings.TrimPrefix(c.Data, "rt:"), ":")
	arg := ""
	if len(parts) > 1 {
		arg = parts[1]
	}
	switch parts[0] {
	case "home":
		show(t.serversScreen(ops))
	case "s":
		servers := t.botServers(ops)
		for _, b := range servers {
			if b.srv.ID == arg {
				show(t.routinesScreen(b, len(servers) > 1))
				return
			}
		}
		show(t.serversScreen(ops))
	case "r", "go":
		r, op := t.routineFor(ops, arg)
		if r == nil {
			note = "That routine is no longer available."
			show(t.serversScreen(ops))
			return
		}
		if parts[0] == "r" {
			show(t.confirmScreen(r, time.Now()))
			return
		}
		note = t.startFromBot(ctx, c, r, op, parts, show)
	case "stop":
		for _, o := range ops {
			if t.s.routines.requestStop(o.OrgID, arg) {
				t.s.audit.Record(o.OrgID, o.Actor, "routine.stop", "success", "", map[string]any{"run": arg, "source": "telegram"})
				note = "Stopping…"
				return
			}
		}
		note = "It is already over."
	}
}

func (t *telegramService) routineFor(ops []model.TelegramOperator, id string) (*model.Routine, model.TelegramOperator) {
	for _, o := range ops {
		if r, err := t.s.store.GetRoutine(o.OrgID, id); err == nil && r.Telegram {
			return r, o
		}
	}
	return nil, model.TelegramOperator{}
}

// startFromBot starts a routine from its "Run now" button and returns the note
// to show on the button.
func (t *telegramService) startFromBot(ctx context.Context, c *telegram.Callback, r *model.Routine, op model.TelegramOperator, parts []string, show func(screen)) string {
	var shown time.Time
	if len(parts) > 2 {
		if unix, err := strconv.ParseInt(parts[2], 36, 64); err == nil {
			shown = time.Unix(unix, 0)
		}
	}
	if time.Since(shown) > confirmTTL {
		show(t.confirmScreen(r, time.Now()))
		return "That was a while ago. Press Run now again to confirm."
	}
	// Telegram repeats a press the API did not acknowledge, e.g. because it was
	// restarted just then. One confirmation starts one run.
	if runs, err := t.s.store.ListRuns(r.OrgID, r.ServerID, 20); err == nil {
		for _, run := range runs {
			if run.ChatID == c.From.ID && run.MessageID == c.Message.ID && !run.StartedAt.Before(shown) {
				return "Already started."
			}
		}
	}
	_, err := t.s.routines.start(r, runRequest{
		Source: "telegram", Actor: op.Actor, UserID: op.UserID, ChatID: c.From.ID, MsgID: c.Message.ID,
	})
	switch {
	case errors.Is(err, errRunBusy):
		return "It is already running."
	case errors.Is(err, errNoAccess):
		return "This server is not connected for routines yet. Do that in Pulse first."
	case err != nil:
		t.s.logger.Warn("routines: could not start from Telegram", "error", err)
		return "I could not start it. Pulse shows the details under Routines."
	}
	return "Started"
}

// masked escapes a line for a message, without anything that looks like a
// credential: an unnamed step shows its command.
func masked(s string) string { return html.EscapeString(outputTail(s, 1, 400)) }

// --- progress ---

var spinner = []string{"◐", "◓", "◑", "◒"}

// followRun keeps one message in step with a run, then posts the result as a
// new message, because Telegram does not notify anyone about an edit.
func (t *telegramService) followRun(ctx context.Context, l *liveRun, over <-chan struct{}) {
	first := l.snapshot()
	if t.client == nil || first.ChatID == 0 || first.MessageID == 0 {
		return
	}
	server := t.serverName(first.OrgID, first.ServerID)
	stop := [][]telegram.Button{{button("⏹ Stop", "rt:stop:"+first.ID)}}
	last, gone := "", false
	for frame := 0; ; frame++ {
		run := l.snapshot()
		wait := t.editEvery
		if time.Since(run.StartedAt) > 2*time.Minute {
			wait *= 2 // long builds do not need a frame every two seconds
		}
		if run.Status == model.RunRunning && !gone {
			if text := progressMessage(run, server, frame, time.Now()); text != last {
				if err := t.client.Edit(ctx, run.ChatID, run.MessageID, text, stop); err != nil {
					wait = max(wait, retryAfter(err))
					var te *telegram.Error
					gone = errors.As(err, &te) && te.RetryAfter == 0 // deleted, or the bot was blocked
				} else {
					last = text
				}
			}
		}
		select {
		case <-over:
			if ctx.Err() == nil {
				t.reportRun(ctx, l.snapshot(), server)
			}
			return
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func retryAfter(err error) time.Duration {
	var te *telegram.Error
	if errors.As(err, &te) && te.RetryAfter > 0 {
		return te.RetryAfter
	}
	return 0
}

// reportRun writes the final state. This is the message people wait for, so it
// is worth a few tries.
func (t *telegramService) reportRun(ctx context.Context, run *model.RoutineRun, server string) {
	try := func(send func() error) {
		for i := 0; i < 4; i++ {
			err := send()
			if err == nil {
				return
			}
			var te *telegram.Error
			if errors.As(err, &te) && te.RetryAfter == 0 {
				t.s.logger.Warn("telegram: could not report a run", "error", err)
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(max(2*time.Second, retryAfter(err))):
			}
		}
	}
	try(func() error {
		return t.client.Edit(ctx, run.ChatID, run.MessageID, progressMessage(run, server, 0, time.Now()), nil)
	})
	again := "🔁 Run again"
	if run.Status == model.RunFailed || run.Status == model.RunLost {
		again = "🔁 Try again"
	}
	rows := [][]telegram.Button{{button(again, "rt:r:"+run.RoutineID), button("All routines", "rt:home")}}
	try(func() error {
		_, err := t.client.Send(ctx, run.ChatID, resultMessage(run, server)+t.s.dashboardLink("Full log", "/app/routines?run="+run.ID), rows)
		return err
	})
}

func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func runLength(run *model.RoutineRun, now time.Time) time.Duration {
	if run.FinishedAt != nil {
		now = *run.FinishedAt
	}
	return now.Sub(run.StartedAt)
}

func progressMessage(run *model.RoutineRun, server string, frame int, now time.Time) string {
	icon := map[model.RunStatus]string{
		model.RunRunning: "⚙️", model.RunSuccess: "✅", model.RunFailed: "❌", model.RunStopped: "⏹", model.RunLost: "⚠️",
	}[run.Status]
	var b strings.Builder
	fmt.Fprintf(&b, "%s <b>%s</b>\n🖥 %s · %s\n", icon, html.EscapeString(run.Name), html.EscapeString(server), clock(runLength(run, now)))
	done, tail := 0, ""
	for _, st := range run.Steps {
		mark, took := "▫️", ""
		switch st.Status {
		case model.RunSuccess:
			mark = "✅"
			done++
		case model.RunRunning:
			mark = spinner[frame%len(spinner)]
			tail = outputTail(st.Output, 6, 60)
		case model.RunSkipped, model.RunPending:
		default:
			mark = icon
		}
		if st.StartedAt != nil {
			end := now
			if st.FinishedAt != nil {
				end = *st.FinishedAt
			}
			took = " · " + clock(end.Sub(*st.StartedAt))
		}
		fmt.Fprintf(&b, "\n%s %s%s", mark, masked(st.Name), took)
	}
	const width = 12
	full := width * done / len(run.Steps)
	b.WriteString("\n\n" + strings.Repeat("▰", full))
	if run.Status == model.RunRunning && full < width {
		// The next cell blinks, so the bar moves during a long step too.
		b.WriteString([]string{"▰", "▱"}[frame%2])
		full++
	}
	b.WriteString(strings.Repeat("▱", width-full))
	fmt.Fprintf(&b, " %d/%d", done, len(run.Steps))
	if tail != "" {
		b.WriteString("\n<pre>" + html.EscapeString(tail) + "</pre>")
	}
	return b.String()
}

func resultMessage(run *model.RoutineRun, server string) string {
	name, took := html.EscapeString(run.Name), clock(runLength(run, time.Now()))
	where := "\n🖥 " + html.EscapeString(server) + " · " + took
	if run.Status == model.RunSuccess {
		return "🎉 <b>" + name + " is done</b>" + where
	}
	head := map[model.RunStatus]string{
		model.RunFailed: "❌ <b>" + name + " failed</b>", model.RunStopped: "⏹ <b>" + name + " was stopped</b>",
	}[run.Status]
	if head == "" {
		head = "⚠️ <b>" + name + ": result unknown</b>"
	}
	text := head + where + "\n\n" + masked(run.Error)
	for _, st := range run.Steps {
		if st.Status == run.Status {
			if tail := outputTail(st.Output, 12, 90); tail != "" {
				text += "\n<pre>" + html.EscapeString(tail) + "</pre>"
			}
		}
	}
	return text
}
