-- +goose Up
CREATE TABLE infrastructure_states (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    current_id uuid,
    lineage text,
    serial bigint,
    lock_id text,
    lock_credential_id uuid,
    lock_payload jsonb,
    UNIQUE (project_id, name),
    CHECK ((lock_id IS NULL) = (lock_credential_id IS NULL)),
    CHECK ((lock_id IS NULL) = (lock_payload IS NULL)),
    CHECK ((lineage IS NULL) = (serial IS NULL))
);

CREATE TABLE infrastructure_state_versions (
    id uuid PRIMARY KEY,
    state_id uuid NOT NULL REFERENCES infrastructure_states (id),
    actor_id uuid NOT NULL REFERENCES users (id),
    attempt_id uuid REFERENCES job_attempts (id),
    pipeline_id uuid REFERENCES pipeline_runs (id),
    lock_id uuid,
    serial bigint NOT NULL CHECK (serial >= 0),
    lineage text NOT NULL,
    bytes bigint NOT NULL CHECK (bytes > 0),
    sha256 text NOT NULL,
    backend text NOT NULL CHECK (backend IN ('local', 's3')),
    key_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    UNIQUE (state_id, id)
);
CREATE INDEX infrastructure_state_history ON infrastructure_state_versions
    (state_id, published_at DESC, id) WHERE published_at IS NOT NULL;
CREATE INDEX infrastructure_state_pending ON infrastructure_state_versions
    (created_at) WHERE published_at IS NULL;
ALTER TABLE infrastructure_states ADD CONSTRAINT infrastructure_state_current
    FOREIGN KEY (id, current_id) REFERENCES infrastructure_state_versions (state_id, id);

CREATE TABLE infrastructure_state_credentials (
    id uuid PRIMARY KEY,
    state_id uuid NOT NULL REFERENCES infrastructure_states (id),
    actor_id uuid NOT NULL REFERENCES users (id),
    token_hash text NOT NULL UNIQUE,
    attempt_id uuid UNIQUE REFERENCES job_attempts (id),
    writable boolean NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX infrastructure_state_credentials_expiry ON infrastructure_state_credentials (expires_at);

CREATE TABLE infrastructure_state_lock_ids (
    state_id uuid NOT NULL REFERENCES infrastructure_states (id),
    lock_id uuid NOT NULL,
    PRIMARY KEY (state_id, lock_id)
);

CREATE VIEW infrastructure_state_live_attempts AS
SELECT a.id, pr.project_id, pr.created_by, pr.snapshot_id, j.name AS job_name
FROM job_attempts a
JOIN job_runs j ON j.id=a.job_id
JOIN pipeline_runs pr ON pr.id=j.pipeline_id
JOIN leases l ON l.attempt_id=a.id AND l.fencing_epoch=a.fencing_epoch
JOIN runners r ON r.id=l.runner_id
JOIN runner_credentials rc ON rc.runner_id=r.id
WHERE a.status IN ('leased','running') AND l.released_at IS NULL AND l.expires_at>clock_timestamp()
  AND r.status IN ('online','paused') AND r.archived_at IS NULL AND r.protected
  AND (rc.expires_at IS NULL OR rc.expires_at>clock_timestamp())
  AND j.protected AND pr.protected AND NOT j.cancel_requested AND NOT pr.cancel_requested
  AND pr.trigger_source<>'pull_request' AND pr.git_ref LIKE 'refs/%' AND pr.git_ref NOT LIKE 'refs/pull/%';

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM infrastructure_states) THEN
        RAISE EXCEPTION 'schema 23 cannot represent infrastructure states';
    END IF;
END
$$;
-- +goose StatementEnd
DROP VIEW infrastructure_state_live_attempts;
DROP TABLE infrastructure_state_lock_ids;
DROP TABLE infrastructure_state_credentials;
ALTER TABLE infrastructure_states DROP CONSTRAINT infrastructure_state_current;
DROP TABLE infrastructure_state_versions;
DROP TABLE infrastructure_states;
