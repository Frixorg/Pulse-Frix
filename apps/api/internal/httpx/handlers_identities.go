package httpx

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/oidc"
	"github.com/frix-me/pulse/api/internal/store"
)

// Telegram shares no email address, so someone who signs in with Google on one
// device and with Telegram on the next gets two accounts, and the second one
// shows none of their servers. Adding the other sign-in method to an account
// fixes that: both then open the same account, and if the added one already had
// an account of its own, its servers move over.

// handleLinkIdentity starts adding a sign-in method. It is a POST that returns
// the address to go to, so another site cannot start it with a mere link.
func (s *Server) handleLinkIdentity(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("provider")
	if !s.oidc.Has(name) {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "this sign-in method is not configured")
		return
	}
	to, err := s.oidc.Start(r.Context(), name, s.principal(r).UserID)
	if err != nil {
		s.logger.Warn("oidc link start failed", "provider", name, "error", err)
		Fail(w, r, http.StatusBadGateway, CodeInternal, "could not reach the sign-in provider")
		return
	}
	JSON(w, http.StatusOK, map[string]string{"url": to})
}

// linkResult sends the browser back to Settings with the outcome.
func linkResult(w http.ResponseWriter, r *http.Request, key, value, provider string) {
	q := url.Values{"tab": {"profile"}, key: {value}, "provider": {provider}}
	http.Redirect(w, r, "/app/settings?"+q.Encode(), http.StatusFound)
}

// finishLink adds the proven identity to the account that asked for it. The
// browser must still be signed in to that very account: otherwise a prepared
// callback link could attach a stranger's sign-in to somebody else's account.
func (s *Server) finishLink(w http.ResponseWriter, r *http.Request, c *oidc.Claims) {
	p := s.principal(r)
	if p == nil || p.UserID != c.LinkUser {
		http.Redirect(w, r, "/login?error=link_expired", http.StatusFound)
		return
	}
	moved, err := s.linkIdentity(model.Membership{OrgID: p.OrgID, UserID: p.UserID, Role: p.Role}, c)
	if err != nil {
		code := "failed"
		switch {
		case errors.Is(err, store.ErrShared):
			code = "shared"
		case errors.Is(err, store.ErrHasPassword):
			code = "password"
		case errors.Is(err, errRunBusy):
			code = "busy"
		default:
			s.logger.Error("could not link identity", "provider", c.Provider, "error", err)
		}
		s.audit.Record(p.OrgID, actorName(p), "account.identity_link", "failure", clientIP(r),
			map[string]any{"provider": c.Provider, "reason": code})
		linkResult(w, r, "link_error", code, c.Provider)
		return
	}
	s.audit.Record(p.OrgID, actorName(p), "account.identity_link", "success", clientIP(r),
		map[string]any{"provider": c.Provider, "servers_moved": moved})
	linkResult(w, r, "linked", strconv.Itoa(moved), c.Provider)
}

// linkIdentity attaches the identity and reports how many servers came with it.
func (s *Server) linkIdentity(into model.Membership, c *oidc.Claims) (int, error) {
	_, from, err := s.store.FindIdentity(c.Provider, c.Subject)
	if errors.Is(err, store.ErrNotFound) {
		return 0, s.store.LinkIdentity(into.OrgID, into.UserID, c.Provider, c.Subject)
	}
	if err != nil {
		return 0, err
	}
	if from.UserID == into.UserID {
		return 0, nil // already linked
	}
	// The sign-in has an account of its own. Both were just proven to be the
	// same person's: this session, and a fresh sign-in at the provider.
	if from.OrgID == into.OrgID || into.Role != model.RoleOwner || from.Role != model.RoleOwner {
		return 0, store.ErrShared
	}
	servers, err := s.store.ListServers(from.OrgID)
	if err != nil {
		return 0, err
	}
	for _, srv := range servers {
		if s.routines.busy(from.OrgID, srv.ID) {
			return 0, errRunBusy
		}
	}
	if err := s.store.MergeAccounts(*from, into, s.routines.reseal); err != nil {
		return 0, err
	}
	return len(servers), nil
}
