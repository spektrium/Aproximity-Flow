-- +goose Up
ALTER TABLE variables
    ADD COLUMN allowed_sources text[] NOT NULL DEFAULT '{}',
    ADD COLUMN requires_typed boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT variables_allowed_sources_check CHECK (
        allowed_sources <@ ARRAY['manual','webhook','schedule','rerun','rollback']::text[]
        AND (is_secret OR cardinality(allowed_sources) = 0)
    );

-- The previous schema has no plaintext metadata describing multiline values.
UPDATE variables SET requires_typed = true WHERE is_secret;

ALTER TABLE job_outputs ADD COLUMN attempt_id uuid REFERENCES job_attempts(id) ON DELETE CASCADE;
ALTER TABLE leases ADD COLUMN dependency_outputs jsonb NOT NULL DEFAULT '{}';

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM variables WHERE cardinality(allowed_sources) > 0) OR
       EXISTS (SELECT 1 FROM job_outputs WHERE attempt_id IS NOT NULL) THEN
        RAISE EXCEPTION 'schema 22 cannot represent source policies or attempt-scoped outputs';
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE leases DROP COLUMN dependency_outputs;
ALTER TABLE job_outputs DROP COLUMN attempt_id;
ALTER TABLE variables DROP CONSTRAINT variables_allowed_sources_check, DROP COLUMN requires_typed, DROP COLUMN allowed_sources;
