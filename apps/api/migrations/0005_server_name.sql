-- A name the operator gives a server; empty means "show the hostname".
ALTER TABLE servers ADD COLUMN IF NOT EXISTS name TEXT NOT NULL DEFAULT '';
