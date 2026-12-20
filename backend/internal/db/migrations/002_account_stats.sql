-- +goose Up
ALTER TABLE metrics_snapshots
    ADD COLUMN IF NOT EXISTS following BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS posts BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE metrics_snapshots
    DROP COLUMN IF EXISTS following,
    DROP COLUMN IF EXISTS posts;
