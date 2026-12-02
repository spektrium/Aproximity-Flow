-- +goose Up
ALTER TABLE pipeline_runs
    ADD COLUMN trigger_source text NOT NULL DEFAULT '',
    ADD COLUMN git_ref text NOT NULL DEFAULT '',
    ADD COLUMN trigger_actor text NOT NULL DEFAULT '';

UPDATE pipeline_runs AS run
SET trigger_source = 'webhook'
FROM webhook_deliveries AS delivery
WHERE delivery.pipeline_id = run.id AND delivery.event = 'push';

-- +goose Down
ALTER TABLE pipeline_runs
    DROP COLUMN trigger_actor,
    DROP COLUMN git_ref,
    DROP COLUMN trigger_source;
