-- +goose Up
CREATE TABLE artifacts (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    job_id uuid NOT NULL REFERENCES job_runs (id),
    attempt_id uuid NOT NULL REFERENCES job_attempts (id),
    path text NOT NULL,
    bytes bigint NOT NULL,
    sha256 text NOT NULL,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    CONSTRAINT artifacts_path_unique UNIQUE (attempt_id, path),
    CONSTRAINT artifacts_bytes_check CHECK (bytes > 0)
);

CREATE TABLE caches (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects (id),
    name text NOT NULL,
    bytes bigint NOT NULL,
    sha256 text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT caches_name_unique UNIQUE (project_id, name),
    CONSTRAINT caches_bytes_check CHECK (bytes > 0)
);

-- +goose Down
DROP TABLE caches;
DROP TABLE artifacts;
