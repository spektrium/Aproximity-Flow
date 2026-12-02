-- +goose Up
CREATE TABLE runners (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL,
    tags jsonb NOT NULL,
    concurrency integer NOT NULL,
    status text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT runners_concurrency_check CHECK (concurrency > 0),
    CONSTRAINT runners_status_check CHECK (status IN ('online', 'paused'))
);

CREATE TABLE runner_credentials (
    runner_id uuid PRIMARY KEY REFERENCES runners (id),
    token_hash text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL
);

CREATE TABLE pipeline_runs (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    snapshot_id uuid NOT NULL REFERENCES pipeline_snapshots (id),
    number integer NOT NULL,
    status text NOT NULL,
    cancel_requested boolean NOT NULL,
    idempotency_key text NOT NULL DEFAULT '',
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL,
    finished_at timestamptz,
    CONSTRAINT pipeline_runs_number_unique UNIQUE (project_id, number)
);

CREATE UNIQUE INDEX pipeline_runs_idempotency_idx ON pipeline_runs (project_id, idempotency_key) WHERE idempotency_key <> '';

CREATE TABLE job_runs (
    id uuid PRIMARY KEY,
    pipeline_id uuid NOT NULL REFERENCES pipeline_runs (id),
    name text NOT NULL,
    stage text NOT NULL,
    status text NOT NULL,
    manual boolean NOT NULL,
    optional boolean NOT NULL,
    allow_failure boolean NOT NULL,
    needs jsonb NOT NULL,
    tags jsonb NOT NULL,
    version integer NOT NULL,
    cancel_requested boolean NOT NULL,
    created_at timestamptz NOT NULL,
    finished_at timestamptz,
    CONSTRAINT job_runs_name_unique UNIQUE (pipeline_id, name)
);

CREATE TABLE job_attempts (
    id uuid PRIMARY KEY,
    job_id uuid NOT NULL REFERENCES job_runs (id),
    number integer NOT NULL,
    status text NOT NULL,
    fencing_epoch bigint NOT NULL,
    result text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    finished_at timestamptz,
    CONSTRAINT job_attempts_number_unique UNIQUE (job_id, number)
);

CREATE TABLE leases (
    id uuid PRIMARY KEY,
    attempt_id uuid NOT NULL UNIQUE REFERENCES job_attempts (id),
    runner_id uuid NOT NULL REFERENCES runners (id),
    fencing_epoch bigint NOT NULL,
    expires_at timestamptz NOT NULL,
    released_at timestamptz
);

CREATE TABLE event_outbox (
    id uuid PRIMARY KEY,
    pipeline_id uuid NOT NULL REFERENCES pipeline_runs (id),
    kind text NOT NULL,
    payload jsonb NOT NULL,
    created_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS event_outbox;
DROP TABLE IF EXISTS leases;
DROP TABLE IF EXISTS job_attempts;
DROP TABLE IF EXISTS job_runs;
DROP TABLE IF EXISTS pipeline_runs;
DROP TABLE IF EXISTS runner_credentials;
DROP TABLE IF EXISTS runners;
