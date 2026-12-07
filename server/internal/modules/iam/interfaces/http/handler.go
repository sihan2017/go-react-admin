package http

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	authzhttp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/domain"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	orgdomain "github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/platform/config"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

type Handler struct {
	svc    *application.IAMService
	users  *orgapp.UserService
	authz  *authzapp.AuthzService
	issuer string
	cfg    *config.Config
}

func NewHandler(svc *application.IAMService, users *orgapp.UserService, authz *authzapp.AuthzService, cfg *config.Config) *Handler {
	return &Handler{svc: svc, users: users, authz: authz, issuer: cfg.Auth.Issuer, cfg: cfg}
}

// RegisterRoutes mounts embedded OIDC OP endpoints, public auth endpoints, and protected IAM endpoints.
func (h *Handler) RegisterRoutes(r *gin.Engine, api *gin.RouterGroup, authMW gin.HandlerFunc) {
	// 1. Embedded OIDC OP standard endpoints (zitadel/oidc v3)
	if h.svc.Provider() != nil {
		opHandler := gin.WrapH(h.svc.Provider())
		r.GET("/.well-known/openid-configuration", opHandler)
		r.GET("/authorize", opHandler)
		r.GET("/authorize/callback", opHandler)
		r.POST("/oauth/token", opHandler)
		r.POST("/oauth/introspect", opHandler)
		r.GET("/userinfo", opHandler)
		r.POST("/userinfo", opHandler)
		r.POST("/revoke", opHandler)
		r.GET("/end_session", opHandler)
		r.POST("/end_session", opHandler)
		r.GET("/keys", opHandler)
	}
	r.GET("/.well-known/jwks.json", h.jwks)

	// Embedded OIDC OP login endpoint
	r.GET("/oidc/login", h.oidcLoginPage)
	r.POST("/oidc/login", h.oidcLoginSubmit)

	// 2. Public Authentication & SSO RP endpoints
	authGrp := api.Group("/auth")
	authGrp.POST("/login", h.login)
	authGrp.POST("/refresh", h.refresh)
	authGrp.GET("/sso/providers", h.listPublicSSO)
	authGrp.GET("/sso/:code/login", h.ssoLoginRedirect)
	authGrp.GET("/sso/:code/callback", h.ssoCallback)

	r.GET("/auth/session", h.loginState)
	r.POST("/logout", authMW, h.logout)

	// 3. Authenticated user self-service & delegation endpoints
	authed := api.Group("", authMW)
	authed.POST("/auth/logout", h.logout)
	authed.POST("/auth/token-exchange", authzhttp.RequirePerm(h.authz, "iam:token-exchange:write", "iam.token"), h.tokenExchange)
	authed.GET("/me", h.me)
	authed.PUT("/me/profile", h.updateMyProfile)
	authed.PUT("/me/password", h.changeMyPassword)
	authed.GET("/me/permissions", h.myPermissions)

	// 4. IAM Admin endpoints (API Keys, OAuth Clients, SSO Connectors)
	authed.GET("/iam/clients", authzhttp.RequirePerm(h.authz, "iam:sso:read", "iam.client"), h.listOAuthClients)
	authed.POST("/iam/clients", authzhttp.RequirePerm(h.authz, "iam:sso:write", "iam.client"), h.createOAuthClient)
	authed.PUT("/iam/clients/:id", authzhttp.RequirePerm(h.authz, "iam:sso:write", "iam.client"), h.updateOAuthClient)
	authed.POST("/iam/clients/:id/rotate-secret", authzhttp.RequirePerm(h.authz, "iam:sso:write", "iam.client"), h.rotateOAuthClientSecret)
	authed.DELETE("/iam/clients/:id", authzhttp.RequirePerm(h.authz, "iam:sso:write", "iam.client"), h.deleteOAuthClient)
	authed.GET("/api-keys", authzhttp.RequirePerm(h.authz, "iam:apikey:read", "iam.api_key"), h.listAPIKeys)
	authed.POST("/api-keys", authzhttp.RequirePerm(h.authz, "iam:apikey:write", "iam.api_key"), h.createAPIKey)
	authed.DELETE("/api-keys/:id", authzhttp.RequirePerm(h.authz, "iam:apikey:write", "iam.api_key"), h.revokeAPIKey)

	authed.GET("/sso/directories", authzhttp.RequirePerm(h.authz, "iam:sso:read", "iam.sso"), h.listSyncDirectories)
	authed.GET("/sso/connectors", authzhttp.RequirePerm(h.authz, "iam:sso:read", "iam.sso"), h.listSSOConnectors)
	authed.POST("/sso/connectors", authzhttp.RequirePerm(h.authz, "iam:sso:write", "iam.sso"), h.saveSSOConnector)
	authed.PUT("/sso/connectors/:id", authzhttp.RequirePerm(h.authz, "iam:sso:write", "iam.sso"), h.saveSSOConnector)
	authed.DELETE("/sso/connectors/:id", authzhttp.RequirePerm(h.authz, "iam:sso:write", "iam.sso"), h.deleteSSOConnector)
}

func (h *Handler) jwks(c *gin.Context) {
	set, err := h.svc.GetJWKS(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, set)
}

func (h *Handler) login(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
		ClientID string `json:"client_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	pair, u, err := h.svc.Login(c.Request.Context(), "default", req.Username, req.Password, req.ClientID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if req.ClientID == "admin-web" {
		h.setBrowserCookies(c, pair)
	}
	response.OK(c, gin.H{
		"tokens": func() *application.TokenPair {
			if req.ClientID == "admin-web" {
				return nil
			}
			return pair
		}(),
		"expires_in": pair.ExpiresIn,
		"user": gin.H{
			"id":           u.ID,
			"code":         u.Code,
			"username":     u.Username,
			"display_name": u.DisplayName,
			"gender":       u.Gender,
			"email":        u.Email,
			"phone":        u.Phone,
			"title":        u.Title,
			"avatar_url":   u.AvatarURL,
		},
	})
}

func (h *Handler) refresh(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = c.ShouldBindJSON(&req)
	browser := false
	if req.RefreshToken == "" {
		if cookie, err := c.Cookie(h.cfg.Auth.RefreshCookieName); err == nil {
			req.RefreshToken = cookie
			browser = true
		}
	}
	if req.RefreshToken == "" {
		response.Fail(c, apperr.BadRequest("refresh token is required"))
		return
	}
	pair, err := h.svc.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if browser {
		h.setBrowserCookies(c, pair)
		response.OK(c, gin.H{"expires_in": pair.ExpiresIn})
		return
	}
	response.OK(c, pair)
}

func (h *Handler) logout(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = c.ShouldBindJSON(&req)
	if req.RefreshToken == "" {
		if cookie, err := c.Cookie(h.cfg.Auth.RefreshCookieName); err == nil {
			req.RefreshToken = cookie
		}
	}
	p := principal.MustFromContext(c.Request.Context())
	if err := h.svc.Logout(c.Request.Context(), p.TokenID, p.SessionID, req.RefreshToken); err != nil {
		h.clearBrowserCookies(c)
		response.Fail(c, err)
		return
	}
	h.clearBrowserCookies(c)
	response.OK(c, gin.H{"logged_out": true})
}

func (h *Handler) tokenExchange(c *gin.Context) {
	var req application.TokenExchangeInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	caller := principal.MustFromContext(c.Request.Context())
	pair, delegated, err := h.svc.TokenExchange(c.Request.Context(), caller, req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"tokens":    pair,
		"principal": delegated,
	})
}

func (h *Handler) me(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	var userInfo any
	if p.Kind == principal.KindUser && p.ID != "" {
		if u, err := h.users.GetByID(c.Request.Context(), p.EffectiveTenant(), p.ID); err == nil && u != nil {
			userInfo = userPayload(u)
		}
	}
	response.OK(c, gin.H{
		"principal": p,
		"user":      userInfo,
	})
}

func userPayload(u *orgdomain.User) gin.H {
	avatar := u.AvatarURL
	if avatar == "" {
		avatar = "/api/v1/avatar/" + u.Code
		if u.Code == "" {
			avatar = "/api/v1/avatar/" + u.Username
		}
	}
	return gin.H{
		"id":             u.ID,
		"code":           u.Code,
		"username":       u.Username,
		"display_name":   u.DisplayName,
		"gender":         u.Gender,
		"email":          u.Email,
		"phone":          u.Phone,
		"title":          u.Title,
		"avatar_url":     avatar,
		"primary_org_id": u.PrimaryOrgID,
		"source":         u.Source,
		"status":         u.Status,
		"ext":            u.Ext,
		"last_login_at":  u.LastLoginAt,
		"created_at":     u.CreatedAt,
	}
}

func (h *Handler) updateMyProfile(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if p.Kind != principal.KindUser || p.ID == "" {
		response.Fail(c, apperr.Forbidden("only user principals can update personal profile"))
		return
	}
	var req struct {
		DisplayName *string        `json:"display_name"`
		Gender      *string        `json:"gender"`
		Email       *string        `json:"email"`
		Phone       *string        `json:"phone"`
		Title       *string        `json:"title"`
		AvatarURL   *string        `json:"avatar_url"`
		Ext         map[string]any `json:"ext"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	existing, err := h.users.GetByID(c.Request.Context(), p.EffectiveTenant(), p.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if existing == nil {
		response.Fail(c, apperr.NotFound("user not found"))
		return
	}

	var mergedExt map[string]any
	if req.Ext != nil {
		mergedExt = make(map[string]any, len(existing.Ext)+len(req.Ext))
		for k, v := range existing.Ext {
			mergedExt[k] = v
		}
		for k, v := range req.Ext {
			mergedExt[k] = v
		}
	}
	var g *orgdomain.Gender
	if req.Gender != nil {
		val := orgdomain.Gender(*req.Gender)
		if val != orgdomain.GenderMale && val != orgdomain.GenderFemale && val != orgdomain.GenderUnknown {
			response.Fail(c, apperr.Validation("gender must be male, female, or unknown"))
			return
		}
		g = &val
	}

	updated, err := h.users.UpdateUser(c.Request.Context(), orgapp.UpdateUserInput{
		TenantID:    p.EffectiveTenant(),
		ID:          p.ID,
		DisplayName: req.DisplayName,
		Gender:      g,
		Email:       req.Email,
		Phone:       req.Phone,
		Title:       req.Title,
		AvatarURL:   req.AvatarURL,
		Ext:         mergedExt,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, userPayload(updated))
}

func (h *Handler) changeMyPassword(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if p.Kind != principal.KindUser || p.ID == "" {
		response.Fail(c, apperr.Forbidden("only user principals can change password"))
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password" binding:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	if err := h.users.ChangePassword(c.Request.Context(), p.EffectiveTenant(), p.ID, req.CurrentPassword, req.NewPassword); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"changed": true})
}

func (h *Handler) myPermissions(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if p.SourceIP == "" {
		p.SourceIP = c.ClientIP()
	}
	org := ""
	if c.Query("endpoint_key") == "org.user.create" {
		org = c.Query("target_org_id")
	}
	caps, err := h.authz.Capabilities(c.Request.Context(), p, org)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, caps)
}

func (h *Handler) listOAuthClients(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	clients, err := h.svc.ListOAuthClients(c.Request.Context(), p.EffectiveTenant())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, clients)
}

func (h *Handler) createOAuthClient(c *gin.Context) {
	var req application.OAuthClientInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	client, secret, err := h.svc.CreateOAuthClient(c.Request.Context(), p.EffectiveTenant(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, gin.H{"client": client, "client_secret": secret})
}

func (h *Handler) updateOAuthClient(c *gin.Context) {
	var req struct {
		application.OAuthClientInput
		RotateSecret bool `json:"rotate_secret"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	if req.RotateSecret {
		endpoint, _ := h.authz.Registry().Endpoint("iam.client.rotate")
		decision, err := h.authz.CheckRoute(c.Request.Context(), p, endpoint, c.Param("id"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		if !decision.Allowed {
			response.Fail(c, apperr.Forbidden(decision.Reason))
			return
		}
	}
	client, secret, err := h.svc.UpdateOAuthClient(c.Request.Context(), p.EffectiveTenant(), c.Param("id"), req.OAuthClientInput, req.RotateSecret)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"client": client, "client_secret": secret})
}

func (h *Handler) rotateOAuthClientSecret(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	client, secret, err := h.svc.RotateOAuthClientSecret(c.Request.Context(), p.EffectiveTenant(), c.Param("id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"client": client, "client_secret": secret})
}

func (h *Handler) deleteOAuthClient(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if err := h.svc.DeleteOAuthClient(c.Request.Context(), p.EffectiveTenant(), c.Param("id")); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) listAPIKeys(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	items, err := h.svc.ListAPIKeys(c.Request.Context(), p.EffectiveTenant())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) createAPIKey(c *gin.Context) {
	var req struct {
		Name       string   `json:"name" binding:"required"`
		Kind       string   `json:"kind"`
		Scopes     []string `json:"scopes"`
		AllowedIPs []string `json:"allowed_ips"`
		RoleCodes  []string `json:"role_codes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	key, rawSecret, err := h.svc.CreateAPIKey(c.Request.Context(), application.CreateAPIKeyInput{
		TenantID:   p.EffectiveTenant(),
		Name:       req.Name,
		Kind:       req.Kind,
		OwnerID:    &p.ID,
		Scopes:     req.Scopes,
		AllowedIPs: req.AllowedIPs,
		RoleCodes:  req.RoleCodes,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, gin.H{
		"api_key": key,
		"secret":  rawSecret,
	})
}

func (h *Handler) revokeAPIKey(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if err := h.svc.RevokeAPIKey(c.Request.Context(), p.EffectiveTenant(), c.Param("id")); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) listPublicSSO(c *gin.Context) {
	list, err := h.svc.ListSSOConnectors(c.Request.Context(), "default")
	if err != nil {
		response.Fail(c, err)
		return
	}
	type pubItem struct {
		Code string `json:"code"`
		Name string `json:"name"`
		Type string `json:"type"`
	}
	out := make([]pubItem, 0)
	for _, it := range list {
		if it.Enabled {
			out = append(out, pubItem{Code: it.Code, Name: it.Name, Type: it.Type})
		}
	}
	response.OK(c, out)
}

func (h *Handler) listSyncDirectories(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	list, err := h.svc.ListSyncDirectories(c.Request.Context(), p.EffectiveTenant())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, list)
}

func (h *Handler) listSSOConnectors(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	list, err := h.svc.ListSSOConnectors(c.Request.Context(), p.EffectiveTenant())
	if err != nil {
		response.Fail(c, err)
		return
	}
	for i := range list {
		delete(list[i].Config, "client_secret")
	}
	response.OK(c, list)
}

func (h *Handler) saveSSOConnector(c *gin.Context) {
	var req domain.SSOConnector
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	req.TenantID = p.EffectiveTenant()
	req.ID = c.Param("id")
	ctx := c.Request.Context()
	err := h.authz.WithAuthorizationLock(ctx, p.EffectiveTenant(), false, func(tx context.Context, _ int64) error {
		secret, isText := req.Config["client_secret"].(string)
		if value, supplied := req.Config["client_secret"]; supplied && value != nil && !isText {
			return apperr.Validation("client_secret must be a string")
		}
		if secret != "" {
			session, err := h.authz.Session(tx, p)
			if err != nil {
				return err
			}
			endpoint := "iam.sso.create"
			if req.ID != "" {
				endpoint = "iam.sso.update"
			}
			plan, err := session.Plan(endpoint)
			if err != nil {
				return err
			}
			if !plan.Field(authzdomain.Record{}, "iam.sso.client_secret").Writable {
				return apperr.Forbidden("permission required to change the SSO client secret")
			}
		}
		return h.svc.SaveSSOConnector(tx, &req)
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	delete(req.Config, "client_secret")
	response.OK(c, req)
}

func (h *Handler) deleteSSOConnector(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if err := h.svc.DeleteSSOConnector(c.Request.Context(), p.EffectiveTenant(), c.Param("id")); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) ssoCallbackURL(c *gin.Context, code string) string {
	base := strings.TrimSuffix(h.issuer, "/")
	if base == "" {
		scheme := "http"
		if c.Request.TLS != nil {
			scheme = "https"
		}
		base = scheme + "://" + c.Request.Host
	}
	return base + "/api/v1/auth/sso/" + code + "/callback"
}

func (h *Handler) ssoLoginRedirect(c *gin.Context) {
	code := c.Param("code")
	urlStr, err := h.svc.StartSSOLogin(c.Request.Context(), "default", code, h.ssoCallbackURL(c, code))
	if err != nil {
		response.Fail(c, err)
		return
	}
	if c.Query("mode") == "json" {
		response.OK(c, gin.H{"authorize_url": urlStr})
		return
	}
	c.Redirect(http.StatusFound, urlStr)
}

func (h *Handler) ssoCallback(c *gin.Context) {
	code := c.Param("code")
	state := c.Query("state")
	authCode := c.Query("code")
	pair, u, err := h.svc.CompleteSSOCallback(c.Request.Context(), "default", code, state, authCode, h.ssoCallbackURL(c, code))
	if c.Query("mode") == "json" {
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, gin.H{
			"tokens": pair,
			"user": gin.H{
				"id": u.ID, "username": u.Username, "display_name": u.DisplayName,
			},
		})
		return
	}
	// The first-party browser receives only HttpOnly Cookies and a local route.
	if err != nil {
		c.Redirect(http.StatusFound, ssoBrowserCallbackLocation(err))
		return
	}
	h.setBrowserCookies(c, pair)
	c.Redirect(http.StatusFound, ssoBrowserCallbackLocation(nil))
}

func ssoBrowserCallbackLocation(callbackError error) string {
	if callbackError != nil {
		return "/admin/auth/sso-callback?error=" + url.QueryEscape(callbackError.Error())
	}
	return "/admin/auth/sso-callback"
}

func (h *Handler) oidcLoginPage(c *gin.Context) {
	id := html.EscapeString(c.Query("id"))
	errMsg := html.EscapeString(c.Query("error"))
	errBanner := ""
	if errMsg != "" {
		errBanner = `<div style="color:#dc2626;background:#fef2f2;padding:8px 12px;border-radius:6px;margin-bottom:12px;font-size:13px;">` + errMsg + `</div>`
	}
	page := `<!doctype html><html><head><meta charset="utf-8"><title>OIDC Sign In</title>
<style>body{font-family:system-ui,-apple-system,sans-serif;background:#f8fafc;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0}
.card{background:#fff;padding:32px;border-radius:12px;box-shadow:0 4px 24px rgba(0,0,0,.08);width:360px}
h1{font-size:20px;margin:0 0 6px}p{color:#64748b;font-size:13px;margin:0 0 20px}
label{display:block;font-size:13px;font-weight:500;margin-bottom:4px}
input{width:100%;box-sizing:border-box;padding:10px 12px;border:1px solid #cbd5e1;border-radius:8px;margin-bottom:14px;font-size:14px}
button{width:100%;padding:10px;background:#0f172a;color:#fff;border:0;border-radius:8px;font-size:14px;font-weight:600;cursor:pointer}</style></head>
<body><div class="card"><h1>FDE Identity Sign In</h1><p>Authorize OIDC client access</p>` + errBanner + `
<form method="post" action="/oidc/login"><input type="hidden" name="id" value="` + id + `"/>
<label>Username</label><input name="username" placeholder="admin" required autofocus/>
<label>Password</label><input type="password" name="password" placeholder="••••••••" required/>
<button type="submit">Sign In &amp; Continue</button></form></div></body></html>`
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(page))
}

func (h *Handler) oidcLoginSubmit(c *gin.Context) {
	id := c.PostForm("id")
	username := c.PostForm("username")
	password := c.PostForm("password")
	if id == "" {
		var body struct {
			ID       string `json:"id"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&body); err == nil {
			id, username, password = body.ID, body.Username, body.Password
		}
	}
	callbackURL, err := h.svc.CompleteOIDCLogin(c.Request.Context(), id, username, password)
	if err != nil {
		if strings.Contains(c.GetHeader("Accept"), "application/json") {
			response.Fail(c, err)
			return
		}
		c.Redirect(http.StatusFound, "/oidc/login?id="+id+"&error=Invalid+credentials")
		return
	}
	if strings.Contains(c.GetHeader("Accept"), "application/json") {
		response.OK(c, gin.H{"redirect_url": callbackURL})
		return
	}
	c.Redirect(http.StatusFound, callbackURL)
}
