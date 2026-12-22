package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/frix-me/pulse/api/internal/model"
	"github.com/frix-me/pulse/api/internal/release"
)

// Updating Pulse is a run like a routine's: it works on the server on its own,
// so it survives the restart of this very API in the middle, and the next
// process picks it up again. The work itself is installer/update.sh.

const (
	updatePrefix = "pulse-update:" // + server id, in place of a routine id
	// Generous, because stopping halfway is the one thing not to do.
	updateMinutes = 120
)

func isUpdateRun(run *model.RoutineRun) bool { return strings.HasPrefix(run.RoutineID, updatePrefix) }

type updateServerView struct {
	ID      string `json:"id"`
	Version string `json:"version"` // empty: an agent too old to say
	Target  string `json:"target"`
	// Outdated means there is something to update here.
	Outdated bool `json:"outdated"`
	// HostsPulse marks the server a self-hosted Pulse itself runs on, where an
	// update replaces the dashboard and API too.
	HostsPulse bool              `json:"hosts_pulse"`
	Connected  bool              `json:"connected"` // Pulse has a key to sign in with
	Run        *model.RoutineRun `json:"run"`       // the newest update, without output
}

type updatesView struct {
	SelfHosted bool               `json:"self_hosted"`
	Current    string             `json:"current"`
	Latest     string             `json:"latest"`
	Checks     bool               `json:"checks"` // looks for new versions by itself
	CheckedAt  *time.Time         `json:"checked_at"`
	CheckError string             `json:"check_error,omitempty"`
	News       []release.Release  `json:"news"` // newer than what runs here, or the current one
	Available  bool               `json:"available"`
	Reason     string             `json:"reason,omitempty"` // why the button cannot work here
	Command    string             `json:"command"`          // does the same, by hand
	Servers    []updateServerView `json:"servers"`
}

// updateCommand is what people can paste into a shell on the server.
func (s *Server) updateCommand() string {
	cmd := "curl -fsSL " + s.updateScriptURL() + " | sudo"
	if s.cfg.UpdateTarball != "" {
		cmd += " PULSE_UPDATE_TARBALL=" + shQuote(s.cfg.UpdateTarball)
	}
	return cmd + " bash"
}

func (s *Server) updateScriptURL() string { return s.cfg.UpdateBase + "/installer/update.sh" }

// updateScript is the same for a run. Nobody can type a password there, and a
// failed download must not look like an update that worked.
func (s *Server) updateScript() string {
	env := ""
	if s.cfg.UpdateTarball != "" {
		env = "env PULSE_UPDATE_TARBALL=" + shQuote(s.cfg.UpdateTarball) + " "
	}
	return fmt.Sprintf(`if [ "$(id -u)" = 0 ]; then as=""
elif sudo -n true 2>/dev/null; then as="sudo -n"
else echo "error: Pulse signs in here as $(id -un), who cannot use sudo without a password. Run the command from the Updates page on this server instead."; exit 1; fi
f=$(mktemp)
trap 'rm -f "$f"' EXIT
curl -fsSL %s -o "$f" || { echo "error: could not download the update. Nothing was changed."; exit 1; }
$as %sbash "$f"`, shQuote(s.updateScriptURL()), env)
}

func (s *Server) updatesView(r *http.Request, force bool) (*updatesView, error) {
	p := s.principal(r)
	v := &updatesView{
		SelfHosted: s.cfg.SelfHosted(), Current: release.Current(), Latest: release.Current(),
		Available: true, Command: s.updateCommand(), Servers: []updateServerView{},
	}
	if err := s.routines.unavailable(); err != nil {
		v.Available, v.Reason = false, sentence(err)
	}
	// Pulse Cloud is updated by whoever runs it. What people update there is the
	// agent on their servers, and the version it should have is this API's own.
	if v.SelfHosted {
		v.Checks = s.releases.Enabled()
		known, at, err := s.releases.Latest(r.Context(), force)
		if err != nil {
			v.CheckError = "Could not look for a new version. Pulse tries again later."
		}
		if !at.IsZero() {
			v.CheckedAt = &at
		}
		for _, rel := range known {
			if release.Newer(rel.Version, v.Current) {
				v.News = append(v.News, rel)
			}
		}
		if len(v.News) > 0 {
			v.Latest = v.News[0].Version
		}
	}
	if len(v.News) == 0 {
		v.News = release.All()[:1]
	}

	servers, err := s.store.ListServers(p.OrgID)
	if err != nil {
		return nil, err
	}
	for _, srv := range servers {
		sv := updateServerView{ID: srv.ID, Target: v.Current}
		seen := false
		if snap, err := s.loadSnapshot(p.OrgID, srv.ID); err == nil {
			sv.Version, sv.HostsPulse, seen = snap.AgentVersion, snap.BesideAPI && v.SelfHosted, true
		}
		if sv.HostsPulse {
			sv.Target = v.Latest
		}
		sv.Outdated = seen && release.Newer(sv.Target, sv.Version)
		_, err := s.store.GetServerAccess(p.OrgID, srv.ID)
		sv.Connected = err == nil
		if runs, err := s.store.ListRuns(p.OrgID, srv.ID, recentRuns); err == nil {
			for i := range runs {
				if isUpdateRun(&runs[i]) {
					sv.Run = &runs[i]
					break
				}
			}
		}
		v.Servers = append(v.Servers, sv)
	}
	return v, nil
}

func (s *Server) handleUpdates(w http.ResponseWriter, r *http.Request) { s.answerUpdates(w, r, false) }

// handleUpdatesCheck looks for a new version now.
func (s *Server) handleUpdatesCheck(w http.ResponseWriter, r *http.Request) {
	s.answerUpdates(w, r, true)
}

func (s *Server) answerUpdates(w http.ResponseWriter, r *http.Request, force bool) {
	v, err := s.updatesView(r, force)
	if err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not load updates")
		return
	}
	JSON(w, http.StatusOK, v)
}

// handleUpdateStart updates Pulse on one server.
func (s *Server) handleUpdateStart(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	srv, err := s.store.GetServer(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "server not found")
		return
	}
	run, err := s.routines.start(&model.Routine{
		ID: updatePrefix + srv.ID, OrgID: p.OrgID, ServerID: srv.ID, Name: "Update Pulse", Dir: "~",
		Steps: []model.RoutineStep{{Name: "Update Pulse", Run: s.updateScript()}}, TimeoutMinutes: updateMinutes,
	}, runRequest{Source: "dashboard", Actor: actorName(p), UserID: p.UserID, IP: clientIP(r)})
	switch {
	case err == nil:
		JSON(w, http.StatusCreated, run)
	case errors.Is(err, errNoAccess):
		Fail(w, r, http.StatusConflict, "ROUTINE_NO_ACCESS", "connect this server first, so Pulse can sign in to it")
	case errors.Is(err, errRunBusy):
		Fail(w, r, http.StatusConflict, "ROUTINE_BUSY", "this server is already being updated")
	default:
		Fail(w, r, http.StatusConflict, CodeConfig, sentence(err))
	}
}
