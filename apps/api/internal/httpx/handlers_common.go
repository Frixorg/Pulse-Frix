package httpx

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/rbac"
)

// newSession builds a session with a CSRF secret and expiry.
func newSession(r *http.Request, orgID, userID string, ttl time.Duration) *model.Session {
	ua := strings.ToValidUTF8(r.UserAgent(), "")
	if len(ua) > 300 {
		ua = strings.ToValidUTF8(ua[:300], "")
	}
	return &model.Session{
		UserID:     userID,
		OrgID:      orgID,
		CSRFSecret: auth.NewID("csrf"),
		ExpiresAt:  time.Now().Add(ttl).UTC(),
		CreatedAt:  time.Now().UTC(),
		UserAgent:  ua,
		IP:         clientIP(r),
	}
}

// sessionPayload is the shape returned by /auth/login and /auth/session.
//
// has_password tells the dashboard whether password management applies to this
// account at all. It is false for identity-provider logins, which is the normal
// case on Pulse Cloud — those people sign in with Google or Telegram and have
// no Pulse password, so Settings must not offer to change one.
func sessionPayload(p *auth.Principal) map[string]any {
	perms := rbac.Permissions(p.Role)
	strs := make([]string, len(perms))
	for i, perm := range perms {
		strs[i] = string(perm)
	}
	return map[string]any{
		"email":        p.Email,
		"name":         p.Name,
		"avatar_url":   avatarPath(p.AvatarURL),
		"role":         string(p.Role),
		"permissions":  strs,
		"has_password": p.HasPassword,
	}
}

// issueSession creates a session and sets the session cookie. Shared by
// password login and OIDC callbacks. The cookie carries a random secret; the
// store keys on its hash.
func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, orgID, userID string) error {
	cookieValue, _, err := auth.GenerateToken("pss")
	if err != nil {
		return err
	}
	sess := newSession(r, orgID, userID, s.cfg.SessionTTL())
	sess.ID = auth.HashToken(cookieValue)
	if err := s.store.CreateSession(sess); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    cookieValue,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secureCookie(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  sess.ExpiresAt,
		MaxAge:   int(s.cfg.SessionTTL().Seconds()),
	})
	return nil
}

// secureCookie reports whether the session cookie may be limited to HTTPS. A
// self-hosted dashboard is often opened as http://<ip>:<port>, where browsers
// drop a Secure cookie: sign-in seems to work and every request after it is
// refused. So there it follows the connection the browser really used.
func (s *Server) secureCookie(r *http.Request) bool {
	if s.cfg.Env != "production" {
		return false
	}
	if !s.cfg.SelfHosted() || r.TLS != nil {
		return true
	}
	return strings.HasPrefix(r.Header.Get("Origin"), "https://") ||
		strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// clearSessionCookie expires the session cookie in the browser. Its attributes
// must match the ones issueSession set, or the browser keeps the old cookie.
func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
}

// decodeJSON reads a size-limited JSON body, rejecting unknown fields.
func decodeJSON(r *http.Request, v any, maxBytes int64) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBytes))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// limitInt clamps a value into [min,max].
func limitInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
