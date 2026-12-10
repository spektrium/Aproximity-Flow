-- +goose Up
CREATE TABLE project_storage_objects (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id),
    name text NOT NULL,
    protected boolean NOT NULL DEFAULT false,
    revision bigint NOT NULL DEFAULT 0,
    current_id uuid,
    deleted_at timestamptz,
    UNIQUE (project_id,name)
);
CREATE TABLE project_storage_versions (
    id uuid PRIMARY KEY,
    object_id uuid NOT NULL REFERENCES project_storage_objects(id),
    sha256 text NOT NULL,
    bytes bigint NOT NULL CHECK (bytes > 0),
    backend text NOT NULL CHECK (backend IN ('local', 's3')),
    key_id text NOT NULL,
    actor_id uuid REFERENCES users(id) ON DELETE SET NULL,
    attempt_id uuid REFERENCES job_attempts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    published_at timestamptz,
    cleanup_claim_until timestamptz,
    UNIQUE (object_id,id)
);
CREATE UNIQUE INDEX project_storage_attempt_publication ON project_storage_versions (object_id,attempt_id)
    WHERE published_at IS NOT NULL AND attempt_id IS NOT NULL;
CREATE INDEX project_storage_history ON project_storage_versions (object_id, published_at DESC);
ALTER TABLE project_storage_objects ADD CONSTRAINT project_storage_current
    FOREIGN KEY (id,current_id) REFERENCES project_storage_versions(object_id,id);

CREATE TABLE project_storage_bindings (
    attempt_id uuid NOT NULL REFERENCES job_attempts(id) ON DELETE CASCADE,
    object_id uuid NOT NULL REFERENCES project_storage_objects(id),
    path text NOT NULL,
    version_id uuid,
    write_revision bigint,
    PRIMARY KEY (attempt_id,path),
    FOREIGN KEY (object_id,version_id) REFERENCES project_storage_versions(object_id,id) ON DELETE CASCADE,
    CHECK ((version_id IS NULL) <> (write_revision IS NULL))
);
CREATE INDEX project_storage_bindings_version ON project_storage_bindings(version_id);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM project_storage_objects) THEN
        RAISE EXCEPTION 'schema 27 cannot represent project storage objects';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE project_storage_bindings;
ALTER TABLE project_storage_objects DROP CONSTRAINT project_storage_current;
DROP TABLE project_storage_versions;
DROP TABLE project_storage_objects;
