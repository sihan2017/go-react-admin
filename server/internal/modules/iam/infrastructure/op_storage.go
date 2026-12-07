package infrastructure

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/google/uuid"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/domain"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	"github.com/zhoujian/go-react-admin/server/internal/platform/kvstore"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"
	"golang.org/x/crypto/bcrypt"
)

const (
	authReqPrefix  = "oidc:authreq:"
	authCodePrefix = "oidc:code:"
	authReqTTL     = 15 * time.Minute
)

// AuthRequestState is persisted in KVStore (PostgreSQL in standalone, Redis in distributed).
type AuthRequestState struct {
	ID            string              `json:"id"`
	ApplicationID string              `json:"application_id"`
	CallbackURI   string              `json:"callback_uri"`
	TransferState string              `json:"transfer_state"`
	Prompt        []string            `json:"prompt"`
	LoginHint     string              `json:"login_hint"`
	MaxAuthAge    *time.Duration      `json:"max_auth_age,omitempty"`
	UserID        string              `json:"user_id"`
	Scopes        []string            `json:"scopes"`
	Audience      []string            `json:"audience"`
	Nonce         string              `json:"nonce"`
	ResponseType  oidc.ResponseType   `json:"response_type"`
	ResponseMode  oidc.ResponseMode   `json:"response_mode"`
	CodeChallenge *oidc.CodeChallenge `json:"code_challenge,omitempty"`
	AMR           []string            `json:"amr,omitempty"`
	AuthTime      time.Time           `json:"auth_time"`
	IsDone        bool                `json:"is_done"`
}

func (a *AuthRequestState) GetID() string                         { return a.ID }
func (a *AuthRequestState) GetACR() string                        { return "" }
func (a *AuthRequestState) GetAMR() []string                      { return a.AMR }
func (a *AuthRequestState) GetAudience() []string                 { return a.Audience }
func (a *AuthRequestState) GetAuthTime() time.Time                { return a.AuthTime }
func (a *AuthRequestState) GetClientID() string                   { return a.ApplicationID }
func (a *AuthRequestState) GetCodeChallenge() *oidc.CodeChallenge { return a.CodeChallenge }
func (a *AuthRequestState) GetNonce() string                      { return a.Nonce }
func (a *AuthRequestState) GetRedirectURI() string                { return a.CallbackURI }
func (a *AuthRequestState) GetResponseType() oidc.ResponseType    { return a.ResponseType }
func (a *AuthRequestState) GetResponseMode() oidc.ResponseMode    { return a.ResponseMode }
func (a *AuthRequestState) GetScopes() []string                   { return a.Scopes }
func (a *AuthRequestState) GetState() string                      { return a.TransferState }
func (a *AuthRequestState) GetSubject() string                    { return a.UserID }
func (a *AuthRequestState) Done() bool                            { return a.IsDone }

type refreshTokenRequest struct {
	sub      string
	clientID string
	scopes   []string
	audience []string
	authTime time.Time
}

func (r *refreshTokenRequest) GetAMR() []string            { return []string{"pwd"} }
func (r *refreshTokenRequest) GetAudience() []string       { return r.audience }
func (r *refreshTokenRequest) GetAuthTime() time.Time      { return r.authTime }
func (r *refreshTokenRequest) GetClientID() string         { return r.clientID }
func (r *refreshTokenRequest) GetScopes() []string         { return r.scopes }
func (r *refreshTokenRequest) GetSubject() string          { return r.sub }
func (r *refreshTokenRequest) SetCurrentScopes(s []string) { r.scopes = s }

type clientCredsRequest struct {
	clientID string
	scopes   []string
}

func (c *clientCredsRequest) GetSubject() string    { return c.clientID }
func (c *clientCredsRequest) GetAudience() []string { return []string{c.clientID} }
func (c *clientCredsRequest) GetScopes() []string   { return c.scopes }

// opClient adapts domain.OAuthClient to zitadel op.Client.
type opClient struct {
	c        *domain.OAuthClient
	loginURL string
}

func (o *opClient) GetID() string                        { return o.c.ID }
func (o *opClient) RedirectURIs() []string               { return o.c.RedirectURIs }
func (o *opClient) PostLogoutRedirectURIs() []string     { return o.c.PostLogoutURIs }
func (o *opClient) LoginURL(id string) string            { return o.loginURL + id }
func (o *opClient) DevMode() bool                        { return o.c.DevMode }
func (o *opClient) IDTokenLifetime() time.Duration       { return 15 * time.Minute }
func (o *opClient) IDTokenUserinfoClaimsAssertion() bool { return true }
func (o *opClient) ClockSkew() time.Duration             { return 5 * time.Second }

func (o *opClient) ApplicationType() op.ApplicationType {
	if o.c.IsConfidential {
		return op.ApplicationTypeWeb
	}
	return op.ApplicationTypeUserAgent
}

func (o *opClient) AuthMethod() oidc.AuthMethod {
	if o.c.IsConfidential {
		return oidc.AuthMethodBasic
	}
	return oidc.AuthMethodNone
}

func (o *opClient) AccessTokenType() op.AccessTokenType {
	return op.AccessTokenTypeJWT
}

func (o *opClient) ResponseTypes() []oidc.ResponseType {
	return []oidc.ResponseType{oidc.ResponseTypeCode}
}

func (o *opClient) GrantTypes() []oidc.GrantType {
	out := make([]oidc.GrantType, 0, len(o.c.GrantTypes))
	for _, g := range o.c.GrantTypes {
		out = append(out, oidc.GrantType(g))
	}
	return out
}

func (o *opClient) RestrictAdditionalIdTokenScopes() func(scopes []string) []string {
	return func(scopes []string) []string { return scopes }
}

func (o *opClient) RestrictAdditionalAccessTokenScopes() func(scopes []string) []string {
	return func(scopes []string) []string { return scopes }
}

func (o *opClient) IsScopeAllowed(scope string) bool {
	if len(o.c.Scopes) == 0 {
		return true
	}
	for _, s := range o.c.Scopes {
		if s == scope {
			return true
		}
	}
	return strings.HasPrefix(scope, "org:") || strings.HasPrefix(scope, "authz:")
}

type signingKeyAdapter struct {
	id  string
	key *rsa.PrivateKey
}

func (s signingKeyAdapter) SignatureAlgorithm() jose.SignatureAlgorithm { return jose.RS256 }
func (s signingKeyAdapter) Key() any                                    { return s.key }
func (s signingKeyAdapter) ID() string                                  { return s.id }

type publicKeyAdapter struct {
	id  string
	key *rsa.PublicKey
}

func (p publicKeyAdapter) ID() string                         { return p.id }
func (p publicKeyAdapter) Algorithm() jose.SignatureAlgorithm { return jose.RS256 }
func (p publicKeyAdapter) Use() string                        { return "sig" }
func (p publicKeyAdapter) Key() any                           { return p.key }

// OPStorage implements zitadel/oidc/v3/pkg/op.Storage + ClientCredentialsStorage + PrivateClaims.
type OPStorage struct {
	repo            domain.IAMRepository
	kv              kvstore.Store
	users           *orgapp.UserService
	authz           *authzapp.AuthzService
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
	loginBaseURL    string
}

func NewOPStorage(
	repo domain.IAMRepository,
	kv kvstore.Store,
	users *orgapp.UserService,
	authz *authzapp.AuthzService,
	accessTTL, refreshTTL time.Duration,
	loginBaseURL string,
) *OPStorage {
	return &OPStorage{
		repo:            repo,
		kv:              kv,
		users:           users,
		authz:           authz,
		accessTokenTTL:  accessTTL,
		refreshTokenTTL: refreshTTL,
		loginBaseURL:    loginBaseURL,
	}
}

func (s *OPStorage) Health(ctx context.Context) error {
	_, err := s.repo.GetActiveSigningKey(ctx)
	return err
}

func (s *OPStorage) CreateAuthRequest(ctx context.Context, authReq *oidc.AuthRequest, userID string) (op.AuthRequest, error) {
	id := uuid.NewString()
	var cc *oidc.CodeChallenge
	if authReq.CodeChallenge != "" {
		cc = &oidc.CodeChallenge{
			Challenge: authReq.CodeChallenge,
			Method:    authReq.CodeChallengeMethod,
		}
	}
	st := &AuthRequestState{
		ID:            id,
		ApplicationID: authReq.ClientID,
		CallbackURI:   authReq.RedirectURI,
		TransferState: authReq.State,
		Prompt:        authReq.Prompt,
		LoginHint:     authReq.LoginHint,
		UserID:        userID,
		Scopes:        authReq.Scopes,
		Audience:      []string{authReq.ClientID},
		Nonce:         authReq.Nonce,
		ResponseType:  authReq.ResponseType,
		ResponseMode:  authReq.ResponseMode,
		CodeChallenge: cc,
	}
	if err := s.SaveAuthRequestState(ctx, st); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *OPStorage) SaveAuthRequestState(ctx context.Context, st *AuthRequestState) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.kv.Set(ctx, authReqPrefix+st.ID, raw, authReqTTL)
}

func (s *OPStorage) GetAuthRequestState(ctx context.Context, id string) (*AuthRequestState, error) {
	raw, err := s.kv.Get(ctx, authReqPrefix+id)
	if err != nil {
		return nil, err
	}
	var st AuthRequestState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func (s *OPStorage) AuthRequestByID(ctx context.Context, id string) (op.AuthRequest, error) {
	return s.GetAuthRequestState(ctx, id)
}

func (s *OPStorage) AuthRequestByCode(ctx context.Context, code string) (op.AuthRequest, error) {
	idBytes, err := s.kv.Get(ctx, authCodePrefix+code)
	if err != nil {
		return nil, err
	}
	return s.GetAuthRequestState(ctx, string(idBytes))
}

func (s *OPStorage) SaveAuthCode(ctx context.Context, id string, code string) error {
	return s.kv.Set(ctx, authCodePrefix+code, []byte(id), 5*time.Minute)
}

func (s *OPStorage) DeleteAuthRequest(ctx context.Context, id string) error {
	return s.kv.Delete(ctx, authReqPrefix+id)
}

func (s *OPStorage) CreateAccessToken(ctx context.Context, req op.TokenRequest) (string, time.Time, error) {
	return uuid.NewString(), time.Now().UTC().Add(s.accessTokenTTL), nil
}

func (s *OPStorage) CreateAccessAndRefreshTokens(ctx context.Context, req op.TokenRequest, currentRefreshToken string) (string, string, time.Time, error) {
	if currentRefreshToken != "" {
		if old, err := s.repo.FindRefreshTokenByHash(ctx, hashSHA256(currentRefreshToken)); err == nil && old != nil {
			_ = s.repo.RevokeRefreshToken(ctx, old.ID)
		}
	}
	clientID := ""
	if r, ok := req.(interface{ GetClientID() string }); ok {
		clientID = r.GetClientID()
	}
	if clientID == "" && len(req.GetAudience()) > 0 {
		clientID = req.GetAudience()[0]
	}

	rawRefresh := "rt_" + uuid.NewString() + "_" + uuid.NewString()
	exp := time.Now().UTC().Add(s.refreshTokenTTL)
	if err := s.repo.CreateRefreshToken(ctx, &domain.RefreshToken{
		ID:        uuid.NewString(),
		TenantID:  "default",
		UserID:    req.GetSubject(),
		ClientID:  clientID,
		TokenHash: hashSHA256(rawRefresh),
		Scopes:    req.GetScopes(),
		ExpiresAt: exp,
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		return "", "", time.Time{}, err
	}
	return uuid.NewString(), rawRefresh, time.Now().UTC().Add(s.accessTokenTTL), nil
}

func (s *OPStorage) TokenRequestByRefreshToken(ctx context.Context, refreshToken string) (op.RefreshTokenRequest, error) {
	rt, err := s.repo.FindRefreshTokenByHash(ctx, hashSHA256(refreshToken))
	if err != nil || rt == nil || rt.Revoked || time.Now().UTC().After(rt.ExpiresAt) {
		return nil, op.ErrInvalidRefreshToken
	}
	return &refreshTokenRequest{
		sub:      rt.UserID,
		clientID: rt.ClientID,
		scopes:   rt.Scopes,
		audience: []string{rt.ClientID},
		authTime: rt.CreatedAt,
	}, nil
}

func (s *OPStorage) TerminateSession(ctx context.Context, userID, clientID string) error {
	return s.repo.RevokeUserRefreshTokens(ctx, "default", userID, clientID)
}

func (s *OPStorage) RevokeToken(ctx context.Context, tokenOrTokenID, userID, _ string) *oidc.Error {
	if userID == "" {
		if rt, err := s.repo.FindRefreshTokenByHash(ctx, hashSHA256(tokenOrTokenID)); err == nil && rt != nil {
			_ = s.repo.RevokeRefreshToken(ctx, rt.ID)
		}
		return nil
	}
	_ = s.kv.Set(ctx, "iam:revoked:"+tokenOrTokenID, []byte("1"), s.accessTokenTTL)
	return nil
}

func (s *OPStorage) GetRefreshTokenInfo(ctx context.Context, _ string, token string) (string, string, error) {
	rt, err := s.repo.FindRefreshTokenByHash(ctx, hashSHA256(token))
	if err != nil || rt == nil {
		return "", "", op.ErrInvalidRefreshToken
	}
	return rt.UserID, rt.ID, nil
}

func (s *OPStorage) SigningKey(ctx context.Context) (op.SigningKey, error) {
	k, err := s.repo.GetActiveSigningKey(ctx)
	if err != nil || k == nil {
		return nil, fmt.Errorf("no active signing key: %w", err)
	}
	return signingKeyAdapter{id: k.ID, key: k.PrivateKey}, nil
}

func (s *OPStorage) SignatureAlgorithms(context.Context) ([]jose.SignatureAlgorithm, error) {
	return []jose.SignatureAlgorithm{jose.RS256}, nil
}

func (s *OPStorage) KeySet(ctx context.Context) ([]op.Key, error) {
	keys, err := s.repo.ListSigningKeys(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]op.Key, 0, len(keys))
	for _, k := range keys {
		out = append(out, publicKeyAdapter{id: k.ID, key: k.PublicKey})
	}
	return out, nil
}

func (s *OPStorage) GetClientByClientID(ctx context.Context, clientID string) (op.Client, error) {
	c, err := s.repo.GetOAuthClient(ctx, clientID)
	if err != nil {
		return nil, oidc.ErrServerError().WithParent(err)
	}
	if c == nil {
		return nil, errors.New("client not found")
	}
	return &opClient{c: c, loginURL: s.loginBaseURL}, nil
}

func (s *OPStorage) AuthorizeClientIDSecret(ctx context.Context, clientID, clientSecret string) error {
	c, err := s.repo.GetOAuthClient(ctx, clientID)
	if err != nil {
		return oidc.ErrServerError().WithParent(err)
	}
	if c == nil || !c.IsConfidential {
		return errors.New("invalid client")
	}
	return bcrypt.CompareHashAndPassword([]byte(c.ClientSecretHash), []byte(clientSecret))
}

func (s *OPStorage) ClientCredentials(ctx context.Context, clientID, clientSecret string) (op.Client, error) {
	if err := s.AuthorizeClientIDSecret(ctx, clientID, clientSecret); err != nil {
		return nil, err
	}
	return s.GetClientByClientID(ctx, clientID)
}

func (s *OPStorage) ClientCredentialsTokenRequest(_ context.Context, clientID string, scopes []string) (op.TokenRequest, error) {
	return &clientCredsRequest{clientID: clientID, scopes: scopes}, nil
}

func (s *OPStorage) SetUserinfoFromScopes(_ context.Context, _ *oidc.UserInfo, _, _ string, _ []string) error {
	return nil
}

func (s *OPStorage) SetUserinfoFromRequest(ctx context.Context, ui *oidc.UserInfo, req op.IDTokenRequest, _ []string) error {
	return s.fillUserinfo(ctx, ui, req.GetSubject())
}

func (s *OPStorage) SetUserinfoFromToken(ctx context.Context, ui *oidc.UserInfo, _, subject, _ string) error {
	return s.fillUserinfo(ctx, ui, subject)
}

func (s *OPStorage) fillUserinfo(ctx context.Context, ui *oidc.UserInfo, subject string) error {
	u, err := s.users.GetByID(ctx, "default", subject)
	if err != nil || u == nil {
		ui.Subject = subject
		return nil
	}
	ui.Subject = u.ID
	ui.Name = u.DisplayName
	ui.PreferredUsername = u.Username
	if u.Email != "" {
		ui.Email = u.Email
		ui.EmailVerified = true
	}
	return nil
}

func (s *OPStorage) SetIntrospectionFromToken(ctx context.Context, resp *oidc.IntrospectionResponse, _, subject, clientID string) error {
	resp.Active = true
	resp.Subject = subject
	resp.ClientID = clientID
	return nil
}

func (s *OPStorage) GetPrivateClaimsFromScopes(ctx context.Context, userID, _ string, _ []string) (map[string]any, error) {
	return s.claimsForSubject(ctx, userID)
}

func (s *OPStorage) GetPrivateClaimsFromRequest(ctx context.Context, req op.TokenRequest, _ []string) (map[string]any, error) {
	return s.claimsForSubject(ctx, req.GetSubject())
}

func (s *OPStorage) claimsForSubject(ctx context.Context, subject string) (map[string]any, error) {
	u, err := s.users.GetByID(ctx, "default", subject)
	if err != nil || u == nil {
		return map[string]any{
			"kind": string(principal.KindService),
			"tid":  "default",
		}, nil
	}
	bindings, _ := s.authz.ListBindingsBySubject(ctx, u.EffectiveTenantSafe(), principal.KindUser, u.ID)
	roles := make([]string, 0, len(bindings))
	for _, b := range bindings {
		roles = append(roles, b.Role.Code)
	}
	memberships, _ := s.users.ListMemberships(ctx, u.EffectiveTenantSafe(), u.ID)
	orgIDs := make([]string, 0, len(memberships))
	for _, m := range memberships {
		orgIDs = append(orgIDs, m.OrgID)
	}
	claims := map[string]any{
		"kind":               string(principal.KindUser),
		"tid":                u.EffectiveTenantSafe(),
		"preferred_username": u.Username,
		"name":               u.DisplayName,
		"roles":              roles,
		"org_ids":            orgIDs,
	}
	if u.PrimaryOrgID != nil {
		claims["org_id"] = *u.PrimaryOrgID
	}
	return claims, nil
}

func (s *OPStorage) GetKeyByIDAndClientID(_ context.Context, _, _ string) (*jose.JSONWebKey, error) {
	return nil, errors.New("client jwt profile keys not configured")
}

func (s *OPStorage) ValidateJWTProfileScopes(_ context.Context, _ string, scopes []string) ([]string, error) {
	return scopes, nil
}

func hashSHA256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
