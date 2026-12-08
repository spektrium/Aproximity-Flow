-- +goose Up
ALTER TABLE variables ADD COLUMN description text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE variables DROP COLUMN description;
