//go:build pgx

package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/frix-me/pulse/api/internal/model"
)

func (p *Postgres) FindIdentity(provider, subject string) (*model.User, *model.Membership, error) {
	var uid string
	err := p.db.QueryRow(`SELECT user_id FROM oidc_identities WHERE provider=$1 AND subject=$2`, provider, subject).Scan(&uid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	return p.userWithMembership(uid)
}

func (p *Postgres) LinkIdentity(orgID, userID, provider, subject string) error {
	err := p.execOne(`
		INSERT INTO oidc_identities(provider,subject,user_id)
		SELECT $1,$2,m.user_id FROM memberships m WHERE m.org_id=$3 AND m.user_id=$4
		ON CONFLICT DO NOTHING`, provider, subject, orgID, userID)
	if errors.Is(err, ErrNotFound) {
		if _, _, e := p.FindIdentity(provider, subject); e == nil {
			return ErrAlreadyExists
		}
	}
	return err
}

// MergeAccounts runs in one transaction: either everything moves or nothing.
func (p *Postgres) MergeAccounts(from, into model.Membership, reseal Reseal) error {
	if from.OrgID == into.OrgID || from.UserID == into.UserID {
		return ErrNotFound
	}
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Locking both organisations makes an agent report that arrives meanwhile
	// wait, instead of creating the server again under the old one.
	var orgs, members, pairs int
	if err := tx.QueryRow(`
		SELECT count(*) FROM (SELECT id FROM organizations WHERE id IN ($1,$2) ORDER BY id FOR UPDATE) o`,
		from.OrgID, into.OrgID).Scan(&orgs); err != nil {
		return err
	}
	if err := tx.QueryRow(`
		SELECT count(*) FILTER (WHERE org_id=$1),
		       count(*) FILTER (WHERE (org_id=$1 AND user_id=$2) OR (org_id=$3 AND user_id=$4))
		FROM memberships`, from.OrgID, from.UserID, into.OrgID, into.UserID).Scan(&members, &pairs); err != nil {
		return err
	}
	if orgs != 2 || pairs != 2 {
		return ErrNotFound
	}
	if members != 1 {
		return ErrShared
	}

	var srcEmail, srcPassword, dstEmail string
	if err := tx.QueryRow(`SELECT COALESCE(email,''),password_hash FROM users WHERE id=$1 FOR UPDATE`, from.UserID).
		Scan(&srcEmail, &srcPassword); err != nil {
		return err
	}
	if err := tx.QueryRow(`SELECT COALESCE(email,'') FROM users WHERE id=$1 FOR UPDATE`, into.UserID).Scan(&dstEmail); err != nil {
		return err
	}
	if srcPassword != "" && dstEmail != "" {
		return ErrHasPassword
	}

	for _, table := range []string{"server_access", "console_logins"} {
		if err := moveAccessRows(tx, table, from, into, reseal); err != nil {
			return err
		}
	}

	run := func(query string, args ...any) {
		if err == nil {
			_, err = tx.Exec(query, args...)
		}
	}
	for _, table := range []string{
		"servers", "agents", "enrollment_tokens", "discovery_snapshots", "log_snapshots", "log_history",
		"metric_samples", "metric_history", "alerts", "alert_instances", "events", "audit_log",
	} {
		run(`UPDATE `+table+` SET org_id=$2 WHERE org_id=$1`, from.OrgID, into.OrgID)
	}
	for _, table := range []string{"routines", "routine_runs"} {
		run(`UPDATE `+table+` SET org_id=$2,doc=jsonb_set(doc,'{org_id}',to_jsonb($2::text)) WHERE org_id=$1`, from.OrgID, into.OrgID)
	}
	// One chat per organisation and one operator per person: what the receiving
	// account already has stays, and the rest goes with the old organisation.
	run(`UPDATE telegram_links SET org_id=$2,link=jsonb_set(link,'{org_id}',to_jsonb($2::text))
		WHERE org_id=$1 AND NOT EXISTS (SELECT 1 FROM telegram_links WHERE org_id=$2)`, from.OrgID, into.OrgID)
	run(`UPDATE telegram_operators SET org_id=$3,user_id=$4,
			doc=doc || jsonb_build_object('org_id',$3::text,'user_id',$4::text)
		WHERE org_id=$1 AND user_id=$2 AND NOT EXISTS (SELECT 1 FROM telegram_operators WHERE org_id=$3 AND user_id=$4)`,
		from.OrgID, from.UserID, into.OrgID, into.UserID)
	run(`INSERT INTO user_preferences AS u(user_id,doc) SELECT $2,doc FROM user_preferences WHERE user_id=$1
		ON CONFLICT (user_id) DO UPDATE SET doc=EXCLUDED.doc || u.doc,updated_at=now()`, from.UserID, into.UserID)
	run(`UPDATE sessions SET org_id=$2,user_id=$3 WHERE user_id=$1`, from.UserID, into.OrgID, into.UserID)
	run(`UPDATE oidc_identities SET user_id=$2 WHERE user_id=$1`, from.UserID, into.UserID)
	run(`DELETE FROM users WHERE id=$1`, from.UserID)
	if srcEmail != "" && dstEmail == "" {
		run(`UPDATE users SET email=$2,password_hash=$3 WHERE id=$1`, into.UserID, srcEmail, srcPassword)
	}
	run(`DELETE FROM organizations WHERE id=$1`, from.OrgID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func moveAccessRows(tx *sql.Tx, table string, from, into model.Membership, reseal Reseal) error {
	rows, err := tx.Query(`SELECT doc FROM `+table+` WHERE org_id=$1`, from.OrgID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var all []model.ServerAccess
	for rows.Next() {
		var raw []byte
		var a model.ServerAccess
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return err
		}
		all = append(all, a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, old := range all {
		now := moveAccess(old, into, reseal)
		raw, err := json.Marshal(now)
		if err != nil {
			return err
		}
		if now.UserID == "" {
			_, err = tx.Exec(`UPDATE `+table+` SET org_id=$2,doc=$3 WHERE server_id=$1`, now.ServerID, now.OrgID, string(raw))
		} else {
			_, err = tx.Exec(`UPDATE `+table+` SET org_id=$2,doc=$3,user_id=$5 WHERE server_id=$1 AND user_id=$4`,
				now.ServerID, now.OrgID, string(raw), old.UserID, now.UserID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
