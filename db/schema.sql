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
    role text NOT NULL DEFAULT 'configuration',
    CONSTRAINT pipeline_snapshots_digest_unique UNIQUE (project_id, digest),
    CONSTRAINT pipeline_snapshots_role_check CHECK (role IN ('configuration', 'execution'))
);

CREATE INDEX pipeline_snapshots_configuration_idx
    ON pipeline_snapshots (project_id, created_at DESC)
    WHERE role = 'configuration';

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
    session_id uuid,
    session_draining boolean NOT NULL DEFAULT false,
    protocol_floor integer NOT NULL DEFAULT 1,
    executor_healthy boolean,
    server_endpoint text NOT NULL DEFAULT '',
    archived_at timestamptz,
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
    registration_request_id uuid,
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
    trigger_source text NOT NULL DEFAULT '',
    git_ref text NOT NULL DEFAULT '',
    trigger_actor text NOT NULL DEFAULT '',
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
    released_at timestamptz,
    acquire_request_id uuid,
    issued_at timestamptz NOT NULL DEFAULT now(),
    renewed_at timestamptz
);

CREATE UNIQUE INDEX leases_acquire_request_idx ON leases (runner_id, acquire_request_id) WHERE acquire_request_id IS NOT NULL;
CREATE INDEX leases_open_expiry_idx ON leases (expires_at) WHERE released_at IS NULL;
CREATE UNIQUE INDEX job_attempts_active_job_idx ON job_attempts (job_id) WHERE status IN ('leased', 'running');

CREATE TABLE log_chunks (
    attempt_id uuid NOT NULL REFERENCES job_attempts (id),
    sequence bigint NOT NULL,
    byte_offset bigint NOT NULL,
    payload bytea NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (attempt_id, sequence)
);

CREATE TABLE git_integrations (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    created_by uuid NOT NULL REFERENCES users (id),
    provider text NOT NULL,
    name text NOT NULL,
    base_url text NOT NULL,
    ca_pem text NOT NULL DEFAULT '',
    status text NOT NULL,
    capabilities jsonb NOT NULL DEFAULT '[]',
    webhook_secret bytea NOT NULL,
    key_id text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT git_integrations_name_unique UNIQUE (organization_id, provider, name)
);

CREATE TABLE git_credentials (
    integration_id uuid PRIMARY KEY REFERENCES git_integrations (id),
    ciphertext bytea NOT NULL,
    key_id text NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE repositories (
    id uuid PRIMARY KEY,
    integration_id uuid NOT NULL REFERENCES git_integrations (id),
    project_id uuid UNIQUE REFERENCES projects (id),
    external_id text NOT NULL,
    owner text NOT NULL,
    name text NOT NULL,
    clone_url text NOT NULL,
    default_branch text NOT NULL,
    protected_refs jsonb NOT NULL DEFAULT '[]',
    created_at timestamptz NOT NULL,
    CONSTRAINT repositories_external_unique UNIQUE (integration_id, external_id),
    CONSTRAINT repositories_protected_refs_check CHECK (jsonb_typeof(protected_refs) = 'array')
);

CREATE TABLE webhook_deliveries (
    id uuid PRIMARY KEY,
    integration_id uuid NOT NULL REFERENCES git_integrations (id),
    delivery_id text NOT NULL,
    event text NOT NULL,
    detail text NOT NULL,
    pipeline_id uuid REFERENCES pipeline_runs (id),
    created_at timestamptz NOT NULL,
    CONSTRAINT webhook_deliveries_unique UNIQUE (integration_id, delivery_id)
);

CREATE TABLE variables (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    name text NOT NULL,
    value text NOT NULL DEFAULT '',
    ciphertext bytea,
    key_id text NOT NULL DEFAULT '',
    protected boolean NOT NULL,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT variables_name_unique UNIQUE (project_id, name)
);

CREATE TABLE artifacts (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    job_id uuid NOT NULL REFERENCES job_runs (id),
    attempt_id uuid NOT NULL REFERENCES job_attempts (id),
    path text NOT NULL,
    bytes bigint NOT NULL,
    sha256 text NOT NULL,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    CONSTRAINT artifacts_path_unique UNIQUE (attempt_id, path)
);

CREATE TABLE caches (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    name text NOT NULL,
    bytes bigint NOT NULL,
    sha256 text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT caches_name_unique UNIQUE (project_id, name)
);

CREATE TABLE event_outbox (
    id uuid PRIMARY KEY,
    pipeline_id uuid NOT NULL REFERENCES pipeline_runs (id),
    kind text NOT NULL,
    payload jsonb NOT NULL,
    created_at timestamptz NOT NULL
);
