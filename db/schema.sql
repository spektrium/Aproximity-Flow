-- sqlc schema for phase 00. The table definition below must stay identical to
-- the up section of migrations/00001_platform_meta.sql. The migration also
-- inserts the singleton row. This file describes structure only.

CREATE TABLE platform_meta (
    id smallint PRIMARY KEY,
    install_id uuid NOT NULL,
    schema_phase text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT platform_meta_singleton CHECK (id = 1)
);

-- Identity tables must stay identical to the up section of
-- migrations/00002_identity.sql. The migration also inserts bootstrap_state.

CREATE TABLE users (
    id uuid PRIMARY KEY,
    username text NOT NULL,
    email text NOT NULL,
    display_name text NOT NULL,
    password_hash text NOT NULL,
    platform_role text NOT NULL,
    status text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    last_login_at timestamptz,
    CONSTRAINT users_username_unique UNIQUE (username),
    CONSTRAINT users_email_unique UNIQUE (email),
    CONSTRAINT users_platform_role_check CHECK (platform_role IN ('admin', 'member')),
    CONSTRAINT users_status_check CHECK (status IN ('active', 'disabled'))
);

CREATE TABLE sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    token_hash text NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL,
    revoked_at timestamptz,
    CONSTRAINT sessions_token_hash_unique UNIQUE (token_hash)
);

CREATE TABLE bootstrap_state (
    id smallint PRIMARY KEY,
    completed_at timestamptz,
    admin_user_id uuid REFERENCES users (id),
    CONSTRAINT bootstrap_state_singleton CHECK (id = 1)
);

CREATE TABLE organizations (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    slug text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT organizations_slug_unique UNIQUE (slug)
);

CREATE TABLE memberships (
    organization_id uuid NOT NULL REFERENCES organizations (id),
    user_id uuid NOT NULL REFERENCES users (id),
    role text NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (organization_id, user_id),
    CONSTRAINT memberships_role_check CHECK (role IN ('owner', 'admin', 'member'))
);

CREATE TABLE projects (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL,
    slug text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT projects_org_slug_unique UNIQUE (organization_id, slug)
);

CREATE TABLE project_memberships (
    project_id uuid NOT NULL REFERENCES projects (id),
    user_id uuid NOT NULL REFERENCES users (id),
    role text NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (project_id, user_id),
    CONSTRAINT project_memberships_role_check CHECK (role IN ('admin', 'write', 'read'))
);

CREATE TABLE audit_events (
    id uuid PRIMARY KEY,
    actor_id uuid,
    action text NOT NULL,
    target text NOT NULL,
    result text NOT NULL,
    request_id text NOT NULL,
    created_at timestamptz NOT NULL
);

CREATE TABLE pipeline_snapshots (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    source_yaml text NOT NULL,
    compiled jsonb NOT NULL,
    compiler_version text NOT NULL,
    digest text NOT NULL,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL,
    CONSTRAINT pipeline_snapshots_digest_unique UNIQUE (project_id, digest)
);

CREATE TABLE runners (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL,
    tags jsonb NOT NULL,
    concurrency integer NOT NULL,
    status text NOT NULL,
    version text NOT NULL DEFAULT '',
    executor text NOT NULL DEFAULT 'docker',
    protected boolean NOT NULL DEFAULT false,
    draining boolean NOT NULL DEFAULT false,
    last_heartbeat timestamptz,
    created_at timestamptz NOT NULL
);

CREATE TABLE runner_credentials (
    runner_id uuid PRIMARY KEY REFERENCES runners (id),
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz,
    created_at timestamptz NOT NULL
);

CREATE TABLE runner_enrollments (
    id uuid PRIMARY KEY,
    runner_id uuid NOT NULL REFERENCES runners (id),
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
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
    sha text NOT NULL DEFAULT '',
    repository text NOT NULL DEFAULT '',
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL,
    finished_at timestamptz,
    CONSTRAINT pipeline_runs_number_unique UNIQUE (project_id, number)
);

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
    image text NOT NULL DEFAULT '',
    steps jsonb NOT NULL DEFAULT '[]'::jsonb,
    timeout_seconds integer NOT NULL DEFAULT 3600,
    protected boolean NOT NULL DEFAULT false,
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

CREATE TABLE log_chunks (
    attempt_id uuid NOT NULL REFERENCES job_attempts (id),
    sequence bigint NOT NULL,
    byte_offset bigint NOT NULL,
    payload bytea NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (attempt_id, sequence)
);

CREATE TABLE event_outbox (
    id uuid PRIMARY KEY,
    pipeline_id uuid NOT NULL REFERENCES pipeline_runs (id),
    kind text NOT NULL,
    payload jsonb NOT NULL,
    created_at timestamptz NOT NULL
);
