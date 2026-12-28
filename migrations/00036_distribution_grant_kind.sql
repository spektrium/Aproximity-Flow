-- +goose Up
-- Download grants live for 15 minutes. Existing rows have no artifact kind, so
-- they are revoked instead of guessing whether a grant was issued for a DEB or a binary.
DELETE FROM distribution_grants;

ALTER TABLE distribution_grants
    ADD COLUMN kind text NOT NULL DEFAULT 'binary',
    ADD COLUMN sha256 text NOT NULL DEFAULT '',
    ADD COLUMN source text NOT NULL DEFAULT 'custom';

ALTER TABLE distribution_grants
    ALTER COLUMN kind DROP DEFAULT,
    ALTER COLUMN sha256 DROP DEFAULT,
    ALTER COLUMN source DROP DEFAULT;

ALTER TABLE distribution_grants
    ADD CONSTRAINT distribution_grants_kind_check CHECK (kind IN ('binary', 'deb')),
    ADD CONSTRAINT distribution_grants_source_check CHECK (source IN ('custom'));

-- +goose Down
ALTER TABLE distribution_grants
    DROP CONSTRAINT IF EXISTS distribution_grants_kind_check,
    DROP CONSTRAINT IF EXISTS distribution_grants_source_check,
    DROP COLUMN IF EXISTS kind,
    DROP COLUMN IF EXISTS sha256,
    DROP COLUMN IF EXISTS source;
