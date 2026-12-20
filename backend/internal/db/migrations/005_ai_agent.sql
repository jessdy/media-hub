-- +goose Up
-- Agent module. Reuses accounts.id. Does not alter existing business tables.

CREATE TABLE IF NOT EXISTS ai_accounts (
    id uuid PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    platform text NOT NULL,
    display_name text NOT NULL,
    external_id text CHECK (external_id IS NULL OR length(trim(external_id)) > 0),
    profile jsonb NOT NULL DEFAULT '{}',
    profile_version int NOT NULL DEFAULT 1,
    connection_state text NOT NULL DEFAULT 'local'
        CHECK (connection_state IN ('local','connected','expired')),
    connection_ref text,
    disabled_at timestamptz,
    last_claimed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS ai_accounts_platform_ext
    ON ai_accounts (platform, external_id) WHERE external_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS ai_materials (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL REFERENCES ai_accounts(id) ON DELETE CASCADE,
    title text NOT NULL DEFAULT '',
    body text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ai_materials_account ON ai_materials(account_id, created_at);

CREATE TABLE IF NOT EXISTS ai_batches (
    id uuid PRIMARY KEY,
    brief text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS ai_definitions (
    id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('agent','skill','team')),
    name text NOT NULL,
    current_version int NOT NULL CHECK (current_version > 0),
    disabled_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id),
    UNIQUE (kind, name)
);

CREATE TABLE IF NOT EXISTS ai_revisions (
    definition_id uuid NOT NULL,
    version int NOT NULL CHECK (version > 0),
    spec jsonb NOT NULL,
    sha256 text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (definition_id, version),
    FOREIGN KEY (definition_id) REFERENCES ai_definitions(id)
);

ALTER TABLE ai_definitions DROP CONSTRAINT IF EXISTS ai_current_revision_fk;
ALTER TABLE ai_definitions ADD CONSTRAINT ai_current_revision_fk
    FOREIGN KEY (id, current_version)
    REFERENCES ai_revisions(definition_id, version)
    DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE IF NOT EXISTS ai_sessions (
    id uuid NOT NULL,
    account_id uuid NOT NULL REFERENCES ai_accounts(id),
    agent_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id),
    UNIQUE (id, account_id, agent_id),
    FOREIGN KEY (agent_id) REFERENCES ai_definitions(id)
);

CREATE TABLE IF NOT EXISTS ai_runs (
    id uuid NOT NULL,
    account_id uuid NOT NULL REFERENCES ai_accounts(id),
    session_id uuid,
    batch_id uuid REFERENCES ai_batches(id),
    target_kind text NOT NULL CHECK (target_kind IN ('agent','team')),
    target_id uuid NOT NULL,
    target_version int NOT NULL,
    snapshot jsonb NOT NULL,
    input jsonb NOT NULL,
    result jsonb,
    error_code text,
    status text NOT NULL CHECK (status IN ('queued','running','waiting_approval',
        'succeeded','failed','rejected','expired','cancelled')),
    next_seq bigint NOT NULL DEFAULT 0,
    deadline_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    PRIMARY KEY (id),
    UNIQUE (id, account_id),
    UNIQUE (batch_id, account_id),
    CHECK (batch_id IS NULL OR target_kind='team'),
    CHECK ((target_kind='agent') = (session_id IS NOT NULL)),
    FOREIGN KEY (target_id, target_version) REFERENCES ai_revisions(definition_id, version),
    FOREIGN KEY (session_id, account_id, target_id) REFERENCES ai_sessions(id, account_id, agent_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS ai_one_open_session ON ai_runs(session_id)
    WHERE session_id IS NOT NULL AND status IN ('queued','running','waiting_approval');
CREATE INDEX IF NOT EXISTS ai_account_queue ON ai_runs(account_id, created_at, id)
    WHERE status IN ('queued','running');
CREATE INDEX IF NOT EXISTS ai_history ON ai_runs(session_id, created_at, id);
CREATE INDEX IF NOT EXISTS ai_deadline ON ai_runs(deadline_at) WHERE ended_at IS NULL;

CREATE TABLE IF NOT EXISTS ai_steps (
    run_id uuid NOT NULL,
    id uuid NOT NULL,
    node_key text NOT NULL,
    agent_id uuid,
    agent_version int,
    input jsonb NOT NULL,
    result jsonb,
    error_code text,
    status text NOT NULL CHECK (status IN ('ready','running','retry_wait',
        'waiting','succeeded','failed','cancelled')),
    attempt int NOT NULL DEFAULT 0 CHECK (attempt >= 0),
    available_at timestamptz NOT NULL DEFAULT now(),
    lease_token uuid,
    lease_until timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    PRIMARY KEY (run_id, id),
    UNIQUE (run_id, node_key),
    CHECK ((agent_id IS NULL) = (agent_version IS NULL)),
    CHECK ((status='running') = (lease_token IS NOT NULL)),
    CHECK ((status='running') = (lease_until IS NOT NULL)),
    FOREIGN KEY (run_id) REFERENCES ai_runs(id),
    FOREIGN KEY (agent_id, agent_version) REFERENCES ai_revisions(definition_id, version)
);
CREATE INDEX IF NOT EXISTS ai_ready ON ai_steps(available_at, run_id)
    WHERE status IN ('ready','retry_wait');
CREATE INDEX IF NOT EXISTS ai_lease ON ai_steps(lease_until) WHERE status='running';

CREATE TABLE IF NOT EXISTS ai_artifacts (
    run_id uuid NOT NULL,
    id uuid NOT NULL,
    step_id uuid NOT NULL,
    kind text NOT NULL,
    body bytea,
    object_key text,
    sha256 text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, id),
    UNIQUE (id),
    UNIQUE (run_id, step_id, kind),
    UNIQUE (run_id, id, sha256),
    CHECK ((body IS NULL) <> (object_key IS NULL)),
    FOREIGN KEY (run_id, step_id) REFERENCES ai_steps(run_id, id)
);

CREATE TABLE IF NOT EXISTS ai_approvals (
    id uuid NOT NULL,
    run_id uuid NOT NULL,
    step_id uuid NOT NULL,
    artifact_id uuid NOT NULL,
    sha256 text NOT NULL,
    status text NOT NULL CHECK (status IN ('pending','approved','revise',
        'rejected','expired','invalidated')),
    expires_at timestamptz NOT NULL,
    decided_by uuid,
    decided_at timestamptz,
    comment text,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id),
    UNIQUE (run_id, step_id),
    UNIQUE (run_id, id, artifact_id),
    FOREIGN KEY (run_id, step_id) REFERENCES ai_steps(run_id, id),
    FOREIGN KEY (run_id, artifact_id, sha256) REFERENCES ai_artifacts(run_id, id, sha256)
);
CREATE UNIQUE INDEX IF NOT EXISTS ai_pending ON ai_approvals(run_id) WHERE status='pending';

CREATE TABLE IF NOT EXISTS ai_drafts (
    run_id uuid NOT NULL,
    id uuid NOT NULL,
    account_id uuid NOT NULL REFERENCES ai_accounts(id),
    approval_id uuid NOT NULL,
    artifact_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id),
    UNIQUE (run_id),
    FOREIGN KEY (run_id, account_id) REFERENCES ai_runs(id, account_id),
    FOREIGN KEY (run_id, approval_id, artifact_id) REFERENCES ai_approvals(run_id, id, artifact_id)
);

CREATE TABLE IF NOT EXISTS ai_memories (
    id uuid NOT NULL,
    account_id uuid NOT NULL REFERENCES ai_accounts(id),
    scope text NOT NULL CHECK (scope IN ('agent','team','account')),
    subject_id uuid NOT NULL,
    memory_key text NOT NULL,
    value text NOT NULL,
    tags text[] NOT NULL DEFAULT '{}',
    source_artifact_id uuid,
    status text NOT NULL CHECK (status IN ('pending','active','superseded','deleted')),
    confirmed_by uuid,
    confirmed_at timestamptz,
    expires_at timestamptz,
    version int NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id),
    CHECK (scope <> 'account' OR subject_id=account_id),
    FOREIGN KEY (source_artifact_id) REFERENCES ai_artifacts(id)
);
CREATE UNIQUE INDEX IF NOT EXISTS ai_live_memory
    ON ai_memories(account_id, scope, subject_id, memory_key)
    WHERE status='active';

CREATE TABLE IF NOT EXISTS ai_events (
    run_id uuid NOT NULL,
    seq bigint NOT NULL,
    event_type text NOT NULL,
    payload jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, seq),
    FOREIGN KEY (run_id) REFERENCES ai_runs(id)
);

CREATE TABLE IF NOT EXISTS ai_requests (
    scope_key text NOT NULL,
    route text NOT NULL,
    idem_key text NOT NULL CHECK (length(idem_key) BETWEEN 1 AND 128),
    request_hash text NOT NULL,
    http_status int,
    response jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (scope_key, route, idem_key)
);

CREATE TABLE IF NOT EXISTS ai_usage (
    call_id uuid NOT NULL,
    run_id uuid NOT NULL,
    step_id uuid NOT NULL,
    attempt int NOT NULL,
    kind text NOT NULL,
    provider_request_id text,
    resource_name text NOT NULL,
    price_snapshot jsonb NOT NULL,
    status text NOT NULL CHECK (status IN ('reserved','settled','released','unknown')),
    reserved_tokens bigint NOT NULL CHECK (reserved_tokens >= 0),
    input_tokens bigint CHECK (input_tokens >= 0),
    output_tokens bigint CHECK (output_tokens >= 0),
    reserved_micros bigint NOT NULL CHECK (reserved_micros >= 0),
    cost_micros bigint CHECK (cost_micros >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    settled_at timestamptz,
    PRIMARY KEY (call_id),
    FOREIGN KEY (run_id, step_id) REFERENCES ai_steps(run_id, id)
);
CREATE INDEX IF NOT EXISTS ai_run_usage ON ai_usage(run_id, step_id, status);

-- +goose Down
ALTER TABLE IF EXISTS ai_definitions DROP CONSTRAINT IF EXISTS ai_current_revision_fk;
DROP TABLE IF EXISTS ai_usage;
DROP TABLE IF EXISTS ai_requests;
DROP TABLE IF EXISTS ai_events;
DROP TABLE IF EXISTS ai_memories;
DROP TABLE IF EXISTS ai_drafts;
DROP TABLE IF EXISTS ai_approvals;
DROP TABLE IF EXISTS ai_artifacts;
DROP TABLE IF EXISTS ai_steps;
DROP TABLE IF EXISTS ai_runs;
DROP TABLE IF EXISTS ai_sessions;
DROP TABLE IF EXISTS ai_revisions;
DROP TABLE IF EXISTS ai_definitions;
DROP TABLE IF EXISTS ai_batches;
DROP TABLE IF EXISTS ai_materials;
DROP TABLE IF EXISTS ai_accounts;
