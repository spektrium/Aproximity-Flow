-- +goose Up
ALTER TABLE git_integrations DROP CONSTRAINT git_integrations_provider_check;
ALTER TABLE git_integrations ADD CONSTRAINT git_integrations_provider_check CHECK (provider IN ('gitea', 'forgejo', 'github'));
ALTER TABLE git_integrations ADD COLUMN auth_type text NOT NULL DEFAULT 'personal_access_token';
ALTER TABLE git_integrations ADD CONSTRAINT git_integrations_auth_check CHECK (auth_type IN ('personal_access_token', 'service_account'));
ALTER TABLE git_integrations ADD COLUMN last_sync_at timestamptz;
ALTER TABLE git_integrations ADD COLUMN last_success_at timestamptz;
ALTER TABLE git_integrations ADD COLUMN last_error text NOT NULL DEFAULT '';
ALTER TABLE git_integrations ADD COLUMN provider_version text NOT NULL DEFAULT '';
ALTER TABLE git_integrations ADD COLUMN identity_login text NOT NULL DEFAULT '';

ALTER TABLE repositories ALTER COLUMN integration_id DROP NOT NULL;
ALTER TABLE repositories ADD COLUMN private boolean NOT NULL DEFAULT false;
ALTER TABLE repositories ADD COLUMN archived boolean NOT NULL DEFAULT false;
ALTER TABLE repositories ADD COLUMN html_url text NOT NULL DEFAULT '';
ALTER TABLE repositories ADD COLUMN full_name text NOT NULL DEFAULT '';
ALTER TABLE repositories ADD COLUMN pipeline_path text NOT NULL DEFAULT '';
ALTER TABLE repositories ADD COLUMN binding text NOT NULL DEFAULT 'integration';
ALTER TABLE repositories ADD COLUMN updated_at timestamptz;
ALTER TABLE repositories ADD COLUMN removed_at timestamptz;
ALTER TABLE repositories ADD CONSTRAINT repositories_binding_check CHECK (binding IN ('integration', 'manual'));

CREATE TABLE webhook_registrations (
    id uuid PRIMARY KEY,
    repository_id uuid NOT NULL UNIQUE REFERENCES repositories (id) ON DELETE CASCADE,
    integration_id uuid NOT NULL REFERENCES git_integrations (id) ON DELETE CASCADE,
    external_hook_id text NOT NULL,
    status text NOT NULL,
    last_error text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT webhook_registrations_status_check CHECK (status IN ('active', 'error'))
);

-- +goose Down
DROP TABLE IF EXISTS webhook_registrations;
ALTER TABLE repositories DROP CONSTRAINT IF EXISTS repositories_binding_check;
ALTER TABLE repositories DROP COLUMN IF EXISTS removed_at;
ALTER TABLE repositories DROP COLUMN IF EXISTS updated_at;
ALTER TABLE repositories DROP COLUMN IF EXISTS binding;
ALTER TABLE repositories DROP COLUMN IF EXISTS pipeline_path;
ALTER TABLE repositories DROP COLUMN IF EXISTS full_name;
ALTER TABLE repositories DROP COLUMN IF EXISTS html_url;
ALTER TABLE repositories DROP COLUMN IF EXISTS archived;
ALTER TABLE repositories DROP COLUMN IF EXISTS private;
ALTER TABLE repositories ALTER COLUMN integration_id SET NOT NULL;
ALTER TABLE git_integrations DROP CONSTRAINT IF EXISTS git_integrations_auth_check;
ALTER TABLE git_integrations DROP COLUMN IF EXISTS identity_login;
ALTER TABLE git_integrations DROP COLUMN IF EXISTS provider_version;
ALTER TABLE git_integrations DROP COLUMN IF EXISTS last_error;
ALTER TABLE git_integrations DROP COLUMN IF EXISTS last_success_at;
ALTER TABLE git_integrations DROP COLUMN IF EXISTS last_sync_at;
ALTER TABLE git_integrations DROP COLUMN IF EXISTS auth_type;
ALTER TABLE git_integrations DROP CONSTRAINT IF EXISTS git_integrations_provider_check;
ALTER TABLE git_integrations ADD CONSTRAINT git_integrations_provider_check CHECK (provider IN ('gitea', 'forgejo'));
