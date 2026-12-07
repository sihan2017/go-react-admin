package http

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

func (h *Handler) catalog(c *gin.Context) {
	ctx := c.Request.Context()
	p := principal.MustFromContext(ctx)
	allowed := false
	for _, entry := range []struct{ action, resource string }{
		{"authz:role:read", "authz.role"}, {"authz:simulate", "authz.simulator"},
	} {
		decision, err := h.svc.Check(ctx, p, entry.action, domain.ResourceRef{Type: entry.resource})
		if err != nil {
			response.Fail(c, err)
			return
		}
		if decision.Allowed {
			allowed = true
			break
		}
	}
	if !allowed {
		response.Fail(c, apperr.Forbidden("permission catalog access required"))
		return
	}
	reg := h.svc.Registry()
	response.OK(c, gin.H{
		"permissions":    reg.AllPermissions(),
		"endpoints":      reg.Endpoints(),
		"fields":         reg.Fields(),
		"resource_types": reg.AllResourceTypes(),
	})
}

func (h *Handler) getRolePolicy(c *gin.Context) {
	ctx := c.Request.Context()
	p := principal.MustFromContext(ctx)
	var policy domain.RolePolicy
	err := h.svc.WithAuthorizationLock(ctx, p.EffectiveTenant(), false, func(tx context.Context, _ int64) error {
		var err error
		policy, err = h.svc.GetRolePolicy(tx, p.EffectiveTenant(), c.Param("id"))
		return err
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, policy)
}

func (h *Handler) updateRolePolicy(c *gin.Context) {
	var req struct {
		Expected    int64              `json:"expected_version" binding:"required"`
		Permissions []string           `json:"permission_codes"`
		DataRules   []domain.DataRule  `json:"data_rules"`
		FieldRules  []domain.FieldRule `json:"field_rules"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest("invalid role policy"))
		return
	}
	ctx := c.Request.Context()
	out, err := h.svc.SaveRolePolicy(ctx, principal.MustFromContext(ctx), c.Param("id"), req.Expected, domain.RolePolicy{
		Permissions: append([]string{}, req.Permissions...), DataRules: append([]domain.DataRule{}, req.DataRules...), FieldRules: append([]domain.FieldRule{}, req.FieldRules...),
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) menus(c *gin.Context) {
	ctx := c.Request.Context()
	tenant := principal.MustFromContext(ctx).EffectiveTenant()
	var out application.MenuConfig
	err := h.svc.WithAuthorizationLock(ctx, tenant, false, func(tx context.Context, _ int64) error {
		var err error
		out, err = h.svc.MenuConfiguration(tx, tenant)
		return err
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) updateMenus(c *gin.Context) {
	var req struct {
		Expected int64                 `json:"expected_revision" binding:"required"`
		Nodes    []domain.MenuOverride `json:"nodes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest("invalid menu configuration"))
		return
	}
	ctx := c.Request.Context()
	out, err := h.svc.SaveMenuConfiguration(ctx, principal.MustFromContext(ctx), req.Expected, req.Nodes)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}
