-- +goose Up
ALTER TABLE runners ADD COLUMN module_abi integer NOT NULL DEFAULT 0;

CREATE TABLE step_executions (
    attempt_id uuid NOT NULL REFERENCES job_attempts (id) ON DELETE CASCADE,
    execution_id text NOT NULL,
    parent_id text NOT NULL DEFAULT '',
    phase text NOT NULL DEFAULT '',
    module text NOT NULL DEFAULT '',
    version text NOT NULL DEFAULT '',
    context text NOT NULL DEFAULT '',
    status text NOT NULL,
    side_effect text NOT NULL DEFAULT '',
    exit_code integer,
    recovery text NOT NULL DEFAULT '',
    started_at timestamptz,
    finished_at timestamptz,
    PRIMARY KEY (attempt_id, execution_id)
);

CREATE TABLE job_outputs (
    job_id uuid NOT NULL REFERENCES job_runs (id) ON DELETE CASCADE,
    name text NOT NULL,
    value text NOT NULL,
    sensitive boolean NOT NULL DEFAULT false,
    PRIMARY KEY (job_id, name)
);

CREATE TABLE module_policies (
    organization_id uuid PRIMARY KEY REFERENCES organizations (id) ON DELETE CASCADE,
    document jsonb NOT NULL,
    updated_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS module_policies;
DROP TABLE IF EXISTS job_outputs;
DROP TABLE IF EXISTS step_executions;
ALTER TABLE runners DROP COLUMN IF EXISTS module_abi;
