package http

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

type Handler struct {
	svc    *application.AuthzService
	lookup domain.BindingLookup
}

func NewHandler(svc *application.AuthzService) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) SetBindingLookup(l domain.BindingLookup) {
	h.lookup = l
}

// RequirePerm enforces authorization on Gin routes using the unified Authorizer pipeline.
func RequirePerm(svc *application.AuthzService, action string, resourceType string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := principal.FromContext(c.Request.Context())
		if !ok || p.ID == "" {
			response.Fail(c, apperr.Unauthorized("authentication required"))
			return
		}
		if p.SourceIP == "" {
			p.SourceIP = c.ClientIP()
		}
		c.Request = c.Request.WithContext(principal.WithContext(c.Request.Context(), p))
		resID := c.Param("id")
		ctx := c.Request.Context()
		endpoint, registered := svc.Registry().EndpointForRoute(c.Request.Method, c.FullPath())
		if !registered || endpoint.ScopeManaged || endpoint.SuperOnly || endpoint.Action != action || endpoint.ResourceType != resourceType {
			response.Fail(c, apperr.Internal("endpoint registration mismatch", nil))
			return
		}
		dec, err := svc.CheckRoute(ctx, p, endpoint, resID)
		if err != nil {
			response.Fail(c, err)
			return
		}
		if !dec.Allowed {
			response.Fail(c, apperr.Forbidden(dec.Reason))
			return
		}
		c.Next()
	}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	g := rg.Group("", authMW)
	g.GET("/permissions", RequirePerm(h.svc, "authz:role:read", "authz.permission"), h.listPermissions)
	g.GET("/resource-types", RequirePerm(h.svc, "authz:role:read", "authz.resource"), h.listResourceTypes)

	g.GET("/roles", RequirePerm(h.svc, "authz:role:read", "authz.role"), h.listRoles)
	g.POST("/roles", RequireSuper(h.svc, application.RoleWrite), h.createRole)
	g.PUT("/roles/:id", RequireSuper(h.svc, application.RoleWrite), h.updateRole)
	g.DELETE("/roles/:id", RequireSuper(h.svc, application.RoleWrite), h.deleteRole)

	g.GET("/role-bindings", RequireEndpoint(h.svc, application.BindingListEndpoint), h.listBindings)
	g.POST("/role-bindings", RequireSuper(h.svc, application.BindingGrant), h.createBinding)
	g.DELETE("/role-bindings/:id", RequireSuper(h.svc, application.BindingRevoke), h.deleteBinding)

	g.GET("/authz/catalog", h.catalog)
	g.GET("/roles/:id/policy", RequirePerm(h.svc, "authz:role:read", "authz.role"), h.getRolePolicy)
	g.PUT("/roles/:id/policy", RequireSuper(h.svc, application.RoleWrite), h.updateRolePolicy)
	g.GET("/authz/menus", RequirePerm(h.svc, "authz:role:read", "authz.menu"), h.menus)
	g.PUT("/authz/menus", RequireSuper(h.svc, application.MenuWrite), h.updateMenus)
	g.POST("/authz/simulate", RequirePerm(h.svc, "authz:simulate", "authz.simulator"), h.simulate)
}

func (h *Handler) listPermissions(c *gin.Context) {
	items, err := h.svc.ListPermissions(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) listResourceTypes(c *gin.Context) {
	response.OK(c, h.svc.ListResourceTypes())
}

func (h *Handler) listRoles(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	items, err := h.svc.ListRoles(c.Request.Context(), p.EffectiveTenant())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) createRole(c *gin.Context) {
	var req struct {
		Code         string           `json:"code" binding:"required"`
		Name         string           `json:"name" binding:"required"`
		Description  string           `json:"description"`
		DataScope    domain.DataScope `json:"data_scope"`
		CustomOrgIDs []string         `json:"custom_org_ids"`
		Permissions  []string         `json:"permissions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	in := application.CreateRoleInput{
		TenantID:     p.EffectiveTenant(),
		Code:         req.Code,
		Name:         req.Name,
		Description:  req.Description,
		DataScope:    req.DataScope,
		CustomOrgIDs: req.CustomOrgIDs,
		Permissions:  req.Permissions,
	}
	if len(in.Permissions) > 0 {
		response.Fail(c, apperr.Conflict("save permission codes in the role policy endpoint"))
		return
	}
	var role *domain.Role
	err := h.svc.ManageRole(c.Request.Context(), p, "authz.role.created", "", func(tx context.Context) error {
		var err error
		role, err = h.svc.CreateRole(tx, in)
		return err
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, role)
}

func (h *Handler) updateRole(c *gin.Context) {
	var req struct {
		Name         *string           `json:"name"`
		Description  *string           `json:"description"`
		DataScope    *domain.DataScope `json:"data_scope"`
		CustomOrgIDs []string          `json:"custom_org_ids"`
		Status       *string           `json:"status"`
		Permissions  []string          `json:"permissions"`
		SetPerms     bool              `json:"set_permissions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	in := application.UpdateRoleInput{
		TenantID:     p.EffectiveTenant(),
		ID:           c.Param("id"),
		Name:         req.Name,
		Description:  req.Description,
		DataScope:    req.DataScope,
		CustomOrgIDs: req.CustomOrgIDs,
		Status:       req.Status,
		Permissions:  req.Permissions,
		SetPerms:     req.SetPerms || req.Permissions != nil,
	}
	if in.SetPerms {
		response.Fail(c, apperr.Conflict("save permission codes in the role policy endpoint"))
		return
	}
	var role *domain.Role
	err := h.svc.ManageRole(c.Request.Context(), p, "authz.role.updated", in.ID, func(tx context.Context) error {
		var err error
		role, err = h.svc.UpdateRole(tx, in)
		return err
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, role)
}

func (h *Handler) deleteRole(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if err := h.svc.ManageRole(c.Request.Context(), p, "authz.role.deleted", c.Param("id"), func(tx context.Context) error {
		return h.svc.DeleteRole(tx, p.EffectiveTenant(), c.Param("id"))
	}); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type enrichedBindingDTO struct {
	domain.RoleBinding
	RoleName        string `json:"role_name"`
	RoleCode        string `json:"role_code"`
	RoleStatus      string `json:"role_status"`
	SubjectName     string `json:"subject_name,omitempty"`
	SubjectCode     string `json:"subject_code,omitempty"`
	SubjectUsername string `json:"subject_username,omitempty"`
	ScopeOrgName    string `json:"scope_org_name,omitempty"`
	ScopeOrgCode    string `json:"scope_org_code,omitempty"`
}

func (h *Handler) listBindings(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	ctx := c.Request.Context()
	var page response.PageQuery
	if err := c.ShouldBindQuery(&page); err != nil {
		response.Fail(c, apperr.Validation("invalid pagination"))
		return
	}
	page.Normalize()
	page.Page = min(page.Page, 1_000_000)

	search := domain.BindingSearch{SubjectID: c.Query("subject_id"), RoleID: c.Query("role_id"), OrgID: c.Query("scope_org_id"),
		Status: c.Query("status"), Source: c.Query("source"), Offset: page.Offset(), Limit: page.PageSize}
	if kind := c.Query("subject_kind"); kind != "" && kind != "user" {
		response.Fail(c, apperr.Validation("only personnel grants are listed here"))
		return
	}
	legacySubject := search.SubjectID != "" && search.RoleID == "" && c.Query("page") == "" && c.Query("page_size") == ""
	if legacySubject {
		search.Limit = 0
	}
	items, total, err := h.svc.SearchUserBindings(ctx, p, search, CurrentEndpointAccess(ctx).Plan)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if legacySubject {
		response.OK(c, items)
		return
	}
	var userIDs, orgIDs []string
	for _, it := range items {
		userIDs = append(userIDs, it.Binding.SubjectID)
		if it.Binding.ScopeOrgID != nil {
			orgIDs = append(orgIDs, *it.Binding.ScopeOrgID)
		}
	}
	var users, orgs map[string]domain.SubjectSummary
	if h.lookup != nil {
		users, err = h.lookup.LookupUsers(ctx, p.EffectiveTenant(), userIDs)
		if err == nil {
			orgs, err = h.lookup.LookupOrgs(ctx, p.EffectiveTenant(), orgIDs)
		}
		if err != nil {
			response.Fail(c, err)
			return
		}
	}
	out := make([]enrichedBindingDTO, 0, len(items))
	for _, it := range items {
		user := users[it.Binding.SubjectID]
		dto := enrichedBindingDTO{RoleBinding: it.Binding, RoleName: it.Role.Name, RoleCode: it.Role.Code, RoleStatus: it.Role.Status,
			SubjectName: user.Name, SubjectCode: user.Code, SubjectUsername: user.Username}
		if it.Binding.ScopeOrgID != nil {
			org := orgs[*it.Binding.ScopeOrgID]
			dto.ScopeOrgName, dto.ScopeOrgCode = org.Name, org.Code
		}
		out = append(out, dto)
	}
	response.OK(c, response.PageResult[enrichedBindingDTO]{Items: out, Total: total, Page: page.Page, PageSize: page.PageSize})
}

func (h *Handler) createBinding(c *gin.Context) {
	var req struct {
		SubjectKind     principal.Kind `json:"subject_kind"`
		SubjectID       string         `json:"subject_id" binding:"required"`
		RoleID          string         `json:"role_id" binding:"required"`
		ScopeOrgID      *string        `json:"scope_org_id"`
		IncludeChildren *bool          `json:"include_children"`
		ExpiresAt       *time.Time     `json:"expires_at"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	inc := false
	if req.IncludeChildren != nil {
		inc = *req.IncludeChildren
	}
	p := principal.MustFromContext(c.Request.Context())
	b, err := h.svc.GrantUserRole(c.Request.Context(), p, application.BindRoleInput{
		TenantID:        p.EffectiveTenant(),
		SubjectKind:     req.SubjectKind,
		SubjectID:       req.SubjectID,
		RoleID:          req.RoleID,
		ScopeOrgID:      req.ScopeOrgID,
		IncludeChildren: inc,
		ExpiresAt:       req.ExpiresAt,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, b)
}

func (h *Handler) deleteBinding(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if err := h.svc.RevokeUserRole(c.Request.Context(), p, c.Param("id")); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) simulate(c *gin.Context) {
	var req struct {
		application.PreviewInput
		Principal principal.Principal `json:"principal"`
		Action    string              `json:"action"`
		Resource  domain.ResourceRef  `json:"resource"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	caller := principal.MustFromContext(c.Request.Context())
	if req.EndpointKey != "" {
		out, err := h.svc.Preview(c.Request.Context(), caller, req.PreviewInput)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, out)
		return
	}
	if req.Principal.ID == "" || req.Action == "" {
		response.Fail(c, apperr.Validation("select a principal and action"))
		return
	}
	req.Principal.TenantID = caller.EffectiveTenant()
	req.Principal.Actor = nil
	dec, err := h.svc.Check(c.Request.Context(), req.Principal, req.Action, req.Resource)
	if err != nil {
		response.Fail(c, err)
		return
	}
	filter, _ := h.svc.Filter(c.Request.Context(), req.Principal, req.Action, req.Resource.Type)
	response.OK(c, gin.H{
		"decision":    dec,
		"data_filter": filter,
	})
}
