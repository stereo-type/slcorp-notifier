-- notifications
CREATE TABLE IF NOT EXISTS notifications (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key TEXT UNIQUE,
    user_id         TEXT NOT NULL,
    type            TEXT NOT NULL,
    priority        TEXT NOT NULL DEFAULT 'normal',
    status          TEXT NOT NULL DEFAULT 'queued',
    template_id     UUID,
    data            JSONB,
    bulk_id         UUID,
    scheduled_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_notifications_user_id   ON notifications(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_bulk_id   ON notifications(bulk_id);
CREATE INDEX IF NOT EXISTS idx_notifications_scheduled ON notifications(scheduled_at) WHERE status = 'scheduled';

-- notification_channels
CREATE TABLE IF NOT EXISTS notification_channels (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    notification_id UUID NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
    channel         TEXT NOT NULL,
    provider        TEXT,
    status          TEXT NOT NULL DEFAULT 'queued',
    external_id     TEXT,
    error_message   TEXT,
    attempts        INT NOT NULL DEFAULT 0,
    sent_at         TIMESTAMPTZ,
    delivered_at    TIMESTAMPTZ,
    opened_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_notification_channels_notification_id ON notification_channels(notification_id);

-- templates
CREATE TABLE IF NOT EXISTS templates (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    type        TEXT NOT NULL,
    channel     TEXT NOT NULL,
    version     INT NOT NULL DEFAULT 1,
    subject     TEXT,
    body_html   TEXT,
    body_text   TEXT,
    variables   JSONB,
    is_active   BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (type, channel, version)
);

-- user_preferences
CREATE TABLE IF NOT EXISTS user_preferences (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      TEXT NOT NULL,
    type_pattern TEXT NOT NULL,
    channels     TEXT[] NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, type_pattern)
);

CREATE INDEX IF NOT EXISTS idx_user_preferences_user_id ON user_preferences(user_id);

-- user_quiet_hours
CREATE TABLE IF NOT EXISTS user_quiet_hours (
    user_id     TEXT PRIMARY KEY,
    enabled     BOOLEAN NOT NULL DEFAULT false,
    timezone    TEXT NOT NULL DEFAULT 'UTC',
    start_time  TIME NOT NULL,
    end_time    TIME NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- user_optouts
CREATE TABLE IF NOT EXISTS user_optouts (
    user_id      TEXT NOT NULL,
    type_pattern TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, type_pattern)
);

-- bulk_jobs
CREATE TABLE IF NOT EXISTS bulk_jobs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key TEXT UNIQUE,
    type            TEXT NOT NULL,
    template_id     UUID REFERENCES templates(id),
    data            JSONB,
    total           INT NOT NULL DEFAULT 0,
    sent            INT NOT NULL DEFAULT 0,
    failed          INT NOT NULL DEFAULT 0,
    status          TEXT NOT NULL DEFAULT 'pending',
    scheduled_at    TIMESTAMPTZ,
    started_at      TIMESTAMPTZ,
    completed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- attachments
CREATE TABLE IF NOT EXISTS attachments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    filename     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes   BIGINT NOT NULL,
    storage_key  TEXT NOT NULL,
    expires_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- notification_attachments
CREATE TABLE IF NOT EXISTS notification_attachments (
    notification_id UUID NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
    attachment_id   UUID NOT NULL REFERENCES attachments(id) ON DELETE CASCADE,
    PRIMARY KEY (notification_id, attachment_id)
);

-- Добавить FK после создания обеих таблиц
ALTER TABLE notifications
    ADD CONSTRAINT fk_notifications_template FOREIGN KEY (template_id) REFERENCES templates(id),
    ADD CONSTRAINT fk_notifications_bulk     FOREIGN KEY (bulk_id)     REFERENCES bulk_jobs(id);
