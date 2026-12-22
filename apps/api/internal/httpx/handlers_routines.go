package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/secretbox"
	"github.com/frix-me/pulse/api/internal/sshx"
	"github.com/frix-me/pulse/api/internal/store"
)

type routineAccessView struct {
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	Username    string    `json:"username"`
	Fingerprint string    `json:"fingerprint"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

type routinesView struct {
	Available bool               `json:"available"`
	Reason    string             `json:"reason,omitempty"`
	Access    *routineAccessView `json:"access"`
	Routines  []model.Routine    `json:"routines"`
	Runs      []model.RoutineRun `json:"runs"` // newest first, without output
}

const recentRuns = 30

func (s *Server) handleRoutines(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	srv, err := s.store.GetServer(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "server not found")
		return
	}
	v := routinesView{Available: true, Routines: []model.Routine{}, Runs: []model.RoutineRun{}}
	if err := s.routines.unavailable(); err != nil {
		v.Available = false
		v.Reason = sentence(err)
		if errors.Is(err, secretbox.ErrNoSecret) {
			v.Reason = "Pulse has no secret to encrypt server keys with. Set PULSE_SESSION_SECRET to a random value of at least 32 characters on the API, then restart it."
		}
	}
	if a, err := s.store.GetServerAccess(p.OrgID, srv.ID); err == nil {
		v.Access = &routineAccessView{a.Host, a.Port, a.User, a.Fingerprint, a.CreatedBy, a.CreatedAt}
	}
	routines, err := s.store.ListRoutines(p.OrgID, srv.ID)
	if err == nil {
		v.Routines = append(v.Routines, routines...)
		var runs []model.RoutineRun
		runs, err = s.store.ListRuns(p.OrgID, srv.ID, recentRuns)
		v.Runs = append(v.Runs, runs...)
	}
	if err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not load routines")
		return
	}
	JSON(w, http.StatusOK, v)
}

type routineRequest struct {
	Name           string              `json:"name"`
	Dir            string              `json:"dir"`
	Steps          []model.RoutineStep `json:"steps"`
	Telegram       bool                `json:"telegram"`
	TimeoutMinutes int                 `json:"timeout_minutes"`
}

// readRoutine validates a request body. It returns a description of the problem
// when the body is unusable.
func readRoutine(r *http.Request) (*routineRequest, string) {
	var q routineRequest
	if err := decodeJSON(r, &q, 128<<10); err != nil {
		return nil, "invalid request body"
	}
	q.Name, q.Dir = strings.TrimSpace(q.Name), strings.TrimSpace(q.Dir)
	unprintable := func(s string) bool { return strings.ContainsAny(s, "\x00\r\n") }
	switch {
	case q.Name == "" || utf8.RuneCountInString(q.Name) > 60 || unprintable(q.Name):
		return nil, "give the routine a name of up to 60 characters"
	case len(q.Dir) > 400 || unprintable(q.Dir):
		return nil, "the folder is not a valid path"
	case strings.HasPrefix(q.Dir, "~") && q.Dir != "~" && !strings.HasPrefix(q.Dir, "~/"):
		return nil, "write the folder as a full path, or relative to the home folder"
	case len(q.Steps) == 0 || len(q.Steps) > 12:
		return nil, "a routine has between 1 and 12 steps"
	}
	if q.TimeoutMinutes == 0 {
		q.TimeoutMinutes = 20
	}
	if q.TimeoutMinutes < 1 || q.TimeoutMinutes > 120 {
		return nil, "the time limit must be between 1 and 120 minutes"
	}
	for i := range q.Steps {
		st := &q.Steps[i]
		st.Run = strings.TrimSpace(strings.ReplaceAll(st.Run, "\r\n", "\n"))
		st.Name = strings.TrimSpace(st.Name)
		if st.Run == "" || len(st.Run) > 4000 || strings.Contains(st.Run, "\x00") {
			return nil, "every step needs a command of up to 4000 characters"
		}
		if utf8.RuneCountInString(st.Name) > 60 || unprintable(st.Name) {
			return nil, "step names can have up to 60 characters"
		}
		if st.Name == "" {
			line, _, _ := strings.Cut(st.Run, "\n")
			if runes := []rune(line); len(runes) > 60 {
				line = string(runes[:59]) + "…"
			}
			st.Name = line
		}
	}
	return &q, ""
}

func (q *routineRequest) apply(rt *model.Routine) {
	rt.Name, rt.Dir, rt.Steps, rt.Telegram, rt.TimeoutMinutes = q.Name, q.Dir, q.Steps, q.Telegram, q.TimeoutMinutes
	rt.UpdatedAt = time.Now().UTC()
}

func (s *Server) handleRoutineCreate(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	srv, err := s.store.GetServer(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "server not found")
		return
	}
	q, problem := readRoutine(r)
	if problem != "" {
		Fail(w, r, http.StatusBadRequest, CodeValidation, problem)
		return
	}
	if have, err := s.store.ListRoutines(p.OrgID, srv.ID); err == nil && len(have) >= 50 {
		Fail(w, r, http.StatusBadRequest, CodeValidation, "a server can have up to 50 routines")
		return
	}
	rt := &model.Routine{ID: auth.NewID("rtn"), OrgID: p.OrgID, ServerID: srv.ID, CreatedBy: p.Email, CreatedAt: time.Now().UTC()}
	q.apply(rt)
	s.saveRoutine(w, r, rt, "routine.create", http.StatusCreated)
}

func (s *Server) handleRoutineUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	rt, err := s.store.GetRoutine(p.OrgID, r.PathValue("rid"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "routine not found")
		return
	}
	q, problem := readRoutine(r)
	if problem != "" {
		Fail(w, r, http.StatusBadRequest, CodeValidation, problem)
		return
	}
	q.apply(rt)
	s.saveRoutine(w, r, rt, "routine.update", http.StatusOK)
}

func (s *Server) saveRoutine(w http.ResponseWriter, r *http.Request, rt *model.Routine, action string, status int) {
	if err := s.store.SaveRoutine(rt); err != nil {
		s.logger.Error("routines: could not save", "error", err)
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not save the routine")
		return
	}
	p := s.principal(r)
	// Not the commands themselves: people put tokens in them.
	s.audit.Record(p.OrgID, p.Email, action, "success", clientIP(r), map[string]any{
		"routine": rt.Name, "id": rt.ID, "server": rt.ServerID, "dir": rt.Dir, "steps": len(rt.Steps), "telegram": rt.Telegram,
	})
	JSON(w, status, rt)
}

func (s *Server) handleRoutineDelete(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	rt, err := s.store.GetRoutine(p.OrgID, r.PathValue("rid"))
	if err == nil {
		err = s.store.DeleteRoutine(p.OrgID, rt.ID)
	}
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "routine not found")
		return
	}
	s.audit.Record(p.OrgID, p.Email, "routine.delete", "success", clientIP(r), map[string]any{
		"routine": rt.Name, "id": rt.ID, "server": rt.ServerID,
	})
	JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleRoutineRun(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	rt, err := s.store.GetRoutine(p.OrgID, r.PathValue("rid"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "routine not found")
		return
	}
	run, err := s.routines.start(rt, runRequest{Source: "dashboard", Actor: actorName(p), UserID: p.UserID, IP: clientIP(r)})
	switch {
	case errors.Is(err, errRunBusy):
		Fail(w, r, http.StatusConflict, "ROUTINE_BUSY", sentence(err))
	case errors.Is(err, errNoAccess), errors.Is(err, secretbox.ErrOpen):
		Fail(w, r, http.StatusConflict, "ROUTINE_NO_ACCESS", sentence(err))
	case err != nil:
		s.logger.Error("routines: could not start", "error", err)
		Fail(w, r, http.StatusConflict, CodeConfig, sentence(err))
	default:
		JSON(w, http.StatusCreated, run)
	}
}

func actorName(p *auth.Principal) string {
	if p.Email != "" {
		return p.Email
	}
	return p.Name
}

// runStepView is a step as the live view reads it. Output starts at byte From
// of everything the step printed, and To is where to continue from.
type runStepView struct {
	model.RunStep
	Output *string `json:"output,omitempty"`
	From   int64   `json:"from"`
	To     int64   `json:"to"`
}

type runView struct {
	model.RoutineRun
	Steps []runStepView `json:"steps"`
}

// handleRunGet returns a run. With ?step=N&offset=B it leaves out the output
// the caller already has: all of the steps before N, and N's first B bytes.
func (s *Server) handleRunGet(w http.ResponseWriter, r *http.Request) {
	run, err := s.routines.get(s.principal(r).OrgID, r.PathValue("run"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "run not found")
		return
	}
	step, _ := strconv.Atoi(r.URL.Query().Get("step"))
	offset, _ := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	v := runView{RoutineRun: *run, Steps: make([]runStepView, len(run.Steps))}
	for i, st := range run.Steps {
		out, from, to := st.Output, st.Dropped, st.Dropped+int64(len(st.Output))
		sv := runStepView{RunStep: st, From: from, To: to}
		sv.RunStep.Output = ""
		if i >= step {
			if i == step && offset > from && offset <= to && (offset == to || utf8.RuneStart(out[offset-from])) {
				out, sv.From = out[offset-from:], offset
			}
			sv.Output = &out
		}
		v.Steps[i] = sv
	}
	JSON(w, http.StatusOK, v)
}

func (s *Server) handleRunStop(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	if run, err := s.routines.get(p.OrgID, r.PathValue("run")); err == nil && isUpdateRun(run) {
		Fail(w, r, http.StatusConflict, CodeValidation, "an update cannot be stopped halfway; it undoes itself if it fails")
		return
	}
	if !s.routines.requestStop(p.OrgID, r.PathValue("run")) {
		Fail(w, r, http.StatusConflict, CodeValidation, "this run is already over")
		return
	}
	s.audit.Record(p.OrgID, p.Email, "routine.stop", "success", clientIP(r), map[string]any{"run": r.PathValue("run")})
	JSON(w, http.StatusOK, map[string]string{"status": "stopping"})
}

// --- access ---

// handleRoutineConnect signs in once with what the operator typed, installs a
// key of Pulse's own and keeps that key, encrypted. The login that was typed is
// not kept.
func (s *Server) handleRoutineConnect(w http.ResponseWriter, r *http.Request) {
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
	creds, problem := s.sshCredentials(p, srv.ID, &req)
	if problem != "" {
		Fail(w, r, http.StatusBadRequest, CodeValidation, problem)
		return
	}
	if s.routines.busy(p.OrgID, srv.ID) {
		Fail(w, r, http.StatusConflict, "ROUTINE_BUSY", "wait for the routine that is running on this server")
		return
	}
	about := map[string]any{"server": srv.ID, "host": creds.Host, "port": creds.Port, "username": creds.User}
	old, oldErr := s.routines.credentials(p.OrgID, srv.ID)

	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	result, err := s.ssh.Setup(ctx, creds, sshx.RoutineKey, srv.Hostname)
	creds.Password, creds.PrivateKey, creds.Passphrase = "", "", ""
	if err == nil && !result.Verified {
		err = errors.New("the key was installed, but the server refused a login with it. " + strings.Join(result.Warnings, " "))
	}
	if err != nil {
		about["error"] = err.Error()
		s.audit.Record(p.OrgID, p.Email, "routine.connect", "failure", clientIP(r), about)
		status, code := sshFailure(err)
		Fail(w, r, status, code, sshUserMessage(err))
		return
	}
	key, err := s.routines.box.Seal([]byte(result.PrivateKey), accessOwner(p.OrgID, srv.ID))
	if err == nil {
		err = s.store.SaveServerAccess(&model.ServerAccess{
			OrgID: p.OrgID, ServerID: srv.ID, Host: creds.Host, Port: creds.Port, User: creds.User,
			Fingerprint: result.Fingerprint, Key: key, CreatedBy: actorName(p), CreatedAt: time.Now().UTC(),
		})
	}
	if err != nil {
		s.logger.Error("routines: could not save access", "error", err)
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not save the key")
		return
	}
	// Moving to another login leaves no key behind on the old one. On the same
	// login, installing the new key already replaced it.
	if oldErr == nil && (old.Host != creds.Host || old.User != creds.User || old.Port != creds.Port) {
		go func() { _ = s.routines.removeKey(old) }()
	}
	about["public_key"] = result.PublicKey
	s.audit.Record(p.OrgID, p.Email, "routine.connect", "success", clientIP(r), about)
	JSON(w, http.StatusOK, map[string]any{"steps": result.Steps})
}

// handleRoutineFolders lists the projects found on the server, to pick from
// instead of typing a path.
func (s *Server) handleRoutineFolders(w http.ResponseWriter, r *http.Request) {
	creds, err := s.routines.credentials(s.principal(r).OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusConflict, "ROUTINE_NO_ACCESS", sentence(err))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), runExecTimeout)
	defer cancel()
	sh, err := s.routines.dial(ctx, creds)
	if err != nil {
		Fail(w, r, http.StatusBadGateway, "ROUTINE_UNREACHABLE", routineDialMessage(err))
		return
	}
	defer sh.Close()
	out, _, err := sh.Exec(ctx, foldersScript)
	if err != nil {
		Fail(w, r, http.StatusBadGateway, "ROUTINE_UNREACHABLE", "could not list the folders")
		return
	}
	JSON(w, http.StatusOK, map[string]any{"data": parseFolders(out)})
}

// handleRoutineDisconnect forgets the key and, when the server answers, takes
// it off the server as well.
func (s *Server) handleRoutineDisconnect(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	id := r.PathValue("id")
	if s.routines.busy(p.OrgID, id) {
		Fail(w, r, http.StatusConflict, "ROUTINE_BUSY", "wait for the routine that is running on this server")
		return
	}
	creds, credErr := s.routines.credentials(p.OrgID, id)
	if err := s.store.DeleteServerAccess(p.OrgID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			Fail(w, r, http.StatusNotFound, CodeNotFound, sentence(errNoAccess))
			return
		}
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not remove the key")
		return
	}
	removed := credErr == nil && s.routines.removeKey(creds) == nil
	s.audit.Record(p.OrgID, p.Email, "routine.disconnect", "success", clientIP(r), map[string]any{"server": id, "key_removed": removed})
	JSON(w, http.StatusOK, map[string]bool{"key_removed": removed})
}

// --- the operator's own Telegram account ---

type operatorView struct {
	Configured  bool       `json:"configured"`
	BotUsername string     `json:"bot_username,omitempty"`
	Name        string     `json:"name,omitempty"` // the linked Telegram account
	LinkedAt    *time.Time `json:"linked_at,omitempty"`
	InviteURL   string     `json:"invite_url,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

func (s *Server) operatorView(r *http.Request) operatorView {
	p := s.principal(r)
	v := operatorView{Configured: s.telegram.client != nil}
	if !v.Configured {
		return v
	}
	if bot, err := s.telegram.identity(r.Context()); err == nil {
		v.BotUsername = bot.Username
	}
	if o, err := s.store.GetTelegramOperator(p.OrgID, p.UserID); err == nil {
		v.Name, v.LinkedAt = o.Name, &o.CreatedAt
	}
	return v
}

func (s *Server) handleOperatorGet(w http.ResponseWriter, r *http.Request) {
	JSON(w, http.StatusOK, s.operatorView(r))
}

func (s *Server) handleOperatorInvite(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	v := s.operatorView(r)
	if v.BotUsername == "" {
		Fail(w, r, http.StatusConflict, CodeConfig, "the Telegram bot is not set up or not reachable")
		return
	}
	inv, err := s.telegram.invite(p.OrgID, p.UserID, actorName(p))
	if err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not create a code")
		return
	}
	v.InviteURL = "https://t.me/" + url.PathEscape(v.BotUsername) + "?start=" + inv.Code
	v.ExpiresAt = &inv.Expires
	JSON(w, http.StatusCreated, v)
}

func (s *Server) handleOperatorDelete(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	if err := s.store.DeleteTelegramOperator(p.OrgID, p.UserID); err != nil && !errors.Is(err, store.ErrNotFound) {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not unlink")
		return
	}
	s.audit.Record(p.OrgID, p.Email, "telegram.operator.unlink", "success", clientIP(r), nil)
	JSON(w, http.StatusOK, s.operatorView(r))
}
