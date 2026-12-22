package store

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/frix-me/pulse/api/internal/model"
)

// refreshProfile applies what the provider reported at sign-in. Caller holds mu.
func (m *Memory) refreshProfile(userID, name, avatarURL string) {
	u := m.users[userID]
	if u == nil {
		return
	}
	if u.Name == "" {
		u.Name = name
	}
	if avatarURL != "" {
		u.AvatarURL = avatarURL
	}
}

// linkIdentity records a sign-in method. Caller holds mu.
func (m *Memory) linkIdentity(userID, provider string) {
	m.identities[userID] = append(m.identities[userID], model.Identity{Provider: provider, CreatedAt: time.Now().UTC()})
}

func (m *Memory) UpdateUserName(orgID, userID, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, mem := m.users[userID], m.memberships[userID]
	if u == nil || mem == nil || mem.OrgID != orgID {
		return ErrNotFound
	}
	u.Name = name
	return nil
}

func (m *Memory) ListIdentities(orgID, userID string) ([]model.Identity, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if mem := m.memberships[userID]; mem == nil || mem.OrgID != orgID {
		return nil, nil
	}
	return append([]model.Identity(nil), m.identities[userID]...), nil
}

func (m *Memory) ListSessionsForUser(orgID, userID string) ([]model.Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.Session
	for _, s := range m.sessions {
		if s.OrgID == orgID && s.UserID == userID && time.Now().Before(s.ExpiresAt) {
			out = append(out, *s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *Memory) GetPreferences(userID string) (Preferences, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := Preferences{}
	for k, v := range m.prefs[userID] {
		out[k] = v
	}
	return out, nil
}

func (m *Memory) PatchPreferences(userID string, change Preferences) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.prefs[userID] == nil {
		m.prefs[userID] = Preferences{}
	}
	for k, v := range change {
		if string(v) == "null" {
			delete(m.prefs[userID], k)
		} else {
			m.prefs[userID][k] = v
		}
	}
	return nil
}

// --- telegram ---
// Links are held as JSON so callers always get their own copy (the link
// contains a map) and the round trip matches the PostgreSQL adapter.

func (m *Memory) GetTelegramLink(orgID string) (*model.TelegramLink, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.telegramLink(orgID)
}

func (m *Memory) telegramLink(orgID string) (*model.TelegramLink, error) {
	raw, ok := m.telegram[orgID]
	if !ok {
		return nil, ErrNotFound
	}
	var l model.TelegramLink
	if err := json.Unmarshal(raw, &l); err != nil {
		return nil, err
	}
	return &l, nil
}

func (m *Memory) SaveTelegramLink(l *model.TelegramLink) error {
	raw, err := json.Marshal(l)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.telegram[l.OrgID] = raw
	return nil
}

func (m *Memory) UpdateTelegramLink(orgID string, fn func(*model.TelegramLink) bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, err := m.telegramLink(orgID)
	if err != nil {
		return err
	}
	if !fn(l) {
		return nil
	}
	raw, err := json.Marshal(l)
	if err != nil {
		return err
	}
	m.telegram[orgID] = raw
	return nil
}

func (m *Memory) DeleteTelegramLink(orgID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.telegram[orgID]; !ok {
		return ErrNotFound
	}
	delete(m.telegram, orgID)
	return nil
}

func (m *Memory) ListTelegramLinks() ([]model.TelegramLink, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.TelegramLink
	for orgID := range m.telegram {
		l, err := m.telegramLink(orgID)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, nil
}

func (m *Memory) GetState(key string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.state[key], nil
}

func (m *Memory) SetState(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state[key] = value
	return nil
}
