-- +goose Up
-- Execution snapshots are input-resolved plans. They are not the active configuration.
ALTER TABLE pipeline_snapshots
    ADD COLUMN role text NOT NULL DEFAULT 'configuration';

ALTER TABLE pipeline_snapshots
    ADD CONSTRAINT pipeline_snapshots_role_check CHECK (role IN ('configuration', 'execution'));

CREATE INDEX pipeline_snapshots_configuration_idx
    ON pipeline_snapshots (project_id, created_at DESC)
    WHERE role = 'configuration';

-- Protected refs are an administrative policy. An empty list protects nothing.
ALTER TABLE repositories
    ADD COLUMN protected_refs jsonb NOT NULL DEFAULT '[]';

ALTER TABLE repositories
    ADD CONSTRAINT repositories_protected_refs_check CHECK (jsonb_typeof(protected_refs) = 'array');

-- +goose Down
ALTER TABLE repositories DROP CONSTRAINT IF EXISTS repositories_protected_refs_check;
ALTER TABLE repositories DROP COLUMN IF EXISTS protected_refs;
DROP INDEX IF EXISTS pipeline_snapshots_configuration_idx;
ALTER TABLE pipeline_snapshots DROP CONSTRAINT IF EXISTS pipeline_snapshots_role_check;
ALTER TABLE pipeline_snapshots DROP COLUMN IF EXISTS role;
