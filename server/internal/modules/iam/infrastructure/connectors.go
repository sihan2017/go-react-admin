package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/domain"
	"golang.org/x/oauth2"
)

func BuildConnector(c domain.SSOConnector) (domain.IdentityConnector, error) {
	switch c.Type {
	case "oidc":
		return &OIDCConnector{cfg: c}, nil
	case "oauth2":
		return &OAuth2Connector{cfg: c}, nil
	default:
		return nil, fmt.Errorf("unsupported sso connector type %q", c.Type)
	}
}

func strFromMap(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func strSliceFromMap(m map[string]any, key string, fallback []string) []string {
	raw, ok := m[key]
	if !ok {
		return fallback
	}
	switch v := raw.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			return out
		}
	case string:
		if parts := strings.Fields(v); len(parts) > 0 {
			return parts
		}
	}
	return fallback
}

// ExtractDotPath extracts a string field from nested JSON maps, e.g. "data.user.userid".
func ExtractDotPath(data map[string]any, path string) string {
	if path == "" || data == nil {
		return ""
	}
	parts := strings.Split(path, ".")
	var cur any = data
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur, ok = m[p]
		if !ok {
			return ""
		}
	}
	if cur == nil {
		return ""
	}
	return fmt.Sprintf("%v", cur)
}

// OIDCConnector handles standard enterprise OIDC Identity Providers (Keycloak, Okta, Azure AD, Authing, etc.).
type OIDCConnector struct {
	cfg domain.SSOConnector
}

func (c *OIDCConnector) Type() string { return "oidc" }

func (c *OIDCConnector) oauthConfig(ctx context.Context, redirectURI string) (*gooidc.Provider, *oauth2.Config, error) {
	issuer := strFromMap(c.cfg.Config, "issuer")
	if issuer == "" {
		return nil, nil, fmt.Errorf("oidc connector %q missing issuer", c.cfg.Code)
	}
	provider, err := gooidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, nil, fmt.Errorf("oidc discovery (%s): %w", issuer, err)
	}
	scopes := strSliceFromMap(c.cfg.Config, "scopes", []string{gooidc.ScopeOpenID, "profile", "email"})
	oc := &oauth2.Config{
		ClientID:     strFromMap(c.cfg.Config, "client_id"),
		ClientSecret: strFromMap(c.cfg.Config, "client_secret"),
		Endpoint:     provider.Endpoint(),
		RedirectURL:  redirectURI,
		Scopes:       scopes,
	}
	return provider, oc, nil
}

func (c *OIDCConnector) AuthCodeURL(ctx context.Context, state, redirectURI string) (string, error) {
	_, oc, err := c.oauthConfig(ctx, redirectURI)
	if err != nil {
		return "", err
	}
	return oc.AuthCodeURL(state), nil
}

func (c *OIDCConnector) Exchange(ctx context.Context, code, redirectURI string) (*domain.ExternalUserInfo, error) {
	provider, oc, err := c.oauthConfig(ctx, redirectURI)
	if err != nil {
		return nil, err
	}
	tok, err := oc.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("oidc token exchange: %w", err)
	}

	claims := map[string]any{}
	if rawIDToken, ok := tok.Extra("id_token").(string); ok && rawIDToken != "" {
		verifier := provider.Verifier(&gooidc.Config{ClientID: oc.ClientID})
		idToken, err := verifier.Verify(ctx, rawIDToken)
		if err != nil {
			return nil, fmt.Errorf("verify id_token: %w", err)
		}
		_ = idToken.Claims(&claims)
	}
	if ui, err := provider.UserInfo(ctx, oauth2.StaticTokenSource(tok)); err == nil {
		var uiClaims map[string]any
		if err := ui.Claims(&uiClaims); err == nil {
			for k, v := range uiClaims {
				if _, exists := claims[k]; !exists {
					claims[k] = v
				}
			}
		}
	}

	sub := ExtractDotPath(claims, strWithDefault(c.cfg.Config, "claim_sub", "sub"))
	if sub == "" {
		return nil, fmt.Errorf("oidc claims missing subject")
	}
	username := ExtractDotPath(claims, strWithDefault(c.cfg.Config, "claim_username", "preferred_username"))
	if username == "" {
		username = ExtractDotPath(claims, "email")
	}
	if username == "" {
		username = sub
	}
	emailVerified, _ := claims["email_verified"].(bool)
	return &domain.ExternalUserInfo{
		Subject:       sub,
		Username:      username,
		DisplayName:   ExtractDotPath(claims, strWithDefault(c.cfg.Config, "claim_name", "name")),
		Email:         ExtractDotPath(claims, strWithDefault(c.cfg.Config, "claim_email", "email")),
		EmailVerified: emailVerified,
		ExternalID:    ExtractDotPath(claims, strWithDefault(c.cfg.Config, "claim_external_id", "employee_id")),
		RawClaims:     claims,
	}, nil
}

// OAuth2Connector supports custom OAuth2 providers (WeCom, DingTalk, Feishu, GitHub, internal SSO).
//
// Non-standard IdPs can be adapted purely through configuration:
//   - token_method: "GET" exchanges the code via query string instead of a
//     POST form (non-standard IdP variant).
//   - userinfo_token_in: "query" passes the access token as a query param
//     (userinfo_token_param, default "access_token") instead of a Bearer header.
//   - userinfo_success_path / userinfo_success_value validate the business
//     envelope (e.g. code = 0).
//   - claim_* keys are dot paths into the userinfo JSON (e.g. "data.uniqueNo").
type OAuth2Connector struct {
	cfg domain.SSOConnector
}

func (c *OAuth2Connector) Type() string { return "oauth2" }

func (c *OAuth2Connector) oauthConfig(redirectURI string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     strFromMap(c.cfg.Config, "client_id"),
		ClientSecret: strFromMap(c.cfg.Config, "client_secret"),
		Endpoint: oauth2.Endpoint{
			AuthURL:  strFromMap(c.cfg.Config, "auth_url"),
			TokenURL: strFromMap(c.cfg.Config, "token_url"),
		},
		RedirectURL: redirectURI,
		Scopes:      strSliceFromMap(c.cfg.Config, "scopes", nil),
	}
}

func (c *OAuth2Connector) AuthCodeURL(_ context.Context, state, redirectURI string) (string, error) {
	oc := c.oauthConfig(redirectURI)
	if oc.Endpoint.AuthURL == "" {
		return "", fmt.Errorf("oauth2 connector %q missing auth_url", c.cfg.Code)
	}
	return oc.AuthCodeURL(state), nil
}

func (c *OAuth2Connector) Exchange(ctx context.Context, code, redirectURI string) (*domain.ExternalUserInfo, error) {
	oc := c.oauthConfig(redirectURI)
	var tok *oauth2.Token
	var err error
	if strings.EqualFold(strFromMap(c.cfg.Config, "token_method"), "get") {
		tok, err = c.exchangeViaQuery(ctx, oc, code, redirectURI)
	} else {
		tok, err = oc.Exchange(ctx, code)
	}
	if err != nil {
		return nil, fmt.Errorf("oauth2 token exchange: %w", err)
	}
	userinfoURL := strFromMap(c.cfg.Config, "userinfo_url")
	if userinfoURL == "" {
		return nil, fmt.Errorf("oauth2 connector %q missing userinfo_url", c.cfg.Code)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, userinfoURL, nil)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(strFromMap(c.cfg.Config, "userinfo_token_in"), "query") {
		param := strFromMap(c.cfg.Config, "userinfo_token_param")
		if param == "" {
			param = "access_token"
		}
		q := req.URL.Query()
		q.Set(param, tok.AccessToken)
		req.URL.RawQuery = q.Encode()
	} else {
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	}
	req.Header.Set("Accept", "application/json")

	hc := &http.Client{Timeout: 8 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("oauth2 userinfo status %d", resp.StatusCode)
	}

	var claims map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&claims); err != nil {
		return nil, err
	}
	if successPath := strFromMap(c.cfg.Config, "userinfo_success_path"); successPath != "" {
		got := ExtractDotPath(claims, successPath)
		want := strWithDefault(c.cfg.Config, "userinfo_success_value", "0")
		if got != want {
			return nil, fmt.Errorf("oauth2 userinfo business error: %s=%q (expected %q)", successPath, got, want)
		}
	}

	sub := ExtractDotPath(claims, strWithDefault(c.cfg.Config, "claim_sub", "id"))
	if sub == "" {
		sub = ExtractDotPath(claims, "sub")
	}
	if sub == "" {
		return nil, fmt.Errorf("oauth2 userinfo missing subject")
	}
	username := ExtractDotPath(claims, strWithDefault(c.cfg.Config, "claim_username", "login"))
	if username == "" {
		username = sub
	}
	externalID := ExtractDotPath(claims, strWithDefault(c.cfg.Config, "claim_external_id", "external_id"))
	if externalID == "" {
		// Fall back to the subject so directory bindings keyed by the same
		// upstream identity still auto-correlates.
		externalID = sub
	}
	emailVerified, _ := claims["email_verified"].(bool)
	return &domain.ExternalUserInfo{
		Subject:       sub,
		Username:      username,
		DisplayName:   ExtractDotPath(claims, strWithDefault(c.cfg.Config, "claim_name", "name")),
		Email:         ExtractDotPath(claims, strWithDefault(c.cfg.Config, "claim_email", "email")),
		EmailVerified: emailVerified,
		Phone:         ExtractDotPath(claims, strFromMap(c.cfg.Config, "claim_phone")),
		AvatarURL:     ExtractDotPath(claims, strFromMap(c.cfg.Config, "claim_avatar_url")),
		ExternalID:    externalID,
		RawClaims:     claims,
	}, nil
}

// exchangeViaQuery performs the authorization-code exchange as a GET request
// with all parameters in the query string, as required by some enterprise
// non-standard IdPs. The token response keeps the standard top-level
// access_token / refresh_token / expires_in fields (numbers or strings).
func (c *OAuth2Connector) exchangeViaQuery(ctx context.Context, oc *oauth2.Config, code, redirectURI string) (*oauth2.Token, error) {
	if oc.Endpoint.TokenURL == "" {
		return nil, fmt.Errorf("oauth2 connector %q missing token_url", c.cfg.Code)
	}
	q := url.Values{
		"client_id":     {oc.ClientID},
		"client_secret": {oc.ClientSecret},
		"code":          {code},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {redirectURI},
	}
	endpoint, err := url.Parse(oc.Endpoint.TokenURL)
	if err != nil {
		return nil, err
	}
	merged := endpoint.Query()
	for k, vs := range q {
		for _, v := range vs {
			merged.Set(k, v)
		}
	}
	endpoint.RawQuery = merged.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	hc := &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("token endpoint status %d", resp.StatusCode)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	access, _ := payload["access_token"].(string)
	if access == "" {
		return nil, fmt.Errorf("token response missing access_token")
	}
	tok := &oauth2.Token{AccessToken: access, TokenType: "Bearer"}
	if refresh, ok := payload["refresh_token"].(string); ok {
		tok.RefreshToken = refresh
	}
	switch exp := payload["expires_in"].(type) {
	case float64:
		if exp > 0 {
			tok.Expiry = time.Now().Add(time.Duration(exp) * time.Second)
		}
	case string:
		if n, err := strconv.ParseInt(exp, 10, 64); err == nil && n > 0 {
			tok.Expiry = time.Now().Add(time.Duration(n) * time.Second)
		}
	}
	return tok, nil
}

func strWithDefault(m map[string]any, key, def string) string {
	if s := strFromMap(m, key); s != "" {
		return s
	}
	return def
}
