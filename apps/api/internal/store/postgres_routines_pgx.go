//go:build pgx

package store

import (
	"encoding/json"

	"github.com/frix-me/pulse/api/internal/model"
)

func queryDocs[T any](p *Postgres, query string, args ...any) ([]T, error) {
	rows, err := p.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func queryDoc[T any](p *Postgres, query string, args ...any) (*T, error) {
	all, err := queryDocs[T](p, query, args...)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, ErrNotFound
	}
	return &all[0], nil
}

// execDoc runs a write whose last parameter is v as JSON.
func (p *Postgres) execDoc(query string, v any, args ...any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return p.execOne(query, append(args, string(raw))...)
}

// execOne fails with ErrNotFound when nothing was written, which is also how a
// row belonging to another organisation reads.
func (p *Postgres) execOne(query string, args ...any) error {
	res, err := p.db.Exec(query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) ListRoutines(orgID, serverID string) ([]model.Routine, error) {
	return queryDocs[model.Routine](p, `SELECT doc FROM routines WHERE org_id=$1 AND server_id=$2 ORDER BY doc->>'created_at'`, orgID, serverID)
}

func (p *Postgres) GetRoutine(orgID, id string) (*model.Routine, error) {
	return queryDoc[model.Routine](p, `SELECT doc FROM routines WHERE org_id=$1 AND id=$2`, orgID, id)
}

func (p *Postgres) SaveRoutine(r *model.Routine) error {
	return p.execDoc(`
		INSERT INTO routines(id,org_id,server_id,doc) VALUES($1,$2,$3,$4)
		ON CONFLICT (id) DO UPDATE SET doc=EXCLUDED.doc WHERE routines.org_id=EXCLUDED.org_id`,
		r, r.ID, r.OrgID, r.ServerID)
}

func (p *Postgres) DeleteRoutine(orgID, id string) error {
	return p.execOne(`DELETE FROM routines WHERE org_id=$1 AND id=$2`, orgID, id)
}

func (p *Postgres) SaveRun(r *model.RoutineRun) error {
	err := p.execDoc(`
		INSERT INTO routine_runs(id,org_id,server_id,status,started_at,doc) VALUES($1,$2,$3,$4,$5,$6)
		ON CONFLICT (id) DO UPDATE SET status=EXCLUDED.status,doc=EXCLUDED.doc WHERE routine_runs.org_id=EXCLUDED.org_id`,
		r, r.ID, r.OrgID, r.ServerID, string(r.Status), r.StartedAt)
	if err != nil || r.Status == model.RunRunning {
		return err
	}
	_, err = p.db.Exec(`
		DELETE FROM routine_runs WHERE server_id=$1 AND status<>'running' AND id NOT IN
			(SELECT id FROM routine_runs WHERE server_id=$1 ORDER BY started_at DESC LIMIT $2)`, r.ServerID, RunsKept)
	return err
}

func (p *Postgres) GetRun(orgID, id string) (*model.RoutineRun, error) {
	return queryDoc[model.RoutineRun](p, `SELECT doc FROM routine_runs WHERE org_id=$1 AND id=$2`, orgID, id)
}

func (p *Postgres) ListRuns(orgID, serverID string, limit int) ([]model.RoutineRun, error) {
	out, err := queryDocs[model.RoutineRun](p, `
		SELECT doc FROM routine_runs WHERE org_id=$1 AND server_id=$2 ORDER BY started_at DESC LIMIT $3`, orgID, serverID, limit)
	for i := range out {
		withoutOutput(&out[i])
	}
	return out, err
}

func (p *Postgres) ListActiveRuns() ([]model.RoutineRun, error) {
	return queryDocs[model.RoutineRun](p, `SELECT doc FROM routine_runs WHERE status='running'`)
}

func (p *Postgres) GetServerAccess(orgID, serverID string) (*model.ServerAccess, error) {
	return queryDoc[model.ServerAccess](p, `SELECT doc FROM server_access WHERE org_id=$1 AND server_id=$2`, orgID, serverID)
}

func (p *Postgres) SaveServerAccess(a *model.ServerAccess) error {
	return p.execDoc(`
		INSERT INTO server_access(server_id,org_id,doc) VALUES($1,$2,$3)
		ON CONFLICT (server_id) DO UPDATE SET doc=EXCLUDED.doc WHERE server_access.org_id=EXCLUDED.org_id`,
		a, a.ServerID, a.OrgID)
}

func (p *Postgres) DeleteServerAccess(orgID, serverID string) error {
	return p.execOne(`DELETE FROM server_access WHERE org_id=$1 AND server_id=$2`, orgID, serverID)
}

func (p *Postgres) GetConsoleLogin(orgID, serverID, userID string) (*model.ServerAccess, error) {
	return queryDoc[model.ServerAccess](p, `SELECT doc FROM console_logins WHERE org_id=$1 AND server_id=$2 AND user_id=$3`, orgID, serverID, userID)
}

func (p *Postgres) SaveConsoleLogin(a *model.ServerAccess) error {
	return p.execDoc(`
		INSERT INTO console_logins(server_id,user_id,org_id,doc) VALUES($1,$2,$3,$4)
		ON CONFLICT (server_id,user_id) DO UPDATE SET doc=EXCLUDED.doc WHERE console_logins.org_id=EXCLUDED.org_id`,
		a, a.ServerID, a.UserID, a.OrgID)
}

func (p *Postgres) DeleteConsoleLogin(orgID, serverID, userID string) error {
	return p.execOne(`DELETE FROM console_logins WHERE org_id=$1 AND server_id=$2 AND user_id=$3`, orgID, serverID, userID)
}

func (p *Postgres) GetTelegramOperator(orgID, userID string) (*model.TelegramOperator, error) {
	return queryDoc[model.TelegramOperator](p, `SELECT doc FROM telegram_operators WHERE org_id=$1 AND user_id=$2`, orgID, userID)
}

func (p *Postgres) FindTelegramOperators(telegramID int64) ([]model.TelegramOperator, error) {
	return queryDocs[model.TelegramOperator](p, `SELECT doc FROM telegram_operators WHERE telegram_id=$1`, telegramID)
}

func (p *Postgres) SaveTelegramOperator(o *model.TelegramOperator) error {
	return p.execDoc(`
		INSERT INTO telegram_operators(org_id,user_id,telegram_id,doc) VALUES($1,$2,$3,$4)
		ON CONFLICT (org_id,user_id) DO UPDATE SET telegram_id=EXCLUDED.telegram_id,doc=EXCLUDED.doc`,
		o, o.OrgID, o.UserID, o.TelegramID)
}

func (p *Postgres) DeleteTelegramOperator(orgID, userID string) error {
	return p.execOne(`DELETE FROM telegram_operators WHERE org_id=$1 AND user_id=$2`, orgID, userID)
}
