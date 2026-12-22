-- Routines: saved commands an operator runs on a server with one click, from
-- the dashboard or the Telegram bot.

BEGIN;

CREATE TABLE IF NOT EXISTS routines (
    id        TEXT PRIMARY KEY,
    org_id    TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    doc       JSONB NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_routines_server ON routines(org_id, server_id);

-- No foreign key to routines: the history outlives a deleted routine.
CREATE TABLE IF NOT EXISTS routine_runs (
    id         TEXT PRIMARY KEY,
    org_id     TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    server_id  TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    status     TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    doc        JSONB NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_routine_runs_server ON routine_runs(org_id, server_id, started_at DESC);
CREATE INDEX IF NOT EXISTS idx_routine_runs_active ON routine_runs(status) WHERE status = 'running';

-- The login routines use. The private key inside doc is encrypted by the API.
CREATE TABLE IF NOT EXISTS server_access (
    server_id TEXT PRIMARY KEY REFERENCES servers(id) ON DELETE CASCADE,
    org_id    TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    doc       JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS telegram_operators (
    org_id      TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    telegram_id BIGINT NOT NULL,
    doc         JSONB NOT NULL,
    PRIMARY KEY (org_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_telegram_operators_tid ON telegram_operators(telegram_id);

COMMIT;
