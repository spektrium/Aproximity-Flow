-- +goose Up
-- A reserved repository cannot dispatch work or be imported by a different
-- project. A new epoch invalidates old grants even on return to the same row.
ALTER TABLE repositories
    ADD COLUMN reserved_project_id uuid UNIQUE REFERENCES projects (id),
    ADD COLUMN source_epoch uuid UNIQUE,
    ADD CONSTRAINT repositories_reserved_check CHECK (
        reserved_project_id IS NULL OR
        (project_id IS NULL AND integration_id IS NOT NULL AND binding='integration')
    );

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM repositories WHERE reserved_project_id IS NOT NULL OR source_epoch IS NOT NULL) THEN
        RAISE EXCEPTION 'Cannot discard source history. Restore the pre-upgrade backup.';
    END IF;
END;
$$;
-- +goose StatementEnd
ALTER TABLE repositories DROP CONSTRAINT repositories_reserved_check,
    DROP COLUMN source_epoch, DROP COLUMN reserved_project_id;
