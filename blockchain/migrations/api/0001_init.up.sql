CREATE TABLE users (
    id            UUID PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('ADMIN', 'AUDITOR')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE idempotency_keys (
    actor        TEXT NOT NULL,
    key          TEXT NOT NULL,
    request_hash CHAR(64) NOT NULL,
    tx_hash      CHAR(64) NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (actor, key)
);

CREATE TABLE files (
    sha256       CHAR(64) PRIMARY KEY,
    file_name    TEXT NOT NULL,
    mime         TEXT NOT NULL,
    size_bytes   BIGINT NOT NULL,
    uploaded_by  TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE citizen_reports (
    id           UUID PRIMARY KEY,
    project_id   TEXT NOT NULL,
    category     TEXT NOT NULL,
    description  TEXT NOT NULL,
    contact      TEXT,
    photo_sha256 CHAR(64),
    content_hash CHAR(64) NOT NULL,
    tx_hash      CHAR(64),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_citizen_reports_project_created ON citizen_reports (project_id, created_at DESC);
