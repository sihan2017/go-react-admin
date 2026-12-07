-- +goose Up
CREATE TABLE dsh_resources (
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    kind VARCHAR(16) NOT NULL CHECK (kind IN ('agent', 'skill')),
    resource_id VARCHAR(128) NOT NULL,
    display_name VARCHAR(256) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, kind, resource_id)
);

CREATE TABLE dsh_resource_grants (
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    kind VARCHAR(16) NOT NULL,
    resource_id VARCHAR(128) NOT NULL,
    subject_kind VARCHAR(16) NOT NULL CHECK (subject_kind IN ('user', 'role')),
    subject_id VARCHAR(128) NOT NULL,
    action VARCHAR(32) NOT NULL CHECK (action = 'use'),
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (tenant_id, kind, resource_id, subject_kind, subject_id, action),
    FOREIGN KEY (tenant_id, kind, resource_id)
        REFERENCES dsh_resources(tenant_id, kind, resource_id) ON DELETE CASCADE
);
CREATE INDEX idx_dsh_resource_grants_subject
    ON dsh_resource_grants(tenant_id, subject_kind, subject_id, action);

INSERT INTO authz_role_permissions(role_id, permission_code)
SELECT r.id, p.permission_code
FROM authz_roles r
CROSS JOIN (VALUES ('dsh:catalog:read'), ('dsh:catalog:write')) AS p(permission_code)
WHERE r.code = 'admin'
ON CONFLICT DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS dsh_resource_grants;
DROP TABLE IF EXISTS dsh_resources;
DELETE FROM authz_role_permissions WHERE permission_code IN ('dsh:catalog:read', 'dsh:catalog:write');
DELETE FROM authz_permissions WHERE code IN ('dsh:catalog:read', 'dsh:catalog:write');
