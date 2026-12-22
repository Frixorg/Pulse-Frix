-- The SSH console login a person saved for a server, so it works on every
-- device they sign in on. The private key inside doc is encrypted by the API.

CREATE TABLE IF NOT EXISTS console_logins (
    server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    user_id   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    org_id    TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    doc       JSONB NOT NULL,
    PRIMARY KEY (server_id, user_id)
);
