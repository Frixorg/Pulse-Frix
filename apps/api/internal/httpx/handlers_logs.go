package httpx

import (
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"github.com/frix-me/pulse/api/internal/metricsproxy"
	"github.com/frix-me/pulse/api/internal/store"
)

type logEntry struct {
	Source  string `json:"source"`
	Stream  string `json:"stream"`
	Time    string `json:"time"`
	Message string `json:"message"`
}

// maxLogLines caps one response to the newest matching lines.
const maxLogLines = 2000

// handleLogs returns stored log lines for a server over a time range
// (range=1h|6h|24h|7d|30d, default 1h), with the set of known sources
// (containers) and optional source/text filters. Log text is JSON-encoded (the
// dashboard escapes it) — never rendered as raw HTML.
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	p := s.principal(r)
	srv, err := s.store.GetServer(p.OrgID, r.PathValue("id"))
	if err != nil {
		Fail(w, r, http.StatusNotFound, CodeNotFound, "server not found")
		return
	}
	rangeTok := r.URL.Query().Get("range")
	if rangeTok == "" {
		rangeTok = "1h"
	}
	dur, _ := metricsproxy.RangeFor(rangeTok)
	source := r.URL.Query().Get("source")
	q := r.URL.Query().Get("q")

	set := map[string]bool{}
	// The latest batch names every container that is running now, even one
	// that has logged nothing inside the range.
	var latest struct {
		Entries []logEntry `json:"entries"`
	}
	if raw, err := s.store.GetLogs(p.OrgID, srv.ServerID); err == nil {
		_ = json.Unmarshal(raw, &latest)
	}
	for _, e := range latest.Entries {
		set[e.Source] = true
	}

	lines, err := s.store.QueryLogs(p.OrgID, srv.ServerID, store.LogQuery{
		Since: time.Now().Add(-dur), Source: source, Text: q, Limit: maxLogLines,
	})
	if err != nil {
		Fail(w, r, http.StatusInternalServerError, CodeInternal, "could not read logs")
		return
	}
	out := make([]logEntry, 0, len(lines))
	for _, l := range lines {
		set[l.Source] = true
		out = append(out, logEntry{Source: l.Source, Stream: l.Stream, Time: l.TS.Format(time.RFC3339Nano), Message: l.Message})
	}
	sources := make([]string, 0, len(set))
	for src := range set {
		sources = append(sources, src)
	}
	sort.Strings(sources)

	JSON(w, http.StatusOK, map[string]any{"sources": sources, "entries": out, "truncated": len(out) >= maxLogLines})
}
