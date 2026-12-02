-- +goose Up
CREATE TABLE git_integrations (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    created_by uuid NOT NULL REFERENCES users (id),
    provider text NOT NULL,
    name text NOT NULL,
    base_url text NOT NULL,
    ca_pem text NOT NULL DEFAULT '',
    status text NOT NULL,
    capabilities jsonb NOT NULL DEFAULT '[]',
    webhook_secret bytea NOT NULL,
    key_id text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT git_integrations_provider_check CHECK (provider IN ('gitea', 'forgejo')),
    CONSTRAINT git_integrations_status_check CHECK (status IN ('active', 'disabled')),
    CONSTRAINT git_integrations_name_unique UNIQUE (organization_id, provider, name)
);

CREATE TABLE git_credentials (
    integration_id uuid PRIMARY KEY REFERENCES git_integrations (id) ON DELETE CASCADE,
    ciphertext bytea NOT NULL,
    key_id text NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE repositories (
    id uuid PRIMARY KEY,
    integration_id uuid NOT NULL REFERENCES git_integrations (id) ON DELETE CASCADE,
    project_id uuid UNIQUE REFERENCES projects (id),
    external_id text NOT NULL,
    owner text NOT NULL,
    name text NOT NULL,
    clone_url text NOT NULL,
    default_branch text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT repositories_external_unique UNIQUE (integration_id, external_id)
);

CREATE TABLE webhook_deliveries (
    id uuid PRIMARY KEY,
    integration_id uuid NOT NULL REFERENCES git_integrations (id) ON DELETE CASCADE,
    delivery_id text NOT NULL,
    event text NOT NULL,
    detail text NOT NULL,
    pipeline_id uuid REFERENCES pipeline_runs (id),
    created_at timestamptz NOT NULL,
    CONSTRAINT webhook_deliveries_unique UNIQUE (integration_id, delivery_id)
);

CREATE INDEX webhook_deliveries_integration_idx ON webhook_deliveries (integration_id, created_at);

-- +goose Down
DROP TABLE IF EXISTS webhook_deliveries;
DROP TABLE IF EXISTS repositories;
DROP TABLE IF EXISTS git_credentials;
DROP TABLE IF EXISTS git_integrations;
