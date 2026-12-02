-- +goose Up
ALTER TABLE runners ADD COLUMN session_id uuid;
ALTER TABLE runners ADD COLUMN session_draining boolean NOT NULL DEFAULT false;
ALTER TABLE runners ADD COLUMN protocol_floor integer NOT NULL DEFAULT 1;
ALTER TABLE runners ADD COLUMN executor_healthy boolean;
ALTER TABLE runner_enrollments ADD COLUMN registration_request_id uuid;

ALTER TABLE runners ADD COLUMN server_endpoint text NOT NULL DEFAULT '';
ALTER TABLE runners ADD COLUMN archived_at timestamptz;

-- +goose Down
ALTER TABLE runners DROP COLUMN archived_at;
ALTER TABLE runners DROP COLUMN server_endpoint;
ALTER TABLE runner_enrollments DROP COLUMN registration_request_id;
ALTER TABLE runners DROP COLUMN executor_healthy;
ALTER TABLE runners DROP COLUMN protocol_floor;
ALTER TABLE runners DROP COLUMN session_draining;
ALTER TABLE runners DROP COLUMN session_id;
