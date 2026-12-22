package store

import (
	"encoding/json"
	"sort"

	"github.com/frix-me/pulse/api/internal/model"
)

// Held as JSON, like the Telegram link, so callers always get their own copy
// and the round trip matches the PostgreSQL adapter.

func putDoc(m *Memory, table map[string]json.RawMessage, id string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	table[id] = raw
	return nil
}

func findDocs[T any](m *Memory, table map[string]json.RawMessage, keep func(*T) bool) ([]T, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []T
	for _, raw := range table {
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		if keep(&v) {
			out = append(out, v)
		}
	}
	return out, nil
}

func oneDoc[T any](m *Memory, table map[string]json.RawMessage, keep func(*T) bool) (*T, error) {
	all, err := findDocs(m, table, keep)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, ErrNotFound
	}
	return &all[0], nil
}

// dropServerRoutines mirrors ON DELETE CASCADE. Caller holds mu.
func (m *Memory) dropServerRoutines(serverID string) {
	for _, table := range []map[string]json.RawMessage{m.routines, m.runs, m.access, m.consoles} {
		for id, raw := range table {
			var v struct {
				ServerID string `json:"server_id"`
			}
			if json.Unmarshal(raw, &v) == nil && v.ServerID == serverID {
				delete(table, id)
			}
		}
	}
}

func (m *Memory) ListRoutines(orgID, serverID string) ([]model.Routine, error) {
	out, err := findDocs(m, m.routines, func(r *model.Routine) bool { return r.OrgID == orgID && r.ServerID == serverID })
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, err
}

func (m *Memory) GetRoutine(orgID, id string) (*model.Routine, error) {
	return oneDoc(m, m.routines, func(r *model.Routine) bool { return r.OrgID == orgID && r.ID == id })
}

func (m *Memory) SaveRoutine(r *model.Routine) error { return putDoc(m, m.routines, r.ID, r) }

func (m *Memory) DeleteRoutine(orgID, id string) error {
	if _, err := m.GetRoutine(orgID, id); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.routines, id)
	return nil
}

func (m *Memory) SaveRun(r *model.RoutineRun) error { return putDoc(m, m.runs, r.ID, r) }

func (m *Memory) GetRun(orgID, id string) (*model.RoutineRun, error) {
	return oneDoc(m, m.runs, func(r *model.RoutineRun) bool { return r.OrgID == orgID && r.ID == id })
}

func (m *Memory) ListRuns(orgID, serverID string, limit int) ([]model.RoutineRun, error) {
	out, err := findDocs(m, m.runs, func(r *model.RoutineRun) bool { return r.OrgID == orgID && r.ServerID == serverID })
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	for i := range out {
		withoutOutput(&out[i])
	}
	return out, err
}

func (m *Memory) ListActiveRuns() ([]model.RoutineRun, error) {
	return findDocs(m, m.runs, func(r *model.RoutineRun) bool { return r.Status == model.RunRunning })
}

func (m *Memory) GetServerAccess(orgID, serverID string) (*model.ServerAccess, error) {
	return oneDoc(m, m.access, func(a *model.ServerAccess) bool { return a.OrgID == orgID && a.ServerID == serverID })
}

func (m *Memory) SaveServerAccess(a *model.ServerAccess) error {
	return putDoc(m, m.access, a.ServerID, a)
}

func (m *Memory) DeleteServerAccess(orgID, serverID string) error {
	if _, err := m.GetServerAccess(orgID, serverID); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.access, serverID)
	return nil
}

func (m *Memory) GetConsoleLogin(orgID, serverID, userID string) (*model.ServerAccess, error) {
	return oneDoc(m, m.consoles, func(a *model.ServerAccess) bool {
		return a.OrgID == orgID && a.ServerID == serverID && a.UserID == userID
	})
}

func (m *Memory) SaveConsoleLogin(a *model.ServerAccess) error {
	return putDoc(m, m.consoles, key(a.ServerID, a.UserID), a)
}

func (m *Memory) DeleteConsoleLogin(orgID, serverID, userID string) error {
	if _, err := m.GetConsoleLogin(orgID, serverID, userID); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.consoles, key(serverID, userID))
	return nil
}

func (m *Memory) GetTelegramOperator(orgID, userID string) (*model.TelegramOperator, error) {
	return oneDoc(m, m.operators, func(o *model.TelegramOperator) bool { return o.OrgID == orgID && o.UserID == userID })
}

func (m *Memory) FindTelegramOperators(telegramID int64) ([]model.TelegramOperator, error) {
	return findDocs(m, m.operators, func(o *model.TelegramOperator) bool { return o.TelegramID == telegramID })
}

func (m *Memory) SaveTelegramOperator(o *model.TelegramOperator) error {
	return putDoc(m, m.operators, key(o.OrgID, o.UserID), o)
}

func (m *Memory) DeleteTelegramOperator(orgID, userID string) error {
	if _, err := m.GetTelegramOperator(orgID, userID); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.operators, key(orgID, userID))
	return nil
}
