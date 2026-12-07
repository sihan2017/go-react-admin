package application

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/google/uuid"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/infrastructure"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	orgdomain "github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/platform/config"
	"github.com/zhoujian/go-react-admin/server/internal/platform/kvstore"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/events"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"github.com/zhoujian/go-react-admin/server/pkg/authsdk"
	"github.com/zitadel/oidc/v3/pkg/op"
	"golang.org/x/crypto/bcrypt"
)

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	SessionID    string `json:"-"`
}

type SessionRevocationSink interface {
	PublishSessionRevocation(ctx context.Context, tenantID, userID, sessionID string) error
	PublishUserRevocation(ctx context.Context, tenantID, userID string) error
}

type IAMService struct {
	cfg         *config.Config
	repo        domain.IAMRepository
	users       *orgapp.UserService
	authz       *authzapp.AuthzService
	kv          kvstore.Store
	bus         events.Bus
	op          *op.Provider
	storage     *infrastructure.OPStorage
	verifier    *authsdk.Verifier
	directories SyncDirectoryReader
	uow         uow.UnitOfWork
	revocations SessionRevocationSink
}

func NewIAMService(
	cfg *config.Config,
	repo domain.IAMRepository,
	users *orgapp.UserService,
	authz *authzapp.AuthzService,
	kv kvstore.Store,
	bus events.Bus,
	u uow.UnitOfWork,
) *IAMService {
	svc := &IAMService{
		cfg:   cfg,
		repo:  repo,
		users: users,
		authz: authz,
		kv:    kv,
		bus:   bus,
		uow:   u,
	}
	svc.storage = infrastructure.NewOPStorage(
		repo, kv, users, authz,
		cfg.Auth.AccessTokenTTL,
		cfg.Auth.RefreshTokenTTL,
		"/oidc/login?id=",
	)
	svc.verifier = authsdk.NewVerifier(authsdk.VerifierConfig{
		Issuer: cfg.Auth.Issuer,
		LocalKeyFn: func(ctx context.Context, kid string) (*rsa.PublicKey, error) {
			return svc.ResolvePublicKey(ctx, kid)
		},
		GatewayEnabled:  cfg.Gateway.Enabled,
		VerifyMode:      cfg.Gateway.VerifyMode,
		SharedSecret:    cfg.Gateway.SharedSecret,
		PrincipalHeader: cfg.Gateway.PrincipalHeader,
		CookieName:      cfg.Auth.AccessCookieName,
	})
	return svc
}

func (s *IAMService) Verifier() *authsdk.Verifier { return s.verifier }
func (s *IAMService) Provider() *op.Provider      { return s.op }

func (s *IAMService) SetSessionRevocationSink(sink SessionRevocationSink) { s.revocations = sink }

// Bootstrap ensures an active RSA-2048 signing key exists, seeds default OIDC clients, and initializes zitadel OP.
func (s *IAMService) Bootstrap(ctx context.Context) error {
	key, err := s.repo.GetActiveSigningKey(ctx)
	if err != nil {
		return err
	}
	if key == nil {
		if _, err := s.generateAndSaveSigningKey(ctx); err != nil {
			return err
		}
	}

	if err := s.seedDefaultClients(ctx); err != nil {
		return err
	}

	var cryptoKey [32]byte
	copy(cryptoKey[:], []byte(s.cfg.Auth.OPCryptoSecret))

	opCfg := &op.Config{
		CryptoKey:             cryptoKey,
		CodeMethodS256:        true,
		AuthMethodPost:        true,
		GrantTypeRefreshToken: true,
	}
	var opts []op.Option
	if strings.HasPrefix(s.cfg.Auth.Issuer, "http://") {
		opts = append(opts, op.WithAllowInsecure())
	}
	provider, err := op.NewProvider(opCfg, s.storage, op.StaticIssuer(s.cfg.Auth.Issuer), opts...)
	if err != nil {
		return fmt.Errorf("init embedded oidc provider: %w", err)
	}
	s.op = provider
	return nil
}

func (s *IAMService) generateAndSaveSigningKey(ctx context.Context) (*domain.SigningKey, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	privBytes := x509.MarshalPKCS1PrivateKey(priv)
	privPEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: privBytes}))
	pubBytes, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, err
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubBytes}))

	sk := &domain.SigningKey{
		ID:         "key-" + uuid.NewString()[:8],
		Algorithm:  "RS256",
		PrivatePEM: privPEM,
		PublicPEM:  pubPEM,
		PrivateKey: priv,
		PublicKey:  &priv.PublicKey,
		IsActive:   true,
		CreatedAt:  time.Now().UTC(),
	}
	if err := s.repo.SaveSigningKey(ctx, sk); err != nil {
		return nil, err
	}
	return sk, nil
}

func (s *IAMService) seedDefaultClients(ctx context.Context) error {
	now := time.Now().UTC()
	clients := []*domain.OAuthClient{
		{
			ID:             "admin-web",
			TenantID:       "default",
			Name:           "FDE Admin Web (SPA PKCE)",
			IsConfidential: false,
			RedirectURIs: []string{
				"http://localhost:5173/auth/callback",
				"http://localhost:8080/auth/callback",
				"http://localhost:9080/auth/callback",
			},
			PostLogoutURIs: []string{
				"http://localhost:5173/sign-in",
				"http://localhost:8080/sign-in",
				"http://localhost:9080/sign-in",
			},
			GrantTypes: []string{"authorization_code", "refresh_token"},
			Scopes:     []string{"openid", "profile", "email", "offline_access"},
			DevMode:    true,
			CreatedAt:  now,
		},
		{
			ID:             "portal-web",
			TenantID:       "default",
			Name:           "Portal Web (Future End-User App)",
			IsConfidential: false,
			RedirectURIs: []string{
				"http://localhost:5174/auth/callback",
				"http://localhost:8080/portal/callback",
				"http://localhost:9080/portal/callback",
			},
			PostLogoutURIs: []string{"http://localhost:5174"},
			GrantTypes:     []string{"authorization_code", "refresh_token"},
			Scopes:         []string{"openid", "profile", "email", "offline_access"},
			DevMode:        true,
			CreatedAt:      now,
		},
	}

	// The demo client_credentials client ships with a well-known secret and is
	// therefore only seeded for local development (debug mode).
	if s.cfg.Server.Mode == "debug" {
		secretHash, _ := bcrypt.GenerateFromPassword([]byte("demo-service-secret"), bcrypt.DefaultCost)
		clients = append(clients, &domain.OAuthClient{
			ID:               "demo-service",
			TenantID:         "default",
			Name:             "Demo Microservice (Client Credentials)",
			ClientSecretHash: string(secretHash),
			IsConfidential:   true,
			GrantTypes:       []string{"client_credentials"},
			Scopes:           []string{"openid", "org:user:read"},
			DevMode:          true,
			CreatedAt:        now,
		})
	}

	for _, c := range clients {
		existing, err := s.repo.GetOAuthClient(ctx, c.ID)
		if err != nil {
			return err
		}
		if existing == nil {
			if err := s.repo.UpsertOAuthClient(ctx, c); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *IAMService) ResolvePublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	keys, err := s.repo.ListSigningKeys(ctx)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		if kid == "" || k.ID == kid {
			return k.PublicKey, nil
		}
	}
	if len(keys) > 0 {
		return keys[0].PublicKey, nil
	}
	return nil, apperr.Unauthorized("no signing key found")
}

func (s *IAMService) GetJWKS(ctx context.Context) (jose.JSONWebKeySet, error) {
	keys, err := s.repo.ListSigningKeys(ctx)
	if err != nil {
		return jose.JSONWebKeySet{}, err
	}
	out := make([]jose.JSONWebKey, 0, len(keys))
	for _, k := range keys {
		out = append(out, jose.JSONWebKey{
			Key:       k.PublicKey,
			KeyID:     k.ID,
			Algorithm: "RS256",
			Use:       "sig",
		})
	}
	return jose.JSONWebKeySet{Keys: out}, nil
}

func (s *IAMService) IsTokenRevoked(ctx context.Context, tokenID string) bool {
	return s.IsCredentialRevoked(ctx, tokenID, "")
}

func (s *IAMService) IsCredentialRevoked(ctx context.Context, tokenID, sessionID string) bool {
	if tokenID != "" {
		if _, err := s.kv.Get(ctx, "iam:revoked:"+tokenID); err == nil {
			return true
		}
	}
	if sessionID == "" {
		return false
	}
	session, err := s.repo.GetLoginSession(ctx, "default", sessionID)
	if err != nil || session == nil || session.Status != "active" || !time.Now().UTC().Before(session.ExpiresAt) {
		return true
	}
	return false
}

func (s *IAMService) GetLoginSession(ctx context.Context, tenantID, id string) (*domain.LoginSession, error) {
	return s.repo.GetLoginSession(ctx, tenantID, id)
}

func (s *IAMService) Login(ctx context.Context, tenantID, username, password, clientID string) (*TokenPair, *orgdomain.User, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	if clientID == "" {
		clientID = "admin-web"
	}
	u, err := s.users.FindByUsername(ctx, tenantID, username)
	if err != nil {
		return nil, nil, err
	}
	if u == nil || !u.CheckPassword(password) {
		return nil, nil, apperr.Unauthorized("invalid username or password")
	}
	if !u.IsActive() {
		return nil, nil, apperr.Forbidden("user account is disabled")
	}
	_ = s.users.TouchLastLogin(ctx, tenantID, u.ID)

	pair, err := s.issueUserTokenPair(ctx, u, clientID, nil, "")
	if err != nil {
		return nil, nil, err
	}
	if s.bus != nil {
		if evt, err := events.New("iam.login", tenantID, map[string]string{
			"user_id": u.ID, "username": u.Username, "method": "password",
		}); err == nil {
			_ = s.bus.Publish(ctx, evt)
		}
	}
	return pair, u, nil
}

func (s *IAMService) issueUserTokenPair(ctx context.Context, u *orgdomain.User, clientID string, scopes []string, sessionID string) (*TokenPair, error) {
	now := time.Now().UTC()
	if sessionID == "" {
		session := &domain.LoginSession{
			ID: uuid.NewString(), TenantID: u.EffectiveTenantSafe(), UserID: u.ID, Status: "active",
			CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(s.cfg.Auth.RefreshTokenTTL),
		}
		if err := s.repo.CreateLoginSession(ctx, session); err != nil {
			return nil, err
		}
		sessionID = session.ID
	} else {
		session, err := s.repo.GetLoginSession(ctx, u.EffectiveTenantSafe(), sessionID)
		if err != nil {
			return nil, err
		}
		if session == nil || session.UserID != u.ID || session.Status != "active" || !now.Before(session.ExpiresAt) {
			return nil, apperr.Unauthorized("interactive login session is invalid or expired")
		}
	}
	p, err := s.buildUserPrincipal(ctx, u, clientID, scopes)
	if err != nil {
		return nil, err
	}
	access, err := s.signPrincipalJWT(ctx, p, clientID, s.cfg.Auth.AccessTokenTTL, sessionID)
	if err != nil {
		return nil, err
	}

	rawRefresh := "rt_" + uuid.NewString() + "_" + uuid.NewString()
	rt := &domain.RefreshToken{
		ID:        uuid.NewString(),
		TenantID:  u.EffectiveTenantSafe(),
		UserID:    u.ID,
		ClientID:  clientID,
		SessionID: sessionID,
		TokenHash: hashStringSHA256(rawRefresh),
		Scopes:    scopes,
		ExpiresAt: now.Add(s.cfg.Auth.RefreshTokenTTL),
		CreatedAt: now,
	}
	if err := s.repo.CreateRefreshToken(ctx, rt); err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken:  access,
		RefreshToken: rawRefresh,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.cfg.Auth.AccessTokenTTL.Seconds()),
		SessionID:    sessionID,
	}, nil
}

func (s *IAMService) buildUserPrincipal(ctx context.Context, u *orgdomain.User, clientID string, scopes []string) (principal.Principal, error) {
	bindings, err := s.authz.ListBindingsBySubject(ctx, u.EffectiveTenantSafe(), principal.KindUser, u.ID)
	if err != nil {
		return principal.Principal{}, err
	}
	roles := make([]string, 0, len(bindings))
	for _, b := range bindings {
		roles = append(roles, b.Role.Code)
	}
	memberships, _ := s.users.ListMemberships(ctx, u.EffectiveTenantSafe(), u.ID)
	orgIDs := make([]string, 0, len(memberships))
	for _, m := range memberships {
		orgIDs = append(orgIDs, m.OrgID)
	}
	var primaryOrg string
	if u.PrimaryOrgID != nil {
		primaryOrg = *u.PrimaryOrgID
	}
	return principal.Principal{
		Kind:        principal.KindUser,
		ID:          u.ID,
		TenantID:    u.EffectiveTenantSafe(),
		Username:    u.Username,
		DisplayName: u.DisplayName,
		ClientID:    clientID,
		PrimaryOrg:  primaryOrg,
		OrgIDs:      orgIDs,
		Roles:       roles,
		Scopes:      scopes,
	}, nil
}

func (s *IAMService) signPrincipalJWT(ctx context.Context, p principal.Principal, aud string, ttl time.Duration, sessionID string) (string, error) {
	sk, err := s.repo.GetActiveSigningKey(ctx)
	if err != nil || sk == nil {
		return "", fmt.Errorf("signing key unavailable: %w", err)
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: sk.PrivateKey},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", sk.ID),
	)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	jti := uuid.NewString()
	audience := jwt.Audience{aud}
	if sessionID != "" {
		audience = append(audience, "dsh")
	}
	claims := authsdk.Claims{
		Claims: jwt.Claims{
			ID:        jti,
			Issuer:    s.cfg.Auth.Issuer,
			Subject:   p.ID,
			Audience:  audience,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Expiry:    jwt.NewNumericDate(now.Add(ttl)),
		},
		Kind:        p.Kind,
		SessionID:   sessionID,
		TenantID:    p.EffectiveTenant(),
		Username:    p.Username,
		DisplayName: p.DisplayName,
		ClientID:    p.ClientID,
		PrimaryOrg:  p.PrimaryOrg,
		OrgIDs:      p.OrgIDs,
		Roles:       p.Roles,
		Scope:       strings.Join(p.Scopes, " "),
		Scopes:      p.Scopes,
		Actor:       principalToActorClaim(p.Actor),
		Constraints: p.Constraints,
	}
	return jwt.Signed(signer).Claims(claims).Serialize()
}

func principalToActorClaim(p *principal.Principal) *authsdk.ActorClaim {
	if p == nil {
		return nil
	}
	return &authsdk.ActorClaim{
		Sub:      p.ID,
		Kind:     p.Kind,
		TenantID: p.TenantID,
		Username: p.Username,
		Scopes:   p.Scopes,
		Actor:    principalToActorClaim(p.Actor),
	}
}

func (s *IAMService) Refresh(ctx context.Context, rawRefresh string) (*TokenPair, error) {
	rt, err := s.repo.FindRefreshTokenByHash(ctx, hashStringSHA256(rawRefresh))
	if err != nil {
		return nil, err
	}
	if rt == nil || rt.Revoked || rt.SessionID == "" || time.Now().UTC().After(rt.ExpiresAt) {
		return nil, apperr.Unauthorized("invalid or expired refresh token")
	}
	session, err := s.repo.GetLoginSession(ctx, rt.TenantID, rt.SessionID)
	if err != nil {
		return nil, err
	}
	if session == nil || session.UserID != rt.UserID || session.Status != "active" || !time.Now().UTC().Before(session.ExpiresAt) {
		return nil, apperr.Unauthorized("interactive login session is invalid or expired")
	}
	// Fail closed: if the old token cannot be revoked, rotation must not
	// proceed, otherwise two valid refresh tokens would coexist.
	if err := s.repo.RevokeRefreshToken(ctx, rt.ID); err != nil {
		return nil, err
	}

	u, err := s.users.GetByID(ctx, rt.TenantID, rt.UserID)
	if err != nil {
		return nil, err
	}
	if u == nil || !u.IsActive() {
		return nil, apperr.Unauthorized("user inactive")
	}
	return s.issueUserTokenPair(ctx, u, rt.ClientID, rt.Scopes, rt.SessionID)
}

func (s *IAMService) Logout(ctx context.Context, tokenID, sessionID, rawRefresh string) error {
	if tokenID != "" {
		_ = s.kv.Set(ctx, "iam:revoked:"+tokenID, []byte("1"), s.cfg.Auth.AccessTokenTTL)
	}
	return s.uow.WithinTx(ctx, func(tx context.Context) error {
		userID := ""
		if sessionID != "" {
			session, err := s.repo.GetLoginSession(tx, "default", sessionID)
			if err != nil {
				return err
			}
			if session != nil {
				userID = session.UserID
			}
			if err := s.repo.RevokeLoginSession(tx, "default", sessionID, time.Now().UTC()); err != nil {
				return err
			}
			if err := s.repo.RevokeSessionRefreshTokens(tx, "default", sessionID); err != nil {
				return err
			}
			if s.revocations != nil {
				if err := s.revocations.PublishSessionRevocation(tx, "default", userID, sessionID); err != nil {
					return err
				}
			}
		}
		if rawRefresh != "" {
			if rt, err := s.repo.FindRefreshTokenByHash(tx, hashStringSHA256(rawRefresh)); err == nil && rt != nil {
				_ = s.repo.RevokeRefreshToken(tx, rt.ID)
			}
		}
		return nil
	})
}

// ValidateInteractiveSession verifies the persisted sid and current user state
// independently of JWT signature verification at the gateway.
func (s *IAMService) ValidateInteractiveSession(ctx context.Context, p principal.Principal) error {
	session, err := s.repo.GetLoginSession(ctx, p.EffectiveTenant(), p.SessionID)
	if err != nil {
		return err
	}
	if session == nil || session.UserID != p.ID || session.Status != "active" || !time.Now().UTC().Before(session.ExpiresAt) {
		return apperr.Unauthorized("interactive login session is invalid or expired")
	}
	user, err := s.users.GetByID(ctx, p.EffectiveTenant(), p.ID)
	if err != nil {
		return err
	}
	if user == nil || !user.IsActive() {
		return apperr.Unauthorized("user inactive")
	}
	return nil
}

type TokenExchangeInput struct {
	TargetKind       principal.Kind `json:"target_kind"` // agent | scoped_token
	SubjectID        string         `json:"subject_id"`  // e.g. agent ID, or auto-generated for scoped_token
	Scopes           []string       `json:"scopes"`
	AllowedIPs       []string       `json:"allowed_ips"`
	AllowedResources []string       `json:"allowed_resources"`
	TTLSeconds       int            `json:"ttl_seconds"`
}

// TokenExchange mints a delegated AI Agent token or a constrained short-lived Scoped Token.
func (s *IAMService) TokenExchange(ctx context.Context, caller principal.Principal, in TokenExchangeInput) (*TokenPair, principal.Principal, error) {
	if in.TargetKind == "" {
		in.TargetKind = principal.KindScopedToken
	}
	if in.TargetKind != principal.KindAgent && in.TargetKind != principal.KindScopedToken {
		return nil, principal.Principal{}, apperr.Validation("target_kind must be agent or scoped_token")
	}
	ttl := time.Duration(in.TTLSeconds) * time.Second
	if ttl <= 0 || ttl > 24*time.Hour {
		ttl = 30 * time.Minute
	}
	exp := time.Now().UTC().Add(ttl)

	// A delegated token can never exceed its caller's own scope ceiling: an
	// empty request inherits the caller's scopes, otherwise requested scopes
	// are intersected with what the caller is allowed.
	if len(caller.Scopes) > 0 {
		if len(in.Scopes) == 0 {
			in.Scopes = append([]string(nil), caller.Scopes...)
		} else {
			capped := make([]string, 0, len(in.Scopes))
			for _, sc := range in.Scopes {
				if caller.AllowsScope(sc) {
					capped = append(capped, sc)
				}
			}
			if len(capped) == 0 {
				return nil, principal.Principal{}, apperr.Forbidden("requested scopes exceed delegation ceiling")
			}
			in.Scopes = capped
		}
	}

	subjectID := in.SubjectID
	if subjectID == "" {
		subjectID = string(in.TargetKind) + "-" + uuid.NewString()[:8]
	}

	callerCopy := caller
	delegated := principal.Principal{
		Kind:     in.TargetKind,
		ID:       subjectID,
		TenantID: caller.EffectiveTenant(),
		ClientID: caller.ClientID,
		Scopes:   in.Scopes,
		Actor:    &callerCopy,
		Constraints: principal.Constraints{
			ExpiresAt:        &exp,
			AllowedIPs:       in.AllowedIPs,
			AllowedResources: in.AllowedResources,
		},
	}

	tok, err := s.signPrincipalJWT(ctx, delegated, caller.ClientID, ttl, "")
	if err != nil {
		return nil, principal.Principal{}, err
	}
	if s.bus != nil {
		if evt, err := events.New("iam.token_exchange", caller.EffectiveTenant(), map[string]string{
			"caller_id": caller.ID, "caller_kind": string(caller.Kind),
			"target_kind": string(in.TargetKind), "subject_id": subjectID,
		}); err == nil {
			_ = s.bus.Publish(ctx, evt)
		}
	}
	return &TokenPair{
		AccessToken: tok,
		TokenType:   "Bearer",
		ExpiresIn:   int64(ttl.Seconds()),
	}, delegated, nil
}

// API Keys
type CreateAPIKeyInput struct {
	TenantID   string
	Name       string
	Kind       string // api_key | service
	OwnerID    *string
	Scopes     []string
	AllowedIPs []string
	RoleCodes  []string
	ExpiresAt  *time.Time
}

func (s *IAMService) CreateAPIKey(ctx context.Context, in CreateAPIKeyInput) (*domain.APIKey, string, error) {
	if in.Kind == "" {
		in.Kind = string(principal.KindAPIKey)
	}
	kind := principal.Kind(in.Kind)
	if kind != principal.KindAPIKey && kind != principal.KindService {
		return nil, "", apperr.Validation("invalid credential principal kind")
	}
	rawKey := "fdek_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	k := &domain.APIKey{
		ID:         uuid.NewString(),
		TenantID:   in.TenantID,
		Name:       in.Name,
		Kind:       in.Kind,
		KeyPrefix:  rawKey[:12],
		KeyHash:    hashStringSHA256(rawKey),
		OwnerID:    in.OwnerID,
		Scopes:     in.Scopes,
		AllowedIPs: in.AllowedIPs,
		Status:     "active",
		ExpiresAt:  in.ExpiresAt,
		CreatedAt:  time.Now().UTC(),
	}
	if len(in.RoleCodes) == 0 {
		if err := s.repo.CreateAPIKey(ctx, k); err != nil {
			return nil, "", err
		}
	} else {
		actor, ok := principal.FromContext(ctx)
		if !ok || actor.EffectiveTenant() != in.TenantID {
			return nil, "", apperr.Forbidden("role grant requires an authorized principal")
		}
		if err := s.authz.WithAuthorizationLock(ctx, in.TenantID, true, func(tx context.Context, _ int64) error {
			if err := s.authz.RequireSuper(tx, actor, authzapp.BindingGrant); err != nil {
				return err
			}
			if err := s.repo.CreateAPIKey(tx, k); err != nil {
				return err
			}
			for _, code := range in.RoleCodes {
				if err := s.authz.BindExistingCredential(tx, actor, kind, k.ID, code); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return nil, "", err
		}
	}
	return k, rawKey, nil
}

func (s *IAMService) ListAPIKeys(ctx context.Context, tenantID string) ([]domain.APIKey, error) {
	return s.repo.ListAPIKeys(ctx, tenantID)
}

func (s *IAMService) RevokeAPIKey(ctx context.Context, tenantID, id string) error {
	return s.repo.RevokeAPIKey(ctx, tenantID, id)
}

func (s *IAMService) ResolveAPIKey(ctx context.Context, rawKey, clientIP string) (principal.Principal, error) {
	k, err := s.repo.FindAPIKeyByHash(ctx, hashStringSHA256(rawKey))
	if err != nil || k == nil || k.Status != "active" {
		return principal.Principal{}, apperr.Unauthorized("invalid api key")
	}
	if k.ExpiresAt != nil && time.Now().UTC().After(*k.ExpiresAt) {
		return principal.Principal{}, apperr.Unauthorized("api key expired")
	}
	cst := principal.Constraints{AllowedIPs: k.AllowedIPs, ExpiresAt: k.ExpiresAt}
	if !cst.MatchesIP(clientIP) {
		return principal.Principal{}, apperr.Forbidden("api key ip denied")
	}
	_ = s.repo.TouchAPIKey(ctx, k.ID)
	return principal.Principal{
		Kind:        principal.Kind(k.Kind),
		ID:          k.ID,
		TenantID:    k.TenantID,
		DisplayName: k.Name,
		Scopes:      k.Scopes,
		Constraints: cst,
		SourceIP:    clientIP,
	}, nil
}

// Enterprise SSO (RP)
func (s *IAMService) ListSSOConnectors(ctx context.Context, tenantID string) ([]domain.SSOConnector, error) {
	return s.repo.ListSSOConnectors(ctx, tenantID)
}

func (s *IAMService) SaveSSOConnector(ctx context.Context, c *domain.SSOConnector) error {
	now := time.Now().UTC()
	c.SyncConfigID = strings.TrimSpace(c.SyncConfigID)
	if c.SyncConfigID != "" {
		directory, err := s.directory(ctx, c.TenantID, c.SyncConfigID)
		if err != nil {
			return err
		}
		if directory == nil {
			return apperr.Validation("sync directory does not exist")
		}
	}
	if c.ID == "" {
		c.ID = uuid.NewString()
		c.CreatedAt = now
	} else {
		existing, err := s.repo.FindSSOConnectorByID(ctx, c.TenantID, c.ID)
		if err != nil {
			return err
		}
		if existing == nil {
			return apperr.NotFound("sso connector not found")
		}
		c.CreatedAt = existing.CreatedAt
		if c.Config == nil {
			c.Config = map[string]any{}
		}
		if secret, _ := c.Config["client_secret"].(string); secret == "" {
			if original, found := existing.Config["client_secret"]; found {
				c.Config["client_secret"] = original
			}
		}
	}
	if c.DefaultRole != "" && c.DefaultRole != authzdomain.RoleUser {
		return apperr.Validation("automatic provisioning requires the base user role")
	}
	c.DefaultRole = authzdomain.RoleUser
	c.UpdatedAt = now
	return s.repo.SaveSSOConnector(ctx, c)
}

func (s *IAMService) DeleteSSOConnector(ctx context.Context, tenantID, id string) error {
	return s.repo.DeleteSSOConnector(ctx, tenantID, id)
}

func (s *IAMService) StartSSOLogin(ctx context.Context, tenantID, code, redirectURI string) (string, error) {
	connCfg, err := s.repo.FindSSOConnectorByCode(ctx, tenantID, code)
	if err != nil || connCfg == nil || !connCfg.Enabled {
		return "", apperr.NotFound("sso connector not found or disabled")
	}
	adapter, err := infrastructure.BuildConnector(*connCfg)
	if err != nil {
		return "", apperr.BadRequest(err.Error())
	}
	state := uuid.NewString()
	_ = s.kv.Set(ctx, "sso:state:"+state, []byte(code), 10*time.Minute)
	return adapter.AuthCodeURL(ctx, state, redirectURI)
}

func (s *IAMService) CompleteSSOCallback(ctx context.Context, tenantID, code, state, authCode, redirectURI string) (*TokenPair, *orgdomain.User, error) {
	if state == "" {
		return nil, nil, apperr.BadRequest("missing state")
	}
	savedCode, err := s.kv.Get(ctx, "sso:state:"+state)
	if err != nil || string(savedCode) != code {
		return nil, nil, apperr.Unauthorized("invalid or expired sso state")
	}
	_ = s.kv.Delete(ctx, "sso:state:"+state)

	connCfg, err := s.repo.FindSSOConnectorByCode(ctx, tenantID, code)
	if err != nil || connCfg == nil || !connCfg.Enabled {
		return nil, nil, apperr.NotFound("sso connector not found")
	}
	adapter, err := infrastructure.BuildConnector(*connCfg)
	if err != nil {
		return nil, nil, err
	}
	extInfo, err := adapter.Exchange(ctx, authCode, redirectURI)
	if err != nil {
		return nil, nil, apperr.Unauthorized("sso exchange failed: " + err.Error())
	}

	user, err := s.resolveSSOUser(ctx, tenantID, connCfg, extInfo)
	if err != nil {
		return nil, nil, err
	}

	// Backfill the avatar from the IdP profile when the local account still
	// carries the generated placeholder: HR snapshots often lack photos while
	// the IdP profile has one.
	if extInfo.AvatarURL != "" && (user.AvatarURL == "" || strings.HasPrefix(user.AvatarURL, "/api/v1/avatar/")) {
		avatar := extInfo.AvatarURL
		if updated, err := s.users.UpdateUser(ctx, orgapp.UpdateUserInput{
			TenantID: tenantID, ID: user.ID, AvatarURL: &avatar,
		}); err == nil {
			user = updated
		}
	}

	pair, err := s.issueUserTokenPair(ctx, user, "admin-web", nil, "")
	return pair, user, err
}

// CompleteOIDCLogin authenticates user for an embedded zitadel/oidc AuthRequest and returns the OP callback URL.
func (s *IAMService) CompleteOIDCLogin(ctx context.Context, authReqID, username, password string) (string, error) {
	st, err := s.storage.GetAuthRequestState(ctx, authReqID)
	if err != nil {
		return "", apperr.NotFound("oidc auth request expired or not found")
	}
	u, err := s.users.FindByUsername(ctx, "default", username)
	if err != nil || u == nil || !u.CheckPassword(password) {
		return "", apperr.Unauthorized("invalid username or password")
	}
	if !u.IsActive() {
		return "", apperr.Forbidden("account disabled")
	}
	st.UserID = u.ID
	st.AuthTime = time.Now().UTC()
	st.AMR = []string{"pwd"}
	st.IsDone = true
	if err := s.storage.SaveAuthRequestState(ctx, st); err != nil {
		return "", err
	}
	return op.AuthCallbackURL(s.op)(ctx, authReqID), nil
}

func (s *IAMService) ListOAuthClients(ctx context.Context, tenantID string) ([]domain.OAuthClient, error) {
	return s.repo.ListOAuthClients(ctx, tenantID)
}

// OAuthClientInput is the admin-managed surface of an OAuth 2.0 / OIDC client.
type OAuthClientInput struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	IsConfidential bool     `json:"is_confidential"`
	RedirectURIs   []string `json:"redirect_uris"`
	PostLogoutURIs []string `json:"post_logout_uris"`
	GrantTypes     []string `json:"grant_types"`
	Scopes         []string `json:"scopes"`
	DevMode        bool     `json:"dev_mode"`
}

// protectedOAuthClientIDs can never be deleted: the console itself depends on them.
var protectedOAuthClientIDs = map[string]bool{"admin-web": true}

var (
	oauthClientIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]([a-z0-9._-]{0,62})$`)
	validGrantTypes      = map[string]bool{
		"authorization_code": true,
		"refresh_token":      true,
		"client_credentials": true,
	}
)

// CreateOAuthClient registers a new client. The plaintext secret is returned only once.
func (s *IAMService) CreateOAuthClient(ctx context.Context, tenantID string, in OAuthClientInput) (*domain.OAuthClient, string, error) {
	in.ID = strings.TrimSpace(in.ID)
	normalized, err := normalizeOAuthClientInput(in)
	if err != nil {
		return nil, "", err
	}
	existing, err := s.repo.GetOAuthClient(ctx, normalized.ID)
	if err != nil {
		return nil, "", err
	}
	if existing != nil {
		return nil, "", apperr.Conflict("client_id already exists: " + normalized.ID)
	}
	client := &domain.OAuthClient{
		ID:             normalized.ID,
		TenantID:       tenantID,
		Name:           normalized.Name,
		IsConfidential: normalized.IsConfidential,
		RedirectURIs:   normalized.RedirectURIs,
		PostLogoutURIs: normalized.PostLogoutURIs,
		GrantTypes:     normalized.GrantTypes,
		Scopes:         normalized.Scopes,
		DevMode:        normalized.DevMode,
		CreatedAt:      time.Now().UTC(),
	}
	secret := ""
	if client.IsConfidential {
		if secret, err = newOAuthClientSecret(); err != nil {
			return nil, "", err
		}
		hash, herr := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
		if herr != nil {
			return nil, "", apperr.Internal("hash client secret", herr)
		}
		client.ClientSecretHash = string(hash)
	}
	if err := s.repo.UpsertOAuthClient(ctx, client); err != nil {
		return nil, "", err
	}
	return client, secret, nil
}

// UpdateOAuthClient updates metadata in place, keeping the current secret unless rotateSecret is set.
func (s *IAMService) UpdateOAuthClient(ctx context.Context, tenantID, clientID string, in OAuthClientInput, rotateSecret bool) (*domain.OAuthClient, string, error) {
	in.ID = clientID
	normalized, err := normalizeOAuthClientInput(in)
	if err != nil {
		return nil, "", err
	}
	existing, err := s.repo.GetOAuthClient(ctx, clientID)
	if err != nil {
		return nil, "", err
	}
	if existing == nil || existing.TenantID != tenantID {
		return nil, "", apperr.NotFound("oauth client not found")
	}
	client := &domain.OAuthClient{
		ID:               existing.ID,
		TenantID:         existing.TenantID,
		Name:             normalized.Name,
		IsConfidential:   normalized.IsConfidential,
		RedirectURIs:     normalized.RedirectURIs,
		PostLogoutURIs:   normalized.PostLogoutURIs,
		GrantTypes:       normalized.GrantTypes,
		Scopes:           normalized.Scopes,
		DevMode:          normalized.DevMode,
		ClientSecretHash: existing.ClientSecretHash,
		CreatedAt:        existing.CreatedAt,
	}
	secret := ""
	// A confidential client always needs a secret; rotate when asked or when it had none.
	if client.IsConfidential && (rotateSecret || client.ClientSecretHash == "") {
		if secret, err = newOAuthClientSecret(); err != nil {
			return nil, "", err
		}
		hash, herr := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
		if herr != nil {
			return nil, "", apperr.Internal("hash client secret", herr)
		}
		client.ClientSecretHash = string(hash)
	}
	if !client.IsConfidential {
		client.ClientSecretHash = ""
	}
	if err := s.repo.UpsertOAuthClient(ctx, client); err != nil {
		return nil, "", err
	}
	return client, secret, nil
}

// RotateOAuthClientSecret issues a new secret for a confidential client.
func (s *IAMService) RotateOAuthClientSecret(ctx context.Context, tenantID, clientID string) (*domain.OAuthClient, string, error) {
	existing, err := s.repo.GetOAuthClient(ctx, clientID)
	if err != nil {
		return nil, "", err
	}
	if existing == nil || existing.TenantID != tenantID {
		return nil, "", apperr.NotFound("oauth client not found")
	}
	if !existing.IsConfidential {
		return nil, "", apperr.Validation("public PKCE clients do not have a secret; switch the client to confidential first")
	}
	secret, err := newOAuthClientSecret()
	if err != nil {
		return nil, "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", apperr.Internal("hash client secret", err)
	}
	existing.ClientSecretHash = string(hash)
	if err := s.repo.UpsertOAuthClient(ctx, existing); err != nil {
		return nil, "", err
	}
	return existing, secret, nil
}

// DeleteOAuthClient removes a client registration.
func (s *IAMService) DeleteOAuthClient(ctx context.Context, tenantID, clientID string) error {
	if protectedOAuthClientIDs[clientID] {
		return apperr.Forbidden("the built-in console client cannot be deleted")
	}
	existing, err := s.repo.GetOAuthClient(ctx, clientID)
	if err != nil {
		return err
	}
	if existing == nil || existing.TenantID != tenantID {
		return apperr.NotFound("oauth client not found")
	}
	return s.repo.DeleteOAuthClient(ctx, tenantID, clientID)
}

func newOAuthClientSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", apperr.Internal("generate client secret", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// normalizeOAuthClientInput validates and fills defaults for an OAuth client definition.
func normalizeOAuthClientInput(in OAuthClientInput) (OAuthClientInput, error) {
	in.ID = strings.TrimSpace(in.ID)
	in.Name = strings.TrimSpace(in.Name)
	if !oauthClientIDPattern.MatchString(in.ID) {
		return in, apperr.Validation("client_id must start with a letter and contain only lowercase letters, digits, '.', '_' or '-' (2-64 chars)")
	}
	if in.Name == "" {
		return in, apperr.Validation("client name is required")
	}

	grants := make([]string, 0, len(in.GrantTypes))
	for _, g := range in.GrantTypes {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		if !validGrantTypes[g] {
			return in, apperr.Validation("unsupported grant type: " + g)
		}
		grants = append(grants, g)
	}
	if len(grants) == 0 {
		grants = []string{"authorization_code", "refresh_token"}
	}
	in.GrantTypes = grants

	needsRedirect := false
	for _, g := range grants {
		if g == "authorization_code" {
			needsRedirect = true
		}
	}
	if needsRedirect && len(in.RedirectURIs) == 0 {
		return in, apperr.Validation("authorization_code clients require at least one redirect_uri")
	}
	if hasGrant(grants, "client_credentials") && !in.IsConfidential {
		return in, apperr.Validation("client_credentials requires a confidential client")
	}

	uris, err := normalizeURIs(in.RedirectURIs, "redirect_uri")
	if err != nil {
		return in, err
	}
	in.RedirectURIs = uris
	if uris, err = normalizeURIs(in.PostLogoutURIs, "post_logout_uri"); err != nil {
		return in, err
	}
	in.PostLogoutURIs = uris

	scopes := make([]string, 0, len(in.Scopes))
	seen := make(map[string]bool, len(in.Scopes))
	for _, sc := range in.Scopes {
		sc = strings.TrimSpace(sc)
		if sc == "" || seen[sc] {
			continue
		}
		seen[sc] = true
		scopes = append(scopes, sc)
	}
	if len(scopes) == 0 {
		scopes = []string{"openid", "profile", "email", "offline_access"}
	}
	in.Scopes = scopes

	// DevMode relaxes strict HTTPS redirect checks in the embedded OP; enable it for localhost.
	if !in.DevMode {
		for _, u := range in.RedirectURIs {
			if strings.HasPrefix(u, "http://localhost") || strings.HasPrefix(u, "http://127.0.0.1") {
				in.DevMode = true
				break
			}
		}
	}
	return in, nil
}

func hasGrant(grants []string, want string) bool {
	for _, g := range grants {
		if g == want {
			return true
		}
	}
	return false
}

func normalizeURIs(raw []string, label string) ([]string, error) {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parsed, err := url.Parse(item)
		if err != nil || parsed.Scheme == "" {
			return nil, apperr.Validation("invalid " + label + ": " + item)
		}
		if parsed.Scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
			return nil, apperr.Validation(label + " must use https outside localhost: " + item)
		}
		out = append(out, item)
	}
	return out, nil
}

func isLoopbackHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func hashStringSHA256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (s *IAMService) RevokeUserSessions(ctx context.Context, tenantID, userID string) error {
	return s.uow.WithinTx(ctx, func(tx context.Context) error {
		if err := s.repo.RevokeUserLoginSessions(tx, tenantID, userID, time.Now().UTC()); err != nil {
			return err
		}
		if err := s.repo.RevokeUserRefreshTokens(tx, tenantID, userID, ""); err != nil {
			return err
		}
		if s.revocations != nil {
			return s.revocations.PublishUserRevocation(tx, tenantID, userID)
		}
		return nil
	})
}
