-- +goose Up
ALTER TABLE secret_provider_network_policy
    ADD COLUMN revision bigint NOT NULL DEFAULT 1;
ALTER TABLE secret_provider_network_policy
    ADD CONSTRAINT secret_provider_network_policy_revision_check CHECK (revision >= 1);

-- +goose Down
ALTER TABLE secret_provider_network_policy DROP CONSTRAINT secret_provider_network_policy_revision_check;
ALTER TABLE secret_provider_network_policy DROP COLUMN revision;
