-- +goose Up
-- Phase 02 identity. Rollback drops these tables and their rows.
-- platform_meta is unchanged, so readiness stays available after this down.

CREATE TABLE users (
    id uuid PRIMARY KEY,
    username text NOT NULL,
    email text NOT NULL,
    display_name text NOT NULL,
    password_hash text NOT NULL,
    platform_role text NOT NULL,
    status text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    last_login_at timestamptz,
    CONSTRAINT users_username_unique UNIQUE (username),
    CONSTRAINT users_email_unique UNIQUE (email),
    CONSTRAINT users_platform_role_check CHECK (platform_role IN ('admin', 'member')),
    CONSTRAINT users_status_check CHECK (status IN ('active', 'disabled'))
);

CREATE TABLE sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    token_hash text NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL,
    revoked_at timestamptz,
    CONSTRAINT sessions_token_hash_unique UNIQUE (token_hash)
);

CREATE TABLE bootstrap_state (
    id smallint PRIMARY KEY,
    completed_at timestamptz,
    admin_user_id uuid REFERENCES users (id),
    CONSTRAINT bootstrap_state_singleton CHECK (id = 1)
);

INSERT INTO bootstrap_state (id, completed_at, admin_user_id)
VALUES (1, NULL, NULL);

CREATE TABLE organizations (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    slug text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT organizations_slug_unique UNIQUE (slug)
);

CREATE TABLE memberships (
    organization_id uuid NOT NULL REFERENCES organizations (id),
    user_id uuid NOT NULL REFERENCES users (id),
    role text NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (organization_id, user_id),
    CONSTRAINT memberships_role_check CHECK (role IN ('owner', 'admin', 'member'))
);

CREATE TABLE projects (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL,
    slug text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT projects_org_slug_unique UNIQUE (organization_id, slug)
);

CREATE TABLE project_memberships (
    project_id uuid NOT NULL REFERENCES projects (id),
    user_id uuid NOT NULL REFERENCES users (id),
    role text NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (project_id, user_id),
    CONSTRAINT project_memberships_role_check CHECK (role IN ('admin', 'write', 'read'))
);

CREATE TABLE audit_events (
    id uuid PRIMARY KEY,
    actor_id uuid,
    action text NOT NULL,
    target text NOT NULL,
    result text NOT NULL,
    request_id text NOT NULL,
    created_at timestamptz NOT NULL
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX audit_events_created_at_idx ON audit_events (created_at);

-- +goose Down
DROP TABLE IF EXISTS audit_events;
DROP TABLE IF EXISTS project_memberships;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS memberships;
DROP TABLE IF EXISTS organizations;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS bootstrap_state;
DROP TABLE IF EXISTS users;
