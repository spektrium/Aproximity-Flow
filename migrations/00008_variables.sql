-- +goose Up
CREATE TABLE variables (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    name text NOT NULL,
    value text NOT NULL DEFAULT '',
    ciphertext bytea,
    key_id text NOT NULL DEFAULT '',
    protected boolean NOT NULL,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT variables_name_unique UNIQUE (project_id, name),
    CONSTRAINT variables_name_check CHECK (name ~ '^[A-Z_][A-Z0-9_]{0,63}$'),
    CONSTRAINT variables_storage_check CHECK ((protected AND ciphertext IS NOT NULL AND value = '') OR (NOT protected AND ciphertext IS NULL))
);

-- +goose Down
DROP TABLE variables;
