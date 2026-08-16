CREATE TABLE attachments (
    id            BIGSERIAL PRIMARY KEY,
    uploader_id   BIGINT NOT NULL REFERENCES users(id),
    target_type   TEXT NOT NULL DEFAULT '',
    target_id     BIGINT NOT NULL DEFAULT 0,
    original_name TEXT NOT NULL,
    storage_key   TEXT NOT NULL UNIQUE,
    content_type  TEXT NOT NULL,
    size          BIGINT NOT NULL,
    sha256        TEXT NOT NULL DEFAULT '',
    width         INTEGER,
    height        INTEGER,
    kind          TEXT NOT NULL DEFAULT 'file',
    status        TEXT NOT NULL DEFAULT 'pending',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at    TIMESTAMPTZ
);

CREATE INDEX idx_attachments_uploader ON attachments (uploader_id, deleted_at);
CREATE INDEX idx_attachments_target ON attachments (target_type, target_id, deleted_at);
CREATE INDEX idx_attachments_status ON attachments (status, deleted_at);
