-- +goose Up
INSERT INTO dsh_resources (
    tenant_id, kind, resource_id, display_name, description, enabled, metadata, created_at, updated_at
) VALUES (
    'default', 'agent', 'standard', 'Standard', 'General-purpose server Agent', TRUE, '{}'::jsonb, NOW(), NOW()
)
ON CONFLICT (tenant_id, kind, resource_id) DO NOTHING;

INSERT INTO dsh_resource_grants (
    tenant_id, kind, resource_id, subject_kind, subject_id, action, created_at
) VALUES
    ('default', 'agent', 'standard', 'role', 'super_admin', 'use', NOW()),
    ('default', 'agent', 'standard', 'role', 'admin', 'use', NOW())
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM dsh_resource_grants
WHERE tenant_id = 'default' AND kind = 'agent' AND resource_id = 'standard'
  AND subject_kind = 'role' AND subject_id IN ('super_admin', 'admin') AND action = 'use';
DELETE FROM dsh_resources
WHERE tenant_id = 'default' AND kind = 'agent' AND resource_id = 'standard';
