-- +goose Up
-- Phase 2 Dynamic Metadata Model Engine extensions
ALTER TABLE meta_models
    ADD COLUMN IF NOT EXISTS display_name_en VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS description     TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS icon            VARCHAR(64) NOT NULL DEFAULT 'Database',
    ADD COLUMN IF NOT EXISTS table_name      VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS expose_menu     BOOLEAN NOT NULL DEFAULT true;

CREATE TABLE IF NOT EXISTS meta_records (
    id         VARCHAR(64) PRIMARY KEY,
    tenant_id  VARCHAR(64) NOT NULL DEFAULT 'default',
    model_name VARCHAR(128) NOT NULL,
    org_id     VARCHAR(64) NULL,
    owner_id   VARCHAR(64) NOT NULL DEFAULT '',
    data       JSONB NOT NULL DEFAULT '{}'::jsonb,
    version    INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_meta_records_model_created ON meta_records(tenant_id, model_name, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_meta_records_model_org     ON meta_records(tenant_id, model_name, org_id);
CREATE INDEX IF NOT EXISTS idx_meta_records_model_owner   ON meta_records(tenant_id, model_name, owner_id);
CREATE INDEX IF NOT EXISTS idx_meta_records_data_gin      ON meta_records USING GIN (data jsonb_path_ops);

-- +goose Down
DROP TABLE IF EXISTS meta_records;
ALTER TABLE meta_models
    DROP COLUMN IF EXISTS expose_menu,
    DROP COLUMN IF EXISTS table_name,
    DROP COLUMN IF EXISTS icon,
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS display_name_en;
