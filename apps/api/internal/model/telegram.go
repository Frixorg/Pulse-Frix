package model

import "time"

// TelegramLink connects one organisation to one Telegram chat (a channel, a
// group or a private chat). The bot token is deployment configuration and is
// never stored here.
type TelegramLink struct {
	OrgID       string           `json:"org_id"`
	ChatID      int64            `json:"chat_id"`
	ChatTitle   string           `json:"chat_title"`
	ChatType    string           `json:"chat_type"` // channel | supergroup | group | private
	ChatHandle  string           `json:"chat_handle,omitempty"`
	ConnectedAt time.Time        `json:"connected_at"`
	Settings    TelegramSettings `json:"settings"`

	// Delivery state, owned by the notifier.
	LastSentAt   *time.Time `json:"last_sent_at,omitempty"`
	LastStatusAt time.Time  `json:"last_status_at"`
	LastError    string     `json:"last_error,omitempty"`
	// Notified holds the alerts already announced to the chat, by dedup key, so
	// a restart neither repeats them nor forgets to announce the recovery.
	Notified map[string]AlertInstance `json:"notified,omitempty"`
}

// TelegramSettings is the part of a link the operator controls.
type TelegramSettings struct {
	AlertsEnabled  bool     `json:"alerts_enabled"`
	MinSeverity    Severity `json:"min_severity"`
	NotifyRecovery bool     `json:"notify_recovery"`
	// StatusEveryHours is the report interval: 0 (off), 1, 6, 12 or 24.
	StatusEveryHours int `json:"status_every_hours"`
	// StatusMinuteUTC anchors the schedule, in minutes after midnight UTC. It
	// is minutes, not hours, because not every time zone is a whole-hour offset.
	StatusMinuteUTC int `json:"status_minute_utc"`
}

// Identity is an external sign-in method linked to a user.
type Identity struct {
	Provider  string    `json:"provider"`
	CreatedAt time.Time `json:"created_at"`
}
