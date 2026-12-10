-- +goose Up
ALTER TABLE infrastructure_state_versions
    ADD COLUMN cleanup_claim_until timestamptz,
    DROP CONSTRAINT infrastructure_state_versions_attempt_id_fkey,
    DROP CONSTRAINT infrastructure_state_versions_pipeline_id_fkey,
    ADD FOREIGN KEY (attempt_id) REFERENCES job_attempts(id) ON DELETE SET NULL,
    ADD FOREIGN KEY (pipeline_id) REFERENCES pipeline_runs(id) ON DELETE SET NULL;

ALTER TABLE infrastructure_state_credentials
    DROP CONSTRAINT infrastructure_state_credentials_attempt_id_fkey,
    ADD FOREIGN KEY (attempt_id) REFERENCES job_attempts(id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE infrastructure_state_credentials
    DROP CONSTRAINT infrastructure_state_credentials_attempt_id_fkey,
    ADD FOREIGN KEY (attempt_id) REFERENCES job_attempts(id);

ALTER TABLE infrastructure_state_versions
    DROP COLUMN cleanup_claim_until,
    DROP CONSTRAINT infrastructure_state_versions_attempt_id_fkey,
    DROP CONSTRAINT infrastructure_state_versions_pipeline_id_fkey,
    ADD FOREIGN KEY (attempt_id) REFERENCES job_attempts(id),
    ADD FOREIGN KEY (pipeline_id) REFERENCES pipeline_runs(id);
