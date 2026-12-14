-- +goose Up
ALTER TABLE pipeline_runs ADD COLUMN system_context jsonb NOT NULL DEFAULT '{}'::jsonb;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pipeline_runs WHERE system_context <> '{}'::jsonb) THEN
        RAISE EXCEPTION 'schema 29 cannot represent a pinned CI context';
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE pipeline_runs DROP COLUMN system_context;
