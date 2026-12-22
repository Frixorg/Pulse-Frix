package httpx

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"

	"github.com/frix-me/pulse/api/internal/store"
)

// Preferences are the dashboard's own notes about how a person likes it: the
// view they picked on a page, the order and colour of groups. The API stores
// the values without reading them; it only bounds their names and size.

const (
	maxPreferenceBody = 64 << 10
	maxPreferenceKeys = 200
)

var preferenceKey = regexp.MustCompile(`^[a-z][A-Za-z0-9_:.-]{0,79}$`)

func (s *Server) handlePreferences(w http.ResponseWriter, r *http.Request) {
	prefs, err := s.store.GetPreferences(s.principal(r).UserID)
	if err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not load preferences")
		return
	}
	JSON(w, http.StatusOK, prefs)
}

// handleUpdatePreferences merges the given keys into the caller's preferences.
// Sending null forgets a key. Two devices changing different things do not
// overwrite each other, because only what changed is sent.
func (s *Server) handleUpdatePreferences(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxPreferenceBody+1))
	if err != nil || len(body) > maxPreferenceBody {
		Fail(w, r, http.StatusRequestEntityTooLarge, CodeValidation, "too much to save at once")
		return
	}
	var change store.Preferences
	if json.Unmarshal(body, &change) != nil || len(change) == 0 {
		Fail(w, r, http.StatusBadRequest, CodeValidation, "invalid request body")
		return
	}
	for k := range change {
		if !preferenceKey.MatchString(k) {
			Fail(w, r, http.StatusBadRequest, CodeValidation, "invalid preference name")
			return
		}
	}
	user := s.principal(r).UserID
	have, err := s.store.GetPreferences(user)
	if err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not load preferences")
		return
	}
	size := 0
	for k, v := range change {
		if string(v) == "null" {
			delete(have, k)
		} else {
			have[k] = v
		}
	}
	for k, v := range have {
		size += len(k) + len(v)
	}
	if len(have) > maxPreferenceKeys || size > 4*maxPreferenceBody {
		Fail(w, r, http.StatusRequestEntityTooLarge, CodeValidation, "too many preferences")
		return
	}
	if err := s.store.PatchPreferences(user, change); err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not save preferences")
		return
	}
	JSON(w, http.StatusOK, map[string]string{"status": "saved"})
}
