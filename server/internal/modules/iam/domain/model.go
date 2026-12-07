package domain

import (
	"context"
	"crypto/rsa"
	"time"
)

type SigningKey struct {
	ID         string
	Algorithm  string
	PrivatePEM string
	PublicPEM  string
	PrivateKey *rsa.PrivateKey
	PublicKey  *rsa.PublicKey
	IsActive   bool
	CreatedAt  time.Time
}

type OAuthClient struct {
	ID               string    `json:"id"`
	TenantID         string    `json:"tenant_id"`
	Name             string    `json:"name"`
	ClientSecretHash string    `json:"-"`
	IsConfidential   bool      `json:"is_confidential"`
	RedirectURIs     []string  `json:"redirect_uris"`
	PostLogoutURIs   []string  `json:"post_logout_uris"`
	GrantTypes       []string  `json:"grant_types"`
	Scopes           []string  `json:"scopes"`
	DevMode          bool      `json:"dev_mode"`
	CreatedAt        time.Time `json:"created_at"`
}

type LoginSession struct {
	ID         string
	TenantID   string
	UserID     string
	Status     string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	RevokedAt  *time.Time
}

type RefreshToken struct {
	ID        string
	TenantID  string
	UserID    string
	ClientID  string
	SessionID string
	TokenHash string
	Scopes    []string
	Revoked   bool
	ExpiresAt time.Time
	CreatedAt time.Time
}

type APIKey struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"` // api_key | service
	KeyPrefix  string     `json:"key_prefix"`
	KeyHash    string     `json:"-"`
	OwnerID    *string    `json:"owner_id,omitempty"`
	Scopes     []string   `json:"scopes"`
	AllowedIPs []string   `json:"allowed_ips"`
	Status     string     `json:"status"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type SSOConnector struct {
	SyncConfigID   string         `json:"sync_config_id"`
	ID             string         `json:"id"`
	TenantID       string         `json:"tenant_id"`
	Code           string         `json:"code"`
	Name           string         `json:"name"`
	Type           string         `json:"type"` // oidc | oauth2
	Enabled        bool           `json:"enabled"`
	AutoCreateUser bool           `json:"auto_create_user"`
	DefaultRole    string         `json:"default_role"`
	Config         map[string]any `json:"config"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

type ExternalIdentity struct {
	ID          string
	TenantID    string
	ConnectorID string
	ExternalSub string
	UserID      string
	RawClaims   map[string]any
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ExternalUserInfo struct {
	Subject       string
	Username      string
	DisplayName   string
	Email         string
	EmailVerified bool
	Phone         string
	AvatarURL     string
	ExternalID    string
	RawClaims     map[string]any
}

// IdentityConnector is the RP adapter port for enterprise SSO (OIDC, WeCom, DingTalk, Feishu, etc.).
type IdentityConnector interface {
	Type() string
	AuthCodeURL(ctx context.Context, state, redirectURI string) (string, error)
	Exchange(ctx context.Context, code, redirectURI string) (*ExternalUserInfo, error)
}

type IAMRepository interface {
	GetActiveSigningKey(ctx context.Context) (*SigningKey, error)
	ListSigningKeys(ctx context.Context) ([]SigningKey, error)
	SaveSigningKey(ctx context.Context, key *SigningKey) error

	GetOAuthClient(ctx context.Context, clientID string) (*OAuthClient, error)
	UpsertOAuthClient(ctx context.Context, client *OAuthClient) error
	ListOAuthClients(ctx context.Context, tenantID string) ([]OAuthClient, error)
	DeleteOAuthClient(ctx context.Context, tenantID, clientID string) error

	CreateLoginSession(ctx context.Context, session *LoginSession) error
	GetLoginSession(ctx context.Context, tenantID, id string) (*LoginSession, error)
	RevokeLoginSession(ctx context.Context, tenantID, id string, revokedAt time.Time) error
	RevokeUserLoginSessions(ctx context.Context, tenantID, userID string, revokedAt time.Time) error

	CreateRefreshToken(ctx context.Context, rt *RefreshToken) error
	FindRefreshTokenByHash(ctx context.Context, hash string) (*RefreshToken, error)
	RevokeRefreshToken(ctx context.Context, id string) error
	RevokeSessionRefreshTokens(ctx context.Context, tenantID, sessionID string) error
	RevokeUserRefreshTokens(ctx context.Context, tenantID, userID, clientID string) error

	CreateAPIKey(ctx context.Context, k *APIKey) error
	FindAPIKeyByHash(ctx context.Context, hash string) (*APIKey, error)
	ListAPIKeys(ctx context.Context, tenantID string) ([]APIKey, error)
	RevokeAPIKey(ctx context.Context, tenantID, id string) error
	TouchAPIKey(ctx context.Context, id string) error

	ListSSOConnectors(ctx context.Context, tenantID string) ([]SSOConnector, error)
	FindSSOConnectorByCode(ctx context.Context, tenantID, code string) (*SSOConnector, error)
	FindSSOConnectorByID(ctx context.Context, tenantID, id string) (*SSOConnector, error)
	SaveSSOConnector(ctx context.Context, c *SSOConnector) error
	DeleteSSOConnector(ctx context.Context, tenantID, id string) error

	FindExternalIdentity(ctx context.Context, tenantID, connectorID, externalSub string) (*ExternalIdentity, error)
	SaveExternalIdentity(ctx context.Context, ext *ExternalIdentity) error
}
