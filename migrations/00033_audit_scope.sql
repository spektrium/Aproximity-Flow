-- +goose Up
-- Historical identifiers intentionally have no cascading foreign keys.
ALTER TABLE audit_events ADD COLUMN project_id uuid, ADD COLUMN organization_id uuid;

-- Only interpret targets emitted by the corresponding resource family.
-- Never infer scope from arbitrary text (notably a failed login name).
-- +goose StatementBegin
CREATE FUNCTION capture_audit_scope() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    resource uuid;
BEGIN
    resource := substring(NEW.target FROM '^([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:$|[ /:])')::uuid;
    IF resource IS NULL THEN RETURN NEW; END IF;
    CASE
        WHEN NEW.action LIKE 'identity.project.%' OR NEW.action LIKE 'variables.%'
          OR NEW.action IN ('artifacts.delete','git.protected_refs','git.repository.import','git.repository.manual','engine.run')
            THEN NEW.project_id := resource;
        WHEN NEW.action LIKE 'engine.run.%' THEN
            SELECT project_id INTO NEW.project_id FROM pipeline_runs WHERE id=resource;
        WHEN NEW.action LIKE 'engine.job.%' THEN
            SELECT r.project_id INTO NEW.project_id FROM job_runs j JOIN pipeline_runs r ON r.id=j.pipeline_id WHERE j.id=resource;
        WHEN NEW.action='engine.protected_grant' THEN
            SELECT r.project_id INTO NEW.project_id FROM job_attempts a JOIN job_runs j ON j.id=a.job_id
                JOIN pipeline_runs r ON r.id=j.pipeline_id WHERE a.id=resource;
        WHEN NEW.action LIKE 'engine.schedule.%' THEN
            SELECT project_id INTO NEW.project_id FROM pipeline_schedules WHERE id=resource;
        WHEN NEW.action LIKE 'deploy.environment.%' THEN
            SELECT project_id INTO NEW.project_id FROM environments WHERE id=resource;
        WHEN NEW.action LIKE 'deploy.approval.%' THEN
            SELECT r.project_id INTO NEW.project_id FROM approvals a JOIN pipeline_runs r ON r.id=a.pipeline_id WHERE a.id=resource;
        WHEN NEW.action='deploy.lock.force_release' THEN
            SELECT project_id INTO NEW.project_id FROM resource_locks WHERE id=resource;
        WHEN NEW.action='compiler.definition' THEN
            SELECT project_id INTO NEW.project_id FROM pipeline_definitions WHERE id=resource;
        WHEN NEW.action='compiler.snapshot' THEN
            SELECT project_id INTO NEW.project_id FROM pipeline_snapshots WHERE id=resource;
        WHEN NEW.action LIKE 'state.%' THEN
            SELECT project_id INTO NEW.project_id FROM infrastructure_states WHERE id=resource;
        WHEN NEW.action IN ('project_storage.read','project_storage.publish') THEN
            SELECT o.project_id INTO NEW.project_id FROM project_storage_versions v JOIN project_storage_objects o ON o.id=v.object_id WHERE v.id=resource;
        WHEN starts_with(NEW.action,'project_storage.') THEN
            SELECT project_id INTO NEW.project_id FROM project_storage_objects WHERE id=resource;
        WHEN starts_with(NEW.action,'private_data.') THEN
            SELECT project_id INTO NEW.project_id FROM private_job_objects WHERE id=resource;
        WHEN NEW.action LIKE 'access.%' OR NEW.action LIKE 'identity.member.%'
          OR NEW.action IN ('identity.organization.create','deploy.network.update','runner.manage')
            THEN NEW.organization_id := resource;
        WHEN NEW.action LIKE 'runner.%' OR NEW.action='engine.runner.create' THEN
            SELECT organization_id INTO NEW.organization_id FROM runners WHERE id=resource;
        WHEN NEW.action LIKE 'git.integration.%' OR NEW.action='git.webhook.rotate' THEN
            SELECT organization_id INTO NEW.organization_id FROM git_integrations WHERE id=resource;
        ELSE RETURN NEW;
    END CASE;
    IF NEW.project_id IS NOT NULL THEN
        SELECT organization_id INTO NEW.organization_id FROM projects WHERE id=NEW.project_id;
        IF NOT FOUND THEN NEW.project_id := NULL; END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER audit_scope_backfill BEFORE UPDATE OF target ON audit_events
    FOR EACH ROW EXECUTE FUNCTION capture_audit_scope();
UPDATE audit_events SET target=target WHERE target ~ '^[0-9a-f]{8}-';
DROP TRIGGER audit_scope_backfill ON audit_events;
CREATE TRIGGER audit_scope_insert BEFORE INSERT ON audit_events
    FOR EACH ROW EXECUTE FUNCTION capture_audit_scope();
CREATE INDEX audit_project_cursor_idx ON audit_events (project_id, created_at DESC, id DESC) WHERE project_id IS NOT NULL;
CREATE INDEX audit_cursor_idx ON audit_events (created_at DESC, id DESC);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'schema 32 cannot preserve audit scope. Restore the coordinated pre-upgrade backup';
END $$;
-- +goose StatementEnd
