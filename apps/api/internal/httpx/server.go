package httpx

import (
	"context"
	"net/http"
	"sync"
	"time"

	"log/slog"

	"github.com/frix-me/pulse/api/internal/audit"
	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/config"
	"github.com/frix-me/pulse/api/internal/metricsproxy"
	"github.com/frix-me/pulse/api/internal/oidc"
	"github.com/frix-me/pulse/api/internal/rbac"
	"github.com/frix-me/pulse/api/internal/release"
	"github.com/frix-me/pulse/api/internal/scanner"
	"github.com/frix-me/pulse/api/internal/sshx"
	"github.com/frix-me/pulse/api/internal/store"
	"github.com/frix-me/pulse/api/internal/telegram"
)

// Server bundles the API dependencies and builds the HTTP handler.
type Server struct {
	cfg     *config.Config
	store   store.Store
	logger  *slog.Logger
	audit   *audit.Recorder
	metrics *metricsproxy.Client
	oidc    *oidc.Manager
	sec     *scanner.Manager
	ssh     *sshx.Manager

	loginLimiter  *Limiter
	enrollLimiter *Limiter
	ingestLimiter *Limiter
	sshLimiter    *Limiter
	setupLimiter  *Limiter
	linkLimiter   *Limiter

	// setupMu serialises first-boot provisioning so two concurrent wizards
	// cannot both observe an empty user table.
	setupMu sync.Mutex

	telegramLimiter *Limiter

	alerts   *alertEngine
	telegram *telegramService
	routines *routineRunner

	// fetchAvatar downloads a provider photo; replaced in tests.
	fetchAvatar func(ctx context.Context, url string) ([]byte, string, error)

	sites    *siteChecker
	releases *release.Checker

	nonceOnce   sync.Once
	nonceCacheV *nonceCache
}

// New constructs a Server.
func New(cfg *config.Config, st store.Store, logger *slog.Logger) *Server {
	// Build OIDC providers (Google, Telegram, ...) with per-provider redirect URIs.
	var provs []oidc.ProviderConfig
	for _, p := range cfg.OIDC {
		provs = append(provs, oidc.ProviderConfig{
			Name:         p.Name,
			Display:      p.Display,
			Issuer:       p.Issuer,
			ClientID:     p.ClientID,
			ClientSecret: p.ClientSecret,
			Scopes:       p.Scopes,
			RedirectURI:  cfg.PublicURL + "/api/v1/auth/" + p.Name + "/callback",
		})
	}

	s := &Server{
		cfg:           cfg,
		store:         st,
		logger:        logger,
		audit:         audit.New(st, logger),
		metrics:       metricsproxy.New(cfg.MetricsURL),
		oidc:          oidc.NewManager(provs),
		sec:           scanner.NewManager(logger),
		ssh:           sshx.NewManager(logger, cfg.EnableSSHConsole),
		loginLimiter:  NewLimiter(0.2, 5),  // ~5 attempts then 1 / 5s
		enrollLimiter: NewLimiter(0.1, 3),  // strict on enrollment
		ingestLimiter: NewLimiter(50, 100), // agent ingestion (per IP)
		sshLimiter:    NewLimiter(0.2, 5),  // console dials: ~5 then 1 / 5s
		setupLimiter:  NewLimiter(0.1, 5),  // first-boot provisioning attempts
		linkLimiter:   NewLimiter(0.2, 5),  // adding a sign-in method
		alerts:        newAlertEngine(),
		fetchAvatar:   fetchAvatar,
		sites:         newSiteChecker(cfg.PublicURL),

		telegramLimiter: NewLimiter(0.2, 5), // link codes and on-demand messages
	}
	s.telegram = newTelegramService(s, telegram.New(cfg.TelegramAPIURL, cfg.TelegramBotToken))
	s.routines = newRoutineRunner(s)
	feed := ""
	if cfg.UpdateCheck {
		feed = cfg.UpdateBase + "/" + release.Path
	}
	s.releases = release.NewChecker(feed)
	return s
}

// Handler builds the fully-wired http.Handler with global middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Health/readiness (unauthenticated, no secrets).
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) { JSON(w, 200, map[string]string{"status": "ready"}) })

	// Auth
	mux.Handle("POST /api/v1/auth/login", s.loginLimiter.Middleware()(http.HandlerFunc(s.handleLogin)))
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/session", s.handleSession)

	// First-boot provisioning. Public by necessity, and closed for good once an
	// account exists (see handlers_setup.go).
	mux.HandleFunc("GET /api/v1/setup/status", s.handleSetupStatus)
	mux.Handle("POST /api/v1/setup", s.setupLimiter.Middleware()(http.HandlerFunc(s.handleSetupComplete)))

	// Account self-service. Any signed-in role manages its own credentials.
	mux.Handle("POST /api/v1/account/email",
		s.loginLimiter.Middleware()(s.requireAuth(s.handleChangeEmail)))
	mux.Handle("POST /api/v1/account/password",
		s.loginLimiter.Middleware()(s.requireAuth(s.handleChangePassword)))

	mux.HandleFunc("GET /api/v1/account/avatar", s.requireAuth(s.handleAvatar))
	mux.HandleFunc("GET /api/v1/account/profile", s.requireAuth(s.handleProfile))
	mux.HandleFunc("PATCH /api/v1/account/profile", s.requireAuth(s.handleUpdateProfile))
	mux.HandleFunc("GET /api/v1/account/preferences", s.requireAuth(s.handlePreferences))
	mux.HandleFunc("PATCH /api/v1/account/preferences", s.requireAuth(s.handleUpdatePreferences))
	mux.Handle("POST /api/v1/account/identities/{provider}",
		s.linkLimiter.Middleware()(s.requireAuth(s.handleLinkIdentity)))
	mux.HandleFunc("GET /api/v1/account/sessions", s.requireAuth(s.handleListSessions))
	mux.HandleFunc("DELETE /api/v1/account/sessions/{id}", s.requireAuth(s.handleRevokeSessions))

	// OIDC (Google, Telegram, ...) — public browser redirects.
	mux.HandleFunc("GET /api/v1/auth/providers", s.handleAuthProviders)
	mux.HandleFunc("GET /api/v1/auth/{provider}/start", s.handleOIDCStart)
	mux.HandleFunc("GET /api/v1/auth/{provider}/callback", s.handleOIDCCallback)

	// Servers
	mux.HandleFunc("GET /api/v1/servers", s.requirePerm(rbac.ServerRead, s.handleListServers))
	mux.HandleFunc("GET /api/v1/servers/{id}", s.requirePerm(rbac.ServerRead, s.handleGetServer))
	mux.HandleFunc("GET /api/v1/servers/{id}/summary", s.requirePerm(rbac.ServerRead, s.handleServerSummary))
	mux.HandleFunc("PATCH /api/v1/servers/{id}", s.requirePerm(rbac.ServerManage, s.handleRenameServer))
	mux.HandleFunc("DELETE /api/v1/servers/{id}", s.requirePerm(rbac.ServerManage, s.handleDeleteServer))

	// Discovery-derived views
	mux.HandleFunc("GET /api/v1/servers/{id}/discovery", s.requirePerm(rbac.ServerRead, s.handleDiscovery))
	mux.HandleFunc("GET /api/v1/servers/{id}/topology", s.requirePerm(rbac.ServerRead, s.handleTopology))
	mux.HandleFunc("GET /api/v1/servers/{id}/services", s.requirePerm(rbac.ServerRead, s.handleServices))
	mux.HandleFunc("GET /api/v1/servers/{id}/containers", s.requirePerm(rbac.ServerRead, s.handleContainers))
	mux.HandleFunc("GET /api/v1/servers/{id}/databases", s.requirePerm(rbac.ServerRead, s.handleDatabases))
	mux.HandleFunc("GET /api/v1/servers/{id}/applications", s.requirePerm(rbac.ServerRead, s.handleApplications))
	mux.HandleFunc("GET /api/v1/servers/{id}/domains", s.requirePerm(rbac.ServerRead, s.handleDomains))
	mux.HandleFunc("GET /api/v1/servers/{id}/domains/{fqdn}/check", s.requirePerm(rbac.ServerRead, s.handleDomainCheck))
	mux.HandleFunc("GET /api/v1/servers/{id}/domains/{fqdn}/image", s.requirePerm(rbac.ServerRead, s.handleDomainImage))
	// Unified host-vs-container inventory, correlated from the same snapshot.
	mux.HandleFunc("GET /api/v1/servers/{id}/inventory", s.requirePerm(rbac.ServerRead, s.handleInventory))
	// Service relationships plus advisory findings about what nothing needs.
	// Read-only and non-destructive, like everything else here: it flags, it
	// never proposes or performs a removal.
	mux.HandleFunc("GET /api/v1/servers/{id}/service-audit", s.requirePerm(rbac.ServerRead, s.handleServiceAudit))
	mux.HandleFunc("GET /api/v1/servers/{id}/security", s.requirePerm(rbac.ServerRead, s.handleSecurity))
	mux.HandleFunc("POST /api/v1/servers/{id}/security/scan", s.requirePerm(rbac.ServerRead, s.handleSecurityScanStart))
	mux.HandleFunc("GET /api/v1/servers/{id}/security/scan/{scanId}", s.requirePerm(rbac.ServerRead, s.handleSecurityScanGet))
	mux.HandleFunc("GET /api/v1/servers/{id}/metrics", s.requirePerm(rbac.ServerRead, s.handleMetrics))
	mux.HandleFunc("GET /api/v1/servers/{id}/logs", s.requirePerm(rbac.ServerRead, s.handleLogs))

	// SSH console. The only write path in Pulse: opt-in (PULSE_SSH_CONSOLE),
	// owner/admin only, audited, and never routed through an agent.
	mux.HandleFunc("GET /api/v1/ssh/capabilities", s.requirePerm(rbac.ServerRead, s.handleSSHCapabilities))
	mux.Handle("POST /api/v1/servers/{id}/ssh/sessions",
		s.sshLimiter.Middleware()(s.requirePerm(rbac.SSHExec, s.handleSSHOpen)))
	mux.Handle("POST /api/v1/servers/{id}/ssh/setup",
		s.sshLimiter.Middleware()(s.requirePerm(rbac.SSHExec, s.handleSSHSetup)))
	mux.HandleFunc("GET /api/v1/servers/{id}/ssh/login", s.requirePerm(rbac.SSHExec, s.handleConsoleLoginGet))
	mux.HandleFunc("PUT /api/v1/servers/{id}/ssh/login", s.requirePerm(rbac.SSHExec, s.handleConsoleLoginSave))
	mux.HandleFunc("DELETE /api/v1/servers/{id}/ssh/login", s.requirePerm(rbac.SSHExec, s.handleConsoleLoginDelete))
	mux.HandleFunc("GET /api/v1/servers/{id}/ssh/sessions/{sid}/attach", s.requirePerm(rbac.SSHExec, s.handleSSHAttach))
	// WebSocket-free transport, for deployments behind a proxy whose CSP has no
	// connect-src and therefore blocks wss:// (see handlers_ssh_stream.go).
	mux.HandleFunc("GET /api/v1/servers/{id}/ssh/sessions/{sid}/stream", s.requirePerm(rbac.SSHExec, s.handleSSHStream))
	mux.HandleFunc("POST /api/v1/servers/{id}/ssh/sessions/{sid}/input", s.requirePerm(rbac.SSHExec, s.handleSSHInput))
	mux.HandleFunc("GET /api/v1/servers/{id}/ssh/sessions/{sid}", s.requirePerm(rbac.SSHExec, s.handleSSHGet))
	mux.HandleFunc("DELETE /api/v1/servers/{id}/ssh/sessions/{sid}", s.requirePerm(rbac.SSHExec, s.handleSSHClose))

	// Routines: saved commands run with one click. Same permission as a console,
	// because writing one is as good as having a shell.
	mux.HandleFunc("GET /api/v1/servers/{id}/routines", s.requirePerm(rbac.SSHExec, s.handleRoutines))
	mux.HandleFunc("POST /api/v1/servers/{id}/routines", s.requirePerm(rbac.SSHExec, s.handleRoutineCreate))
	mux.Handle("POST /api/v1/servers/{id}/routine-access",
		s.sshLimiter.Middleware()(s.requirePerm(rbac.SSHExec, s.handleRoutineConnect)))
	mux.HandleFunc("DELETE /api/v1/servers/{id}/routine-access", s.requirePerm(rbac.SSHExec, s.handleRoutineDisconnect))
	mux.HandleFunc("GET /api/v1/servers/{id}/routine-folders", s.requirePerm(rbac.SSHExec, s.handleRoutineFolders))
	mux.HandleFunc("PUT /api/v1/routines/{rid}", s.requirePerm(rbac.SSHExec, s.handleRoutineUpdate))
	mux.HandleFunc("DELETE /api/v1/routines/{rid}", s.requirePerm(rbac.SSHExec, s.handleRoutineDelete))
	mux.HandleFunc("POST /api/v1/routines/{rid}/run", s.requirePerm(rbac.SSHExec, s.handleRoutineRun))
	mux.HandleFunc("GET /api/v1/routine-runs/{run}", s.requirePerm(rbac.SSHExec, s.handleRunGet))
	// Updates of Pulse itself. Starting one needs what running a command needs.
	mux.HandleFunc("GET /api/v1/updates", s.requirePerm(rbac.ServerRead, s.handleUpdates))
	mux.Handle("POST /api/v1/updates/check",
		s.linkLimiter.Middleware()(s.requirePerm(rbac.ServerRead, s.handleUpdatesCheck)))
	mux.HandleFunc("POST /api/v1/servers/{id}/update", s.requirePerm(rbac.SSHExec, s.handleUpdateStart))
	mux.HandleFunc("POST /api/v1/routine-runs/{run}/stop", s.requirePerm(rbac.SSHExec, s.handleRunStop))
	// Which Telegram account is this person's, so the bot can run routines.
	mux.HandleFunc("GET /api/v1/account/telegram", s.requireAuth(s.handleOperatorGet))
	mux.Handle("POST /api/v1/account/telegram",
		s.telegramLimiter.Middleware()(s.requirePerm(rbac.SSHExec, s.handleOperatorInvite)))
	mux.HandleFunc("DELETE /api/v1/account/telegram", s.requireAuth(s.handleOperatorDelete))

	// Agents & enrollment
	mux.HandleFunc("POST /api/v1/agents/enrollment-tokens", s.requirePerm(rbac.ServerManage, s.handleCreateEnrollment))
	mux.Handle("POST /api/v1/agents/enroll", s.enrollLimiter.Middleware()(http.HandlerFunc(s.handleEnroll)))
	// Signed re-bind for an agent this control plane stopped recognising. Same
	// per-IP limiter as enrolment: one host recovering is 3 attempts then a
	// trickle, which its 60s retry never runs into.
	mux.Handle("POST /api/v1/agents/reenroll", s.enrollLimiter.Middleware()(http.HandlerFunc(s.handleReenroll)))
	mux.Handle("POST /api/v1/agents/ingest", s.ingestLimiter.Middleware()(http.HandlerFunc(s.handleIngest)))
	mux.HandleFunc("POST /api/v1/agents/{id}/revoke", s.requirePerm(rbac.ServerManage, s.handleRevokeAgent))

	// Alerts, events, audit
	mux.HandleFunc("GET /api/v1/alerts", s.requirePerm(rbac.AlertRead, s.handleListAlerts))
	mux.HandleFunc("POST /api/v1/alerts", s.requirePerm(rbac.AlertManage, s.handleCreateAlert))
	mux.HandleFunc("PATCH /api/v1/alerts/{id}", s.requirePerm(rbac.AlertManage, s.handleUpdateAlert))
	mux.HandleFunc("DELETE /api/v1/alerts/{id}", s.requirePerm(rbac.AlertManage, s.handleDeleteAlert))
	mux.HandleFunc("GET /api/v1/alerts/instances", s.requirePerm(rbac.AlertRead, s.handleAlertInstances))
	mux.HandleFunc("GET /api/v1/events", s.requirePerm(rbac.EventRead, s.handleListEvents))
	mux.HandleFunc("GET /api/v1/audit", s.requirePerm(rbac.AuditRead, s.handleListAudit))

	// Telegram delivery for alerts and status reports.
	mux.HandleFunc("GET /api/v1/integrations/telegram", s.requirePerm(rbac.AlertRead, s.handleTelegramGet))
	mux.HandleFunc("PATCH /api/v1/integrations/telegram", s.requirePerm(rbac.AlertManage, s.handleTelegramSettings))
	mux.HandleFunc("DELETE /api/v1/integrations/telegram", s.requirePerm(rbac.AlertManage, s.handleTelegramDisconnect))
	mux.Handle("POST /api/v1/integrations/telegram/link",
		s.telegramLimiter.Middleware()(s.requirePerm(rbac.AlertManage, s.handleTelegramLink)))
	mux.HandleFunc("DELETE /api/v1/integrations/telegram/link", s.requirePerm(rbac.AlertManage, s.handleTelegramLinkCancel))
	mux.Handle("POST /api/v1/integrations/telegram/send",
		s.telegramLimiter.Middleware()(s.requirePerm(rbac.AlertManage, s.handleTelegramSend)))

	// Global middleware chain (outermost first).
	return Chain(mux,
		WithRequestID,
		Recover(s.logger),
		Logger(s.logger),
		SecurityHeaders,
		CORS(s.cfg.CORSOrigins),
		Authenticate(s.store),
	)
}

// RunBackground runs work that is not tied to a request until ctx is cancelled.
func (s *Server) RunBackground(ctx context.Context) {
	s.routines.resume()
	s.telegram.run(ctx)
}

// Shutdown releases long-lived resources: open SSH consoles, and the
// connections routines are followed over. The routines themselves carry on.
func (s *Server) Shutdown() {
	s.routines.cancel()
	s.ssh.Shutdown()
}

// HTTPServer returns a configured *http.Server with sane timeouts.
func (s *Server) HTTPServer() *http.Server {
	return &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// The SSH console streams for as long as the operator keeps the
		// terminal open; wsx.Accept clears these deadlines once it hijacks the
		// connection, so ordinary requests keep their timeouts.
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}
}

// --- auth helpers ---

// requirePerm wraps a handler, enforcing authentication and a permission. This
// is the API-layer authorization gate; the store layer enforces org scoping
// again (never trust the frontend / a single layer).
func (s *Server) requirePerm(p rbac.Permission, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := auth.FromContext(r.Context())
		if !ok {
			Fail(w, r, http.StatusUnauthorized, CodeAuth, "authentication required")
			return
		}
		if !rbac.Can(principal.Role, p) {
			Fail(w, r, http.StatusForbidden, CodePermission, "insufficient permissions")
			return
		}
		h(w, r)
	}
}

// requireAuth wraps a handler that any authenticated caller may reach,
// regardless of role — used for endpoints that act on the caller's OWN account
// rather than on tenant resources.
func (s *Server) requireAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.FromContext(r.Context()); !ok {
			Fail(w, r, http.StatusUnauthorized, CodeAuth, "authentication required")
			return
		}
		h(w, r)
	}
}

// principal returns the authenticated principal (guaranteed by requirePerm).
func (s *Server) principal(r *http.Request) *auth.Principal {
	p, _ := auth.FromContext(r.Context())
	return p
}
