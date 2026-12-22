package store

import (
	"encoding/json"
	"strings"

	"github.com/frix-me/pulse/api/internal/model"
)

func (m *Memory) FindIdentity(provider, subject string) (*model.User, *model.Membership, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	uid, ok := m.oidcByKey[provider+":"+subject]
	if !ok || m.users[uid] == nil || m.memberships[uid] == nil {
		return nil, nil, ErrNotFound
	}
	u, mem := *m.users[uid], *m.memberships[uid]
	return &u, &mem, nil
}

func (m *Memory) LinkIdentity(orgID, userID, provider, subject string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mem := m.memberships[userID]; mem == nil || mem.OrgID != orgID {
		return ErrNotFound
	}
	k := provider + ":" + subject
	if _, taken := m.oidcByKey[k]; taken {
		return ErrAlreadyExists
	}
	m.oidcByKey[k] = userID
	m.linkIdentity(userID, provider)
	return nil
}

// moveKeys renames every "org/server" key of one org to another.
func moveKeys[T any](table map[string]T, from, into string) {
	for k, v := range table {
		if rest, ok := strings.CutPrefix(k, from+"/"); ok {
			delete(table, k)
			table[key(into, rest)] = v
		}
	}
}

// rewriteDoc decodes, changes and stores a document again.
func rewriteDoc[T any](raw json.RawMessage, change func(*T)) (json.RawMessage, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	change(&v)
	return json.Marshal(v)
}

func (m *Memory) MergeAccounts(from, into model.Membership, reseal Reseal) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	src, dst := m.users[from.UserID], m.users[into.UserID]
	if src == nil || dst == nil || from.OrgID == into.OrgID ||
		m.memberships[from.UserID] == nil || m.memberships[from.UserID].OrgID != from.OrgID ||
		m.memberships[into.UserID] == nil || m.memberships[into.UserID].OrgID != into.OrgID {
		return ErrNotFound
	}
	for uid, mem := range m.memberships {
		if mem.OrgID == from.OrgID && uid != from.UserID {
			return ErrShared
		}
	}
	if src.PasswordHash != "" && dst.Email != "" {
		return ErrHasPassword
	}

	// Documents first: they are the only part that can fail.
	for _, table := range []map[string]json.RawMessage{m.routines, m.runs} {
		for id, raw := range table {
			doc, err := rewriteDoc(raw, func(d *map[string]json.RawMessage) {
				if string((*d)["org_id"]) == `"`+from.OrgID+`"` {
					(*d)["org_id"] = json.RawMessage(`"` + into.OrgID + `"`)
				}
			})
			if err != nil {
				return err
			}
			table[id] = doc
		}
	}
	for _, table := range []map[string]json.RawMessage{m.access, m.consoles} {
		for id, raw := range table {
			var old model.ServerAccess
			if err := json.Unmarshal(raw, &old); err != nil {
				return err
			}
			if old.OrgID != from.OrgID {
				continue
			}
			now := moveAccess(old, into, reseal)
			doc, err := json.Marshal(now)
			if err != nil {
				return err
			}
			delete(table, id)
			if now.UserID != "" {
				id = key(now.ServerID, now.UserID)
			}
			table[id] = doc
		}
	}

	for _, s := range m.servers {
		if s.OrgID == from.OrgID {
			s.OrgID = into.OrgID
		}
	}
	for _, a := range m.agents {
		if a.OrgID == from.OrgID {
			a.OrgID = into.OrgID
		}
	}
	for _, t := range m.enrollments {
		if t.OrgID == from.OrgID {
			t.OrgID = into.OrgID
		}
	}
	for _, a := range m.alerts {
		if a.OrgID == from.OrgID {
			a.OrgID = into.OrgID
		}
	}
	for _, i := range m.instances {
		if i.OrgID == from.OrgID {
			i.OrgID = into.OrgID
		}
	}
	for _, e := range m.events {
		if e.OrgID == from.OrgID {
			e.OrgID = into.OrgID
		}
	}
	for _, e := range m.audit {
		if e.OrgID == from.OrgID {
			e.OrgID = into.OrgID
		}
	}
	for _, table := range []map[string]json.RawMessage{m.discovery, m.logs, m.metrics} {
		moveKeys(table, from.OrgID, into.OrgID)
	}
	moveKeys(m.metricHist, from.OrgID, into.OrgID)
	moveKeys(m.logHist, from.OrgID, into.OrgID)

	if raw, ok := m.telegram[from.OrgID]; ok {
		if _, has := m.telegram[into.OrgID]; !has {
			if doc, err := rewriteDoc(raw, func(l *model.TelegramLink) { l.OrgID = into.OrgID }); err == nil {
				m.telegram[into.OrgID] = doc
			}
		}
		delete(m.telegram, from.OrgID)
	}
	if raw, ok := m.operators[key(from.OrgID, from.UserID)]; ok {
		if _, has := m.operators[key(into.OrgID, into.UserID)]; !has {
			if doc, err := rewriteDoc(raw, func(o *model.TelegramOperator) {
				o.OrgID, o.UserID = into.OrgID, into.UserID
			}); err == nil {
				m.operators[key(into.OrgID, into.UserID)] = doc
			}
		}
		delete(m.operators, key(from.OrgID, from.UserID))
	}

	merged := Preferences{}
	for _, p := range []Preferences{m.prefs[from.UserID], m.prefs[into.UserID]} {
		for k, v := range p {
			merged[k] = v
		}
	}
	m.prefs[into.UserID] = merged
	delete(m.prefs, from.UserID)

	for _, s := range m.sessions {
		if s.UserID == from.UserID {
			s.UserID, s.OrgID = into.UserID, into.OrgID
		}
	}
	for k, uid := range m.oidcByKey {
		if uid == from.UserID {
			m.oidcByKey[k] = into.UserID
		}
	}
	m.identities[into.UserID] = append(m.identities[into.UserID], m.identities[from.UserID]...)
	delete(m.identities, from.UserID)
	if src.Email != "" {
		delete(m.usersByMail, src.Email)
		if dst.Email == "" {
			dst.Email, dst.PasswordHash = src.Email, src.PasswordHash
			m.usersByMail[dst.Email] = dst.ID
		}
	}
	delete(m.memberships, from.UserID)
	delete(m.users, from.UserID)
	delete(m.orgs, from.OrgID)
	return nil
}
