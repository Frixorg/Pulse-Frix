package httpx

import (
	"net/http"
	"net/url"
	"time"

	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/rbac"
)

type telegramChatView struct {
	Title       string                 `json:"title"`
	Type        string                 `json:"type"`
	Handle      string                 `json:"handle,omitempty"`
	ConnectedAt time.Time              `json:"connected_at"`
	LastSentAt  *time.Time             `json:"last_sent_at,omitempty"`
	LastError   string                 `json:"last_error,omitempty"`
	Settings    model.TelegramSettings `json:"settings"`
}

type telegramPendingView struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
	Error     string    `json:"error,omitempty"`
	// StartedBy is the Telegram name of whoever opened the bot with the code.
	StartedBy  string `json:"started_by,omitempty"`
	ChannelURL string `json:"channel_url"`
	GroupURL   string `json:"group_url"`
	DirectURL  string `json:"direct_url"`
}

type telegramView struct {
	Configured  bool                 `json:"configured"`
	BotUsername string               `json:"bot_username,omitempty"`
	BotError    string               `json:"bot_error,omitempty"`
	Chat        *telegramChatView    `json:"chat"`
	Pending     *telegramPendingView `json:"pending"`
}

func (s *Server) telegramView(r *http.Request) telegramView {
	p := s.principal(r)
	v := telegramView{Configured: s.telegram.client != nil}
	if !v.Configured {
		return v
	}
	if bot, err := s.telegram.identity(r.Context()); err != nil {
		v.BotError = telegramErrorText(err)
	} else {
		v.BotUsername = bot.Username
	}
	if l, err := s.store.GetTelegramLink(p.OrgID); err == nil {
		v.Chat = &telegramChatView{
			Title: l.ChatTitle, Type: l.ChatType, Handle: l.ChatHandle, ConnectedAt: l.ConnectedAt,
			LastSentAt: l.LastSentAt, LastError: l.LastError, Settings: l.Settings,
		}
	}
	// The code is a credential: whoever posts it receives this org's alerts.
	if pend := s.telegram.pendingFor(p.OrgID); pend != nil && v.BotUsername != "" && rbac.Can(p.Role, rbac.AlertManage) {
		bot := "https://t.me/" + url.PathEscape(v.BotUsername)
		v.Pending = &telegramPendingView{
			Code: pend.Code, ExpiresAt: pend.Expires, Error: pend.Err, StartedBy: pend.UserName,
			ChannelURL: addToChannelURL(v.BotUsername),
			GroupURL:   addToGroupURL(v.BotUsername, pend.Code),
			DirectURL:  bot + "?start=" + pend.Code,
		}
	}
	return v
}

func (s *Server) handleTelegramGet(w http.ResponseWriter, r *http.Request) {
	JSON(w, http.StatusOK, s.telegramView(r))
}

// handleTelegramLink starts linking a chat and returns the one-time code.
func (s *Server) handleTelegramLink(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	if s.telegram.client == nil {
		Fail(w, r, http.StatusConflict, CodeConfig, "no Telegram bot is configured on this deployment")
		return
	}
	if _, err := s.telegram.identity(r.Context()); err != nil {
		Fail(w, r, http.StatusBadGateway, CodeConfig, telegramErrorText(err))
		return
	}
	if _, err := s.telegram.startLink(p.OrgID, p.Email); err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not create a code")
		return
	}
	JSON(w, http.StatusCreated, s.telegramView(r))
}

func (s *Server) handleTelegramLinkCancel(w http.ResponseWriter, r *http.Request) {
	s.telegram.cancelLink(s.principal(r).OrgID)
	JSON(w, http.StatusOK, s.telegramView(r))
}

func (s *Server) handleTelegramSettings(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	var req model.TelegramSettings
	if err := decodeJSON(r, &req, 4096); err != nil {
		Fail(w, r, http.StatusBadRequest, CodeValidation, "invalid request body")
		return
	}
	switch req.MinSeverity {
	case model.SevInfo, model.SevWarning, model.SevCritical:
	default:
		Fail(w, r, http.StatusBadRequest, CodeValidation, "min_severity must be INFO, WARNING or CRITICAL")
		return
	}
	switch req.StatusEveryHours {
	case 0, 1, 6, 12, 24:
	default:
		Fail(w, r, http.StatusBadRequest, CodeValidation, "status_every_hours must be 0, 1, 6, 12 or 24")
		return
	}
	if req.StatusMinuteUTC < 0 || req.StatusMinuteUTC >= 24*60 {
		Fail(w, r, http.StatusBadRequest, CodeValidation, "status_minute_utc must be between 0 and 1439")
		return
	}
	err := s.store.UpdateTelegramLink(p.OrgID, func(l *model.TelegramLink) bool {
		// A new schedule starts at its next slot rather than immediately.
		if l.Settings.StatusEveryHours != req.StatusEveryHours || l.Settings.StatusMinuteUTC != req.StatusMinuteUTC {
			l.LastStatusAt = time.Now().UTC()
		}
		l.Settings = req
		return true
	})
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "no Telegram chat is connected")
		return
	}
	s.audit.Record(p.OrgID, p.Email, "telegram.settings", "success", clientIP(r), nil)
	JSON(w, http.StatusOK, s.telegramView(r))
}

// handleTelegramSend posts a test message or an on-demand status report.
func (s *Server) handleTelegramSend(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	var req struct {
		Kind string `json:"kind"`
	}
	if err := decodeJSON(r, &req, 1024); err != nil || (req.Kind != "test" && req.Kind != "status") {
		Fail(w, r, http.StatusBadRequest, CodeValidation, "kind must be test or status")
		return
	}
	l, err := s.store.GetTelegramLink(p.OrgID)
	if err != nil || s.telegram.client == nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "no Telegram chat is connected")
		return
	}
	text := "👋 <b>It works</b>\nThis is a test. Your alerts will arrive here."
	rows := s.linkRow("Open Pulse", "/app/alerts", "")
	if req.Kind == "status" {
		_ = s.evaluateAlerts(p.OrgID)
		text, rows = s.statusMessage(p.OrgID, time.Now().UTC()), s.telegram.statusRows(l.ChatType == "private")
	}
	if err := s.telegram.send(r.Context(), l, text, rows); err != nil {
		Fail(w, r, http.StatusBadGateway, CodeConfig, telegramErrorText(err))
		return
	}
	JSON(w, http.StatusOK, s.telegramView(r))
}

func (s *Server) handleTelegramDisconnect(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	if err := s.store.DeleteTelegramLink(p.OrgID); err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "no Telegram chat is connected")
		return
	}
	s.audit.Record(p.OrgID, p.Email, "telegram.disconnect", "success", clientIP(r), nil)
	JSON(w, http.StatusOK, s.telegramView(r))
}
