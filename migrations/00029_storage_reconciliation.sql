-- +goose Up
ALTER TABLE infrastructure_states ADD COLUMN archived_at timestamptz;
ALTER TABLE infrastructure_state_credentials ADD COLUMN revoked_at timestamptz;
ALTER TABLE caches ADD COLUMN expires_at timestamptz;
UPDATE caches SET expires_at=created_at+interval '7 days';
ALTER TABLE caches ALTER COLUMN expires_at SET NOT NULL;
CREATE INDEX caches_expiry ON caches (expires_at);
CREATE TABLE storage_blob_reap (
    backend text NOT NULL CHECK (backend IN ('local', 's3')),
    object_key text NOT NULL,
    delete_after timestamptz NOT NULL,
    claim_until timestamptz,
    PRIMARY KEY (backend,object_key)
);
CREATE INDEX storage_blob_reap_due ON storage_blob_reap (delete_after);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM storage_blob_reap) OR EXISTS (SELECT 1 FROM caches WHERE backend='s3')
       OR EXISTS (SELECT 1 FROM infrastructure_states WHERE archived_at IS NOT NULL)
       OR EXISTS (SELECT 1 FROM infrastructure_state_credentials WHERE revoked_at IS NOT NULL) THEN
        RAISE EXCEPTION 'schema 28 cannot represent pending cleanup, S3 caches, archived state or revoked credentials';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE storage_blob_reap;
ALTER TABLE caches DROP COLUMN expires_at;
ALTER TABLE infrastructure_state_credentials DROP COLUMN revoked_at;
ALTER TABLE infrastructure_states DROP COLUMN archived_at;
