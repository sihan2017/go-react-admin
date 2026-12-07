package http

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

type endpointAccessKey struct{}

type EndpointAccess struct {
	Plan    domain.AccessPlan
	Session *application.Session
}

func CurrentEndpointAccess(ctx context.Context) EndpointAccess {
	access, _ := ctx.Value(endpointAccessKey{}).(EndpointAccess)
	return access
}

func RequireEndpoint(svc *application.AuthzService, key string) gin.HandlerFunc {
	endpoint, ok := svc.Registry().Endpoint(key)
	if !ok || !endpoint.ScopeManaged {
		panic("missing scoped authorization endpoint: " + key)
	}
	return func(c *gin.Context) {
		if c.FullPath() != endpoint.Path || c.Request.Method != endpoint.Method {
			response.Fail(c, apperr.Internal("endpoint registration mismatch", nil))
			c.Abort()
			return
		}
		p := principal.MustFromContext(c.Request.Context())
		if p.SourceIP == "" {
			p.SourceIP = c.ClientIP()
		}
		ctx := principal.WithContext(c.Request.Context(), p)
		run := func(tx context.Context) error {
			session, err := svc.Session(tx, p)
			if err != nil {
				return err
			}
			plan, err := session.Plan(key)
			if err != nil {
				return err
			}
			if !plan.Admitted {
				return apperr.Forbidden("endpoint permission required")
			}
			c.Request = c.Request.WithContext(context.WithValue(tx, endpointAccessKey{}, EndpointAccess{Plan: plan, Session: session}))
			c.Next()
			return nil
		}
		original := c.Request.WithContext(ctx)
		defer func() { c.Request = original }()
		var err error
		if endpoint.Method == http.MethodGet {
			err = svc.WithAuthorizationLock(ctx, p.EffectiveTenant(), false, func(tx context.Context, _ int64) error { return run(tx) })
		} else {
			err = run(ctx)
		}
		if err != nil {
			if c.Writer.Written() {
				_ = c.Error(err)
			} else {
				response.Fail(c, err)
			}
		}
	}
}

func RequireSuper(svc *application.AuthzService, action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		endpoint, found := svc.Registry().EndpointForRoute(c.Request.Method, c.FullPath())
		if !found || !endpoint.SuperOnly || endpoint.Action != action {
			response.Fail(c, apperr.Internal("administrative endpoint registration mismatch", nil))
			return
		}
		p := principal.MustFromContext(c.Request.Context())
		if p.SourceIP == "" {
			p.SourceIP = c.ClientIP()
		}
		c.Request = c.Request.WithContext(principal.WithContext(c.Request.Context(), p))
		if err := svc.RequireSuper(c.Request.Context(), p, action); err != nil {
			response.Fail(c, err)
			c.Abort()
			return
		}
		c.Next()
	}
}
