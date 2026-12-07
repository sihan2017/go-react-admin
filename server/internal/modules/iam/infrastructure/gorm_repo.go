package infrastructure

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type signingKeyPO struct {
	ID         string    `gorm:"column:id;primaryKey"`
	Algorithm  string    `gorm:"column:algorithm"`
	PrivatePEM string    `gorm:"column:private_pem"`
	PublicPEM  string    `gorm:"column:public_pem"`
	IsActive   bool      `gorm:"column:is_active"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

func (signingKeyPO) TableName() string { return "iam_signing_keys" }

type oauthClientPO struct {
	ID               string    `gorm:"column:id;primaryKey"`
	TenantID         string    `gorm:"column:tenant_id"`
	Name             string    `gorm:"column:name"`
	ClientSecretHash string    `gorm:"column:client_secret_hash"`
	IsConfidential   bool      `gorm:"column:is_confidential"`
	RedirectURIs     []byte    `gorm:"column:redirect_uris;type:jsonb"`
	PostLogoutURIs   []byte    `gorm:"column:post_logout_uris;type:jsonb"`
	GrantTypes       []byte    `gorm:"column:grant_types;type:jsonb"`
	Scopes           []byte    `gorm:"column:scopes;type:jsonb"`
	DevMode          bool      `gorm:"column:dev_mode"`
	CreatedAt        time.Time `gorm:"column:created_at"`
}

func (oauthClientPO) TableName() string { return "iam_oauth_clients" }

type loginSessionPO struct {
	ID         string     `gorm:"column:id;primaryKey"`
	TenantID   string     `gorm:"column:tenant_id"`
	UserID     string     `gorm:"column:user_id"`
	Status     string     `gorm:"column:status"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
	LastSeenAt time.Time  `gorm:"column:last_seen_at"`
	ExpiresAt  time.Time  `gorm:"column:expires_at"`
	RevokedAt  *time.Time `gorm:"column:revoked_at"`
}

func (loginSessionPO) TableName() string { return "iam_login_sessions" }

type refreshTokenPO struct {
	ID        string    `gorm:"column:id;primaryKey"`
	TenantID  string    `gorm:"column:tenant_id"`
	UserID    string    `gorm:"column:user_id"`
	ClientID  string    `gorm:"column:client_id"`
	SessionID string    `gorm:"column:session_id"`
	TokenHash string    `gorm:"column:token_hash"`
	Scopes    []byte    `gorm:"column:scopes;type:jsonb"`
	Revoked   bool      `gorm:"column:revoked"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (refreshTokenPO) TableName() string { return "iam_refresh_tokens" }

type apiKeyPO struct {
	ID         string     `gorm:"column:id;primaryKey"`
	TenantID   string     `gorm:"column:tenant_id"`
	Name       string     `gorm:"column:name"`
	Kind       string     `gorm:"column:kind"`
	KeyPrefix  string     `gorm:"column:key_prefix"`
	KeyHash    string     `gorm:"column:key_hash"`
	OwnerID    *string    `gorm:"column:owner_id"`
	Scopes     []byte     `gorm:"column:scopes;type:jsonb"`
	AllowedIPs []byte     `gorm:"column:allowed_ips;type:jsonb"`
	Status     string     `gorm:"column:status"`
	ExpiresAt  *time.Time `gorm:"column:expires_at"`
	LastUsedAt *time.Time `gorm:"column:last_used_at"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
}

func (apiKeyPO) TableName() string { return "iam_api_keys" }

type ssoConnectorPO struct {
	SyncConfigID   string    `gorm:"column:sync_config_id"`
	ID             string    `gorm:"column:id;primaryKey"`
	TenantID       string    `gorm:"column:tenant_id"`
	Code           string    `gorm:"column:code"`
	Name           string    `gorm:"column:name"`
	Type           string    `gorm:"column:type"`
	Enabled        bool      `gorm:"column:enabled"`
	AutoCreateUser bool      `gorm:"column:auto_create_user"`
	DefaultRole    string    `gorm:"column:default_role"`
	ConfigJSON     []byte    `gorm:"column:config_json;type:jsonb"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
}

func (ssoConnectorPO) TableName() string { return "iam_sso_connectors" }

type externalIdentityPO struct {
	ID          string    `gorm:"column:id;primaryKey"`
	TenantID    string    `gorm:"column:tenant_id"`
	ConnectorID string    `gorm:"column:connector_id"`
	ExternalSub string    `gorm:"column:external_sub"`
	UserID      string    `gorm:"column:user_id"`
	RawClaims   []byte    `gorm:"column:raw_claims;type:jsonb"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (externalIdentityPO) TableName() string { return "iam_external_identities" }

type GormIAMRepo struct{ db *gorm.DB }

func NewGormIAMRepo(db *gorm.DB) *GormIAMRepo { return &GormIAMRepo{db: db} }

func parseSigningKey(po signingKeyPO) (*domain.SigningKey, error) {
	privBlock, _ := pem.Decode([]byte(po.PrivatePEM))
	if privBlock == nil {
		return nil, errors.New("invalid private key PEM")
	}
	priv, err := x509.ParsePKCS1PrivateKey(privBlock.Bytes)
	if err != nil {
		return nil, err
	}
	return &domain.SigningKey{
		ID: po.ID, Algorithm: po.Algorithm, PrivatePEM: po.PrivatePEM, PublicPEM: po.PublicPEM,
		PrivateKey: priv, PublicKey: &priv.PublicKey, IsActive: po.IsActive, CreatedAt: po.CreatedAt,
	}, nil
}

func (r *GormIAMRepo) GetActiveSigningKey(ctx context.Context) (*domain.SigningKey, error) {
	var po signingKeyPO
	err := uow.DBFromContext(ctx, r.db).Where("is_active = true").Order("created_at DESC").First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseSigningKey(po)
}

func (r *GormIAMRepo) ListSigningKeys(ctx context.Context) ([]domain.SigningKey, error) {
	var rows []signingKeyPO
	if err := uow.DBFromContext(ctx, r.db).Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.SigningKey, 0, len(rows))
	for _, row := range rows {
		k, err := parseSigningKey(row)
		if err != nil {
			return nil, err
		}
		out = append(out, *k)
	}
	return out, nil
}

func (r *GormIAMRepo) SaveSigningKey(ctx context.Context, k *domain.SigningKey) error {
	return uow.DBFromContext(ctx, r.db).Create(&signingKeyPO{
		ID: k.ID, Algorithm: k.Algorithm, PrivatePEM: k.PrivatePEM, PublicPEM: k.PublicPEM,
		IsActive: k.IsActive, CreatedAt: k.CreatedAt,
	}).Error
}

func mustJSON(v any, fallback string) []byte {
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 || string(b) == "null" {
		return []byte(fallback)
	}
	return b
}

func toClientDomain(po oauthClientPO) *domain.OAuthClient {
	c := &domain.OAuthClient{
		ID: po.ID, TenantID: po.TenantID, Name: po.Name, ClientSecretHash: po.ClientSecretHash,
		IsConfidential: po.IsConfidential, DevMode: po.DevMode, CreatedAt: po.CreatedAt,
	}
	_ = json.Unmarshal(po.RedirectURIs, &c.RedirectURIs)
	_ = json.Unmarshal(po.PostLogoutURIs, &c.PostLogoutURIs)
	_ = json.Unmarshal(po.GrantTypes, &c.GrantTypes)
	_ = json.Unmarshal(po.Scopes, &c.Scopes)
	return c
}

func (r *GormIAMRepo) GetOAuthClient(ctx context.Context, clientID string) (*domain.OAuthClient, error) {
	var po oauthClientPO
	err := uow.DBFromContext(ctx, r.db).Where("id = ?", clientID).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toClientDomain(po), nil
}

func (r *GormIAMRepo) UpsertOAuthClient(ctx context.Context, c *domain.OAuthClient) error {
	po := oauthClientPO{
		ID: c.ID, TenantID: c.TenantID, Name: c.Name, ClientSecretHash: c.ClientSecretHash,
		IsConfidential: c.IsConfidential,
		RedirectURIs:   mustJSON(c.RedirectURIs, "[]"),
		PostLogoutURIs: mustJSON(c.PostLogoutURIs, "[]"),
		GrantTypes:     mustJSON(c.GrantTypes, "[]"),
		Scopes:         mustJSON(c.Scopes, "[]"),
		DevMode:        c.DevMode,
		CreatedAt:      c.CreatedAt,
	}
	return uow.DBFromContext(ctx, r.db).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"name", "redirect_uris", "post_logout_uris", "grant_types", "scopes",
			"dev_mode", "is_confidential", "client_secret_hash",
		}),
	}).Create(&po).Error
}

func (r *GormIAMRepo) DeleteOAuthClient(ctx context.Context, tenantID, clientID string) error {
	return uow.DBFromContext(ctx, r.db).
		Where("tenant_id = ? AND id = ?", tenantID, clientID).
		Delete(&oauthClientPO{}).Error
}

func (r *GormIAMRepo) ListOAuthClients(ctx context.Context, tenantID string) ([]domain.OAuthClient, error) {
	var rows []oauthClientPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenantID).Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.OAuthClient, 0, len(rows))
	for _, row := range rows {
		out = append(out, *toClientDomain(row))
	}
	return out, nil
}

func (r *GormIAMRepo) CreateLoginSession(ctx context.Context, session *domain.LoginSession) error {
	return uow.DBFromContext(ctx, r.db).Create(&loginSessionPO{
		ID: session.ID, TenantID: session.TenantID, UserID: session.UserID, Status: session.Status,
		CreatedAt: session.CreatedAt, LastSeenAt: session.LastSeenAt, ExpiresAt: session.ExpiresAt,
	}).Error
}

func (r *GormIAMRepo) GetLoginSession(ctx context.Context, tenantID, id string) (*domain.LoginSession, error) {
	var po loginSessionPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.LoginSession{
		ID: po.ID, TenantID: po.TenantID, UserID: po.UserID, Status: po.Status,
		CreatedAt: po.CreatedAt, LastSeenAt: po.LastSeenAt, ExpiresAt: po.ExpiresAt, RevokedAt: po.RevokedAt,
	}, nil
}

func (r *GormIAMRepo) RevokeLoginSession(ctx context.Context, tenantID, id string, revokedAt time.Time) error {
	return uow.DBFromContext(ctx, r.db).Model(&loginSessionPO{}).
		Where("tenant_id = ? AND id = ? AND status = 'active'", tenantID, id).
		Updates(map[string]any{"status": "revoked", "revoked_at": revokedAt}).Error
}

func (r *GormIAMRepo) RevokeUserLoginSessions(ctx context.Context, tenantID, userID string, revokedAt time.Time) error {
	return uow.DBFromContext(ctx, r.db).Model(&loginSessionPO{}).
		Where("tenant_id = ? AND user_id = ? AND status = 'active'", tenantID, userID).
		Updates(map[string]any{"status": "revoked", "revoked_at": revokedAt}).Error
}

func (r *GormIAMRepo) CreateRefreshToken(ctx context.Context, rt *domain.RefreshToken) error {
	return uow.DBFromContext(ctx, r.db).Create(&refreshTokenPO{
		ID: rt.ID, TenantID: rt.TenantID, UserID: rt.UserID, ClientID: rt.ClientID, SessionID: rt.SessionID,
		TokenHash: rt.TokenHash, Scopes: mustJSON(rt.Scopes, "[]"), Revoked: rt.Revoked,
		ExpiresAt: rt.ExpiresAt, CreatedAt: rt.CreatedAt,
	}).Error
}

func (r *GormIAMRepo) FindRefreshTokenByHash(ctx context.Context, hash string) (*domain.RefreshToken, error) {
	var po refreshTokenPO
	err := uow.DBFromContext(ctx, r.db).Where("token_hash = ?", hash).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var scopes []string
	_ = json.Unmarshal(po.Scopes, &scopes)
	return &domain.RefreshToken{
		ID: po.ID, TenantID: po.TenantID, UserID: po.UserID, ClientID: po.ClientID, SessionID: po.SessionID,
		TokenHash: po.TokenHash, Scopes: scopes, Revoked: po.Revoked,
		ExpiresAt: po.ExpiresAt, CreatedAt: po.CreatedAt,
	}, nil
}

func (r *GormIAMRepo) RevokeRefreshToken(ctx context.Context, id string) error {
	return uow.DBFromContext(ctx, r.db).Model(&refreshTokenPO{}).Where("id = ?", id).Update("revoked", true).Error
}

func (r *GormIAMRepo) RevokeSessionRefreshTokens(ctx context.Context, tenantID, sessionID string) error {
	return uow.DBFromContext(ctx, r.db).Model(&refreshTokenPO{}).
		Where("tenant_id = ? AND session_id = ?", tenantID, sessionID).Update("revoked", true).Error
}

func (r *GormIAMRepo) RevokeUserRefreshTokens(ctx context.Context, tenantID, userID, clientID string) error {
	q := uow.DBFromContext(ctx, r.db).Model(&refreshTokenPO{}).Where("tenant_id = ? AND user_id = ?", tenantID, userID)
	if clientID != "" {
		q = q.Where("client_id = ?", clientID)
	}
	return q.Update("revoked", true).Error
}

func toAPIKeyDomain(po apiKeyPO) *domain.APIKey {
	k := &domain.APIKey{
		ID: po.ID, TenantID: po.TenantID, Name: po.Name, Kind: po.Kind,
		KeyPrefix: po.KeyPrefix, KeyHash: po.KeyHash, OwnerID: po.OwnerID,
		Status: po.Status, ExpiresAt: po.ExpiresAt, LastUsedAt: po.LastUsedAt, CreatedAt: po.CreatedAt,
	}
	_ = json.Unmarshal(po.Scopes, &k.Scopes)
	_ = json.Unmarshal(po.AllowedIPs, &k.AllowedIPs)
	return k
}

func (r *GormIAMRepo) CreateAPIKey(ctx context.Context, k *domain.APIKey) error {
	return uow.DBFromContext(ctx, r.db).Create(&apiKeyPO{
		ID: k.ID, TenantID: k.TenantID, Name: k.Name, Kind: k.Kind,
		KeyPrefix: k.KeyPrefix, KeyHash: k.KeyHash, OwnerID: k.OwnerID,
		Scopes: mustJSON(k.Scopes, "[]"), AllowedIPs: mustJSON(k.AllowedIPs, "[]"),
		Status: k.Status, ExpiresAt: k.ExpiresAt, CreatedAt: k.CreatedAt,
	}).Error
}

func (r *GormIAMRepo) FindAPIKeyByHash(ctx context.Context, hash string) (*domain.APIKey, error) {
	var po apiKeyPO
	err := uow.DBFromContext(ctx, r.db).Where("key_hash = ?", hash).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toAPIKeyDomain(po), nil
}

func (r *GormIAMRepo) ListAPIKeys(ctx context.Context, tenantID string) ([]domain.APIKey, error) {
	var rows []apiKeyPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenantID).Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.APIKey, 0, len(rows))
	for _, row := range rows {
		out = append(out, *toAPIKeyDomain(row))
	}
	return out, nil
}

func (r *GormIAMRepo) RevokeAPIKey(ctx context.Context, tenantID, id string) error {
	return uow.DBFromContext(ctx, r.db).Model(&apiKeyPO{}).Where("tenant_id = ? AND id = ?", tenantID, id).Update("status", "revoked").Error
}

func (r *GormIAMRepo) TouchAPIKey(ctx context.Context, id string) error {
	now := time.Now().UTC()
	return uow.DBFromContext(ctx, r.db).Model(&apiKeyPO{}).Where("id = ?", id).Update("last_used_at", &now).Error
}

func toConnectorDomain(po ssoConnectorPO) *domain.SSOConnector {
	cfg := make(map[string]any)
	_ = json.Unmarshal(po.ConfigJSON, &cfg)
	return &domain.SSOConnector{
		SyncConfigID: po.SyncConfigID,
		ID:           po.ID, TenantID: po.TenantID, Code: po.Code, Name: po.Name, Type: po.Type,
		Enabled: po.Enabled, AutoCreateUser: po.AutoCreateUser, DefaultRole: po.DefaultRole,
		Config: cfg, CreatedAt: po.CreatedAt, UpdatedAt: po.UpdatedAt,
	}
}

func (r *GormIAMRepo) ListSSOConnectors(ctx context.Context, tenantID string) ([]domain.SSOConnector, error) {
	var rows []ssoConnectorPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenantID).Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.SSOConnector, 0, len(rows))
	for _, row := range rows {
		out = append(out, *toConnectorDomain(row))
	}
	return out, nil
}

func (r *GormIAMRepo) FindSSOConnectorByCode(ctx context.Context, tenantID, code string) (*domain.SSOConnector, error) {
	var po ssoConnectorPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND code = ?", tenantID, code).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toConnectorDomain(po), nil
}

func (r *GormIAMRepo) FindSSOConnectorByID(ctx context.Context, tenantID, id string) (*domain.SSOConnector, error) {
	var po ssoConnectorPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toConnectorDomain(po), nil
}

func (r *GormIAMRepo) SaveSSOConnector(ctx context.Context, c *domain.SSOConnector) error {
	return uow.DBFromContext(ctx, r.db).Save(&ssoConnectorPO{
		SyncConfigID: c.SyncConfigID,
		ID:           c.ID, TenantID: c.TenantID, Code: c.Code, Name: c.Name, Type: c.Type,
		Enabled: c.Enabled, AutoCreateUser: c.AutoCreateUser, DefaultRole: c.DefaultRole,
		ConfigJSON: mustJSON(c.Config, "{}"), CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}).Error
}

func (r *GormIAMRepo) DeleteSSOConnector(ctx context.Context, tenantID, id string) error {
	return uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&ssoConnectorPO{}).Error
}

func (r *GormIAMRepo) FindExternalIdentity(ctx context.Context, tenantID, connectorID, externalSub string) (*domain.ExternalIdentity, error) {
	var po externalIdentityPO
	err := uow.DBFromContext(ctx, r.db).
		Where("tenant_id = ? AND connector_id = ? AND external_sub = ?", tenantID, connectorID, externalSub).
		First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	claims := make(map[string]any)
	_ = json.Unmarshal(po.RawClaims, &claims)
	return &domain.ExternalIdentity{
		ID: po.ID, TenantID: po.TenantID, ConnectorID: po.ConnectorID,
		ExternalSub: po.ExternalSub, UserID: po.UserID, RawClaims: claims,
		CreatedAt: po.CreatedAt, UpdatedAt: po.UpdatedAt,
	}, nil
}

func (r *GormIAMRepo) SaveExternalIdentity(ctx context.Context, ext *domain.ExternalIdentity) error {
	return uow.DBFromContext(ctx, r.db).Save(&externalIdentityPO{
		ID: ext.ID, TenantID: ext.TenantID, ConnectorID: ext.ConnectorID,
		ExternalSub: ext.ExternalSub, UserID: ext.UserID, RawClaims: mustJSON(ext.RawClaims, "{}"),
		CreatedAt: ext.CreatedAt, UpdatedAt: ext.UpdatedAt,
	}).Error
}
