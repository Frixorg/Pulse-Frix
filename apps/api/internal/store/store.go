// Package store defines the control-plane persistence interface and ships an
// in-memory implementation used for development and tests. A PostgreSQL adapter
// is provided under the `pgx` build tag (see postgres_pgx.go and ./migrations).
//
// Every tenant-scoped method takes an orgID; there is deliberately NO "get by
// id without scope" method, so cross-tenant access is impossible by
// construction. See docs/DATA_MODEL.md#multi-tenancy.
package store

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/frix-me/pulse/api/internal/model"
)

// ErrNotFound is returned when a scoped lookup misses.
var ErrNotFound = errors.New("not found")

// ErrAlreadyExists is returned when creating a duplicate (e.g. an email).
var ErrAlreadyExists = errors.New("already exists")

// ErrShared is returned when an account cannot be merged into another because
// other people use it too.
var ErrShared = errors.New("other people use this account")

// ErrHasPassword is returned when merging would destroy a password login.
var ErrHasPassword = errors.New("this account signs in with a password")

// Reseal re-encrypts the key of an access record that changes owner.
type Reseal func(old, now *model.ServerAccess)

// MetricSample is one stored metrics reading with its ingest time. The Sample
// is the raw agent metrics JSON; the handler extracts the requested series.
type MetricSample struct {
	TS     time.Time
	Sample json.RawMessage
}

// HistoryRetention is how long metric and log history is kept. It is longer
// than the widest dashboard range (30d) so that range is always complete.
const HistoryRetention = 35 * 24 * time.Hour

// Preferences are a person's dashboard settings by name, as raw JSON.
type Preferences map[string]json.RawMessage

// LogLine is one stored container log line.
type LogLine struct {
	TS      time.Time
	Source  string
	Stream  string
	Message string
}

// LogQuery filters QueryLogs. Text is a case-insensitive substring; Limit caps
// the result to the NEWEST matching lines.
type LogQuery struct {
	Since  time.Time
	Source string
	Text   string
	Limit  int
}

// PasswordAccount is one account that signs in with an email and password.
type PasswordAccount struct {
	Email  string
	Member model.Membership
}

// Store is the control-plane persistence interface.
type Store interface {
	// --- auth ---
	FindLoginByEmail(email string) (*model.User, *model.Membership, error)
	SeedOrgOwner(orgName, email, passwordHash string) (*model.Organization, *model.User, error)
	GetUser(orgID, userID string) (*model.User, error)
	// GetMembership resolves a user's role in an org by user id (not email), so
	// it works for identity-provider users who share no email address.
	GetMembership(orgID, userID string) (*model.Membership, error)

	// ListPasswordAccounts returns every account that signs in with an email and
	// password, oldest first. Recovery on a self-hosted control plane uses it.
	ListPasswordAccounts() ([]PasswordAccount, error)

	// UpsertOIDCUser finds the user for (provider, subject) or, on first login,
	// creates a new tenant (org + owner user). Email may be empty. The name fills
	// a blank one; a non-empty avatarURL always replaces the stored photo.
	UpsertOIDCUser(provider, subject, email, name, avatarURL string) (*model.User, *model.Membership, error)

	// FindIdentity returns the account an external sign-in belongs to.
	FindIdentity(provider, subject string) (*model.User, *model.Membership, error)
	// LinkIdentity adds an external sign-in to an existing account. It fails
	// with ErrAlreadyExists when the sign-in belongs to any account.
	LinkIdentity(orgID, userID, provider, subject string) error
	// MergeAccounts moves everything of one account (servers, history, alerts,
	// sign-in methods, sessions) into another and deletes the emptied one. The
	// caller must have proof that one person holds both. reseal re-encrypts a
	// stored key for its new owner.
	MergeAccounts(from, into model.Membership, reseal Reseal) error

	// CountUsers reports how many accounts exist across the whole control
	// plane. It is deliberately NOT org-scoped: it answers exactly one
	// question — "has this deployment been provisioned yet?" — which gates the
	// first-boot setup endpoint.
	CountUsers() (int, error)
	// UpdateUserEmail and UpdateUserPassword change the caller's own
	// credentials. Both are org-scoped so a session can only ever touch a user
	// inside its own tenant.
	UpdateUserEmail(orgID, userID, email string) error
	UpdateUserPassword(orgID, userID, passwordHash string) error

	UpdateUserName(orgID, userID, name string) error
	// ListIdentities returns the external sign-in methods linked to a user.
	ListIdentities(orgID, userID string) ([]model.Identity, error)

	// GetState reads a small fact about the installation, "" when unset.
	GetState(key string) (string, error)
	SetState(key, value string) error
	// GetPreferences returns a user's dashboard preferences, never nil.
	GetPreferences(userID string) (Preferences, error)
	// PatchPreferences merges changes in; a null value removes its key.
	PatchPreferences(userID string, change Preferences) error

	CreateSession(s *model.Session) error
	// ListSessionsForUser returns a user's unexpired sessions, newest first.
	ListSessionsForUser(orgID, userID string) ([]model.Session, error)
	GetSession(id string) (*model.Session, error)
	DeleteSession(id string) error
	// DeleteSessionsForUser revokes every session a user holds. Called on
	// password change so a stolen cookie dies with the old password.
	DeleteSessionsForUser(userID string) error

	// --- servers & agents ---
	ListServers(orgID string) ([]model.Server, error)
	GetServer(orgID, id string) (*model.Server, error)
	UpsertServer(orgID string, s *model.Server) error
	// RenameServer sets the operator's own name for a server; "" clears it.
	RenameServer(orgID, id, name string) error
	DeleteServer(orgID, id string) error
	TouchServerSeen(orgID, serverID string, now time.Time, status model.Health) error
	// EnsureServer creates the server row if it's missing, otherwise refreshes
	// last-seen/status — so a live, enrolled agent always has a visible server
	// even if the server was removed. hostname is applied only when non-empty.
	EnsureServer(orgID, serverID, hostname string, now time.Time, status model.Health) error

	CreateEnrollmentToken(t *model.EnrollmentToken) error
	// RenewEnrollmentToken creates the token, or gives an unused one a new
	// expiry. A token that was used stays used.
	RenewEnrollmentToken(t *model.EnrollmentToken) error
	ConsumeEnrollmentToken(hash string, now time.Time) (*model.EnrollmentToken, error)
	CreateAgent(a *model.Agent) error
	GetAgentByAgentID(agentID string) (*model.Agent, error)
	// GetAgentByPublicKey resolves an agent by the Ed25519 key it enrolled
	// with. Unlike GetAgentByAgentID it ALSO returns revoked agents, so signed
	// re-enrolment can refuse a deliberately revoked agent rather than
	// silently reinstating it.
	GetAgentByPublicKey(publicKey string) (*model.Agent, error)
	RevokeAgent(orgID, id string, now time.Time) error

	// --- discovery & metrics (latest snapshot per server) ---
	SaveDiscovery(orgID, serverID string, snapshot json.RawMessage) error
	GetDiscovery(orgID, serverID string) (json.RawMessage, error)
	SaveLogs(orgID, serverID string, logs json.RawMessage) error
	GetLogs(orgID, serverID string) (json.RawMessage, error)
	SaveMetrics(orgID, serverID string, sample json.RawMessage) error
	GetMetrics(orgID, serverID string) (json.RawMessage, error)
	// AppendMetricSample records a point in the append-only history; QueryMetricHistory
	// returns points at/after `since`, oldest first, downsampled to at most
	// maxPoints (the last sample of each time bucket). Together they power the charts.
	AppendMetricSample(orgID, serverID string, ts time.Time, sample json.RawMessage) error
	QueryMetricHistory(orgID, serverID string, since time.Time, maxPoints int) ([]MetricSample, error)
	// AppendLogs stores log lines, ignoring exact duplicates (the agent re-sends
	// an overlapping tail every cycle). QueryLogs returns matches oldest first.
	AppendLogs(orgID, serverID string, lines []LogLine) error
	QueryLogs(orgID, serverID string, q LogQuery) ([]LogLine, error)

	// --- alerts, events, audit ---
	ListAlerts(orgID string) ([]model.Alert, error)
	CreateAlert(a *model.Alert) error
	UpdateAlert(orgID string, a *model.Alert) error
	DeleteAlert(orgID, id string) error
	ListAlertInstances(orgID string) ([]model.AlertInstance, error)
	UpsertAlertInstance(i *model.AlertInstance) error

	// --- telegram ---
	GetTelegramLink(orgID string) (*model.TelegramLink, error)
	// SaveTelegramLink connects a chat, replacing any previous one.
	SaveTelegramLink(l *model.TelegramLink) error
	// UpdateTelegramLink atomically applies fn to the stored link, so the
	// notifier and the settings form cannot overwrite each other. The change is
	// discarded when fn returns false.
	UpdateTelegramLink(orgID string, fn func(*model.TelegramLink) bool) error
	DeleteTelegramLink(orgID string) error
	// ListTelegramLinks spans every organisation. It exists only for the
	// background notifier and must never back a request handler.
	ListTelegramLinks() ([]model.TelegramLink, error)

	// --- routines ---
	// serverID is Server.ID throughout.
	ListRoutines(orgID, serverID string) ([]model.Routine, error)
	GetRoutine(orgID, id string) (*model.Routine, error)
	SaveRoutine(r *model.Routine) error
	DeleteRoutine(orgID, id string) error
	SaveRun(r *model.RoutineRun) error
	GetRun(orgID, id string) (*model.RoutineRun, error)
	// ListRuns returns the newest runs first, without step output.
	ListRuns(orgID, serverID string, limit int) ([]model.RoutineRun, error)
	// ListActiveRuns spans every organisation. It exists only so a restarted
	// API can pick its runs up again, and must never back a request handler.
	ListActiveRuns() ([]model.RoutineRun, error)
	GetServerAccess(orgID, serverID string) (*model.ServerAccess, error)
	SaveServerAccess(a *model.ServerAccess) error
	DeleteServerAccess(orgID, serverID string) error
	// Console logins: like ServerAccess, but one per person and server.
	GetConsoleLogin(orgID, serverID, userID string) (*model.ServerAccess, error)
	SaveConsoleLogin(a *model.ServerAccess) error
	DeleteConsoleLogin(orgID, serverID, userID string) error
	GetTelegramOperator(orgID, userID string) (*model.TelegramOperator, error)
	// FindTelegramOperators returns every Pulse account a Telegram user linked.
	// The bot has no session, so this is how it learns the organisation.
	FindTelegramOperators(telegramID int64) ([]model.TelegramOperator, error)
	SaveTelegramOperator(o *model.TelegramOperator) error
	DeleteTelegramOperator(orgID, userID string) error

	AppendEvent(e *model.Event) error
	ListEvents(orgID string, limit int) ([]model.Event, error)

	AppendAudit(e *model.AuditEntry) error
	ListAudit(orgID string, limit int) ([]model.AuditEntry, error)
}

// withoutOutput strips a run down to what a list shows.
func withoutOutput(r *model.RoutineRun) {
	for i := range r.Steps {
		r.Steps[i].Output, r.Steps[i].Dropped = "", 0
	}
}

// RunsKept is how many runs of one server the history holds.
const RunsKept = 50

// moveAccess is an access record as its new owner holds it.
func moveAccess(old model.ServerAccess, into model.Membership, reseal Reseal) model.ServerAccess {
	now := old
	now.OrgID = into.OrgID
	if old.UserID != "" {
		now.UserID = into.UserID
	}
	reseal(&old, &now)
	return now
}
