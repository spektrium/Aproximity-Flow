-- +goose Up
-- Phase 00 operational metadata. One row per installation.
-- Rollback drops this table only. It holds no tenant data and no secrets.

CREATE TABLE platform_meta (
    id smallint PRIMARY KEY,
    install_id uuid NOT NULL,
    schema_phase text NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT platform_meta_singleton CHECK (id = 1)
);

INSERT INTO platform_meta (id, install_id, schema_phase, created_at)
VALUES (1, gen_random_uuid(), '00', now());

-- +goose Down
DROP TABLE IF EXISTS platform_meta;
