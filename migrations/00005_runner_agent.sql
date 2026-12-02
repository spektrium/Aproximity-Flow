-- +goose Up
ALTER TABLE runners DROP CONSTRAINT runners_status_check;
ALTER TABLE runners ADD CONSTRAINT runners_status_check CHECK (status IN ('online', 'paused', 'offline', 'revoked'));
ALTER TABLE runners ADD COLUMN version text NOT NULL DEFAULT '';
ALTER TABLE runners ADD COLUMN executor text NOT NULL DEFAULT 'docker';
ALTER TABLE runners ADD COLUMN protected boolean NOT NULL DEFAULT false;
ALTER TABLE runners ADD COLUMN draining boolean NOT NULL DEFAULT false;
ALTER TABLE runners ADD COLUMN last_heartbeat timestamptz;

ALTER TABLE runner_credentials ADD COLUMN expires_at timestamptz;

CREATE TABLE runner_enrollments (
    id uuid PRIMARY KEY,
    runner_id uuid NOT NULL REFERENCES runners (id),
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL
);

ALTER TABLE pipeline_runs ADD COLUMN sha text NOT NULL DEFAULT '';
ALTER TABLE pipeline_runs ADD COLUMN repository text NOT NULL DEFAULT '';

ALTER TABLE job_runs ADD COLUMN image text NOT NULL DEFAULT '';
ALTER TABLE job_runs ADD COLUMN steps jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE job_runs ADD COLUMN timeout_seconds integer NOT NULL DEFAULT 3600;
ALTER TABLE job_runs ADD COLUMN protected boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE job_runs DROP COLUMN IF EXISTS protected;
ALTER TABLE job_runs DROP COLUMN IF EXISTS timeout_seconds;
ALTER TABLE job_runs DROP COLUMN IF EXISTS steps;
ALTER TABLE job_runs DROP COLUMN IF EXISTS image;
ALTER TABLE pipeline_runs DROP COLUMN IF EXISTS repository;
ALTER TABLE pipeline_runs DROP COLUMN IF EXISTS sha;
DROP TABLE IF EXISTS runner_enrollments;
ALTER TABLE runner_credentials DROP COLUMN IF EXISTS expires_at;
ALTER TABLE runners DROP COLUMN IF EXISTS last_heartbeat;
ALTER TABLE runners DROP COLUMN IF EXISTS draining;
ALTER TABLE runners DROP COLUMN IF EXISTS protected;
ALTER TABLE runners DROP COLUMN IF EXISTS executor;
ALTER TABLE runners DROP COLUMN IF EXISTS version;
ALTER TABLE runners DROP CONSTRAINT IF EXISTS runners_status_check;
ALTER TABLE runners ADD CONSTRAINT runners_status_check CHECK (status IN ('online', 'paused'));
