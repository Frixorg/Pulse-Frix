//go:build pgx

package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/frix-me/pulse/api/internal/model"
)

// refreshProfile applies what the provider reported at sign-in. It is best
// effort: a failure here must not stop anyone signing in.
func (p *Postgres) refreshProfile(userID, name, avatarURL string) {
	_, _ = p.db.Exec(`
		UPDATE users SET
			name=CASE WHEN COALESCE(name,'')='' THEN $2 ELSE name END,
			avatar_url=CASE WHEN $3='' THEN avatar_url ELSE $3 END
		WHERE id=$1`, userID, name, avatarURL)
}

func (p *Postgres) UpdateUserName(orgID, userID, name string) error {
	res, err := p.db.Exec(`
		UPDATE users SET name=$1
		WHERE id=$2 AND EXISTS (SELECT 1 FROM memberships m WHERE m.user_id=$2 AND m.org_id=$3)`,
		name, userID, orgID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) ListIdentities(orgID, userID string) ([]model.Identity, error) {
	rows, err := p.db.Query(`
		SELECT i.provider,i.created_at FROM oidc_identities i
		JOIN memberships m ON m.user_id=i.user_id
		WHERE i.user_id=$1 AND m.org_id=$2 ORDER BY i.created_at`, userID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Identity
	for rows.Next() {
		var i model.Identity
		if err := rows.Scan(&i.Provider, &i.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (p *Postgres) ListSessionsForUser(orgID, userID string) ([]model.Session, error) {
	rows, err := p.db.Query(`
		SELECT id,user_id,org_id,expires_at,created_at,user_agent,ip FROM sessions
		WHERE org_id=$1 AND user_id=$2 AND expires_at>now()
		ORDER BY created_at DESC NULLS LAST`, orgID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Session
	for rows.Next() {
		var s model.Session
		var created sql.NullTime
		if err := rows.Scan(&s.ID, &s.UserID, &s.OrgID, &s.ExpiresAt, &created, &s.UserAgent, &s.IP); err != nil {
			return nil, err
		}
		s.CreatedAt = created.Time
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *Postgres) GetPreferences(userID string) (Preferences, error) {
	out := Preferences{}
	var raw []byte
	err := p.db.QueryRow(`SELECT doc FROM user_preferences WHERE user_id=$1`, userID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	return out, json.Unmarshal(raw, &out)
}

func (p *Postgres) PatchPreferences(userID string, change Preferences) error {
	raw, err := json.Marshal(change)
	if err != nil {
		return err
	}
	// One statement, so two devices saving at once cannot lose each other's
	// change. Only top-level nulls remove a key.
	_, err = p.db.Exec(`
		INSERT INTO user_preferences AS u(user_id,doc,updated_at)
		SELECT $1, COALESCE(jsonb_object_agg(key,value) FILTER (WHERE value<>'null'::jsonb),'{}'), now()
		FROM jsonb_each($2::jsonb)
		ON CONFLICT (user_id) DO UPDATE SET
			doc=(u.doc - ARRAY(SELECT key FROM jsonb_each($2::jsonb))) || EXCLUDED.doc, updated_at=now()`,
		userID, string(raw))
	return err
}

// --- telegram ---

type rowScanner interface{ Scan(dest ...any) error }

func scanTelegramLink(row rowScanner) (*model.TelegramLink, error) {
	var raw []byte
	if err := row.Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var l model.TelegramLink
	if err := json.Unmarshal(raw, &l); err != nil {
		return nil, err
	}
	return &l, nil
}

func (p *Postgres) GetTelegramLink(orgID string) (*model.TelegramLink, error) {
	return scanTelegramLink(p.db.QueryRow(`SELECT link FROM telegram_links WHERE org_id=$1`, orgID))
}

func (p *Postgres) SaveTelegramLink(l *model.TelegramLink) error {
	raw, err := json.Marshal(l)
	if err != nil {
		return err
	}
	_, err = p.db.Exec(`
		INSERT INTO telegram_links(org_id,link,updated_at) VALUES($1,$2,now())
		ON CONFLICT (org_id) DO UPDATE SET link=EXCLUDED.link,updated_at=now()`, l.OrgID, string(raw))
	return err
}

func (p *Postgres) UpdateTelegramLink(orgID string, fn func(*model.TelegramLink) bool) error {
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	l, err := scanTelegramLink(tx.QueryRow(`SELECT link FROM telegram_links WHERE org_id=$1 FOR UPDATE`, orgID))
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
	if _, err := tx.Exec(`UPDATE telegram_links SET link=$2,updated_at=now() WHERE org_id=$1`, orgID, string(raw)); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *Postgres) DeleteTelegramLink(orgID string) error {
	res, err := p.db.Exec(`DELETE FROM telegram_links WHERE org_id=$1`, orgID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) ListTelegramLinks() ([]model.TelegramLink, error) {
	rows, err := p.db.Query(`SELECT link FROM telegram_links ORDER BY org_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.TelegramLink
	for rows.Next() {
		l, err := scanTelegramLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

func (p *Postgres) GetState(key string) (string, error) {
	var v string
	err := p.db.QueryRow(`SELECT value FROM app_state WHERE key=$1`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (p *Postgres) SetState(key, value string) error {
	_, err := p.db.Exec(`
		INSERT INTO app_state(key,value) VALUES($1,$2)
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`, key, value)
	return err
}
