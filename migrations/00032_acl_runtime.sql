-- +goose Up
ALTER TABLE access_roles DROP CONSTRAINT IF EXISTS access_roles_permissions_check;
ALTER TABLE access_roles ADD CONSTRAINT access_roles_permissions_check CHECK (
    permissions <@ ARRAY[
        'project.read','pipeline.read','pipeline.write','artifact.read','job.logs.read',
        'pipeline.run','pipeline.retry','pipeline.cancel','job.manual.run','pipeline.run_protected',
        'schedule.manage','variable.manage','secret.metadata','secret.manage',
        'environment.manage','environment.deploy','environment.approve',
        'storage.project.read','storage.project.write','storage.project.manage','storage.private_data.inspect',
        'state.read','state.write','state.manage','state.force_unlock','audit.read'
    ]::text[]
);

ALTER TABLE job_runs ADD COLUMN operator_id uuid REFERENCES users (id);
ALTER TABLE job_runs ADD COLUMN operator_action text NOT NULL DEFAULT '';
ALTER TABLE job_runs ADD COLUMN queued_at timestamptz;
ALTER TABLE job_attempts ADD COLUMN operator_id uuid REFERENCES users (id);
ALTER TABLE job_attempts ADD COLUMN initiator_id uuid REFERENCES users (id);

ALTER TABLE pipeline_schedules ADD COLUMN paused boolean NOT NULL DEFAULT false;
ALTER TABLE pipeline_schedules ADD COLUMN last_skip_reason text NOT NULL DEFAULT '';
ALTER TABLE pipeline_schedules ADD COLUMN last_skip_at timestamptz;

DROP VIEW effective_project_memberships;
DROP VIEW project_sources;

CREATE VIEW project_sources AS
SELECT project_id,user_id,role,'direct' AS source,NULL::uuid AS binding_id,ARRAY[]::text[] AS permissions FROM project_memberships
UNION ALL
SELECT p.id,coalesce(b.user_id,gm.user_id),
    CASE WHEN b.builtin='manager' THEN 'write' ELSE coalesce(b.builtin,'read') END,
    CASE WHEN b.subject_group IS NOT NULL THEN 'group-share' ELSE b.scope END,b.id,
    CASE WHEN b.builtin='manager' THEN ARRAY['group.manage']::text[] ELSE coalesce(r.permissions,ARRAY[]::text[]) END
FROM access_bindings b
JOIN projects p ON p.organization_id=b.organization_id AND (b.project_id IS NULL OR b.project_id=p.id)
LEFT JOIN access_bindings gm ON gm.group_id=b.subject_group
LEFT JOIN access_roles r ON r.id=b.role_id
LEFT JOIN group_tree t ON t.id=p.group_id AND t.ancestor=b.group_id
WHERE current_setting('aflow.hierarchy',true)='on'
AND (b.subject_group IS NULL OR gm.user_id IS NOT NULL)
AND (b.group_id IS NULL OR t.id IS NOT NULL);

CREATE VIEW effective_project_memberships AS
SELECT s.project_id,s.user_id,
    CASE WHEN bool_or(s.role='admin') THEN 'admin' WHEN bool_or(s.role='write') THEN 'write' ELSE 'read' END AS role,
    array_remove(array_agg(DISTINCT permission),NULL) AS permissions
FROM project_sources s JOIN users u ON u.id=s.user_id AND u.status='active'
LEFT JOIN LATERAL unnest(s.permissions) permission ON true
GROUP BY s.project_id,s.user_id;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS(SELECT FROM access_groups) OR EXISTS(SELECT FROM access_roles) OR EXISTS(SELECT FROM access_bindings) THEN
        RAISE EXCEPTION 'schema 31 cannot represent expanded access roles or operator attribution';
    END IF;
    IF EXISTS(SELECT FROM job_runs WHERE operator_id IS NOT NULL) OR EXISTS(SELECT FROM job_attempts WHERE operator_id IS NOT NULL) THEN
        RAISE EXCEPTION 'schema 31 cannot represent expanded access roles or operator attribution';
    END IF;
    IF EXISTS(SELECT FROM access_roles WHERE NOT (permissions <@ ARRAY['pipeline.run','pipeline.retry','pipeline.cancel','job.manual.run']::text[])) THEN
        RAISE EXCEPTION 'schema 31 cannot represent expanded access roles or operator attribution';
    END IF;
END $$;
-- +goose StatementEnd

DROP VIEW effective_project_memberships;
DROP VIEW project_sources;

CREATE VIEW project_sources AS
SELECT project_id,user_id,role,'direct' AS source,NULL::uuid AS binding_id,ARRAY[]::text[] AS permissions FROM project_memberships
UNION ALL
SELECT p.id,coalesce(b.user_id,gm.user_id),
    CASE WHEN b.builtin='manager' THEN 'admin' ELSE coalesce(b.builtin,'read') END,
    CASE WHEN b.subject_group IS NOT NULL THEN 'group-share' ELSE b.scope END,b.id,coalesce(r.permissions,ARRAY[]::text[])
FROM access_bindings b
JOIN projects p ON p.organization_id=b.organization_id AND (b.project_id IS NULL OR b.project_id=p.id)
LEFT JOIN access_bindings gm ON gm.group_id=b.subject_group
LEFT JOIN access_roles r ON r.id=b.role_id
LEFT JOIN group_tree t ON t.id=p.group_id AND t.ancestor=b.group_id
WHERE current_setting('aflow.hierarchy',true)='on'
AND (b.subject_group IS NULL OR gm.user_id IS NOT NULL)
AND (b.group_id IS NULL OR t.id IS NOT NULL);

CREATE VIEW effective_project_memberships AS
SELECT s.project_id,s.user_id,
    CASE WHEN bool_or(s.role='admin') THEN 'admin' WHEN bool_or(s.role='write') THEN 'write' ELSE 'read' END AS role,
    array_remove(array_agg(DISTINCT permission),NULL) AS permissions
FROM project_sources s JOIN users u ON u.id=s.user_id AND u.status='active'
LEFT JOIN LATERAL unnest(s.permissions) permission ON true
GROUP BY s.project_id,s.user_id;

ALTER TABLE pipeline_schedules DROP COLUMN IF EXISTS last_skip_at;
ALTER TABLE pipeline_schedules DROP COLUMN IF EXISTS last_skip_reason;
ALTER TABLE pipeline_schedules DROP COLUMN IF EXISTS paused;
ALTER TABLE job_attempts DROP COLUMN IF EXISTS initiator_id;
ALTER TABLE job_attempts DROP COLUMN IF EXISTS operator_id;
ALTER TABLE job_runs DROP COLUMN IF EXISTS queued_at;
ALTER TABLE job_runs DROP COLUMN IF EXISTS operator_action;
ALTER TABLE job_runs DROP COLUMN IF EXISTS operator_id;

ALTER TABLE access_roles DROP CONSTRAINT IF EXISTS access_roles_permissions_check;
ALTER TABLE access_roles ADD CONSTRAINT access_roles_permissions_check CHECK (
    permissions <@ ARRAY['pipeline.run','pipeline.retry','pipeline.cancel','job.manual.run']::text[]
);
