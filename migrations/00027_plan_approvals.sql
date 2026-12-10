-- +goose Up
ALTER TABLE approvals ADD COLUMN plan_binding jsonb;
ALTER TABLE private_job_objects ADD COLUMN plan_report jsonb;
CREATE TABLE infrastructure_plan_origins (
    attempt_id uuid PRIMARY KEY REFERENCES job_attempts(id) ON DELETE CASCADE,
    state_id uuid NOT NULL REFERENCES infrastructure_states(id),
    state_version uuid,
    state_lineage text,
    state_serial bigint
);
CREATE TABLE infrastructure_plan_consumers (
    attempt_id uuid PRIMARY KEY REFERENCES job_attempts(id) ON DELETE CASCADE,
    object_id uuid NOT NULL,
    sha256 text NOT NULL,
    apply_step text NOT NULL,
    plan_report jsonb NOT NULL,
    state_id uuid NOT NULL REFERENCES infrastructure_states(id),
    state_version uuid,
    state_lineage text,
    state_serial bigint
);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM approvals WHERE plan_binding IS NOT NULL)
       OR EXISTS (SELECT 1 FROM infrastructure_plan_origins) THEN
        RAISE EXCEPTION 'schema 26 cannot represent approved infrastructure plans';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE infrastructure_plan_consumers;
DROP TABLE infrastructure_plan_origins;
ALTER TABLE private_job_objects DROP COLUMN plan_report;
ALTER TABLE approvals DROP COLUMN plan_binding;
