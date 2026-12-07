-- +goose Up
CREATE TABLE dsh_revocation_events (
    event_id VARCHAR(192) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    event_type VARCHAR(48) NOT NULL,
    payload JSONB NOT NULL,
    delivery_state VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (delivery_state IN ('pending', 'delivered')),
    delivery_attempts INT NOT NULL DEFAULT 0,
    last_error VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    delivered_at TIMESTAMPTZ
);
CREATE INDEX idx_dsh_revocation_pending ON dsh_revocation_events(delivery_state, created_at);

INSERT INTO authz_role_permissions(role_id, permission_code)
SELECT r.id, p.permission_code
FROM authz_roles r
CROSS JOIN (VALUES
    ('app:admin:access'),
    ('app:dsh:access'),
    ('menu:dsh')
) AS p(permission_code)
WHERE r.code IN ('super_admin', 'admin')
ON CONFLICT DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS dsh_revocation_events;
DELETE FROM authz_role_permissions WHERE permission_code IN ('app:admin:access', 'app:dsh:access', 'menu:dsh');
DELETE FROM authz_permissions WHERE code IN ('app:admin:access', 'app:dsh:access', 'menu:dsh');
