-- +goose Up
-- Older servers require the protected column. Removing it makes their variable
-- reads and writes fail closed after the schema switch.
ALTER TABLE variables RENAME COLUMN protected TO is_secret;
ALTER TABLE variables DROP CONSTRAINT variables_name_check;
ALTER TABLE variables ADD CONSTRAINT variables_name_check CHECK (name ~ '^[A-Za-z_][A-Za-z0-9_]{0,63}$');
ALTER TABLE variables
    ADD COLUMN protected_refs_only boolean NOT NULL DEFAULT true,
    ADD COLUMN protected_runners_only boolean NOT NULL DEFAULT true,
    ADD COLUMN allowed_environments uuid[] NOT NULL DEFAULT '{}',
    ADD COLUMN delivery text NOT NULL DEFAULT 'env',
    ADD CONSTRAINT variables_delivery_check CHECK (delivery = 'env' OR (is_secret AND delivery = 'file'));

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM variables
        WHERE name !~ '^[A-Z_][A-Z0-9_]{0,63}$'
           OR (is_secret AND (delivery <> 'env' OR NOT protected_refs_only OR NOT protected_runners_only OR cardinality(allowed_environments) > 0))
    ) THEN
        RAISE EXCEPTION 'schema 21 cannot represent the current variable names or secret policies';
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE variables DROP CONSTRAINT variables_delivery_check, DROP COLUMN delivery, DROP COLUMN protected_refs_only, DROP COLUMN protected_runners_only, DROP COLUMN allowed_environments;
ALTER TABLE variables DROP CONSTRAINT variables_name_check;
ALTER TABLE variables ADD CONSTRAINT variables_name_check CHECK (name ~ '^[A-Z_][A-Z0-9_]{0,63}$');
ALTER TABLE variables RENAME COLUMN is_secret TO protected;
