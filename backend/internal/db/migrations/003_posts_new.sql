-- +goose Up
ALTER TABLE metrics_snapshots
    ADD COLUMN IF NOT EXISTS posts_new BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE metrics_snapshots
    DROP COLUMN IF EXISTS posts_new;
