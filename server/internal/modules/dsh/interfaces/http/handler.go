package http

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/zhoujian/go-react-admin/server/internal/modules/dsh/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/dsh/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

// Handler implements the private APISIX forward-auth endpoint.
type Handler struct {
	svc          *application.Service
	catalog      *application.CatalogService
	cookieName   string
	credential   string
	publicOrigin *url.URL
}

func NewHandler(svc *application.Service, catalog *application.CatalogService, cookieName, rawPublicOrigin, credential string) (*Handler, error) {
	publicOrigin, err := url.Parse(rawPublicOrigin)
	if err != nil || publicOrigin.Scheme == "" || publicOrigin.Host == "" || publicOrigin.User != nil ||
		(publicOrigin.Path != "" && publicOrigin.Path != "/") || publicOrigin.RawQuery != "" || publicOrigin.Fragment != "" {
		return nil, fmt.Errorf("auth.public_origin must be an explicit HTTP origin")
	}
	if publicOrigin.Scheme != "http" && publicOrigin.Scheme != "https" {
		return nil, fmt.Errorf("auth.public_origin must use HTTP or HTTPS")
	}
	return &Handler{svc: svc, catalog: catalog, cookieName: cookieName, publicOrigin: publicOrigin, credential: credential}, nil
}

func (h *Handler) Admission(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if c.Request.Host != h.publicOrigin.Host || c.GetHeader("X-Forwarded-Host") != h.publicOrigin.Hostname() || c.GetHeader("X-Forwarded-Proto") != h.publicOrigin.Scheme {
		response.Fail(c, apperr.Forbidden("forwarded public origin mismatch"))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	if err := h.svc.AuthenticateInteractive(c.Request.Context(), p); err != nil {
		response.Fail(c, err)
		return
	}
	method := c.GetHeader("X-Forwarded-Method")
	if method == "" {
		method = c.Request.Method
	}
	_, cookieErr := c.Cookie(h.cookieName)
	cookieAuthenticated := cookieErr == nil
	unsafeCookieWrite := cookieAuthenticated && method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
	upgrade := c.GetHeader("Upgrade") != "" || c.GetHeader("X-Forwarded-Upgrade") != ""
	if unsafeCookieWrite || upgrade {
		origin := c.GetHeader("Origin")
		if origin != h.publicOrigin.Scheme+"://"+h.publicOrigin.Host {
			response.Fail(c, apperr.Forbidden("request origin mismatch"))
			return
		}
	}
	if err := h.svc.RequireApplication(c.Request.Context(), p, c.Query("application")); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h *Handler) Bootstrap(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	caller := principal.MustFromContext(c.Request.Context())
	bootstrap, err := h.catalog.Bootstrap(c.Request.Context(), caller)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, bootstrap)
}

type authorizeRequest struct {
	Subject struct {
		Sub string `json:"sub"`
		Sid string `json:"sid"`
	} `json:"subject"`
	Action   string `json:"action"`
	Resource struct {
		Kind domain.ResourceKind `json:"kind"`
		ID   string              `json:"id"`
	} `json:"resource"`
}

// Authorize accepts only the DSH service credential. The subject contains the
// already verified sub and sid; The platform, not the caller, supplies the tenant and
// rechecks the persistent login session before evaluating resource grants.
func (h *Handler) Authorize(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	credential, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || h.credential == "" || subtle.ConstantTimeCompare([]byte(credential), []byte(h.credential)) != 1 {
		response.Fail(c, apperr.Unauthorized("DSH service credential required"))
		return
	}
	var input authorizeRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64*1024)
	if err := c.ShouldBindJSON(&input); err != nil || input.Subject.Sub == "" || input.Subject.Sid == "" {
		response.Fail(c, apperr.Validation("invalid DSH authorization request"))
		return
	}
	caller := principal.Principal{
		Kind: principal.KindUser, ID: input.Subject.Sub, SessionID: input.Subject.Sid,
		TenantID: "default", Audience: []string{"dsh"},
	}
	decision, err := h.catalog.Authorize(c.Request.Context(), caller, input.Action, input.Resource.Kind, input.Resource.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, decision)
}
