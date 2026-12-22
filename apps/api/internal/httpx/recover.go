package httpx

import (
	"errors"
	"fmt"

	"github.com/frix-me/pulse/api/internal/auth"
)

// RecoverLogin gives the operator of a self-hosted control plane their account
// back: the first account gets a new password, and other password accounts are
// joined into it. Older versions opened such an account, empty, on every restart
// after the email was changed.
//
// It is never reachable over HTTP. Whoever can run it already controls the host
// and the database on it.
func (s *Server) RecoverLogin() (email, password string, joined int, err error) {
	if !s.cfg.SelfHosted() {
		return "", "", 0, errors.New("only a self-hosted Pulse can do this")
	}
	accounts, err := s.store.ListPasswordAccounts()
	if err != nil {
		return "", "", 0, err
	}
	if len(accounts) == 0 {
		return "", "", 0, errors.New("there is no account yet; open the dashboard to create one")
	}
	first := accounts[0]
	password, _, err = auth.GenerateToken("pulse")
	if err != nil {
		return "", "", 0, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", "", 0, err
	}
	if err := s.store.UpdateUserPassword(first.Member.OrgID, first.Member.UserID, hash); err != nil {
		return "", "", 0, err
	}
	// Nobody stays signed in with a password that no longer counts.
	if err := s.store.DeleteSessionsForUser(first.Member.UserID); err != nil {
		return "", "", 0, err
	}
	for _, other := range accounts[1:] {
		if err := s.store.DeleteSessionsForUser(other.Member.UserID); err != nil {
			return "", "", joined, err
		}
		// Its password goes with it; the first account's sign-in is the one kept.
		if err := s.store.UpdateUserPassword(other.Member.OrgID, other.Member.UserID, ""); err != nil {
			return "", "", joined, err
		}
		if err := s.store.MergeAccounts(other.Member, first.Member, s.routines.reseal); err != nil {
			return "", "", joined, fmt.Errorf("could not join %s: %w", other.Email, err)
		}
		joined++
	}
	s.audit.Record(first.Member.OrgID, first.Email, "account.recover", "success", "", map[string]any{"joined": joined})
	return first.Email, password, joined, nil
}
