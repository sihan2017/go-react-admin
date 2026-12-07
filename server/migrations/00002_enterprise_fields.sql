-- +goose Up
-- Enterprise fields & scale indexes for 10,000+ users and 600+ (7-level) organizations

ALTER TABLE sys_organizations
    ADD COLUMN IF NOT EXISTS org_type VARCHAR(32) NOT NULL DEFAULT 'department',
    ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_org_leader ON sys_organizations(tenant_id, leader_id) WHERE leader_id IS NOT NULL;

ALTER TABLE sys_users
    ADD COLUMN IF NOT EXISTS code VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS gender VARCHAR(16) NOT NULL DEFAULT 'unknown',
    ADD COLUMN IF NOT EXISTS title VARCHAR(128) NOT NULL DEFAULT '';

UPDATE sys_users SET code = 'EMP-' || upper(left(id, 6)) WHERE code = '';

CREATE UNIQUE INDEX IF NOT EXISTS uq_user_tenant_code ON sys_users(tenant_id, code) WHERE code <> '';
CREATE INDEX IF NOT EXISTS idx_user_primary_org ON sys_users(tenant_id, primary_org_id);
CREATE INDEX IF NOT EXISTS idx_user_status ON sys_users(tenant_id, status);
CREATE INDEX IF NOT EXISTS idx_user_gender ON sys_users(tenant_id, gender);
CREATE INDEX IF NOT EXISTS idx_membership_org ON sys_user_memberships(tenant_id, org_id);

-- +goose Down
DROP INDEX IF EXISTS idx_membership_org;
DROP INDEX IF EXISTS idx_user_gender;
DROP INDEX IF EXISTS idx_user_status;
DROP INDEX IF EXISTS idx_user_primary_org;
DROP INDEX IF EXISTS uq_user_tenant_code;
DROP INDEX IF EXISTS idx_org_leader;

ALTER TABLE sys_users
    DROP COLUMN IF EXISTS title,
    DROP COLUMN IF EXISTS gender,
    DROP COLUMN IF EXISTS code;

ALTER TABLE sys_organizations
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS org_type;
