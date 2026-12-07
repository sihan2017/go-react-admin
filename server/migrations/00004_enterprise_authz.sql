-- +goose Up
ALTER TABLE authz_roles ADD COLUMN policy_version BIGINT NOT NULL DEFAULT 1;
ALTER TABLE authz_role_bindings ADD COLUMN source VARCHAR(32) NOT NULL DEFAULT 'legacy_unknown';
ALTER TABLE authz_role_bindings ADD COLUMN granted_by VARCHAR(128) NOT NULL DEFAULT '';

CREATE TABLE authz_role_data_rules (
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    role_id VARCHAR(64) NOT NULL REFERENCES authz_roles(id) ON DELETE CASCADE,
    resource_type VARCHAR(128) NOT NULL,
    action_code VARCHAR(128) NOT NULL,
    scope_kind VARCHAR(32) NOT NULL CHECK (scope_kind IN ('ALL', 'ORG_ONLY', 'ORG_AND_CHILDREN', 'CUSTOM_ORGS', 'SELF')),
    custom_org_ids JSONB NOT NULL DEFAULT '[]',
    PRIMARY KEY (tenant_id, role_id, resource_type, action_code)
);
CREATE TABLE authz_role_field_rules (
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    role_id VARCHAR(64) NOT NULL REFERENCES authz_roles(id) ON DELETE CASCADE,
    field_key VARCHAR(128) NOT NULL,
    read_mode VARCHAR(16) NOT NULL CHECK (read_mode IN ('hidden', 'masked', 'plain')),
    write_actions JSONB NOT NULL DEFAULT '[]',
    PRIMARY KEY (tenant_id, role_id, field_key)
);
CREATE TABLE authz_menu_nodes (
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    code VARCHAR(128) NOT NULL,
    parent_code VARCHAR(128) NOT NULL DEFAULT '',
    title_overrides JSONB NOT NULL DEFAULT '{}',
    sort_order INT NOT NULL DEFAULT 0,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    PRIMARY KEY (tenant_id, code)
);
CREATE TABLE authz_tenant_revisions (
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default' PRIMARY KEY,
    authorization_revision BIGINT NOT NULL DEFAULT 1
);

-- Backfill only permissions that the role actually held. Transfer and tenant-wide
-- statistics are deliberately separate capabilities requiring explicit grants.
WITH mapping(old_code, action_code, endpoint_code) AS (VALUES
    ('org:user:read', 'org:user:read', 'api:org.user.list'),
    ('org:user:read', 'org:user:read', 'api:org.user.detail'),
    ('org:user:read', 'org:user:stats', 'api:org.user.stats'),
    ('org:user:write', 'org:user:create', 'api:org.user.create'),
    ('org:user:write', 'org:user:update', 'api:org.user.update'),
    ('org:user:write', 'org:user:change_status', 'api:org.user.batch_status'),
    ('org:user:write', 'org:user:reset_password', 'api:org.user.reset_password')
)
INSERT INTO authz_role_data_rules (tenant_id, role_id, resource_type, action_code, scope_kind, custom_org_ids)
SELECT DISTINCT r.tenant_id, r.id, 'org.user', m.action_code, r.data_scope, r.custom_org_ids
FROM authz_roles r JOIN authz_role_permissions p ON r.id = p.role_id
JOIN mapping m ON p.permission_code IN (m.old_code, '*')
WHERE r.data_scope IN ('ALL', 'ORG_ONLY', 'ORG_AND_CHILDREN', 'CUSTOM_ORGS', 'SELF');

INSERT INTO authz_role_permissions(role_id, permission_code)
SELECT role_id, action_code FROM authz_role_data_rules
UNION
SELECT d.role_id, v.endpoint_code FROM authz_role_data_rules d
JOIN (VALUES
    ('org:user:read', 'api:org.user.list'), ('org:user:read', 'api:org.user.detail'),
    ('org:user:stats', 'api:org.user.stats'), ('org:user:create', 'api:org.user.create'),
    ('org:user:update', 'api:org.user.update'), ('org:user:change_status', 'api:org.user.batch_status'),
    ('org:user:reset_password', 'api:org.user.reset_password')
) v(action_code, endpoint_code) ON d.action_code = v.action_code
ON CONFLICT DO NOTHING;

INSERT INTO authz_role_permissions(role_id, permission_code)
SELECT role_id, 'ui:users:edit_button' FROM authz_role_data_rules WHERE action_code = 'org:user:update'
UNION
SELECT role_id, 'ui:dashboard:user_stats' FROM authz_role_data_rules WHERE action_code = 'org:user:stats'
ON CONFLICT DO NOTHING;

INSERT INTO authz_role_field_rules(tenant_id, role_id, field_key, read_mode, write_actions)
SELECT tenant_id, role_id, field_key,
    CASE WHEN bool_or(action_code = 'org:user:read') THEN 'plain' ELSE 'hidden' END,
    COALESCE(jsonb_agg(action_code ORDER BY action_code) FILTER (WHERE action_code IN ('org:user:create','org:user:update')), '[]')
FROM authz_role_data_rules CROSS JOIN (VALUES ('org.user.phone'), ('org.user.email')) f(field_key)
WHERE action_code IN ('org:user:read','org:user:create','org:user:update')
GROUP BY tenant_id, role_id, field_key;

-- Freeze historical wildcard grants to the catalog and the mappings above.
INSERT INTO authz_role_permissions(role_id, permission_code)
SELECT p.role_id, d.code FROM authz_role_permissions p CROSS JOIN authz_permissions d
WHERE p.permission_code = '*' AND d.code <> '*'
ON CONFLICT DO NOTHING;
DELETE FROM authz_role_permissions WHERE permission_code = '*';

INSERT INTO authz_role_permissions(role_id, permission_code)
SELECT role_id, 'authz:binding:read' FROM authz_role_permissions WHERE permission_code = 'authz:role:read'
ON CONFLICT DO NOTHING;

CREATE INDEX idx_users_authz_primary_org ON sys_users(tenant_id, primary_org_id);

-- +goose Down
DROP INDEX IF EXISTS idx_users_authz_primary_org;
DELETE FROM authz_role_permissions WHERE permission_code IN (
    'org:user:stats', 'org:user:create', 'org:user:update', 'org:user:transfer',
    'org:user:change_status', 'org:user:reset_password', 'api:org.user.list', 'api:org.user.detail',
    'api:org.user.stats', 'api:org.user.create', 'api:org.user.update', 'api:org.user.transfer',
    'api:org.user.batch_status', 'api:org.user.reset_password', 'ui:users:edit_button', 'ui:dashboard:user_stats',
    'authz:binding:read', 'authz:binding:grant', 'authz:binding:revoke', 'authz:menu:write', 'platform:overview:read'
);
DROP TABLE authz_tenant_revisions;
DROP TABLE authz_menu_nodes;
DROP TABLE authz_role_field_rules;
DROP TABLE authz_role_data_rules;
ALTER TABLE authz_role_bindings DROP COLUMN granted_by, DROP COLUMN source;
ALTER TABLE authz_roles DROP COLUMN policy_version;
