package scanner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/frix-me/pulse/api/internal/ssrf"
)

const (
	overallTimeout  = 4 * time.Minute
	perCheckTimeout = 40 * time.Second
	perReqTimeout   = 6 * time.Second
	maxJobs         = 40 // retained job history before pruning oldest
)

// registry is the full ordered list of checks (passive first, then active).
func registry() []checkDef {
	return append(passiveChecks(), activeChecks()...)
}

// severityRank orders findings for display (most serious first).
func severityRank(s string) int {
	switch s {
	case SeverityCritical:
		return 0
	case SeverityHigh:
		return 1
	case SeverityMedium:
		return 2
	case SeverityLow:
		return 3
	default:
		return 4
	}
}

// job is a running/finished scan plus its lock.
type job struct {
	mu sync.Mutex
	st ScanState
}

func (j *job) log(level, check, msg string) {
	j.mu.Lock()
	j.st.Logs = append(j.st.Logs, LogEntry{T: time.Now().UTC(), Level: level, Check: check, Msg: msg})
	j.mu.Unlock()
}

func (j *job) snapshot() ScanState {
	j.mu.Lock()
	defer j.mu.Unlock()
	cp := j.st
	cp.Checks = append([]Check(nil), j.st.Checks...)
	cp.Findings = append([]Finding(nil), j.st.Findings...)
	cp.Logs = append([]LogEntry(nil), j.st.Logs...)
	cp.Categories = append([]string(nil), j.st.Categories...)
	cp.Targets = append([]string(nil), j.st.Targets...)
	return cp
}

// Manager owns scan jobs and the latest result per server. In-memory by design:
// scans are cheap to re-run and results are not security-of-record.
type Manager struct {
	mu     sync.Mutex
	jobs   map[string]*job
	latest map[string]string // serverID -> scanID
	order  []string          // scanID insertion order, for pruning
	logger *slog.Logger
}

// NewManager constructs a Manager.
func NewManager(logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		jobs:   map[string]*job{},
		latest: map[string]string{},
		logger: logger,
	}
}

func newScanID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "scan_" + hex.EncodeToString(b)
}

// selectChecks returns the checks to run for a mode + optional category filter.
func selectChecks(mode string, cats []string) []checkDef {
	catSet := map[string]bool{}
	for _, c := range cats {
		catSet[c] = true
	}
	var out []checkDef
	for _, d := range registry() {
		if mode == ModePassive && d.meta.Kind != KindPassive {
			continue
		}
		if mode == ModeActive && d.meta.Kind != KindActive {
			continue
		}
		if len(catSet) > 0 && !catSet[d.meta.Category] {
			continue
		}
		out = append(out, d)
	}
	return out
}

// Catalogue returns the full check catalogue with default (not_run) status.
func Catalogue() []Check {
	var out []Check
	for _, d := range registry() {
		c := d.meta
		c.Status = StatusNotRun
		out = append(out, c)
	}
	return out
}

func newJob(in *Input, mode string, defs []checkDef) *job {
	checks := make([]Check, 0, len(defs))
	for _, d := range defs {
		c := d.meta
		c.Status = StatusNotRun
		checks = append(checks, c)
	}
	var urls []string
	for _, t := range in.Targets {
		urls = append(urls, t.URL)
	}
	return &job{st: ScanState{
		ID: newScanID(), ServerID: in.ServerID, Status: ScanQueued, Mode: mode, Targets: urls,
		Total: len(defs), StartedAt: time.Now().UTC(), Checks: checks, Findings: []Finding{}, Logs: []LogEntry{},
	}}
}

func (m *Manager) keep(j *job) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.jobs[j.st.ID] = j
	m.latest[j.st.ServerID] = j.st.ID
	m.order = append(m.order, j.st.ID)
	m.prune()
}

// StartScan launches a scan in the background and returns its id immediately.
func (m *Manager) StartScan(in *Input, mode string, cats []string) string {
	if mode == "" {
		mode = ModeFull
	}
	defs := selectChecks(mode, cats)
	j := newJob(in, mode, defs)
	j.st.Categories = cats
	m.keep(j)
	in.httpClient = ssrf.SafeClient(perReqTimeout)
	in.dial = ssrf.SafeDial(perReqTimeout)
	in.live = mode != ModePassive
	id := j.st.ID
	go m.run(j, in, defs)
	return id
}

// prune caps retained jobs (call with m.mu held).
func (m *Manager) prune() {
	for len(m.order) > maxJobs {
		old := m.order[0]
		m.order = m.order[1:]
		// Keep it if it's still some server's latest.
		stillLatest := false
		for _, id := range m.latest {
			if id == old {
				stillLatest = true
				break
			}
		}
		if !stillLatest {
			delete(m.jobs, old)
		}
	}
}

// run executes the selected checks one after another, updating job state live.
func (m *Manager) run(j *job, in *Input, defs []checkDef) {
	ctx, cancel := context.WithTimeout(context.Background(), overallTimeout)
	defer cancel()

	j.mu.Lock()
	j.st.Status = ScanRunning
	j.mu.Unlock()
	j.log(LogInfo, "", fmt.Sprintf("Started: %d checks, %s", len(defs), plural(len(in.Targets), "site", "sites")))

	for i, d := range defs {
		j.mu.Lock()
		j.st.Current = d.meta.Name
		j.mu.Unlock()
		m.runOne(ctx, j, d, in)
		j.advance(i, len(defs))
	}

	j.mu.Lock()
	sort.SliceStable(j.st.Findings, func(a, b int) bool {
		return severityRank(j.st.Findings[a].Severity) < severityRank(j.st.Findings[b].Severity)
	})
	now := time.Now().UTC()
	j.st.FinishedAt = &now
	j.st.Status = ScanDone
	j.st.Current = ""
	j.st.Progress = 1
	total := len(j.st.Findings)
	j.mu.Unlock()
	j.log(LogSuccess, "", "Done: "+plural(total, "thing to look at", "things to look at"))
}

// runOne runs a single check with panic isolation and its own deadline, and
// records how it went. A check that found nothing to look at, or ran out of
// time, is never reported as passed.
func (m *Manager) runOne(parent context.Context, j *job, d checkDef, in *Input) {
	ctx, cancel := context.WithTimeout(parent, perCheckTimeout)
	defer cancel()
	start := time.Now()
	count, seen := 0, 0

	defer func() {
		if r := recover(); r != nil {
			m.logger.Error("security check panicked", "check", d.meta.ID, "recover", r)
			j.log(LogError, d.meta.ID, "This check failed on Pulse's side")
			j.finishCheck(d.meta.ID, StatusError, count, time.Since(start), "", "This check failed on Pulse's side")
			return
		}
		scope := ""
		if d.unit != "" && seen > 0 {
			scope = plural(seen, d.unit, d.unit+"s")
		}
		switch {
		case count > 0:
			j.log(LogWarn, d.meta.ID, d.meta.Name+": "+plural(count, "finding", "findings"))
			j.finishCheck(d.meta.ID, StatusIssues, count, time.Since(start), scope, "")
		case ctx.Err() != nil:
			j.log(LogWarn, d.meta.ID, d.meta.Name+": ran out of time")
			j.finishCheck(d.meta.ID, StatusError, 0, time.Since(start), scope, "Ran out of time")
		case seen == 0:
			j.log(LogInfo, d.meta.ID, d.meta.Name+": "+d.none)
			j.finishCheck(d.meta.ID, StatusSkipped, 0, time.Since(start), "", d.none)
		default:
			j.log(LogSuccess, d.meta.ID, d.meta.Name+": fine, "+scope)
			j.finishCheck(d.meta.ID, StatusPass, 0, time.Since(start), scope, "")
		}
	}()

	emit := func(f Finding) {
		f.CheckID, f.Category = d.meta.ID, d.meta.Category
		if f.OWASP == "" {
			f.OWASP = d.meta.OWASP
		}
		j.mu.Lock()
		j.st.Findings = append(j.st.Findings, f)
		j.mu.Unlock()
		count++
	}
	if d.meta.Kind == KindActive && len(in.Targets) == 0 {
		return
	}
	seen = d.run(ctx, in, emit, func(level, msg string) { j.log(level, d.meta.ID, msg) })
}

func (j *job) advance(i, total int) {
	j.mu.Lock()
	j.st.Completed = i + 1
	if total > 0 {
		j.st.Progress = float64(i+1) / float64(total)
	}
	j.mu.Unlock()
}

func (j *job) finishCheck(id, status string, count int, dur time.Duration, scope, note string) {
	j.mu.Lock()
	for k := range j.st.Checks {
		if j.st.Checks[k].ID == id {
			j.st.Checks[k].Status = status
			j.st.Checks[k].Count = count
			j.st.Checks[k].DurationMS = dur.Milliseconds()
			j.st.Checks[k].Scope, j.st.Checks[k].Note = scope, note
			break
		}
	}
	j.mu.Unlock()
}

// Get returns a snapshot of a scan by id.
func (m *Manager) Get(scanID string) (ScanState, bool) {
	m.mu.Lock()
	j, ok := m.jobs[scanID]
	m.mu.Unlock()
	if !ok {
		return ScanState{}, false
	}
	return j.snapshot(), true
}

// Latest returns the most recent scan for a server.
func (m *Manager) Latest(serverID string) (ScanState, bool) {
	m.mu.Lock()
	id, ok := m.latest[serverID]
	var j *job
	if ok {
		j = m.jobs[id]
	}
	m.mu.Unlock()
	if j == nil {
		return ScanState{}, false
	}
	return j.snapshot(), true
}

// RunPassiveSync runs only the passive checks inline (fast, no network) and
// stores the result as the server's latest scan. Used to populate the page on
// first load without waiting for an active scan.
func (m *Manager) RunPassiveSync(in *Input) ScanState {
	defs := selectChecks(ModePassive, nil)
	j := newJob(in, ModePassive, defs)
	m.run(j, in, defs)
	m.keep(j)
	return j.snapshot()
}
