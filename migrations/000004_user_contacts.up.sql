CREATE TABLE IF NOT EXISTS user_contacts (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    TEXT NOT NULL,
    type       TEXT NOT NULL,
    data       JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_user_contacts_user_id ON user_contacts(user_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_user_contacts_user_type ON user_contacts(user_id, type);
