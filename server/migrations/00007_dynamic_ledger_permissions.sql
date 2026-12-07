-- +goose Up
-- Preserve existing access for published models by mapping each granted action
-- to the endpoints it previously controlled. Drafts receive no grants.
WITH operations(action, operation) AS (VALUES
    ('read', 'list'), ('read', 'detail'), ('read', 'schema'),
    ('write', 'create'), ('write', 'update'), ('delete', 'delete')
)
INSERT INTO authz_role_permissions (role_id, permission_code)
SELECT r.id, 'api:dyn.' || m.name || '.' || m.id || '.' || o.operation
FROM authz_roles r
JOIN authz_role_permissions p ON p.role_id = r.id
JOIN meta_models m ON m.tenant_id = r.tenant_id AND m.status = 'published'
JOIN operations o ON p.permission_code = 'dyn.' || m.name || ':' || o.action
ON CONFLICT DO NOTHING;

INSERT INTO authz_role_data_rules (tenant_id, role_id, resource_type, action_code, scope_kind, custom_org_ids)
SELECT r.tenant_id, r.id, 'dyn.' || m.name, p.permission_code, r.data_scope,
       CASE WHEN r.data_scope = 'CUSTOM_ORGS' THEN r.custom_org_ids ELSE '[]'::jsonb END
FROM authz_roles r
JOIN authz_role_permissions p ON p.role_id = r.id
JOIN meta_models m ON m.tenant_id = r.tenant_id AND m.status = 'published'
    AND p.permission_code IN ('dyn.' || m.name || ':read', 'dyn.' || m.name || ':write', 'dyn.' || m.name || ':delete')
WHERE r.data_scope IN ('ALL', 'ORG_ONLY', 'ORG_AND_CHILDREN', 'CUSTOM_ORGS', 'SELF')
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM authz_role_data_rules WHERE resource_type LIKE 'dyn.%';
DELETE FROM authz_role_permissions WHERE permission_code LIKE 'api:dyn.%';
DELETE FROM authz_permissions WHERE code LIKE 'api:dyn.%';
