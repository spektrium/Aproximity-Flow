-- +goose Up
ALTER TABLE leases ADD COLUMN acquire_request_id uuid;
ALTER TABLE leases ADD COLUMN issued_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE leases ADD COLUMN renewed_at timestamptz;
UPDATE leases l SET issued_at = a.created_at FROM job_attempts a WHERE a.id = l.attempt_id;
CREATE UNIQUE INDEX leases_acquire_request_idx ON leases (runner_id, acquire_request_id) WHERE acquire_request_id IS NOT NULL;
CREATE INDEX leases_open_expiry_idx ON leases (expires_at) WHERE released_at IS NULL;
CREATE UNIQUE INDEX job_attempts_active_job_idx ON job_attempts (job_id) WHERE status IN ('leased', 'running');

-- +goose Down
DROP INDEX job_attempts_active_job_idx;
DROP INDEX leases_open_expiry_idx;
DROP INDEX leases_acquire_request_idx;
ALTER TABLE leases DROP COLUMN acquire_request_id;
ALTER TABLE leases DROP COLUMN renewed_at;
ALTER TABLE leases DROP COLUMN issued_at;
