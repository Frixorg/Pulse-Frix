package httpx

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/ssrf"
)

const maxAvatarBytes = 2 << 20

// avatarPath is the photo's address for this account, or "" when the identity
// provider supplied none. The suffix changes with the photo so browsers can
// cache it.
func avatarPath(avatarURL string) string {
	if avatarURL == "" {
		return ""
	}
	return "/api/v1/account/avatar?v=" + auth.HashToken(avatarURL)[:12]
}

var imageClient = ssrf.SafeClient(10 * time.Second)

// fetchAvatar downloads a provider's profile photo, over https only.
func fetchAvatar(ctx context.Context, rawURL string) ([]byte, string, error) {
	u, err := ssrf.Validate(rawURL)
	if err != nil {
		return nil, "", err
	}
	if u.Scheme != "https" {
		return nil, "", errors.New("avatar is not served over https")
	}
	return fetchImage(ctx, u.String(), maxAvatarBytes)
}

// fetchImage downloads a small raster image through the SSRF guard. The type is
// sniffed from the bytes, so an SVG or HTML payload is never relayed.
func fetchImage(ctx context.Context, rawURL string, maxBytes int64) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := imageClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", errors.New("image: status " + resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(body)) > maxBytes {
		return nil, "", errors.New("image is too large")
	}
	ct := http.DetectContentType(body)
	switch ct {
	case "image/jpeg", "image/png", "image/webp", "image/gif", "image/x-icon":
		return body, ct, nil
	}
	return nil, "", errors.New("not an image")
}

// handleAvatar serves the caller's own profile photo. Relaying it keeps the
// dashboard's strict image policy intact and does not reveal the viewer's
// address to the provider on every page load.
func (s *Server) handleAvatar(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	if p.AvatarURL == "" {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "this account has no profile photo")
		return
	}
	body, ct, err := s.fetchAvatar(r.Context(), p.AvatarURL)
	if err != nil {
		s.logger.Warn("could not fetch avatar", "error", err)
		Fail(w, r, http.StatusBadGateway, CodeInternal, "could not load the profile photo")
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(body)
}

type profileView struct {
	Name       string           `json:"name"`
	Email      string           `json:"email"`
	CreatedAt  time.Time        `json:"created_at"`
	Identities []model.Identity `json:"identities"`
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	u, err := s.store.GetUser(p.OrgID, p.UserID)
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "account not found")
		return
	}
	ids, err := s.store.ListIdentities(p.OrgID, p.UserID)
	if err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not load sign-in methods")
		return
	}
	if ids == nil {
		ids = []model.Identity{}
	}
	JSON(w, http.StatusOK, profileView{Name: u.Name, Email: u.Email, CreatedAt: u.CreatedAt, Identities: ids})
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req, 2048); err != nil {
		Fail(w, r, http.StatusBadRequest, CodeValidation, "invalid request body")
		return
	}
	name := strings.Join(strings.Fields(req.Name), " ")
	if n := utf8.RuneCountInString(name); n == 0 || n > 60 {
		Fail(w, r, http.StatusBadRequest, CodeValidation, "the name must be between 1 and 60 characters")
		return
	}
	if err := s.store.UpdateUserName(p.OrgID, p.UserID, name); err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not update the name")
		return
	}
	p.Name = name
	JSON(w, http.StatusOK, sessionPayload(p))
}

// --- sessions ---

type sessionView struct {
	ID        string     `json:"id"`
	Current   bool       `json:"current"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
	ExpiresAt time.Time  `json:"expires_at"`
	UserAgent string     `json:"user_agent"`
	IP        string     `json:"ip"`
}

// publicSessionID shortens the stored key (a hash of the cookie, not the cookie)
// to something that names a session without reproducing the key.
func publicSessionID(id string) string { return id[:min(16, len(id))] }

func currentSessionID(r *http.Request) string {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return ""
	}
	return auth.HashToken(c.Value)
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	list, err := s.store.ListSessionsForUser(p.OrgID, p.UserID)
	if err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not list sessions")
		return
	}
	cur := currentSessionID(r)
	out := make([]sessionView, 0, len(list))
	for _, sess := range list {
		v := sessionView{
			ID: publicSessionID(sess.ID), Current: sess.ID == cur,
			ExpiresAt: sess.ExpiresAt, UserAgent: sess.UserAgent, IP: sess.IP,
		}
		if !sess.CreatedAt.IsZero() {
			created := sess.CreatedAt
			v.CreatedAt = &created
		}
		out = append(out, v)
	}
	JSON(w, http.StatusOK, Page{Data: out})
}

// handleRevokeSessions signs out one of the caller's other sessions, or all of
// them when the id is "others". The current one is ended by logging out.
func (s *Server) handleRevokeSessions(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	id, cur := r.PathValue("id"), currentSessionID(r)
	list, err := s.store.ListSessionsForUser(p.OrgID, p.UserID)
	if err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not list sessions")
		return
	}
	revoked := 0
	for _, sess := range list {
		if sess.ID == cur || (id != "others" && publicSessionID(sess.ID) != id) {
			continue
		}
		if err := s.store.DeleteSession(sess.ID); err != nil {
			Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not sign that session out")
			return
		}
		revoked++
	}
	if revoked == 0 && id != "others" {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "session not found")
		return
	}
	s.audit.Record(p.OrgID, p.Email, "account.sessions_revoke", "success", clientIP(r), map[string]any{"count": revoked})
	JSON(w, http.StatusOK, map[string]int{"revoked": revoked})
}
