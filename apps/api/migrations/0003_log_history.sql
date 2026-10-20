-- Append-only container log history, so the Logs page can show past days and
-- weeks instead of only the latest tail. The agent re-sends an overlapping
-- tail every cycle, so exact duplicates are dropped by the unique index.
-- Pruned by the app to store.HistoryRetention.

BEGIN;

CREATE TABLE IF NOT EXISTS log_history (
    org_id     TEXT NOT NULL,
    server_id  TEXT NOT NULL,
    ts         TIMESTAMPTZ NOT NULL,
    source     TEXT NOT NULL,
    stream     TEXT NOT NULL DEFAULT '',
    message    TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_log_history_dedup
    ON log_history(org_id, server_id, source, ts, md5(message));
CREATE INDEX IF NOT EXISTS idx_log_history_lookup
    ON log_history(org_id, server_id, ts DESC);

COMMIT;
