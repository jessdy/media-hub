-- +goose Up
CREATE TABLE IF NOT EXISTS ai_mcp_servers (
    id uuid PRIMARY KEY,
    name text NOT NULL UNIQUE,
    transport text NOT NULL CHECK (transport IN ('builtin', 'http')),
    endpoint text NOT NULL DEFAULT '',
    token text NOT NULL DEFAULT '',
    tools jsonb NOT NULL DEFAULT '[]',
    status text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'ready', 'error')),
    last_error text NOT NULL DEFAULT '',
    disabled_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS ai_mcp_servers;
