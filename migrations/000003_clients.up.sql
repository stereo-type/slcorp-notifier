CREATE TABLE IF NOT EXISTS clients (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id          TEXT UNIQUE NOT NULL,
    client_secret_hash TEXT NOT NULL,
    name               TEXT NOT NULL,
    scopes             TEXT[] NOT NULL DEFAULT '{}',
    revoked_at         TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_clients_client_id ON clients(client_id);
