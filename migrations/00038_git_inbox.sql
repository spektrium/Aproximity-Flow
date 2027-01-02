-- +goose Up
-- Empty source_key is reserved for old receipts, whose activation is unknown.
ALTER TABLE webhook_deliveries
    DROP CONSTRAINT webhook_deliveries_unique,
    ADD COLUMN source_key text NOT NULL DEFAULT '',
    ADD COLUMN provider text NOT NULL DEFAULT '',
    ADD COLUMN project_id uuid REFERENCES projects(id),
    ADD COLUMN fingerprint bytea,
    ADD COLUMN git_ref text NOT NULL DEFAULT '',
    ADD COLUMN commit_sha text NOT NULL DEFAULT '',
    ADD COLUMN facts jsonb,
    ADD COLUMN attempts integer NOT NULL DEFAULT 0,
    ADD COLUMN lease_id uuid,
    ADD COLUMN next_try timestamptz,
    ADD COLUMN updated_at timestamptz,
    ADD COLUMN diagnostic text NOT NULL DEFAULT '',
    ADD CONSTRAINT webhook_deliveries_unique UNIQUE (integration_id, delivery_id, source_key),
    ADD CONSTRAINT receipt_fingerprint CHECK (fingerprint IS NULL OR octet_length(fingerprint)=32);
CREATE INDEX webhook_due ON webhook_deliveries (next_try,id) WHERE next_try IS NOT NULL;
CREATE TABLE git_delivery_documents (
    receipt_id uuid NOT NULL REFERENCES webhook_deliveries(id) ON DELETE CASCADE,
    path text NOT NULL,
    outcome text NOT NULL,
    digest text NOT NULL DEFAULT '',
    pipeline_id uuid UNIQUE REFERENCES pipeline_runs(id),
    PRIMARY KEY (receipt_id, path)
);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM webhook_deliveries WHERE fingerprint IS NOT NULL)
        OR EXISTS (SELECT FROM git_delivery_documents) THEN
        RAISE EXCEPTION 'Cannot discard delivery history. Restore a consistent backup.';
    END IF;
END;
$$;
-- +goose StatementEnd
DROP TABLE git_delivery_documents;
ALTER TABLE webhook_deliveries
    DROP CONSTRAINT webhook_deliveries_unique,
    DROP COLUMN source_key, DROP COLUMN provider, DROP COLUMN project_id,
    DROP COLUMN fingerprint, DROP COLUMN git_ref, DROP COLUMN commit_sha,
    DROP COLUMN facts, DROP COLUMN attempts, DROP COLUMN lease_id,
    DROP COLUMN next_try, DROP COLUMN updated_at, DROP COLUMN diagnostic,
    ADD CONSTRAINT webhook_deliveries_unique UNIQUE (integration_id,delivery_id);
