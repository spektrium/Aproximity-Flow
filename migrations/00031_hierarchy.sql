-- +goose Up
CREATE TABLE access_groups (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations(id),
    parent_id uuid,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    slug text NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,62}$'),
    description text NOT NULL DEFAULT '' CHECK (length(description)<=500),
    UNIQUE (organization_id,id),
    UNIQUE (organization_id,slug),
    FOREIGN KEY (organization_id,parent_id) REFERENCES access_groups(organization_id,id),
    CHECK (parent_id IS DISTINCT FROM id)
);
CREATE INDEX access_children ON access_groups(organization_id,parent_id);
ALTER TABLE projects ADD COLUMN group_id uuid,
    ADD UNIQUE (organization_id,id),
    ADD FOREIGN KEY (organization_id,group_id) REFERENCES access_groups(organization_id,id);
CREATE INDEX project_group ON projects(organization_id,group_id);

-- +goose StatementBegin
CREATE FUNCTION check_group_path() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM id FROM organizations WHERE id=NEW.organization_id FOR UPDATE;
    IF EXISTS (
        WITH RECURSIVE tree(id,parent_id,depth) AS (
            SELECT id,parent_id,1 FROM access_groups WHERE organization_id=NEW.organization_id AND id=NEW.id
            UNION ALL
            SELECT g.id,g.parent_id,t.depth+1 FROM tree t JOIN access_groups g ON g.parent_id=t.id
            WHERE t.depth<=8
        ), ancestors(id,parent_id,depth) AS (
            SELECT id,parent_id,1 FROM access_groups WHERE id=NEW.parent_id
            UNION ALL
            SELECT g.id,g.parent_id,a.depth+1 FROM ancestors a JOIN access_groups g ON g.id=a.parent_id
            WHERE a.depth<=8
        )
        SELECT 1 WHERE (SELECT max(depth) FROM tree)+coalesce((SELECT max(depth) FROM ancestors),0)>8
    ) THEN
        RAISE EXCEPTION 'invalid group path' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER group_path AFTER INSERT OR UPDATE OF parent_id ON access_groups
    FOR EACH ROW EXECUTE FUNCTION check_group_path();

CREATE TABLE access_roles (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations(id),
    name text NOT NULL CHECK(length(name) BETWEEN 1 AND 80),
    description text NOT NULL DEFAULT '' CHECK(length(description)<=500),
    scope text NOT NULL CHECK(scope IN ('organization','group','project')),
    permissions text[] NOT NULL CHECK (permissions <@ ARRAY['pipeline.run','pipeline.retry','pipeline.cancel','job.manual.run']::text[]),
    UNIQUE(organization_id,name),
    UNIQUE(organization_id,id,scope)
);
CREATE TABLE access_bindings (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    user_id uuid,
    subject_group uuid,
    group_id uuid,
    project_id uuid,
    scope text GENERATED ALWAYS AS (CASE WHEN group_id IS NOT NULL THEN 'group' WHEN project_id IS NOT NULL THEN 'project' ELSE 'organization' END) STORED,
    builtin text CHECK (builtin IN ('read','write','admin','manager')),
    role_id uuid,
    CHECK(num_nonnulls(user_id,subject_group)=1 AND num_nonnulls(group_id,project_id)<=1 AND num_nonnulls(builtin,role_id)=1),
    CHECK(subject_group IS NULL OR project_id IS NOT NULL),
    CHECK(builtin IS DISTINCT FROM 'manager' OR group_id IS NOT NULL),
    FOREIGN KEY(organization_id,user_id) REFERENCES memberships(organization_id,user_id) ON DELETE CASCADE,
    FOREIGN KEY(organization_id,subject_group) REFERENCES access_groups(organization_id,id),
    FOREIGN KEY(organization_id,group_id) REFERENCES access_groups(organization_id,id),
    FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
    FOREIGN KEY(organization_id,role_id,scope) REFERENCES access_roles(organization_id,id,scope)
);
CREATE UNIQUE INDEX binding_subject ON access_bindings(organization_id,coalesce(user_id,subject_group),scope,coalesce(group_id,project_id,organization_id),coalesce(builtin,role_id::text), (user_id IS NULL));
CREATE INDEX binding_user ON access_bindings(user_id,organization_id);
CREATE INDEX binding_group ON access_bindings(group_id,user_id);
CREATE INDEX binding_project ON access_bindings(project_id);
CREATE INDEX binding_role ON access_bindings(role_id);
CREATE VIEW group_tree AS
WITH RECURSIVE paths(id,ancestor,depth) AS (
    SELECT id,id,1 FROM access_groups
    UNION ALL
    SELECT p.id,g.parent_id,p.depth+1 FROM paths p JOIN access_groups g ON g.id=p.ancestor
    WHERE g.parent_id IS NOT NULL AND p.depth<8
) SELECT * FROM paths;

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

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS(SELECT FROM access_groups) OR EXISTS(SELECT FROM access_roles) OR EXISTS(SELECT FROM access_bindings) THEN
        RAISE EXCEPTION 'schema 30 cannot represent hierarchical access';
    END IF;
END $$;
-- +goose StatementEnd
DROP VIEW effective_project_memberships, project_sources, group_tree;
DROP TABLE access_bindings, access_roles;
ALTER TABLE projects DROP COLUMN group_id, DROP CONSTRAINT projects_organization_id_id_key;
DROP TABLE access_groups;
DROP FUNCTION check_group_path();
