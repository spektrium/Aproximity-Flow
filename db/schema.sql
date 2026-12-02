-- sqlc schema for phase 00. The table definition below must stay identical to
-- the up section of migrations/00001_platform_meta.sql. The migration also
-- inserts the singleton row. This file describes structure only.

CREATE TABLE platform_meta (
    id smallint PRIMARY KEY,
    install_id uuid NOT NULL,
    schema_phase text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT platform_meta_singleton CHECK (id = 1)
);
