package http

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/application"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

func (h *Handler) setBrowserCookies(c *gin.Context, pair *application.TokenPair) {
	secure := h.cfg.Auth.CookieSecure
	now := time.Now().UTC()
	http.SetCookie(c.Writer, &http.Cookie{
		Name: h.cfg.Auth.AccessCookieName, Value: pair.AccessToken, Path: "/",
		Expires: now.Add(h.cfg.Auth.AccessTokenTTL), MaxAge: int(h.cfg.Auth.AccessTokenTTL.Seconds()),
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name: h.cfg.Auth.RefreshCookieName, Value: pair.RefreshToken, Path: "/api/v1/auth",
		Expires: now.Add(h.cfg.Auth.RefreshTokenTTL), MaxAge: int(h.cfg.Auth.RefreshTokenTTL.Seconds()),
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearBrowserCookies(c *gin.Context) {
	secure := h.cfg.Auth.CookieSecure
	for _, item := range []struct {
		name string
		path string
	}{{h.cfg.Auth.AccessCookieName, "/"}, {h.cfg.Auth.RefreshCookieName, "/api/v1/auth"}} {
		http.SetCookie(c.Writer, &http.Cookie{
			Name: item.name, Value: "", Path: item.path, MaxAge: -1, Expires: time.Unix(1, 0),
			HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
		})
	}
}

func (h *Handler) browserPrincipal(c *gin.Context) (principal.Principal, bool) {
	raw, err := c.Cookie(h.cfg.Auth.AccessCookieName)
	if err != nil || raw == "" {
		return principal.Principal{}, false
	}
	p, err := h.svc.Verifier().VerifyToken(c.Request.Context(), raw)
	if err != nil || p.Kind != principal.KindUser || p.SessionID == "" || h.svc.IsCredentialRevoked(c.Request.Context(), p.TokenID, p.SessionID) {
		return principal.Principal{}, false
	}
	return p, true
}

func (h *Handler) loginState(c *gin.Context) {
	p, ok := h.browserPrincipal(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"active": false})
		return
	}
	applications := make([]gin.H, 0, 2)
	if capabilities, err := h.authz.GetSubjectCapabilities(c.Request.Context(), p); err == nil {
		permissions := make(map[string]bool, len(capabilities.Permissions))
		for _, permission := range capabilities.Permissions {
			permissions[permission] = true
		}
		applications = loginStateApplications(permissions)
	}
	c.JSON(http.StatusOK, gin.H{"active": true, "userId": p.ID, "applications": applications})
}

func loginStateApplications(permissions map[string]bool) []gin.H {
	applications := make([]gin.H, 0, 2)
	if permissions["app:admin:access"] {
		applications = append(applications, gin.H{"id": "admin", "href": "/admin/"})
	}
	if permissions["app:dsh:access"] {
		applications = append(applications, gin.H{"id": "dsh", "href": "/"})
	}
	return applications
}
