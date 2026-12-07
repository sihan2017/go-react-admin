-- +goose Up
WITH mapping(action_code, resource_code) AS (VALUES
    ('org:org:read', 'api:org.organization.list'),
    ('org:org:read', 'api:org.organization.tree'),
    ('org:org:write', 'api:org.organization.create'),
    ('org:org:write', 'api:org.organization.update'),
    ('org:org:write', 'api:org.organization.delete'),
    ('org:org:read', 'api:org.position.list'),
    ('org:org:write', 'api:org.position.create'),
    ('org:org:write', 'api:org.position.update'),
    ('org:org:write', 'api:org.position.delete'),
    ('org:org:write', 'ui:orgs:manage'),
    ('org:org:read', 'ui:orgs:positions'),
    ('org:org:write', 'ui:orgs:manage_positions'),
    ('authz:role:read', 'api:authz.role.list'),
    ('authz:role:read', 'api:authz.role.policy'),
    ('authz:role:read', 'api:authz.permission.list'),
    ('authz:role:read', 'api:authz.resource.list'),
    ('authz:role:read', 'api:authz.menu.list'),
    ('authz:binding:read', 'ui:roles:bindings'),
    ('authz:simulate', 'api:authz.simulator.run'),
    ('orgsync:read', 'api:orgsync.config.list'),
    ('orgsync:write', 'api:orgsync.config.create'),
    ('orgsync:write', 'api:orgsync.config.update'),
    ('orgsync:write', 'api:orgsync.config.delete'),
    ('orgsync:read', 'api:orgsync.run.list'),
    ('orgsync:run', 'api:orgsync.run.run'),
    ('orgsync:run', 'api:orgsync.run.enqueue'),
    ('orgsync:run', 'api:orgsync.run.approve'),
    ('orgsync:write', 'ui:orgsync:manage'),
    ('orgsync:run', 'ui:orgsync:run'),
    ('orgsync:read', 'ui:orgsync:history'),
    ('iam:sso:read', 'api:iam.sso.list'),
    ('iam:sso:read', 'api:iam.sso.directories'),
    ('iam:sso:write', 'api:iam.sso.create'),
    ('iam:sso:write', 'api:iam.sso.update'),
    ('iam:sso:write', 'api:iam.sso.delete'),
    ('iam:sso:read', 'api:iam.client.list'),
    ('iam:sso:write', 'api:iam.client.create'),
    ('iam:sso:write', 'api:iam.client.update'),
    ('iam:sso:write', 'api:iam.client.rotate'),
    ('iam:sso:write', 'api:iam.client.delete'),
    ('iam:sso:write', 'ui:sso:manage'),
    ('iam:sso:read', 'ui:sso:oauth'),
    ('iam:sso:write', 'ui:sso:oauth_manage'),
    ('iam:apikey:read', 'api:iam.api_key.list'),
    ('iam:apikey:write', 'api:iam.api_key.create'),
    ('iam:apikey:write', 'api:iam.api_key.delete'),
    ('iam:token-exchange:write', 'api:iam.token.issue'),
    ('iam:apikey:write', 'ui:credentials:manage'),
    ('iam:token-exchange:write', 'ui:credentials:issue'),
    ('meta:model:read', 'api:meta.model.list'),
    ('meta:model:read', 'api:meta.model.detail'),
    ('meta:model:read', 'api:meta.model.ddl'),
    ('meta:model:write', 'api:meta.model.create'),
    ('meta:model:write', 'api:meta.model.update'),
    ('meta:model:write', 'api:meta.model.delete'),
    ('meta:model:write', 'api:meta.model.publish'),
    ('meta:model:write', 'api:meta.model.materialize'),
    ('meta:model:write', 'ui:models:manage'),
    ('audit:read', 'api:audit.log.list'),
    ('platform:overview:read', 'api:platform.overview.stats'),
    ('org:user:read', 'api:platform.system.info'),
    ('platform:overview:read', 'ui:dashboard:overview'),
    ('platform:overview:read', 'ui:dashboard:org_depth'),
    ('audit:read', 'ui:dashboard:activity'),
    ('audit:read', 'api:platform.jobs.list'),
    ('audit:read', 'api:platform.jobs.detail'),
    ('orgsync:run', 'api:platform.jobs.retry'),
    ('orgsync:run', 'api:platform.jobs.cancel'),
    ('orgsync:run', 'api:platform.jobs.trigger'),
    ('orgsync:run', 'ui:jobs:manage'),
    ('orgsync:run', 'api:orgsync.run.preview'),
    ('authz:binding:read', 'api:authz.binding.list')
)
INSERT INTO authz_role_permissions (role_id, permission_code)
SELECT grants.role_id, mapping.resource_code FROM authz_role_permissions grants
JOIN mapping ON grants.permission_code = mapping.action_code
ON CONFLICT DO NOTHING;

INSERT INTO authz_role_data_rules (tenant_id, role_id, resource_type, action_code, scope_kind, custom_org_ids)
SELECT r.tenant_id, r.id, 'authz.binding', 'authz:binding:read', r.data_scope, r.custom_org_ids
FROM authz_roles r JOIN authz_role_permissions grants ON grants.role_id = r.id
WHERE grants.permission_code = 'authz:binding:read'
ON CONFLICT DO NOTHING;

INSERT INTO authz_role_field_rules (tenant_id, role_id, field_key, read_mode, write_actions)
SELECT r.tenant_id, r.id, 'iam.sso.client_secret', 'hidden', '["iam:sso:write"]'::jsonb
FROM authz_roles r JOIN authz_role_permissions grants ON grants.role_id = r.id
WHERE grants.permission_code = 'iam:sso:write'
ON CONFLICT DO NOTHING;

UPDATE authz_menu_nodes SET parent_code = 'menu:authz'
WHERE code = 'menu:apikeys' AND parent_code = 'menu:iam';
UPDATE authz_roles SET policy_version = policy_version + 1;
UPDATE authz_tenant_revisions SET authorization_revision = authorization_revision + 1;

CREATE INDEX authz_binding_personnel_page_idx ON authz_role_bindings (tenant_id, created_at DESC, id DESC) WHERE subject_kind = 'user';

-- +goose Down
DROP INDEX authz_binding_personnel_page_idx;
UPDATE authz_menu_nodes SET parent_code = 'menu:iam'
WHERE code = 'menu:apikeys' AND parent_code = 'menu:authz';
DELETE FROM authz_role_data_rules WHERE action_code = 'authz:binding:read';
DELETE FROM authz_role_field_rules WHERE field_key = 'iam.sso.client_secret';
DELETE FROM authz_role_permissions WHERE permission_code IN (
    'api:org.organization.list',
    'api:org.organization.tree',
    'api:org.organization.create',
    'api:org.organization.update',
    'api:org.organization.delete',
    'api:org.position.list',
    'api:org.position.create',
    'api:org.position.update',
    'api:org.position.delete',
    'ui:orgs:manage',
    'ui:orgs:positions',
    'ui:orgs:manage_positions',
    'api:authz.role.list',
    'api:authz.role.policy',
    'api:authz.permission.list',
    'api:authz.resource.list',
    'api:authz.menu.list',
    'ui:roles:bindings',
    'api:authz.simulator.run',
    'api:orgsync.config.list',
    'api:orgsync.config.create',
    'api:orgsync.config.update',
    'api:orgsync.config.delete',
    'api:orgsync.run.list',
    'api:orgsync.run.run',
    'api:orgsync.run.enqueue',
    'api:orgsync.run.approve',
    'ui:orgsync:manage',
    'ui:orgsync:run',
    'ui:orgsync:history',
    'api:iam.sso.list',
    'api:iam.sso.directories',
    'api:iam.sso.create',
    'api:iam.sso.update',
    'api:iam.sso.delete',
    'api:iam.client.list',
    'api:iam.client.create',
    'api:iam.client.update',
    'api:iam.client.rotate',
    'api:iam.client.delete',
    'ui:sso:manage',
    'ui:sso:oauth',
    'ui:sso:oauth_manage',
    'api:iam.api_key.list',
    'api:iam.api_key.create',
    'api:iam.api_key.delete',
    'api:iam.token.issue',
    'ui:credentials:manage',
    'ui:credentials:issue',
    'api:meta.model.list',
    'api:meta.model.detail',
    'api:meta.model.ddl',
    'api:meta.model.create',
    'api:meta.model.update',
    'api:meta.model.delete',
    'api:meta.model.publish',
    'api:meta.model.materialize',
    'ui:models:manage',
    'api:audit.log.list',
    'api:platform.overview.stats',
    'api:platform.system.info',
    'ui:dashboard:overview',
    'ui:dashboard:org_depth',
    'ui:dashboard:activity',
    'api:platform.jobs.list',
    'api:platform.jobs.detail',
    'api:platform.jobs.retry',
    'api:platform.jobs.cancel',
    'api:platform.jobs.trigger',
    'ui:jobs:manage',
    'api:orgsync.run.preview',
    'api:authz.binding.list'
);
