// Command pulse-api is the Pulse control-plane API. It serves the REST API and
// the agent ingest endpoint. The default build uses an in-memory store; build
// with -tags pgx for the PostgreSQL adapter.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/config"
	"github.com/frix-me/pulse/api/internal/httpx"
	"github.com/frix-me/pulse/api/internal/release"
	"github.com/frix-me/pulse/api/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(release.Current())
		return
	}
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	st, err := buildStore(cfg, logger)
	if err != nil {
		logger.Error("failed to initialise store", "error", err)
		os.Exit(1)
	}

	if len(os.Args) > 1 {
		if os.Args[1] != "recover" {
			logger.Error("unknown command", "command", os.Args[1])
			os.Exit(2)
		}
		if err := recoverLogin(httpx.New(cfg, st, logger)); err != nil {
			fmt.Fprintln(os.Stderr, "recover:", err)
			os.Exit(1)
		}
		return
	}

	bootstrapOwner(st, logger)

	srv := httpx.New(cfg, st, logger)
	srv.AdmitLocalAgent()
	httpServer := srv.HTTPServer()

	go func() {
		logger.Info("pulse-api listening",
			"addr", cfg.Addr, "mode", cfg.Mode, "tenancy", cfg.Tenancy)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "error", err)
			os.Exit(1)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go srv.RunBackground(ctx)
	<-ctx.Done()

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
	// Hijacked connections (open SSH consoles) are not covered by
	// http.Server.Shutdown, so close them explicitly.
	srv.Shutdown()
}

// bootstrapOwner seeds the initial administrator from the environment when the
// store holds no account yet. This is the installer's provisioning path; when
// the variables are unset the API instead offers the first-boot wizard at
// /setup (see internal/httpx/handlers_setup.go).
//
// ADMIN_EMAIL / ADMIN_PASSWORD are the documented names; the older
// PULSE_BOOTSTRAP_* pair still works so existing .env files keep running. The
// password is always provided out-of-band and only its PBKDF2 hash is stored.
func bootstrapOwner(st store.Store, logger *slog.Logger) {
	email := auth.NormalizeEmail(firstEnv("ADMIN_EMAIL", "PULSE_BOOTSTRAP_EMAIL"))
	password := firstEnv("ADMIN_PASSWORD", "PULSE_BOOTSTRAP_PASSWORD")
	if email == "" || password == "" {
		return
	}
	if err := auth.ValidateEmail(email); err != nil {
		logger.Error("bootstrap: ADMIN_EMAIL is not valid", "error", err)
		return
	}
	// Only the very first start seeds. The email may have been changed in
	// Settings since, and seeding the old one again would open a second, empty
	// account beside the one that holds the servers.
	if n, err := st.CountUsers(); err != nil || n > 0 {
		if err != nil {
			logger.Warn("bootstrap: could not count accounts", "error", err)
		}
		return
	}
	// A weak seeded password is refused outright rather than silently baked
	// into a deployment that is about to be exposed to the internet.
	if err := auth.ValidatePasswordPolicy(password, email); err != nil {
		logger.Error("bootstrap: ADMIN_PASSWORD rejected", "error", err,
			"hint", "set a stronger value, or leave it unset and use the /setup wizard")
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		logger.Error("bootstrap: could not hash password", "error", err)
		return
	}
	if _, _, err := st.SeedOrgOwner("Default", email, hash); err != nil {
		logger.Warn("bootstrap: could not seed owner", "error", err)
		return
	}
	logger.Info("bootstrap: seeded initial administrator", "email", email)
}

// recoverLogin is `pulse-api recover`, run on the host itself by someone who can
// no longer reach their servers in the dashboard.
func recoverLogin(srv *httpx.Server) error {
	email, password, joined, err := srv.RecoverLogin()
	if err != nil {
		return err
	}
	if joined > 0 {
		fmt.Printf("Joined %d other account(s); their servers are in this one now.\n", joined)
	}
	fmt.Printf("Sign in on any device with:\n  Email:    %s\n  Password: %s\nChange the password in Settings afterwards.\n", email, password)
	return nil
}

// firstEnv returns the first non-empty environment variable among keys.
func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}
