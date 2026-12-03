-- +goose Up
-- A project can keep more than one pipeline. The id is stable for a path and source.
CREATE TABLE pipeline_definitions (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    path text NOT NULL,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    source_kind text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    missing boolean NOT NULL DEFAULT false,
    snapshot_id uuid REFERENCES pipeline_snapshots (id),
    commit_sha text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT pipeline_definitions_source_check CHECK (source_kind IN ('git', 'managed')),
    CONSTRAINT pipeline_definitions_path_unique UNIQUE (project_id, source_kind, path)
);

CREATE INDEX pipeline_definitions_project_idx ON pipeline_definitions (project_id, path);

ALTER TABLE pipeline_schedules
    ADD COLUMN definition_id uuid REFERENCES pipeline_definitions (id);

ALTER TABLE pipeline_runs
    ADD COLUMN definition_id uuid REFERENCES pipeline_definitions (id);

-- +goose Down
ALTER TABLE pipeline_runs DROP COLUMN IF EXISTS definition_id;
ALTER TABLE pipeline_schedules DROP COLUMN IF EXISTS definition_id;
DROP TABLE IF EXISTS pipeline_definitions;
