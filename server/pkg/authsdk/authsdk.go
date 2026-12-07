package authsdk

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

// Claims defines the standard + extension JWT payload minted by IAM and parsed by authsdk.
type Claims struct {
	jwt.Claims
	Kind        principal.Kind        `json:"kind,omitempty"`
	SessionID   string                `json:"sid,omitempty"`
	TenantID    string                `json:"tid,omitempty"`
	Username    string                `json:"preferred_username,omitempty"`
	DisplayName string                `json:"name,omitempty"`
	ClientID    string                `json:"azp,omitempty"`
	PrimaryOrg  string                `json:"org_id,omitempty"`
	OrgIDs      []string              `json:"org_ids,omitempty"`
	Roles       []string              `json:"roles,omitempty"`
	Scope       string                `json:"scope,omitempty"`
	Scopes      []string              `json:"scopes,omitempty"`
	Actor       *ActorClaim           `json:"act,omitempty"`
	Constraints principal.Constraints `json:"cst,omitempty"`
}

type ActorClaim struct {
	Sub      string         `json:"sub"`
	Kind     principal.Kind `json:"kind,omitempty"`
	TenantID string         `json:"tid,omitempty"`
	Username string         `json:"preferred_username,omitempty"`
	Scopes   []string       `json:"scopes,omitempty"`
	Actor    *ActorClaim    `json:"act,omitempty"`
}

type VerifierConfig struct {
	Issuer          string
	JWKSURL         string
	LocalKeyFn      func(ctx context.Context, kid string) (*rsa.PublicKey, error) // optional in-process shortcut
	GatewayEnabled  bool
	VerifyMode      string // local | gateway | both
	SharedSecret    string
	PrincipalHeader string
	CookieName      string
	HTTPClient      *http.Client
	RefreshInterval time.Duration
}

// Verifier validates JWT tokens (via local key or remote JWKS) and/or APISIX gateway headers.
type Verifier struct {
	cfg       VerifierConfig
	mu        sync.RWMutex
	jwks      map[string]*rsa.PublicKey
	lastFetch time.Time
}

func NewVerifier(cfg VerifierConfig) *Verifier {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 5 * time.Second}
	}
	if cfg.RefreshInterval <= 0 {
		cfg.RefreshInterval = 5 * time.Minute
	}
	if cfg.VerifyMode == "" {
		cfg.VerifyMode = "local"
	}
	if cfg.PrincipalHeader == "" {
		cfg.PrincipalHeader = "X-Auth-Principal"
	}
	return &Verifier{
		cfg:  cfg,
		jwks: make(map[string]*rsa.PublicKey),
	}
}

func (v *Verifier) VerifyToken(ctx context.Context, rawToken string) (principal.Principal, error) {
	tok, err := jwt.ParseSigned(rawToken, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		return principal.Principal{}, fmt.Errorf("parse jwt: %w", err)
	}
	var kid string
	if len(tok.Headers) > 0 {
		kid = tok.Headers[0].KeyID
	}
	pub, err := v.resolveKey(ctx, kid)
	if err != nil {
		return principal.Principal{}, err
	}

	var claims Claims
	if err := tok.Claims(pub, &claims); err != nil {
		return principal.Principal{}, fmt.Errorf("verify jwt signature: %w", err)
	}
	if err := claims.Validate(jwt.Expected{
		Issuer: v.cfg.Issuer,
		Time:   time.Now(),
	}); err != nil {
		return principal.Principal{}, fmt.Errorf("validate jwt claims: %w", err)
	}
	return claimsToPrincipal(claims), nil
}

func (v *Verifier) resolveKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	if v.cfg.LocalKeyFn != nil {
		if k, err := v.cfg.LocalKeyFn(ctx, kid); err == nil && k != nil {
			return k, nil
		}
	}
	v.mu.RLock()
	k := v.jwks[kid]
	stale := time.Since(v.lastFetch) > v.cfg.RefreshInterval
	v.mu.RUnlock()
	if k != nil && !stale {
		return k, nil
	}
	if v.cfg.JWKSURL == "" {
		return nil, errors.New("no verification key available")
	}
	if err := v.refreshJWKS(ctx); err != nil {
		if k != nil {
			return k, nil
		}
		return nil, err
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if kid != "" {
		if k = v.jwks[kid]; k != nil {
			return k, nil
		}
	}
	for _, anyKey := range v.jwks {
		return anyKey, nil
	}
	return nil, errors.New("matching jwk not found")
}

func (v *Verifier) refreshJWKS(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.cfg.JWKSURL, nil)
	if err != nil {
		return err
	}
	resp, err := v.cfg.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks endpoint status %d", resp.StatusCode)
	}
	var set jose.JSONWebKeySet
	if err := json.NewDecoder(resp.Body).Decode(&set); err != nil {
		return err
	}
	next := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if pub, ok := k.Key.(*rsa.PublicKey); ok {
			next[k.KeyID] = pub
		}
	}
	v.mu.Lock()
	v.jwks = next
	v.lastFetch = time.Now()
	v.mu.Unlock()
	return nil
}

func claimsToPrincipal(c Claims) principal.Principal {
	kind := c.Kind
	if kind == "" {
		kind = principal.KindUser
	}
	scopes := c.Scopes
	if len(scopes) == 0 && c.Scope != "" {
		scopes = strings.Fields(c.Scope)
	}
	return principal.Principal{
		Kind:        kind,
		ID:          c.Subject,
		TenantID:    c.TenantID,
		Username:    c.Username,
		DisplayName: c.DisplayName,
		ClientID:    c.ClientID,
		PrimaryOrg:  c.PrimaryOrg,
		OrgIDs:      c.OrgIDs,
		Roles:       c.Roles,
		Scopes:      scopes,
		Actor:       actorToPrincipal(c.Actor),
		Constraints: c.Constraints,
		TokenID:     c.ID,
		SessionID:   c.SessionID,
		Audience:    append([]string(nil), c.Audience...),
	}
}

func actorToPrincipal(a *ActorClaim) *principal.Principal {
	if a == nil || a.Sub == "" {
		return nil
	}
	k := a.Kind
	if k == "" {
		k = principal.KindUser
	}
	return &principal.Principal{
		Kind:     k,
		ID:       a.Sub,
		TenantID: a.TenantID,
		Username: a.Username,
		Scopes:   a.Scopes,
		Actor:    actorToPrincipal(a.Actor),
	}
}

// APIKeyResolver allows resolving an X-API-Key header into a Principal.
type APIKeyResolver func(ctx context.Context, rawKey, clientIP string) (principal.Principal, error)

// GinMiddleware authenticates Bearer JWTs, optional X-API-Key, and/or APISIX gateway headers.
func GinMiddleware(v *Verifier, isRevoked func(ctx context.Context, tokenID, sessionID string) bool, apiKeyFn APIKeyResolver) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()

		// 1. Gateway-trusted header mode (only when gateway enabled and shared secret matches).
		// In both "gateway" and "both" modes a successfully validated gateway principal is
		// applied; "both" additionally falls back to local credentials when the header is
		// absent or invalid.
		if v.cfg.GatewayEnabled && (v.cfg.VerifyMode == "gateway" || v.cfg.VerifyMode == "both") {
			if rawHdr := c.GetHeader(v.cfg.PrincipalHeader); rawHdr != "" &&
				v.cfg.SharedSecret != "" && c.GetHeader("X-Gateway-Secret") == v.cfg.SharedSecret {
				if decoded, err := base64.StdEncoding.DecodeString(rawHdr); err == nil {
					var p principal.Principal
					if err := json.Unmarshal(decoded, &p); err == nil && p.ID != "" {
						p.SourceIP = c.ClientIP()
						c.Request = c.Request.WithContext(principal.WithContext(ctx, p))
						c.Next()
						return
					}
				}
			}
			if v.cfg.VerifyMode == "gateway" {
				response.Fail(c, apperr.Unauthorized("missing or invalid gateway principal"))
				return
			}
		}

		// 2. Bearer JWT or the first-party HttpOnly access Cookie. Two different
		// credentials are ambiguous and must never be selected by precedence.
		authz := c.GetHeader("Authorization")
		bearer := ""
		if strings.HasPrefix(authz, "Bearer ") {
			bearer = strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
		}
		cookieToken := ""
		if v.cfg.CookieName != "" {
			if cookie, err := c.Cookie(v.cfg.CookieName); err == nil {
				cookieToken = cookie
			}
		}
		if bearer != "" && cookieToken != "" && bearer != cookieToken {
			response.Fail(c, apperr.Unauthorized("conflicting authorization credentials"))
			return
		}
		raw := bearer
		if raw == "" {
			raw = cookieToken
		}
		if raw != "" {
			p, err := v.VerifyToken(ctx, raw)
			if err != nil {
				response.Fail(c, apperr.Unauthorized("invalid or expired token"))
				return
			}
			if isRevoked != nil && (p.TokenID != "" || p.SessionID != "") && isRevoked(ctx, p.TokenID, p.SessionID) {
				response.Fail(c, apperr.Unauthorized("token has been revoked"))
				return
			}
			p.SourceIP = c.ClientIP()
			c.Request = c.Request.WithContext(principal.WithContext(ctx, p))
			c.Next()
			return
		}

		// 3. API Key
		if apiKey := c.GetHeader("X-API-Key"); apiKey != "" && apiKeyFn != nil {
			p, err := apiKeyFn(ctx, apiKey, c.ClientIP())
			if err != nil {
				response.Fail(c, apperr.Unauthorized("invalid api key"))
				return
			}
			p.SourceIP = c.ClientIP()
			c.Request = c.Request.WithContext(principal.WithContext(ctx, p))
			c.Next()
			return
		}

		response.Fail(c, apperr.Unauthorized("missing authorization credentials"))
	}
}
