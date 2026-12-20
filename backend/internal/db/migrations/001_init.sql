-- +goose Up
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE IF NOT EXISTS accounts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    platform        TEXT NOT NULL CHECK (platform IN ('xhs', 'wechat_mp', 'baijiahao', 'toutiao', 'x')),
    display_name    TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'expired'
                    CHECK (status IN ('login_ok', 'expired', 'disabled', 'pending')),
    obscura_identity TEXT NOT NULL UNIQUE,
    fingerprint_seed BIGINT NOT NULL,
    storage_path    TEXT NOT NULL,
    proxy_url       TEXT,
    timezone        TEXT DEFAULT 'Asia/Shanghai',
    meta            JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_login_at   TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_accounts_platform ON accounts(platform);
CREATE INDEX IF NOT EXISTS idx_accounts_status ON accounts(status);

CREATE TABLE IF NOT EXISTS account_credentials (
    account_id  UUID PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    app_id      TEXT,
    app_secret  TEXT,
    api_key     TEXT,
    api_secret  TEXT,
    access_token TEXT,
    refresh_token TEXT,
    extra       JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS posts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title           TEXT NOT NULL DEFAULT '',
    body            TEXT NOT NULL DEFAULT '',
    cover_path      TEXT,
    media_paths     JSONB NOT NULL DEFAULT '[]'::jsonb,
    platform_fields JSONB NOT NULL DEFAULT '{}'::jsonb,
    status          TEXT NOT NULL DEFAULT 'draft'
                    CHECK (status IN ('draft', 'ready', 'archived')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS publish_tasks (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    post_id       UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    account_id    UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    scheduled_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    status        TEXT NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'running', 'success', 'failed', 'cancelled')),
    remote_url    TEXT,
    error         TEXT,
    started_at    TIMESTAMPTZ,
    finished_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_publish_tasks_status ON publish_tasks(status);
CREATE INDEX IF NOT EXISTS idx_publish_tasks_scheduled ON publish_tasks(scheduled_at);

CREATE TABLE IF NOT EXISTS metrics_snapshots (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id    UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    post_id       UUID REFERENCES posts(id) ON DELETE SET NULL,
    metric_date   DATE NOT NULL,
    followers     BIGINT NOT NULL DEFAULT 0,
    views         BIGINT NOT NULL DEFAULT 0,
    likes         BIGINT NOT NULL DEFAULT 0,
    comments      BIGINT NOT NULL DEFAULT 0,
    shares        BIGINT NOT NULL DEFAULT 0,
    raw           JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_metrics_account_day
    ON metrics_snapshots (account_id, metric_date) WHERE post_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_metrics_account_post_day
    ON metrics_snapshots (account_id, post_id, metric_date) WHERE post_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_metrics_account_date ON metrics_snapshots(account_id, metric_date);

CREATE TABLE IF NOT EXISTS jobs (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    type       TEXT NOT NULL,
    payload    JSONB NOT NULL DEFAULT '{}'::jsonb,
    run_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    status     TEXT NOT NULL DEFAULT 'pending'
               CHECK (status IN ('pending', 'running', 'done', 'failed')),
    attempts   INT NOT NULL DEFAULT 0,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_jobs_poll ON jobs(status, run_at);

-- +goose Down
DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS metrics_snapshots;
DROP TABLE IF EXISTS publish_tasks;
DROP TABLE IF EXISTS posts;
DROP TABLE IF EXISTS account_credentials;
DROP TABLE IF EXISTS accounts;
