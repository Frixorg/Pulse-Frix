package httpx

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/frix-me/pulse/api/internal/auth"
	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/rbac"
	"github.com/frix-me/pulse/api/internal/secretbox"
	"github.com/frix-me/pulse/api/internal/sshx"
	"github.com/frix-me/pulse/api/internal/store"
)

const (
	maxActiveRuns   = 32
	runReconnectFor = 5 * time.Minute // a server may reboot, or its network drop
	runExecTimeout  = 30 * time.Second
)

var (
	errRunBusy  = errors.New("this routine is already running")
	errNoAccess = errors.New("this server is not set up for routines yet")
)

// routineRunner executes routines and keeps the live state of each run.
type routineRunner struct {
	s      *Server
	box    *secretbox.Box
	boxErr error
	// Replaced in tests.
	dial func(ctx context.Context, c sshx.Credentials) (sshx.Shell, error)
	poll time.Duration

	ctx    context.Context
	cancel context.CancelFunc

	mu   sync.Mutex
	live map[string]*liveRun // by run id
}

type liveRun struct {
	mu   sync.Mutex
	run  model.RoutineRun
	stop bool // someone asked for it to stop
	// resumed marks a run that a previous API process started.
	resumed bool
	wake    chan struct{}
}

func newRoutineRunner(s *Server) *routineRunner {
	r := &routineRunner{s: s, dial: sshx.Connect, poll: time.Second, live: map[string]*liveRun{}}
	r.box, r.boxErr = secretbox.New(s.cfg.SessionSecret, "pulse-server-access-v1")
	r.ctx, r.cancel = context.WithCancel(context.Background())
	return r
}

// unavailable says why routines cannot be used on this deployment, or nil.
func (r *routineRunner) unavailable() error {
	if err := r.s.ssh.Unavailable(); err != nil {
		return err
	}
	return r.boxErr
}

func accessOwner(orgID, serverID string) string { return orgID + "/" + serverID }

// ownerOf binds a stored key to the row it belongs to.
func ownerOf(a *model.ServerAccess) string {
	owner := accessOwner(a.OrgID, a.ServerID)
	if a.UserID != "" {
		owner += "/" + a.UserID
	}
	return owner
}

// reseal re-encrypts a stored key when its server moves to another account. A
// key that cannot be opened was already useless and stays as it is.
func (r *routineRunner) reseal(old, now *model.ServerAccess) {
	if r.boxErr != nil {
		return
	}
	plain, err := r.box.Open(old.Key, ownerOf(old))
	if err != nil {
		return
	}
	if key, err := r.box.Seal(plain, ownerOf(now)); err == nil {
		now.Key = key
	}
}

func (r *routineRunner) credentials(orgID, serverID string) (sshx.Credentials, error) {
	a, err := r.s.store.GetServerAccess(orgID, serverID)
	if errors.Is(err, store.ErrNotFound) {
		return sshx.Credentials{}, errNoAccess
	}
	if err != nil {
		return sshx.Credentials{}, err
	}
	if r.boxErr != nil {
		return sshx.Credentials{}, r.boxErr
	}
	key, err := r.box.Open(a.Key, accessOwner(orgID, serverID))
	if err != nil {
		return sshx.Credentials{}, err
	}
	return sshx.Credentials{Host: a.Host, Port: a.Port, User: a.User, PrivateKey: string(key), KnownFingerprint: a.Fingerprint}, nil
}

type runRequest struct {
	Source string
	Actor  string
	UserID string
	ChatID int64 // set when the bot shows the progress
	MsgID  int64
	IP     string
}

// start begins a run and returns at once. One routine never runs twice at the
// same time: two deploys of one app would trip over each other.
func (r *routineRunner) start(rt *model.Routine, req runRequest) (*model.RoutineRun, error) {
	if err := r.unavailable(); err != nil {
		return nil, err
	}
	if _, err := r.credentials(rt.OrgID, rt.ServerID); err != nil {
		return nil, err
	}
	run := model.RoutineRun{
		ID: auth.NewID("run"), OrgID: rt.OrgID, ServerID: rt.ServerID, RoutineID: rt.ID, Name: rt.Name, Dir: rt.Dir,
		Status: model.RunRunning, Source: req.Source, Actor: req.Actor, UserID: req.UserID,
		StartedAt: time.Now().UTC(), TimeoutMinutes: rt.TimeoutMinutes, ChatID: req.ChatID, MessageID: req.MsgID,
	}
	for _, s := range rt.Steps {
		run.Steps = append(run.Steps, model.RunStep{Name: s.Name, Run: s.Run, Status: model.RunPending})
	}

	r.mu.Lock()
	for _, l := range r.live {
		if l.routine() == rt.ID {
			r.mu.Unlock()
			return nil, errRunBusy
		}
	}
	if len(r.live) >= maxActiveRuns {
		r.mu.Unlock()
		return nil, errors.New("too many routines are running; try again in a moment")
	}
	l := &liveRun{run: run, wake: make(chan struct{}, 1)}
	r.live[run.ID] = l
	r.mu.Unlock()

	if err := r.s.store.SaveRun(&run); err != nil {
		r.forget(run.ID)
		return nil, err
	}
	r.s.audit.Record(rt.OrgID, req.Actor, "routine.run", "success", req.IP, map[string]any{
		"routine": rt.Name, "run": run.ID, "server": rt.ServerID, "source": req.Source,
	})
	go r.execute(l)
	return &run, nil
}

func (l *liveRun) routine() string { return l.run.RoutineID } // never changes

func (r *routineRunner) forget(id string) {
	r.mu.Lock()
	delete(r.live, id)
	r.mu.Unlock()
}

// resume picks up the runs a previous API process was following.
func (r *routineRunner) resume() {
	runs, err := r.s.store.ListActiveRuns()
	if err != nil {
		r.s.logger.Warn("routines: could not list unfinished runs", "error", err)
		return
	}
	for i := range runs {
		l := &liveRun{run: runs[i], resumed: true, wake: make(chan struct{}, 1)}
		r.mu.Lock()
		_, dup := r.live[runs[i].ID]
		if !dup {
			r.live[runs[i].ID] = l
		}
		r.mu.Unlock()
		if !dup {
			go r.execute(l)
		}
	}
}

// get returns a run as it is now, live or finished.
func (r *routineRunner) get(orgID, id string) (*model.RoutineRun, error) {
	r.mu.Lock()
	l := r.live[id]
	r.mu.Unlock()
	if l != nil && l.run.OrgID == orgID {
		return l.snapshot(), nil
	}
	return r.s.store.GetRun(orgID, id)
}

func (l *liveRun) snapshot() *model.RoutineRun {
	l.mu.Lock()
	defer l.mu.Unlock()
	cp := l.run
	cp.Steps = append([]model.RunStep(nil), l.run.Steps...)
	return &cp
}

// requestStop asks a run to end. It reports whether there was one to stop.
func (r *routineRunner) requestStop(orgID, id string) bool {
	r.mu.Lock()
	l := r.live[id]
	r.mu.Unlock()
	if l == nil || l.run.OrgID != orgID {
		return false
	}
	l.mu.Lock()
	l.stop = true
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
	return true
}

func (l *liveRun) stopping() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stop
}

func (l *liveRun) change(fn func(*model.RoutineRun)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fn(&l.run)
}

func (r *routineRunner) save(l *liveRun) {
	if err := r.s.store.SaveRun(l.snapshot()); err != nil {
		r.s.logger.Error("routines: could not save run", "error", err, "run", l.run.ID)
	}
}

func (r *routineRunner) execute(l *liveRun) {
	// Progress in Telegram follows from the side: a slow Telegram must not slow
	// a deploy down.
	watched := make(chan struct{})
	over := make(chan struct{})
	go func() {
		defer close(watched)
		r.s.telegram.followRun(r.ctx, l, over)
	}()

	status, reason := r.follow(l)
	if r.ctx.Err() != nil && status == "" {
		close(over)
		return // the API is shutting down; the next one resumes this run
	}
	now := time.Now().UTC()
	l.change(func(run *model.RoutineRun) {
		run.Status, run.Error, run.FinishedAt = status, reason, &now
		for i := range run.Steps {
			switch st := &run.Steps[i]; st.Status {
			case model.RunRunning:
				st.Status, st.FinishedAt = status, &now
			case model.RunPending:
				st.Status = model.RunSkipped
			}
		}
	})
	r.save(l)
	r.forget(l.run.ID)
	close(over)
	r.s.audit.Record(l.run.OrgID, l.run.Actor, "routine.finish", string(status), "", map[string]any{
		"routine": l.run.Name, "run": l.run.ID, "server": l.run.ServerID,
	})
	select {
	case <-watched:
	case <-time.After(time.Minute):
	}
}

// follow drives a run to its end and says how it ended. An empty status means
// the API itself is stopping.
func (r *routineRunner) follow(l *liveRun) (status model.RunStatus, reason string) {
	run := l.snapshot()
	deadline := run.StartedAt.Add(time.Duration(run.TimeoutMinutes) * time.Minute)
	if l.resumed && !run.Launched {
		return model.RunFailed, "Pulse was restarted before the routine could start. Nothing ran."
	}
	creds, err := r.credentials(run.OrgID, run.ServerID)
	if err != nil {
		return model.RunFailed, sentence(err)
	}

	var sh sshx.Shell
	defer func() {
		if sh != nil {
			_ = sh.Close()
		}
	}()
	var downSince time.Time
	// exec runs one script, reconnecting as long as that makes sense.
	exec := func(script string) ([]byte, int, error) {
		for {
			ctx, cancel := context.WithTimeout(r.ctx, runExecTimeout)
			var out []byte
			var code int
			var err error
			if sh == nil {
				sh, err = r.dial(ctx, creds)
			}
			if err == nil {
				out, code, err = sh.Exec(ctx, script)
			}
			cancel()
			if err == nil {
				downSince = time.Time{}
				return out, code, nil
			}
			if sh != nil {
				_ = sh.Close()
				sh = nil
			}
			if r.ctx.Err() != nil {
				return nil, 0, r.ctx.Err()
			}
			if downSince.IsZero() {
				downSince = time.Now()
			}
			// Before anything was started there is nothing to wait for, and a
			// refused key will not start being accepted.
			launched := l.snapshot().Launched
			if !launched || errors.Is(err, sshx.ErrAuth) || errors.Is(err, sshx.ErrHostKeyMismatch) || time.Since(downSince) > runReconnectFor {
				return nil, 0, err
			}
			select {
			case <-r.ctx.Done():
				return nil, 0, r.ctx.Err()
			case <-time.After(3 * r.poll):
			}
		}
	}

	step, wasLaunched := 0, run.Launched
	if !run.Launched {
		// Sign in first: a failure up to here means nothing ran.
		if _, _, err := exec("true\n"); err != nil {
			if r.ctx.Err() != nil {
				return "", ""
			}
			return model.RunFailed, routineDialMessage(err)
		}
		if l.stopping() {
			return model.RunStopped, "Stopped before anything ran."
		}
		now := time.Now().UTC()
		l.change(func(run *model.RoutineRun) {
			run.Launched = true
			run.Steps[0].Status, run.Steps[0].StartedAt = model.RunRunning, &now
		})
		r.save(l)
		// The script does nothing if this run was already started, so exec may
		// safely repeat it.
		if _, code, err := exec(launchScript(run)); err != nil {
			if r.ctx.Err() != nil {
				return "", ""
			}
			return model.RunLost, "The connection dropped while starting. Check the server before running it again."
		} else if code != 0 {
			return model.RunFailed, "Pulse could not write its files to ~/.pulse on the server. Is the disk full or the home folder read-only?"
		}
	} else {
		for step < len(run.Steps) && run.Steps[step].Status == model.RunSuccess {
			step++
		}
	}

	stopped := false
	timedOut := false
	for ; step < len(run.Steps); step++ {
		var offset int64
		var clean outputCleaner
		l.change(func(run *model.RoutineRun) {
			st := &run.Steps[step]
			if st.StartedAt == nil {
				now := time.Now().UTC()
				st.StartedAt = &now
			}
			// Read again from the start after a restart of the API.
			st.Status, st.Output, st.Dropped = model.RunRunning, "", 0
		})
		for {
			if !stopped && (l.stopping() || time.Now().After(deadline)) {
				stopped, timedOut = true, !l.stopping()
				if _, _, err := exec(stopScript(run.ID)); err != nil {
					if r.ctx.Err() != nil {
						return "", ""
					}
					return model.RunLost, "Pulse lost the connection while stopping it. It may still be running on the server."
				}
			}
			out, _, err := exec(pollScript(run.ID, step, offset))
			if err != nil {
				if r.ctx.Err() != nil {
					return "", ""
				}
				return model.RunLost, "Pulse lost the connection to the server. The routine may still be running there."
			}
			st, ok := parsePoll(out)
			if !ok {
				return model.RunLost, "The server gave an answer Pulse does not understand."
			}
			if st.Gone {
				if wasLaunched && offset == 0 && step == 0 {
					return model.RunFailed, "Pulse was restarted before the routine could start. Nothing ran."
				}
				return model.RunLost, "The run's files disappeared from the server, so its result is unknown."
			}
			offset += int64(len(st.Out))
			more := len(st.Out) == pollChunk
			ended := !more && (st.Exit != nil || st.Dead)
			if text := clean.feed(st.Out, ended); text != "" {
				l.change(func(run *model.RoutineRun) { appendOutput(&run.Steps[step], text) })
			}
			if ended {
				if st.Exit != nil && *st.Exit == 0 {
					break
				}
				r.finishStep(l, step, st.Exit)
				_, _, _ = exec(cleanScript(run.ID))
				switch {
				case timedOut:
					return model.RunFailed, fmt.Sprintf("Stopped after %d minutes, its time limit.", run.TimeoutMinutes)
				case stopped:
					return model.RunStopped, "Stopped by hand. This step may be half done."
				case st.Dead:
					return model.RunFailed, "It ended without a result. The server may have restarted, or something killed it."
				default:
					return model.RunFailed, exitMessage(l.snapshot().Steps[step], *st.Exit)
				}
			}
			if more {
				continue
			}
			select {
			case <-r.ctx.Done():
				return "", ""
			case <-l.wake:
			case <-time.After(r.poll):
			}
		}
		zero := 0
		r.finishStep(l, step, &zero)
	}
	_, _, _ = exec(cleanScript(run.ID))
	return model.RunSuccess, ""
}

// exitMessage names the last line a failed step printed. A script under `set -e`
// can stop without an error of its own, which looks as if Pulse cut it off.
func exitMessage(st model.RunStep, code int) string {
	// A tool's own words beat the last line, which is often just progress.
	lines := strings.Split(outputTail(st.Output, 12, 200), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if low := strings.ToLower(line); !strings.HasPrefix(low, "error:") && !strings.HasPrefix(low, "fatal:") {
			continue
		}
		if strings.HasSuffix(line, ":") && i+1 < len(lines) {
			line += " " + strings.TrimSpace(lines[i+1])
		}
		return fmt.Sprintf("“%s” failed (exit code %d). %s", st.Name, code, line)
	}
	msg := fmt.Sprintf("“%s” ended itself with exit code %d", st.Name, code)
	if last := outputTail(st.Output, 1, 120); last != "" {
		return msg + ", right after printing: " + last
	}
	return msg + " and printed nothing."
}

func (r *routineRunner) finishStep(l *liveRun, step int, exit *int) {
	now := time.Now().UTC()
	l.change(func(run *model.RoutineRun) {
		st := &run.Steps[step]
		st.ExitCode, st.FinishedAt = exit, &now
		if exit != nil && *exit == 0 {
			st.Status = model.RunSuccess
			if step+1 < len(run.Steps) {
				run.Steps[step+1].Status, run.Steps[step+1].StartedAt = model.RunRunning, &now
			}
		}
	})
	r.save(l)
}

// mayRun reports whether a user holds the permission routines need, right now.
func (s *Server) mayRun(orgID, userID string) bool {
	m, err := s.store.GetMembership(orgID, userID)
	return err == nil && rbac.Can(m.Role, rbac.SSHExec)
}

func sentence(err error) string {
	msg := err.Error()
	if msg == "" {
		return msg
	}
	return strings.ToUpper(msg[:1]) + msg[1:] + "."
}

// routineDialMessage is sshUserMessage for a login nobody typed.
func routineDialMessage(err error) string {
	switch {
	case errors.Is(err, sshx.ErrAuth):
		return "The server no longer accepts Pulse's key. Connect it for routines again."
	case errors.Is(err, sshx.ErrHostKeyMismatch):
		return "This server's identity changed since it was connected, so Pulse did not sign in. If you reinstalled it, connect it for routines again."
	}
	return "Could not reach the server: " + sshUserMessage(err)
}

// removeKey takes Pulse's key off a server again.
func (r *routineRunner) removeKey(creds sshx.Credentials) error {
	ctx, cancel := context.WithTimeout(r.ctx, runExecTimeout)
	defer cancel()
	sh, err := r.dial(ctx, creds)
	if err != nil {
		return err
	}
	defer sh.Close()
	return sshx.Uninstall(ctx, sh, creds.PrivateKey)
}

// busy reports whether a run on this server is in progress.
func (r *routineRunner) busy(orgID, serverID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.live {
		if l.run.OrgID == orgID && l.run.ServerID == serverID {
			return true
		}
	}
	return false
}
