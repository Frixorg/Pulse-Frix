package httpx

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/telegram"
)

// Linking a Telegram chat to an organisation.
//
// One bot serves every organisation, so a channel name typed into the dashboard
// proves nothing: it would let anyone aim their alerts at someone else's
// channel. A one-time code does, in either of two ways:
//
//   - The person opens the bot with the code (one tap from the dashboard). That
//     ties their Telegram account to the link, and whichever chat THEY then add
//     the bot to is connected at once.
//   - The code is posted in the chat itself.
//
// The bot answers at every step, because a bot that says nothing after being
// added looks broken.

const (
	addedChatTTL = 24 * time.Hour
	staleMessage = 10 * time.Minute // do not answer a backlog after downtime
	hintInterval = 20 * time.Second
)

type pendingLink struct {
	Code    string
	Expires time.Time
	Actor   string
	Err     string
	// UserID is the Telegram account that opened the bot with the code.
	UserID   int64
	UserName string
}

type addedChat struct {
	Chat    telegram.Chat
	CanPost bool
	At      time.Time
}

func addToChannelURL(bot string) string {
	return "https://t.me/" + url.PathEscape(bot) + "?startchannel&admin=post_messages"
}

func addToGroupURL(bot, code string) string {
	return "https://t.me/" + url.PathEscape(bot) + "?startgroup=" + code
}

func (t *telegramService) startLink(orgID, actor string) (*pendingLink, error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	p := &pendingLink{
		Code:    "PULSE-" + base32.StdEncoding.EncodeToString(b),
		Expires: time.Now().Add(telegramCodeTTL).UTC(),
		Actor:   actor,
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending[orgID] = p
	return p, nil
}

func (t *telegramService) cancelLink(orgID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.pending, orgID)
}

func (t *telegramService) pendingFor(orgID string) *pendingLink {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.prunePending()
	p := t.pending[orgID]
	if p == nil {
		return nil
	}
	cp := *p
	return &cp
}

// prunePending drops expired codes. Caller holds mu.
func (t *telegramService) prunePending() {
	for org, p := range t.pending {
		if time.Now().After(p.Expires) {
			delete(t.pending, org)
		}
	}
}

// claim removes and returns the pending link that match accepts. A code is
// single use, so whoever claims it first is the only one to get it.
func (t *telegramService) claim(match func(*pendingLink) bool) (string, *pendingLink) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.prunePending()
	for org, p := range t.pending {
		if match(p) {
			delete(t.pending, org)
			return org, p
		}
	}
	return "", nil
}

// bind ties a Telegram account to the link whose code the text carries.
func (t *telegramService) bind(text string, u telegram.User) *pendingLink {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.prunePending()
	var found *pendingLink
	for _, p := range t.pending {
		if strings.Contains(text, p.Code) {
			found = p
		}
	}
	if found == nil {
		return nil
	}
	// One link at a time per person, so "the chat I add the bot to" is never
	// ambiguous.
	for _, p := range t.pending {
		if p != found && p.UserID == u.ID {
			p.UserID, p.UserName = 0, ""
		}
	}
	found.UserID, found.UserName = u.ID, u.FirstName
	if found.UserName == "" {
		found.UserName = "Telegram user"
	}
	cp := *found
	return &cp
}

func (t *telegramService) setPendingError(msg string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.pending {
		p.Err = msg
	}
}

func isConflict(err error) bool {
	var te *telegram.Error
	return errors.As(err, &te) && te.Code == 409
}

func linkErrorMessage(err error) string {
	if isConflict(err) {
		return "Something else is already reading this bot's messages (a webhook or another Pulse deployment). Stop it, or use a separate bot."
	}
	return telegramErrorText(err)
}

// updateLoop reads the bot's updates until ctx is cancelled.
func (t *telegramService) updateLoop(ctx context.Context) {
	var offset int64
	lastErr := ""
	for ctx.Err() == nil {
		updates, err := t.client.GetUpdates(ctx, offset, 50*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			// Said once per kind of failure: this loop never stops trying.
			if msg := err.Error(); msg != lastErr {
				t.s.logger.Warn("telegram: could not read updates", "error", err)
				lastErr = msg
			}
			t.setPendingError(linkErrorMessage(err))
			wait := 5 * time.Second
			if isConflict(err) {
				wait = 30 * time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			continue
		}
		if lastErr != "" {
			lastErr = ""
			t.setPendingError("")
		}
		for _, u := range updates {
			offset = u.ID + 1
			t.handleUpdate(ctx, u)
		}
	}
}

func (t *telegramService) handleUpdate(ctx context.Context, u telegram.Update) {
	switch {
	case u.Callback != nil:
		t.onButton(ctx, u.Callback)
	case u.Membership != nil:
		t.onMembership(ctx, u.Membership)
	default:
		if m := u.Any(); m != nil && (m.Date == 0 || time.Since(time.Unix(m.Date, 0)) < staleMessage) {
			t.onMessage(ctx, m)
		}
	}
}

// onMembership reacts to the bot being added to or removed from a chat.
func (t *telegramService) onMembership(ctx context.Context, m *telegram.MemberUpdate) {
	if m.Chat.Type == "private" {
		return
	}
	t.forgetAdded(m.Chat.ID)
	if m.New.Status != "member" && m.New.Status != "administrator" {
		for _, l := range t.linksTo(m.Chat.ID) {
			l := l
			t.update(&l, func(cur *model.TelegramLink) {
				cur.LastError = "The bot was removed from this chat. Add it back, or connect another chat."
			})
		}
		return
	}
	canPost := m.Chat.Type != "channel" || m.New.CanPostMessages
	t.rememberAdded(m.From.ID, addedChat{Chat: m.Chat, CanPost: canPost, At: time.Now()})

	if !canPost {
		if t.waitingFor(m.From.ID) {
			t.say(ctx, m.From.ID, fmt.Sprintf("I'm in <b>%s</b>, but I'm not allowed to post there.\n\nOpen the channel's administrators, choose me, and turn on <b>Post messages</b>. I'll connect it as soon as you do.",
				html.EscapeString(m.Chat.DisplayName())))
		}
		return
	}
	if org, p := t.claim(func(p *pendingLink) bool { return p.UserID != 0 && p.UserID == m.From.ID }); p != nil {
		t.connect(ctx, org, p, m.Chat)
		if m.From.ID != m.Chat.ID {
			t.say(ctx, m.From.ID, fmt.Sprintf("✅ Done. Pulse now posts to <b>%s</b>.", html.EscapeString(m.Chat.DisplayName())))
		}
		return
	}
	if len(t.linksTo(m.Chat.ID)) > 0 || !t.mayHint(m.Chat.ID) {
		return
	}
	t.sayScreen(ctx, m.Chat.ID, t.nextStep(m.Chat.Type))
}

// nextStep tells a chat the bot was just added to how to finish.
func (t *telegramService) nextStep(chatType string) screen {
	where := "Post the code here in the channel"
	if chatType != "channel" {
		// In a group, Telegram only shows a bot the messages addressed to it.
		where = "Send <code>/start</code> followed by the code, here in the group"
	}
	return screen{
		text: "👋 <b>One step left</b>\nThis chat is not connected to Pulse yet.\n\n" +
			"1. Get a code in Pulse, under <b>Alerts</b>\n" +
			"2. " + where,
		rows: t.s.linkRow("🔑 Get the code", "/app/alerts", telegram.Primary),
	}
}

func (t *telegramService) onMessage(ctx context.Context, m *telegram.Message) {
	text := strings.ToUpper(strings.TrimSpace(m.Text))

	if m.Chat.Type == "private" && m.From != nil && t.onOperatorMessage(ctx, m, text) {
		return
	}
	if m.Chat.Type == "private" && m.From != nil {
		if p := t.bind(text, *m.From); p != nil {
			t.askWhere(ctx, m.Chat.ID, p)
			return
		}
	} else if org, p := t.claim(func(p *pendingLink) bool { return strings.Contains(text, p.Code) }); p != nil {
		t.connect(ctx, org, p, m.Chat)
		return
	}

	links := t.linksTo(m.Chat.ID)
	orgs := t.orgsFor(m.Chat.ID, m.Chat.Type == "private")
	command, _, _ := strings.Cut(text, " ")
	command, _, _ = strings.Cut(command, "@")
	switch {
	case (command == "/STATUS" || command == "/ALERTS") && len(orgs) > 0:
		if !t.mayHint(m.Chat.ID) {
			return
		}
		sc := t.statusScreen(orgs, m.Chat.Type == "private")
		if command == "/ALERTS" {
			sc = t.alertsScreen(orgs, m.Chat.Type == "private")
		}
		t.sayScreen(ctx, m.Chat.ID, sc)
	case strings.Contains(text, "PULSE-") && len(links) == 0:
		if t.mayHint(m.Chat.ID) {
			t.sayScreen(ctx, m.Chat.ID, screen{
				text: "⌛ <b>That code no longer works</b>\nIt has expired or was already used.",
				rows: t.s.linkRow("🔑 Get a new one", "/app/alerts", telegram.Primary),
			})
		}
	case m.Chat.Type == "private":
		if !t.mayHint(m.Chat.ID) {
			return
		}
		if len(orgs) == 0 && command != "/HELP" {
			t.hello(ctx, m.Chat.ID)
			return
		}
		sc := t.homeScreen(orgs, m.Chat.ID)
		if command == "/HELP" {
			sc = t.helpScreen(orgs)
		}
		t.sayScreen(ctx, m.Chat.ID, sc)
	case len(links) > 0:
		// Connected: stay out of the conversation.
	case command == "/START" || command == "/STATUS" || command == "/ALERTS":
		if t.mayHint(m.Chat.ID) {
			t.sayScreen(ctx, m.Chat.ID, t.nextStep(m.Chat.Type))
		}
	}
}

// askWhere lets the person who opened the bot pick where messages should go.
func (t *telegramService) askWhere(ctx context.Context, chatID int64, p *pendingLink) {
	bot, err := t.identity(ctx)
	if err != nil {
		return
	}
	var buttons []telegram.Button
	for _, a := range t.addedBy(p.UserID) {
		if a.CanPost {
			buttons = append(buttons, telegram.Button{Text: "✅ Use " + a.Chat.DisplayName(), Style: telegram.Success, Data: "use:" + strconv.FormatInt(a.Chat.ID, 10)})
		}
	}
	buttons = append(buttons,
		telegram.Button{Text: "📢 Add me to a channel", URL: addToChannelURL(bot.Username)},
		telegram.Button{Text: "👥 Add me to a group", URL: addToGroupURL(bot.Username, p.Code)},
		telegram.Button{Text: "💬 Send everything here", Data: "use:" + strconv.FormatInt(chatID, 10)},
	)
	t.say(ctx, chatID, "📍 <b>Where should I send alerts and reports?</b>\n\n"+
		"Pick one. I connect it as soon as you add me.\n\n"+
		"<i>Already added me? Post this code there:</i>\n<code>"+p.Code+"</code>", buttons...)
}

func (t *telegramService) onButton(ctx context.Context, c *telegram.Callback) {
	if strings.HasPrefix(c.Data, "rt:") {
		t.onRoutineButton(ctx, c)
		return
	}
	if strings.HasPrefix(c.Data, "m:") {
		t.onMenuButton(ctx, c)
		return
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(c.Data, "use:"), 10, 64)
	if err != nil {
		_ = t.client.AnswerCallback(ctx, c.ID, "")
		return
	}
	// Only this person's own chat, or one they added the bot to themselves.
	chat, ok := telegram.Chat{ID: id, Type: "private", FirstName: c.From.FirstName}, id == c.From.ID
	for _, a := range t.addedBy(c.From.ID) {
		if a.Chat.ID == id && a.CanPost {
			chat, ok = a.Chat, true
		}
	}
	if !ok {
		_ = t.client.AnswerCallback(ctx, c.ID, "I can no longer post there. Add me again.")
		return
	}
	org, p := t.claim(func(p *pendingLink) bool { return p.UserID != 0 && p.UserID == c.From.ID })
	if p == nil {
		_ = t.client.AnswerCallback(ctx, c.ID, "This link has expired. Start again from Pulse.")
		return
	}
	_ = t.client.AnswerCallback(ctx, c.ID, "Connected")
	t.connect(ctx, org, p, chat)
}

// connect saves the link, then tells the chat what will arrive in it.
func (t *telegramService) connect(ctx context.Context, orgID string, p *pendingLink, chat telegram.Chat) {
	now := time.Now().UTC()
	link := &model.TelegramLink{
		OrgID: orgID, ChatID: chat.ID, ChatTitle: chat.DisplayName(), ChatType: chat.Type,
		ChatHandle: chat.Username, ConnectedAt: now, LastStatusAt: now,
		Settings: model.TelegramSettings{
			AlertsEnabled: true, MinSeverity: model.SevInfo, NotifyRecovery: true,
			StatusEveryHours: 24, StatusMinuteUTC: now.Hour()*60 + now.Minute(),
		},
	}
	// Moving to another chat keeps the preferences already chosen.
	if prev, err := t.s.store.GetTelegramLink(orgID); err == nil {
		link.Settings = prev.Settings
	}
	if err := t.s.store.SaveTelegramLink(link); err != nil {
		t.s.logger.Error("telegram: could not save link", "error", err)
		return
	}
	t.s.audit.Record(orgID, p.Actor, "telegram.connect", "success", "", map[string]any{"chat": link.ChatTitle})
	text, rows := t.welcome(link)
	err := t.client.SendBanner(ctx, link.ChatID, text, rows)
	if err != nil {
		// Without the picture then; this also records what is wrong, if anything.
		err = t.send(ctx, link, text, rows)
	}
	if err == nil {
		_ = t.send(ctx, link, t.s.statusMessage(orgID, now), t.statusRows(chat.Type == "private"))
	}
}

func (t *telegramService) welcome(l *model.TelegramLink) (string, [][]telegram.Button) {
	var b strings.Builder
	b.WriteString("✅ <b>Connected to Pulse</b>\n")
	if l.Settings.AlertsEnabled {
		b.WriteString("\n🚨 A message when an alert fires")
		if l.Settings.NotifyRecovery {
			b.WriteString(", and when it clears")
		}
	}
	at := fmt.Sprintf("%02d:%02d UTC", l.Settings.StatusMinuteUTC/60, l.Settings.StatusMinuteUTC%60)
	switch every := l.Settings.StatusEveryHours; every {
	case 0:
	case 1:
		b.WriteString("\n📊 A status report every hour")
	case 24:
		b.WriteString("\n📊 A status report every day at " + at)
	default:
		fmt.Fprintf(&b, "\n📊 A status report every %d hours", every)
	}
	rows := t.s.linkRow("⚙️ Change what I send", "/app/alerts", "")
	if rules, err := t.s.store.ListAlerts(l.OrgID); err == nil && len(rules) == 0 {
		b.WriteString("\n\nThere are no alert rules yet, so nothing can fire. Add one, for example CPU above 90%.")
		rows = t.s.linkRow("➕ Add an alert rule", "/app/alerts", telegram.Primary)
	}
	return b.String(), rows
}

// --- small helpers ---

func (t *telegramService) sayScreen(ctx context.Context, chatID int64, sc screen) {
	if _, err := t.client.Send(ctx, chatID, sc.text, sc.rows); err != nil {
		t.s.logger.Warn("telegram: could not reply", "error", err)
	}
}

// say sends a message that is not a delivery to a linked chat.
func (t *telegramService) say(ctx context.Context, chatID int64, text string, buttons ...telegram.Button) {
	if err := t.client.SendMessage(ctx, chatID, text, buttons...); err != nil {
		t.s.logger.Warn("telegram: could not reply", "error", err)
	}
}

func (t *telegramService) mayHint(chatID int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	for id, at := range t.replied {
		if now.Sub(at) > hintInterval {
			delete(t.replied, id)
		}
	}
	if _, recent := t.replied[chatID]; recent {
		return false
	}
	t.replied[chatID] = now
	return true
}

func (t *telegramService) linksTo(chatID int64) []model.TelegramLink {
	all, err := t.s.store.ListTelegramLinks()
	if err != nil {
		return nil
	}
	var out []model.TelegramLink
	for _, l := range all {
		if l.ChatID == chatID {
			out = append(out, l)
		}
	}
	return out
}

func (t *telegramService) waitingFor(userID int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.prunePending()
	for _, p := range t.pending {
		if p.UserID != 0 && p.UserID == userID {
			return true
		}
	}
	return false
}

func (t *telegramService) rememberAdded(userID int64, a addedChat) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, chats := range t.added {
		if len(chats) == 0 || time.Since(chats[len(chats)-1].At) > addedChatTTL {
			delete(t.added, id)
		}
	}
	list := append(t.added[userID], a)
	if len(list) > 3 {
		list = list[len(list)-3:]
	}
	t.added[userID] = list
}

// forgetAdded drops a chat for everyone: whoever changed the bot's standing
// there need not be who added it.
func (t *telegramService) forgetAdded(chatID int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, chats := range t.added {
		var keep []addedChat
		for _, a := range chats {
			if a.Chat.ID != chatID {
				keep = append(keep, a)
			}
		}
		t.added[id] = keep
	}
}

func (t *telegramService) addedBy(userID int64) []addedChat {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []addedChat
	for _, a := range t.added[userID] {
		if time.Since(a.At) < addedChatTTL {
			out = append(out, a)
		}
	}
	return out
}
