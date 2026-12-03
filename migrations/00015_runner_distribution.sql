-- +goose Up
CREATE TABLE instance_settings (
    key text PRIMARY KEY,
    value text NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE distribution_grants (
    id uuid PRIMARY KEY,
    token_hash text NOT NULL UNIQUE,
    os text NOT NULL,
    arch text NOT NULL,
    version text NOT NULL,
    expires_at timestamptz NOT NULL,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL
);

CREATE INDEX distribution_grants_expires_idx ON distribution_grants (expires_at);

-- +goose Down
DROP TABLE IF EXISTS distribution_grants;
DROP TABLE IF EXISTS instance_settings;
