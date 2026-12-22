package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/sshx"
	"github.com/frix-me/pulse/api/internal/store"
)

// A console login is the key one-click setup made for a person, kept encrypted
// with their account so the console opens on every device they sign in on. It is
// theirs alone, and the API never hands the key back.

type consoleLoginView struct {
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	Username    string    `json:"username"`
	Fingerprint string    `json:"fingerprint"`
	CreatedAt   time.Time `json:"created_at"`
}

func viewConsoleLogin(a *model.ServerAccess) consoleLoginView {
	return consoleLoginView{a.Host, a.Port, a.User, a.Fingerprint, a.CreatedAt}
}

func (s *Server) handleConsoleLoginGet(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	out := struct {
		// Available is false when this deployment has no secret to encrypt with.
		Available bool              `json:"available"`
		Login     *consoleLoginView `json:"login"`
	}{Available: s.routines.unavailable() == nil}
	a, err := s.store.GetConsoleLogin(p.OrgID, r.PathValue("id"), p.UserID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not load the saved login")
		return
	}
	if err == nil && out.Available {
		v := viewConsoleLogin(a)
		out.Login = &v
	}
	JSON(w, http.StatusOK, out)
}

func (s *Server) handleConsoleLoginSave(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	if err := s.routines.unavailable(); err != nil {
		Fail(w, r, http.StatusConflict, CodeConfig, sentence(err))
		return
	}
	srv, err := s.store.GetServer(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "server not found")
		return
	}
	var req sshOpenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		Fail(w, r, http.StatusBadRequest, CodeValidation, "invalid request body")
		return
	}
	req.AuthMethod = "key"
	creds, problem := credentialsFrom(&req)
	if problem == "" && !strings.Contains(creds.PrivateKey, "PRIVATE KEY") {
		problem = "a private key is required"
	}
	if problem != "" {
		Fail(w, r, http.StatusBadRequest, CodeValidation, problem)
		return
	}
	a := &model.ServerAccess{
		OrgID: p.OrgID, ServerID: srv.ID, UserID: p.UserID, Host: creds.Host, Port: creds.Port, User: creds.User,
		Fingerprint: creds.KnownFingerprint, CreatedBy: actorName(p), CreatedAt: time.Now().UTC(),
	}
	a.Key, err = s.routines.box.Seal([]byte(creds.PrivateKey), ownerOf(a))
	if err == nil {
		err = s.store.SaveConsoleLogin(a)
	}
	if err != nil {
		s.logger.Error("ssh console: could not save login", "error", err)
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not save the key")
		return
	}
	s.audit.Record(p.OrgID, actorName(p), "ssh.login_save", "success", clientIP(r),
		map[string]any{"server": srv.ID, "host": a.Host, "port": a.Port, "username": a.User})
	JSON(w, http.StatusOK, viewConsoleLogin(a))
}

func (s *Server) handleConsoleLoginDelete(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	id := r.PathValue("id")
	if err := s.store.DeleteConsoleLogin(p.OrgID, id, p.UserID); err != nil && !errors.Is(err, store.ErrNotFound) {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not forget the key")
		return
	}
	s.audit.Record(p.OrgID, actorName(p), "ssh.login_forget", "success", clientIP(r), map[string]any{"server": id})
	JSON(w, http.StatusOK, map[string]string{"status": "forgotten"})
}

// sshCredentials reads a login from the request, or the saved one when the
// request asks for that. The saved key only ever goes to the host and user it
// was saved for, whatever else the request says.
func (s *Server) sshCredentials(p *auth.Principal, serverID string, req *sshOpenRequest) (sshx.Credentials, string) {
	if req.AuthMethod != "account" {
		return credentialsFrom(req)
	}
	if s.routines.boxErr != nil {
		return sshx.Credentials{}, sentence(s.routines.boxErr)
	}
	a, err := s.store.GetConsoleLogin(p.OrgID, serverID, p.UserID)
	if err != nil {
		return sshx.Credentials{}, "no key is saved for this server"
	}
	key, err := s.routines.box.Open(a.Key, ownerOf(a))
	if err != nil {
		return sshx.Credentials{}, "the saved key can no longer be read; set up SSH for this server again"
	}
	c := sshx.Credentials{Host: a.Host, Port: a.Port, User: a.User, PrivateKey: string(key), KnownFingerprint: a.Fingerprint}
	// The person may have accepted a new host key after a reinstall.
	if fp := strings.TrimSpace(req.KnownFingerprint); fp != "" {
		c.KnownFingerprint = fp
	}
	return c, ""
}

// pinConsoleLogin remembers the host key the last successful login saw.
func (s *Server) pinConsoleLogin(p *auth.Principal, serverID, fingerprint string) {
	a, err := s.store.GetConsoleLogin(p.OrgID, serverID, p.UserID)
	if err != nil || fingerprint == "" || a.Fingerprint == fingerprint {
		return
	}
	a.Fingerprint = fingerprint
	_ = s.store.SaveConsoleLogin(a)
}
