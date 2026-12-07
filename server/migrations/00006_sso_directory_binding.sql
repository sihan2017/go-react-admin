-- +goose Up
ALTER TABLE iam_sso_connectors ADD COLUMN sync_config_id VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE sys_users ADD COLUMN sync_config_id VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE sys_organizations ADD COLUMN sync_config_id VARCHAR(64) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE sys_organizations DROP COLUMN sync_config_id;
ALTER TABLE sys_users DROP COLUMN sync_config_id;
ALTER TABLE iam_sso_connectors DROP COLUMN sync_config_id;
