-- +goose Up
CREATE TABLE private_job_objects (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id),
    pipeline_id uuid NOT NULL REFERENCES pipeline_runs(id),
    snapshot_id uuid NOT NULL REFERENCES pipeline_snapshots(id),
    producer_job_id uuid NOT NULL REFERENCES job_runs(id),
    producer_attempt_id uuid NOT NULL REFERENCES job_attempts(id),
    name text NOT NULL,
    path text NOT NULL,
    sha256 text NOT NULL,
    bytes bigint NOT NULL CHECK (bytes > 0),
    backend text NOT NULL CHECK (backend IN ('local', 's3')),
    key_id text NOT NULL,
    protected boolean NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    published_at timestamptz,
    expires_at timestamptz NOT NULL,
    cleanup_claim_until timestamptz
);
CREATE INDEX private_job_objects_project ON private_job_objects (project_id);
CREATE INDEX private_job_objects_attempt ON private_job_objects (producer_attempt_id, name);
CREATE UNIQUE INDEX private_job_objects_published ON private_job_objects (producer_attempt_id, name)
    WHERE published_at IS NOT NULL;
CREATE INDEX private_job_objects_expiry ON private_job_objects (expires_at);

CREATE TABLE private_job_bindings (
    consumer_attempt_id uuid NOT NULL REFERENCES job_attempts(id) ON DELETE CASCADE,
    object_id uuid NOT NULL REFERENCES private_job_objects(id) ON DELETE CASCADE,
    path text NOT NULL,
    PRIMARY KEY (consumer_attempt_id, path)
);
CREATE INDEX private_job_bindings_object ON private_job_bindings (object_id);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM private_job_objects) THEN
        RAISE EXCEPTION 'schema 25 cannot represent private job objects';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE private_job_bindings;
DROP TABLE private_job_objects;
