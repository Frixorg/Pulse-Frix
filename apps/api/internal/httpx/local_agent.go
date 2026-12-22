package httpx

import (
	"os"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/model"
)

// AdmitLocalAgent lets the agent that a self-hosted install starts beside this
// API connect to the first account, over the same enrollment path every agent
// uses. The installer hands both the same single-use token; only its hash is
// stored.
//
// It runs at start-up and again when /setup creates the account, because the
// agent has been waiting since before there was one. Without that the dashboard
// asks people to connect the very server it is running on.
func (s *Server) AdmitLocalAgent() {
	plain := os.Getenv("PULSE_BOOTSTRAP_ENROLLMENT_TOKEN")
	if plain == "" {
		return
	}
	accounts, err := s.store.ListPasswordAccounts()
	if err != nil {
		s.logger.Warn("local agent: could not list accounts", "error", err)
		return
	}
	if len(accounts) == 0 {
		return
	}
	if err := s.store.RenewEnrollmentToken(&model.EnrollmentToken{
		OrgID:     accounts[0].Member.OrgID,
		TokenHash: auth.HashToken(plain),
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}); err != nil {
		s.logger.Warn("local agent: could not admit it", "error", err)
	}
}
