-- +goose Up
-- Initial schema for FDE Modular Monolith Scaffold (PostgreSQL)

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Platform generic KV store (standalone driver for OIDC auth requests, revocations, locks/tokens)
CREATE TABLE IF NOT EXISTS sys_kv_store (
    key         TEXT PRIMARY KEY,
    value       BYTEA NOT NULL,
    expires_at  TIMESTAMPTZ NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sys_kv_store_expires ON sys_kv_store(expires_at) WHERE expires_at IS NOT NULL;

-- Organizations (materialized path tree)
CREATE TABLE IF NOT EXISTS sys_organizations (
    id          VARCHAR(64) PRIMARY KEY,
    tenant_id   VARCHAR(64) NOT NULL DEFAULT 'default',
    parent_id   VARCHAR(64) NULL,
    code        VARCHAR(128) NOT NULL,
    name        VARCHAR(255) NOT NULL,
    path        TEXT NOT NULL,
    depth       INT NOT NULL DEFAULT 0,
    sort_order  INT NOT NULL DEFAULT 0,
    status      VARCHAR(32) NOT NULL DEFAULT 'active',
    leader_id   VARCHAR(64) NULL,
    source      VARCHAR(32) NOT NULL DEFAULT 'local',
    external_id VARCHAR(255) NULL,
    ext         JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_org_tenant_code ON sys_organizations(tenant_id, code);
CREATE INDEX IF NOT EXISTS idx_org_parent ON sys_organizations(tenant_id, parent_id);
CREATE INDEX IF NOT EXISTS idx_org_path ON sys_organizations(path);
CREATE UNIQUE INDEX IF NOT EXISTS uq_org_external_id ON sys_organizations(tenant_id, external_id) WHERE external_id IS NOT NULL AND external_id <> '';

-- Positions
CREATE TABLE IF NOT EXISTS sys_positions (
    id          VARCHAR(64) PRIMARY KEY,
    tenant_id   VARCHAR(64) NOT NULL DEFAULT 'default',
    code        VARCHAR(128) NOT NULL,
    name        VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status      VARCHAR(32) NOT NULL DEFAULT 'active',
    source      VARCHAR(32) NOT NULL DEFAULT 'local',
    external_id VARCHAR(255) NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_pos_tenant_code ON sys_positions(tenant_id, code);
CREATE UNIQUE INDEX IF NOT EXISTS uq_pos_external_id ON sys_positions(tenant_id, external_id) WHERE external_id IS NOT NULL AND external_id <> '';

-- Unified Users (shared across admin & portal, differentiated by roles)
CREATE TABLE IF NOT EXISTS sys_users (
    id             VARCHAR(64) PRIMARY KEY,
    tenant_id      VARCHAR(64) NOT NULL DEFAULT 'default',
    username       VARCHAR(128) NOT NULL,
    display_name   VARCHAR(255) NOT NULL DEFAULT '',
    email          VARCHAR(255) NOT NULL DEFAULT '',
    phone          VARCHAR(64) NOT NULL DEFAULT '',
    avatar_url     TEXT NOT NULL DEFAULT '',
    password_hash  TEXT NOT NULL DEFAULT '',
    status         VARCHAR(32) NOT NULL DEFAULT 'active',
    primary_org_id VARCHAR(64) NULL,
    source         VARCHAR(32) NOT NULL DEFAULT 'local',
    external_id    VARCHAR(255) NULL,
    ext            JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_login_at  TIMESTAMPTZ NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_tenant_username ON sys_users(tenant_id, username);
CREATE INDEX IF NOT EXISTS idx_user_email ON sys_users(tenant_id, email) WHERE email <> '';
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_external_id ON sys_users(tenant_id, external_id) WHERE external_id IS NOT NULL AND external_id <> '';

-- User-Organization-Position Memberships
CREATE TABLE IF NOT EXISTS sys_user_memberships (
    id          VARCHAR(64) PRIMARY KEY,
    tenant_id   VARCHAR(64) NOT NULL DEFAULT 'default',
    user_id     VARCHAR(64) NOT NULL REFERENCES sys_users(id) ON DELETE CASCADE,
    org_id      VARCHAR(64) NOT NULL REFERENCES sys_organizations(id) ON DELETE CASCADE,
    position_id VARCHAR(64) NULL,
    is_primary  BOOLEAN NOT NULL DEFAULT false,
    is_leader   BOOLEAN NOT NULL DEFAULT false,
    source      VARCHAR(32) NOT NULL DEFAULT 'local',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_membership_user_org ON sys_user_memberships(tenant_id, user_id, org_id);

-- Authz: Code-declared Permissions synced into DB
CREATE TABLE IF NOT EXISTS authz_permissions (
    code          VARCHAR(128) PRIMARY KEY,
    name          VARCHAR(255) NOT NULL,
    type          VARCHAR(32) NOT NULL, -- menu | action | api
    resource_type VARCHAR(128) NOT NULL DEFAULT '',
    parent_code   VARCHAR(128) NOT NULL DEFAULT '',
    menu_path     VARCHAR(255) NOT NULL DEFAULT '',
    menu_icon     VARCHAR(64) NOT NULL DEFAULT '',
    sort_order    INT NOT NULL DEFAULT 0,
    description   TEXT NOT NULL DEFAULT '',
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Authz: Roles (super_admin, admin, user + custom)
CREATE TABLE IF NOT EXISTS authz_roles (
    id          VARCHAR(64) PRIMARY KEY,
    tenant_id   VARCHAR(64) NOT NULL DEFAULT 'default',
    code        VARCHAR(128) NOT NULL,
    name        VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_builtin  BOOLEAN NOT NULL DEFAULT false,
    is_immutable BOOLEAN NOT NULL DEFAULT false,
    data_scope  VARCHAR(64) NOT NULL DEFAULT 'SELF', -- ALL | ORG_AND_CHILDREN | ORG_ONLY | CUSTOM_ORGS | SELF
    custom_org_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    status      VARCHAR(32) NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_role_tenant_code ON authz_roles(tenant_id, code);

CREATE TABLE IF NOT EXISTS authz_role_permissions (
    role_id         VARCHAR(64) NOT NULL REFERENCES authz_roles(id) ON DELETE CASCADE,
    permission_code VARCHAR(128) NOT NULL,
    PRIMARY KEY (role_id, permission_code)
);

-- Authz: RoleBindings supporting generic subject_kind + org scope + expiration
CREATE TABLE IF NOT EXISTS authz_role_bindings (
    id               VARCHAR(64) PRIMARY KEY,
    tenant_id        VARCHAR(64) NOT NULL DEFAULT 'default',
    subject_kind     VARCHAR(32) NOT NULL DEFAULT 'user', -- user | service | agent | api_key
    subject_id       VARCHAR(128) NOT NULL,
    role_id          VARCHAR(64) NOT NULL REFERENCES authz_roles(id) ON DELETE CASCADE,
    scope_org_id     VARCHAR(64) NULL,
    include_children BOOLEAN NOT NULL DEFAULT true,
    expires_at       TIMESTAMPTZ NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_rb_subject ON authz_role_bindings(tenant_id, subject_kind, subject_id);

-- IAM: RSA Signing Keys persisted for OIDC / JWT
CREATE TABLE IF NOT EXISTS iam_signing_keys (
    id          VARCHAR(64) PRIMARY KEY,
    algorithm   VARCHAR(32) NOT NULL DEFAULT 'RS256',
    private_pem TEXT NOT NULL,
    public_pem  TEXT NOT NULL,
    is_active   BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- IAM: OAuth2 / OIDC Clients
CREATE TABLE IF NOT EXISTS iam_oauth_clients (
    id                      VARCHAR(128) PRIMARY KEY,
    tenant_id               VARCHAR(64) NOT NULL DEFAULT 'default',
    name                    VARCHAR(255) NOT NULL,
    client_secret_hash      TEXT NOT NULL DEFAULT '',
    is_confidential         BOOLEAN NOT NULL DEFAULT false,
    redirect_uris           JSONB NOT NULL DEFAULT '[]'::jsonb,
    post_logout_uris        JSONB NOT NULL DEFAULT '[]'::jsonb,
    grant_types             JSONB NOT NULL DEFAULT '["authorization_code","refresh_token"]'::jsonb,
    scopes                  JSONB NOT NULL DEFAULT '["openid","profile","email","offline_access"]'::jsonb,
    dev_mode                BOOLEAN NOT NULL DEFAULT true,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- IAM: Refresh Tokens (rotation + revocation)
CREATE TABLE IF NOT EXISTS iam_refresh_tokens (
    id          VARCHAR(64) PRIMARY KEY,
    tenant_id   VARCHAR(64) NOT NULL DEFAULT 'default',
    user_id     VARCHAR(64) NOT NULL,
    client_id   VARCHAR(128) NOT NULL DEFAULT 'admin-web',
    token_hash  VARCHAR(128) NOT NULL UNIQUE,
    scopes      JSONB NOT NULL DEFAULT '[]'::jsonb,
    revoked     BOOLEAN NOT NULL DEFAULT false,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_rt_user ON iam_refresh_tokens(user_id);

-- IAM: API Keys & Service Accounts
CREATE TABLE IF NOT EXISTS iam_api_keys (
    id          VARCHAR(64) PRIMARY KEY,
    tenant_id   VARCHAR(64) NOT NULL DEFAULT 'default',
    name        VARCHAR(255) NOT NULL,
    kind        VARCHAR(32) NOT NULL DEFAULT 'api_key', -- api_key | service
    key_prefix  VARCHAR(32) NOT NULL,
    key_hash    VARCHAR(128) NOT NULL UNIQUE,
    owner_id    VARCHAR(64) NULL,
    scopes      JSONB NOT NULL DEFAULT '[]'::jsonb,
    allowed_ips JSONB NOT NULL DEFAULT '[]'::jsonb,
    status      VARCHAR(32) NOT NULL DEFAULT 'active',
    expires_at  TIMESTAMPTZ NULL,
    last_used_at TIMESTAMPTZ NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- IAM: Enterprise SSO Connectors (RP)
CREATE TABLE IF NOT EXISTS iam_sso_connectors (
    id               VARCHAR(64) PRIMARY KEY,
    tenant_id        VARCHAR(64) NOT NULL DEFAULT 'default',
    code             VARCHAR(64) NOT NULL,
    name             VARCHAR(255) NOT NULL,
    type             VARCHAR(32) NOT NULL, -- oidc | oauth2
    enabled          BOOLEAN NOT NULL DEFAULT true,
    auto_create_user BOOLEAN NOT NULL DEFAULT true,
    default_role     VARCHAR(64) NOT NULL DEFAULT 'user',
    config_json      JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_sso_tenant_code ON iam_sso_connectors(tenant_id, code);

-- IAM: External Identity Mapping
CREATE TABLE IF NOT EXISTS iam_external_identities (
    id            VARCHAR(64) PRIMARY KEY,
    tenant_id     VARCHAR(64) NOT NULL DEFAULT 'default',
    connector_id  VARCHAR(64) NOT NULL REFERENCES iam_sso_connectors(id) ON DELETE CASCADE,
    external_sub  VARCHAR(255) NOT NULL,
    user_id       VARCHAR(64) NOT NULL REFERENCES sys_users(id) ON DELETE CASCADE,
    raw_claims    JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_ext_identity ON iam_external_identities(tenant_id, connector_id, external_sub);

-- OrgSync Configurations
CREATE TABLE IF NOT EXISTS orgsync_configs (
    id                VARCHAR(64) PRIMARY KEY,
    tenant_id         VARCHAR(64) NOT NULL DEFAULT 'default',
    name              VARCHAR(255) NOT NULL,
    source_type       VARCHAR(32) NOT NULL DEFAULT 'http', -- http | file
    enabled           BOOLEAN NOT NULL DEFAULT true,
    cron_expr         VARCHAR(64) NOT NULL DEFAULT '0 */6 * * *',
    default_role      VARCHAR(64) NOT NULL DEFAULT 'user', -- user | admin
    safety_threshold  DOUBLE PRECISION NOT NULL DEFAULT 0.20,
    http_config       JSONB NOT NULL DEFAULT '{}'::jsonb,
    field_mapping     JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_cursor       VARCHAR(128) NOT NULL DEFAULT '',
    last_synced_at    TIMESTAMPTZ NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- OrgSync Run History & Diff Reports
CREATE TABLE IF NOT EXISTS orgsync_runs (
    id           VARCHAR(64) PRIMARY KEY,
    tenant_id    VARCHAR(64) NOT NULL DEFAULT 'default',
    config_id    VARCHAR(64) NOT NULL REFERENCES orgsync_configs(id) ON DELETE CASCADE,
    trigger_type VARCHAR(32) NOT NULL DEFAULT 'manual', -- manual | cron | upload
    dry_run      BOOLEAN NOT NULL DEFAULT false,
    status       VARCHAR(32) NOT NULL DEFAULT 'running', -- running | completed | pending_approval | failed | rejected
    summary      JSONB NOT NULL DEFAULT '{}'::jsonb,
    diff_report  JSONB NOT NULL DEFAULT '{}'::jsonb,
    snapshot     JSONB NULL,
    error_msg    TEXT NOT NULL DEFAULT '',
    started_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at  TIMESTAMPTZ NULL
);
CREATE INDEX IF NOT EXISTS idx_orgsync_runs_cfg ON orgsync_runs(config_id, started_at DESC);

-- Audit Logs
CREATE TABLE IF NOT EXISTS sys_audit_logs (
    id             VARCHAR(64) PRIMARY KEY,
    tenant_id      VARCHAR(64) NOT NULL DEFAULT 'default',
    principal_kind VARCHAR(32) NOT NULL DEFAULT '',
    principal_id   VARCHAR(128) NOT NULL DEFAULT '',
    actor_id       VARCHAR(128) NOT NULL DEFAULT '',
    action         VARCHAR(128) NOT NULL,
    resource_type  VARCHAR(128) NOT NULL DEFAULT '',
    resource_id    VARCHAR(128) NOT NULL DEFAULT '',
    method         VARCHAR(16) NOT NULL DEFAULT '',
    path           VARCHAR(255) NOT NULL DEFAULT '',
    status_code    INT NOT NULL DEFAULT 200,
    ip             VARCHAR(64) NOT NULL DEFAULT '',
    request_id     VARCHAR(64) NOT NULL DEFAULT '',
    detail         JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_audit_created ON sys_audit_logs(tenant_id, created_at DESC);

-- Phase 2 Dynamic Model Registry Skeleton
CREATE TABLE IF NOT EXISTS meta_models (
    id               VARCHAR(64) PRIMARY KEY,
    tenant_id        VARCHAR(64) NOT NULL DEFAULT 'default',
    name             VARCHAR(128) NOT NULL,
    display_name     VARCHAR(255) NOT NULL,
    storage_strategy VARCHAR(32) NOT NULL DEFAULT 'jsonb', -- jsonb | table
    version          INT NOT NULL DEFAULT 1,
    schema_def       JSONB NOT NULL DEFAULT '{}'::jsonb,
    status           VARCHAR(32) NOT NULL DEFAULT 'draft',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_meta_model_name ON meta_models(tenant_id, name);

-- +goose Down
DROP TABLE IF EXISTS meta_models;
DROP TABLE IF EXISTS sys_audit_logs;
DROP TABLE IF EXISTS orgsync_runs;
DROP TABLE IF EXISTS orgsync_configs;
DROP TABLE IF EXISTS iam_external_identities;
DROP TABLE IF EXISTS iam_sso_connectors;
DROP TABLE IF EXISTS iam_api_keys;
DROP TABLE IF EXISTS iam_refresh_tokens;
DROP TABLE IF EXISTS iam_oauth_clients;
DROP TABLE IF EXISTS iam_signing_keys;
DROP TABLE IF EXISTS authz_role_bindings;
DROP TABLE IF EXISTS authz_role_permissions;
DROP TABLE IF EXISTS authz_roles;
DROP TABLE IF EXISTS authz_permissions;
DROP TABLE IF EXISTS sys_user_memberships;
DROP TABLE IF EXISTS sys_users;
DROP TABLE IF EXISTS sys_positions;
DROP TABLE IF EXISTS sys_organizations;
DROP TABLE IF EXISTS sys_kv_store;
