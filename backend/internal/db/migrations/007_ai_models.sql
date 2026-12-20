-- +goose Up
CREATE TABLE IF NOT EXISTS ai_models (
    id uuid PRIMARY KEY,
    alias text NOT NULL UNIQUE,
    label text NOT NULL,
    description text NOT NULL DEFAULT '',
    kind text NOT NULL CHECK (kind IN ('fake', 'http')),
    base_url text NOT NULL DEFAULT '',
    api_key text NOT NULL DEFAULT '',
    provider_model text NOT NULL DEFAULT '',
    strict boolean NOT NULL DEFAULT false,
    disabled_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS ai_models;
