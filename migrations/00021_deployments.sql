-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('environments') IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM pg_attribute
        WHERE attrelid = 'variables'::regclass AND attname = 'description' AND NOT attisdropped
    ) THEN
        RAISE EXCEPTION 'Pre-release deployment schema detected. Restore the backup from before 00020_deployments before upgrading.';
    END IF;
END
$$;
-- +goose StatementEnd

-- Deployment management extends the existing queue. It does not add a second scheduler.

ALTER TABLE runners ADD COLUMN service_abi integer NOT NULL DEFAULT 0;

ALTER TABLE pipeline_runs ADD COLUMN rollback_of uuid;
ALTER TABLE pipeline_runs ADD COLUMN diff_resolution jsonb NOT NULL DEFAULT '{}';

ALTER TABLE artifacts ADD COLUMN backend text NOT NULL DEFAULT 'local';
ALTER TABLE artifacts ADD COLUMN object_key text NOT NULL DEFAULT '';
ALTER TABLE caches ADD COLUMN backend text NOT NULL DEFAULT 'local';
ALTER TABLE caches ADD COLUMN object_key text NOT NULL DEFAULT '';

CREATE INDEX job_runs_queued_idx ON job_runs (pipeline_id, created_at)
    WHERE status = 'queued' AND NOT cancel_requested;

CREATE TABLE environments (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    name text NOT NULL,
    slug text NOT NULL,
    description text NOT NULL DEFAULT '',
    url text NOT NULL DEFAULT '',
    kind text NOT NULL,
    protected boolean NOT NULL DEFAULT false,
    allowed_refs jsonb NOT NULL DEFAULT '[]',
    required_capabilities jsonb NOT NULL DEFAULT '[]',
    network_profile text NOT NULL DEFAULT '',
    deployment_policy jsonb NOT NULL DEFAULT '{}',
    approval_policy jsonb NOT NULL DEFAULT '{}',
    archived_at timestamptz,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT environments_slug_unique UNIQUE (project_id, slug),
    CONSTRAINT environments_name_unique UNIQUE (project_id, name),
    CONSTRAINT environments_kind_check CHECK (kind IN ('development', 'testing', 'staging', 'production', 'custom')),
    CONSTRAINT environments_name_check CHECK (char_length(name) BETWEEN 1 AND 80),
    CONSTRAINT environments_slug_check CHECK (slug ~ '^[a-z][a-z0-9-]{0,40}$')
);

CREATE INDEX environments_project_idx ON environments (project_id, slug);

CREATE TABLE environment_access (
    environment_id uuid NOT NULL REFERENCES environments (id),
    subject_kind text NOT NULL,
    subject_id text NOT NULL,
    permission text NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (environment_id, subject_kind, subject_id, permission),
    CONSTRAINT environment_access_kind_check CHECK (subject_kind IN ('user', 'group', 'service_account')),
    CONSTRAINT environment_access_permission_check CHECK (permission IN ('deploy', 'approve', 'manage'))
);

CREATE TABLE environment_variables (
    id uuid PRIMARY KEY,
    environment_id uuid NOT NULL REFERENCES environments (id),
    name text NOT NULL,
    value text NOT NULL DEFAULT '',
    ciphertext bytea,
    key_id text NOT NULL DEFAULT '',
    protected boolean NOT NULL,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT environment_variables_name_unique UNIQUE (environment_id, name),
    CONSTRAINT environment_variables_name_check CHECK (name ~ '^[A-Z_][A-Z0-9_]{0,63}$'),
    CONSTRAINT environment_variables_storage_check CHECK ((protected AND ciphertext IS NOT NULL AND value = '') OR (NOT protected AND ciphertext IS NULL))
);

CREATE TABLE job_gates (
    job_id uuid PRIMARY KEY REFERENCES job_runs (id) ON DELETE CASCADE,
    environment_id uuid REFERENCES environments (id),
    environment_name text NOT NULL DEFAULT '',
    concurrency_key text NOT NULL DEFAULT '',
    network_profile text NOT NULL DEFAULT '',
    network_enforced text NOT NULL DEFAULT '',
    payload_digest text NOT NULL DEFAULT '',
    policy_revision text NOT NULL DEFAULT '',
    approval_required boolean NOT NULL DEFAULT false,
    services jsonb NOT NULL DEFAULT '[]',
    changes jsonb,
    reason text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL
);

CREATE TABLE approvals (
    id uuid PRIMARY KEY,
    job_id uuid NOT NULL REFERENCES job_runs (id),
    pipeline_id uuid NOT NULL REFERENCES pipeline_runs (id),
    environment_id uuid NOT NULL REFERENCES environments (id),
    snapshot_id uuid NOT NULL,
    commit_sha text NOT NULL DEFAULT '',
    payload_digest text NOT NULL,
    policy_revision text NOT NULL,
    required_count integer NOT NULL,
    prevent_self boolean NOT NULL DEFAULT false,
    separation boolean NOT NULL DEFAULT false,
    expires_at timestamptz,
    status text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT approvals_status_check CHECK (status IN ('pending', 'approved', 'rejected', 'expired', 'revoked')),
    CONSTRAINT approvals_count_check CHECK (required_count > 0)
);

CREATE INDEX approvals_job_idx ON approvals (job_id, created_at DESC);

CREATE TABLE approval_decisions (
    id uuid PRIMARY KEY,
    approval_id uuid NOT NULL REFERENCES approvals (id),
    actor_id uuid NOT NULL REFERENCES users (id),
    decision text NOT NULL,
    comment text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    CONSTRAINT approval_decisions_decision_check CHECK (decision IN ('approve', 'reject', 'revoke')),
    CONSTRAINT approval_decisions_actor_unique UNIQUE (approval_id, actor_id, decision)
);

CREATE TABLE deployments (
    id uuid PRIMARY KEY,
    environment_id uuid NOT NULL REFERENCES environments (id),
    pipeline_id uuid NOT NULL REFERENCES pipeline_runs (id),
    job_id uuid NOT NULL REFERENCES job_runs (id),
    attempt_id uuid,
    commit_sha text NOT NULL DEFAULT '',
    artifact_refs jsonb NOT NULL DEFAULT '[]',
    image_digest text NOT NULL DEFAULT '',
    initiator uuid,
    approvers jsonb NOT NULL DEFAULT '[]',
    started_at timestamptz,
    finished_at timestamptz,
    result text NOT NULL DEFAULT '',
    health text NOT NULL DEFAULT 'unknown',
    health_detail text NOT NULL DEFAULT '',
    previous_id uuid REFERENCES deployments (id),
    url text NOT NULL DEFAULT '',
    kind text NOT NULL DEFAULT 'deploy',
    created_at timestamptz NOT NULL,
    CONSTRAINT deployments_kind_check CHECK (kind IN ('deploy', 'rollback')),
    CONSTRAINT deployments_health_check CHECK (health IN ('unknown', 'healthy', 'unhealthy'))
);

CREATE INDEX deployments_environment_idx ON deployments (environment_id, created_at DESC);
CREATE INDEX deployments_attempt_idx ON deployments (attempt_id);

ALTER TABLE pipeline_runs
    ADD CONSTRAINT pipeline_runs_rollback_fk FOREIGN KEY (rollback_of) REFERENCES deployments (id);

CREATE TABLE resource_locks (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    lock_key text NOT NULL,
    environment_id uuid REFERENCES environments (id),
    holder_job_id uuid REFERENCES job_runs (id),
    holder_attempt_id uuid,
    state text NOT NULL,
    reason text NOT NULL DEFAULT '',
    acquired_at timestamptz,
    released_at timestamptz,
    CONSTRAINT resource_locks_state_check CHECK (state IN ('held', 'unknown', 'released'))
);

CREATE UNIQUE INDEX resource_locks_active_idx ON resource_locks (project_id, lock_key)
    WHERE state IN ('held', 'unknown');

CREATE TABLE network_profile_grants (
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    name text NOT NULL,
    enabled boolean NOT NULL,
    PRIMARY KEY (organization_id, name)
);

CREATE TABLE instance_trust (
    id integer PRIMARY KEY DEFAULT 1,
    ca_pem text NOT NULL DEFAULT '',
    http_proxy text NOT NULL DEFAULT '',
    https_proxy text NOT NULL DEFAULT '',
    no_proxy text NOT NULL DEFAULT '',
    registry_ca_pem text NOT NULL DEFAULT '',
    git_ca_pem text NOT NULL DEFAULT '',
    job_ca_pem text NOT NULL DEFAULT '',
    ssh_known_hosts text NOT NULL DEFAULT '',
    private_dns text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL,
    CONSTRAINT instance_trust_singleton CHECK (id = 1)
);

CREATE TABLE storage_settings (
    id integer PRIMARY KEY DEFAULT 1,
    backend text NOT NULL DEFAULT 'local',
    endpoint text NOT NULL DEFAULT '',
    bucket text NOT NULL DEFAULT '',
    region text NOT NULL DEFAULT '',
    prefix text NOT NULL DEFAULT '',
    path_style boolean NOT NULL DEFAULT true,
    updated_at timestamptz NOT NULL,
    CONSTRAINT storage_settings_singleton CHECK (id = 1),
    CONSTRAINT storage_settings_backend_check CHECK (backend IN ('local', 's3'))
);

-- +goose Down
ALTER TABLE pipeline_runs DROP CONSTRAINT IF EXISTS pipeline_runs_rollback_fk;
DROP TABLE IF EXISTS storage_settings;
DROP TABLE IF EXISTS instance_trust;
DROP TABLE IF EXISTS network_profile_grants;
DROP TABLE IF EXISTS resource_locks;
DROP TABLE IF EXISTS deployments;
DROP TABLE IF EXISTS approval_decisions;
DROP TABLE IF EXISTS approvals;
DROP TABLE IF EXISTS job_gates;
DROP TABLE IF EXISTS environment_variables;
DROP TABLE IF EXISTS environment_access;
DROP TABLE IF EXISTS environments;
DROP INDEX IF EXISTS job_runs_queued_idx;
ALTER TABLE caches DROP COLUMN IF EXISTS object_key;
ALTER TABLE caches DROP COLUMN IF EXISTS backend;
ALTER TABLE artifacts DROP COLUMN IF EXISTS object_key;
ALTER TABLE artifacts DROP COLUMN IF EXISTS backend;
ALTER TABLE pipeline_runs DROP COLUMN IF EXISTS diff_resolution;
ALTER TABLE pipeline_runs DROP COLUMN IF EXISTS rollback_of;
ALTER TABLE runners DROP COLUMN IF EXISTS service_abi;
