-- +goose Up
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

CREATE INDEX pipeline_snapshots_project_created_idx ON pipeline_snapshots (project_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS pipeline_snapshots;
