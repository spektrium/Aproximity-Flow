-- +goose Up
-- Trust is a server decision stored with the run. The reason is a stable code, never a secret.
ALTER TABLE pipeline_runs
    ADD COLUMN trust_reason text NOT NULL DEFAULT '';

ALTER TABLE pipeline_runs
    ADD COLUMN protected boolean NOT NULL DEFAULT false;

-- A schedule may name one protected ref. Authorization is recorded when an
-- owner or admin saves the snapshot and is checked again when the minute fires.
ALTER TABLE pipeline_schedules
    ADD COLUMN git_ref text NOT NULL DEFAULT '';

ALTER TABLE pipeline_schedules
    ADD COLUMN trust_authorized boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE pipeline_schedules DROP COLUMN IF EXISTS trust_authorized;
ALTER TABLE pipeline_schedules DROP COLUMN IF EXISTS git_ref;
ALTER TABLE pipeline_runs DROP COLUMN IF EXISTS protected;
ALTER TABLE pipeline_runs DROP COLUMN IF EXISTS trust_reason;
