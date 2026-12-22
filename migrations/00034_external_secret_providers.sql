-- +goose Up
CREATE TABLE secret_provider_network_policy (
    id smallint PRIMARY KEY CHECK (id = 1),
    allow_private boolean NOT NULL DEFAULT false,
    allow_http boolean NOT NULL DEFAULT false,
    allow_loopback boolean NOT NULL DEFAULT false,
    allowed_hosts text[] NOT NULL DEFAULT '{}',
    updated_at timestamptz NOT NULL,
    updated_by uuid REFERENCES users (id)
);
INSERT INTO secret_provider_network_policy (id, updated_at) VALUES (1, NOW());

CREATE TABLE secret_providers (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL,
    provider_type text NOT NULL,
    description text NOT NULL DEFAULT '',
    enabled boolean NOT NULL DEFAULT true,
    public_config jsonb NOT NULL,
    credential_ciphertext bytea NOT NULL,
    credential_key_id text NOT NULL,
    config_revision bigint NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    credentials_rotated_at timestamptz,
    last_test_at timestamptz,
    last_test_result text NOT NULL DEFAULT '',
    last_test_category text NOT NULL DEFAULT '',
    pending_public_config jsonb,
    pending_credential_ciphertext bytea,
    pending_credential_key_id text NOT NULL DEFAULT '',
    CONSTRAINT secret_providers_name_unique UNIQUE (organization_id, name),
    CONSTRAINT secret_providers_type_check CHECK (provider_type = 'infisical'),
    CONSTRAINT secret_providers_name_check CHECK (char_length(name) BETWEEN 1 AND 80),
    CONSTRAINT secret_providers_description_check CHECK (char_length(description) <= 1024),
    CONSTRAINT secret_providers_revision_check CHECK (config_revision >= 1)
);
CREATE INDEX secret_providers_org_idx ON secret_providers (organization_id, name);

CREATE TABLE secret_provider_mappings (
    id uuid PRIMARY KEY,
    provider_id uuid NOT NULL REFERENCES secret_providers (id),
    project_id uuid NOT NULL REFERENCES projects (id),
    external_project_id text NOT NULL,
    allowed_environments text[] NOT NULL DEFAULT '{}',
    allowed_path_prefixes text[] NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT secret_provider_mappings_unique UNIQUE (provider_id, project_id, external_project_id),
    CONSTRAINT secret_provider_mappings_project_check CHECK (char_length(external_project_id) BETWEEN 1 AND 128)
);
CREATE INDEX secret_provider_mappings_project_idx ON secret_provider_mappings (project_id);

ALTER TABLE variables DROP CONSTRAINT variables_storage_check;
ALTER TABLE variables
    ADD COLUMN source_type text NOT NULL DEFAULT 'builtin',
    ADD COLUMN provider_id uuid REFERENCES secret_providers (id),
    ADD COLUMN mapping_id uuid REFERENCES secret_provider_mappings (id),
    ADD COLUMN external_environment text NOT NULL DEFAULT '',
    ADD COLUMN external_path text NOT NULL DEFAULT '',
    ADD COLUMN external_key text NOT NULL DEFAULT '';
ALTER TABLE variables ADD CONSTRAINT variables_source_check CHECK (source_type IN ('builtin', 'external'));
ALTER TABLE variables ADD CONSTRAINT variables_storage_check CHECK (
    (NOT is_secret AND source_type = 'builtin' AND ciphertext IS NULL AND provider_id IS NULL AND mapping_id IS NULL)
    OR (is_secret AND source_type = 'builtin' AND ciphertext IS NOT NULL AND value = '' AND provider_id IS NULL AND mapping_id IS NULL)
    OR (is_secret AND source_type = 'external' AND ciphertext IS NULL AND value = '' AND provider_id IS NOT NULL AND mapping_id IS NOT NULL
        AND external_environment <> '' AND external_path <> '' AND external_key <> '')
);
CREATE INDEX variables_provider_idx ON variables (provider_id) WHERE provider_id IS NOT NULL;
CREATE INDEX variables_mapping_idx ON variables (mapping_id) WHERE mapping_id IS NOT NULL;

CREATE TABLE secret_attempt_deliveries (
    attempt_id uuid NOT NULL REFERENCES job_attempts (id),
    name text NOT NULL,
    digest text NOT NULL,
    delivered_at timestamptz NOT NULL,
    PRIMARY KEY (attempt_id, name)
);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM secret_providers) OR EXISTS (SELECT 1 FROM variables WHERE source_type = 'external') THEN
        RAISE EXCEPTION 'schema 33 cannot represent external secret providers';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE secret_attempt_deliveries;
DROP INDEX variables_mapping_idx;
DROP INDEX variables_provider_idx;
ALTER TABLE variables DROP CONSTRAINT variables_storage_check;
ALTER TABLE variables DROP CONSTRAINT variables_source_check;
ALTER TABLE variables
    DROP COLUMN source_type,
    DROP COLUMN provider_id,
    DROP COLUMN mapping_id,
    DROP COLUMN external_environment,
    DROP COLUMN external_path,
    DROP COLUMN external_key;
ALTER TABLE variables ADD CONSTRAINT variables_storage_check CHECK ((is_secret AND ciphertext IS NOT NULL AND value = '') OR (NOT is_secret AND ciphertext IS NULL));
DROP TABLE secret_provider_mappings;
DROP TABLE secret_providers;
DROP TABLE secret_provider_network_policy;
