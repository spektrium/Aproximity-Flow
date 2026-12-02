-- +goose Up
CREATE TABLE pipeline_schedules (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    snapshot_id uuid NOT NULL REFERENCES pipeline_snapshots (id),
    schedule_key text NOT NULL,
    cron text NOT NULL,
    timezone text NOT NULL,
    active boolean NOT NULL,
    version integer NOT NULL,
    misfire text NOT NULL DEFAULT 'skip',
    actor_id uuid NOT NULL REFERENCES users (id),
    last_occurrence timestamptz,
    next_occurrence timestamptz,
    CONSTRAINT pipeline_schedules_key_unique UNIQUE (project_id, schedule_key),
    CONSTRAINT pipeline_schedules_misfire_check CHECK (misfire = 'skip'),
    CONSTRAINT pipeline_schedules_version_check CHECK (version > 0)
);

CREATE INDEX pipeline_schedules_active_idx ON pipeline_schedules (project_id) WHERE active;

-- +goose Down
DROP TABLE IF EXISTS pipeline_schedules;
