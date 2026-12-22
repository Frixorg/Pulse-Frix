package model

import "time"

// Routine is a named list of commands an operator saved for one server, e.g.
// "Redeploy shop": git pull, then ./deploy.sh, in apps/shop.
type Routine struct {
	ID       string `json:"id"`
	OrgID    string `json:"org_id"`
	ServerID string `json:"server_id"` // Server.ID
	Name     string `json:"name"`
	// Dir is where every step starts: absolute, or relative to the home
	// directory of the login user.
	Dir   string        `json:"dir"`
	Steps []RoutineStep `json:"steps"`
	// Telegram lets linked operators start it from the bot.
	Telegram       bool      `json:"telegram"`
	TimeoutMinutes int       `json:"timeout_minutes"`
	CreatedBy      string    `json:"created_by"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// RoutineStep is one command, or a few lines of shell that stop at the first
// one to fail.
type RoutineStep struct {
	Name string `json:"name"`
	Run  string `json:"run"`
}

type RunStatus string

const (
	RunPending RunStatus = "pending"
	RunRunning RunStatus = "running"
	RunSuccess RunStatus = "success"
	RunFailed  RunStatus = "failed"
	RunStopped RunStatus = "stopped"
	// RunLost means Pulse could no longer see the run. It may have finished.
	RunLost RunStatus = "lost"
	// RunSkipped is a step after one that failed.
	RunSkipped RunStatus = "skipped"
)

// RoutineRun is one execution. It carries its own copy of the steps, so editing
// a routine never rewrites what an earlier run did.
type RoutineRun struct {
	ID             string     `json:"id"`
	OrgID          string     `json:"org_id"`
	ServerID       string     `json:"server_id"`
	RoutineID      string     `json:"routine_id"`
	Name           string     `json:"name"`
	Dir            string     `json:"dir"`
	Status         RunStatus  `json:"status"`
	Error          string     `json:"error,omitempty"`
	Steps          []RunStep  `json:"steps"`
	Source         string     `json:"source"` // dashboard | telegram
	Actor          string     `json:"actor"`
	UserID         string     `json:"user_id"`
	StartedAt      time.Time  `json:"started_at"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	TimeoutMinutes int        `json:"timeout_minutes"`
	// Launched is set once the commands are on their way to the server, after
	// which a restarted API looks for the run there instead of failing it.
	Launched bool `json:"launched"`
	// ChatID and MessageID are the Telegram message showing progress.
	ChatID    int64 `json:"chat_id,omitempty"`
	MessageID int64 `json:"message_id,omitempty"`
}

type RunStep struct {
	Name       string     `json:"name"`
	Run        string     `json:"run"`
	Status     RunStatus  `json:"status"`
	ExitCode   *int       `json:"exit_code,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Output     string     `json:"output"`
	// Dropped counts the bytes cut from the start of a very long output.
	Dropped int64 `json:"dropped"`
}

// ServerAccess is the login Pulse uses to run routines on a server. Key is the
// private key, encrypted; it is never sent to a browser.
type ServerAccess struct {
	OrgID       string    `json:"org_id"`
	ServerID    string    `json:"server_id"`
	UserID      string    `json:"user_id,omitempty"` // console logins belong to one person
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	User        string    `json:"user"`
	Fingerprint string    `json:"fingerprint"`
	Key         []byte    `json:"key"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

// TelegramOperator ties a person's Telegram account to their Pulse account, so
// the bot knows who is asking. Their role is looked up on every use.
type TelegramOperator struct {
	OrgID      string    `json:"org_id"`
	UserID     string    `json:"user_id"`
	TelegramID int64     `json:"telegram_id"`
	Name       string    `json:"name"`  // on Telegram
	Actor      string    `json:"actor"` // on Pulse, for the audit trail
	CreatedAt  time.Time `json:"created_at"`
}
