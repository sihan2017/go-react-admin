package http

import (
	"context"
	"fmt"
	"hash/fnv"
	"html"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	authzhttp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

type Handler struct {
	orgs      *application.OrgService
	users     *application.UserService
	authz     *authzapp.AuthzService
	personnel *application.PersonnelService
}

func NewHandler(orgs *application.OrgService, users *application.UserService, authz *authzapp.AuthzService) *Handler {
	return &Handler{orgs: orgs, users: users, authz: authz, personnel: application.NewPersonnelService(users, authz)}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	// Public deterministic SVG avatar generator (no external CDN dependency)
	rg.GET("/avatar/:seed", h.serveAvatar)

	g := rg.Group("", authMW)

	// Organizations
	g.GET("/orgs", authzhttp.RequirePerm(h.authz, "org:org:read", "org.organization"), h.listOrgs)
	g.GET("/orgs/tree", authzhttp.RequirePerm(h.authz, "org:org:read", "org.organization"), h.getOrgTree)
	g.POST("/orgs", authzhttp.RequirePerm(h.authz, "org:org:write", "org.organization"), h.createOrg)
	g.PUT("/orgs/:id", authzhttp.RequirePerm(h.authz, "org:org:write", "org.organization"), h.updateOrg)
	g.DELETE("/orgs/:id", authzhttp.RequirePerm(h.authz, "org:org:write", "org.organization"), h.deleteOrg)

	// Positions
	g.GET("/positions", authzhttp.RequirePerm(h.authz, "org:org:read", "org.position"), h.listPositions)
	g.POST("/positions", authzhttp.RequirePerm(h.authz, "org:org:write", "org.position"), h.createPosition)
	g.PUT("/positions/:id", authzhttp.RequirePerm(h.authz, "org:org:write", "org.position"), h.updatePosition)
	g.DELETE("/positions/:id", authzhttp.RequirePerm(h.authz, "org:org:write", "org.position"), h.deletePosition)

	// Personnel operations carry independently registered endpoint and action grants.
	g.GET("/users", authzhttp.RequireEndpoint(h.authz, application.PersonnelList), h.listUsers)
	g.GET("/users/:id", authzhttp.RequireEndpoint(h.authz, application.PersonnelDetail), h.getUser)
	g.POST("/users", authzhttp.RequireEndpoint(h.authz, application.PersonnelCreate), h.createUser)
	g.POST("/users/batch-status", authzhttp.RequireEndpoint(h.authz, application.PersonnelStatus), h.batchUserStatus)
	g.PUT("/users/:id", authzhttp.RequireEndpoint(h.authz, application.PersonnelUpdate), h.updateUser)
	g.POST("/users/:id/transfer", authzhttp.RequireEndpoint(h.authz, application.PersonnelTransfer), h.transferUser)
	g.POST("/users/:id/reset-password", authzhttp.RequireEndpoint(h.authz, application.PersonnelPassword), h.resetPassword)
	g.GET("/stats/users", authzhttp.RequireEndpoint(h.authz, application.PersonnelStats), h.personnelStats)
	g.PUT("/users/:id/roles", func(c *gin.Context) {
		response.Fail(c, apperr.Conflict("use the individual role binding endpoints"))
	})
}

var avatarPalettes = [][2]string{
	{"#2563eb", "#1d4ed8"},
	{"#059669", "#047857"},
	{"#7c3aed", "#6d28d9"},
	{"#db2777", "#be185d"},
	{"#d97706", "#b45309"},
	{"#0891b2", "#0e7490"},
	{"#4f46e5", "#4338ca"},
	{"#dc2626", "#b91c1c"},
}

func (h *Handler) serveAvatar(c *gin.Context) {
	seed := c.Param("seed")
	if seed == "" {
		seed = "U"
	}
	f := fnv.New32a()
	_, _ = f.Write([]byte(seed))
	pair := avatarPalettes[int(f.Sum32())%len(avatarPalettes)]
	label := strings.ToUpper(seed)
	if len(label) > 2 {
		label = label[len(label)-2:]
	}
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient></defs><rect width="64" height="64" rx="16" fill="url(#g)"/><text x="50%%" y="53%%" dominant-baseline="middle" text-anchor="middle" fill="#ffffff" font-family="system-ui,-apple-system,sans-serif" font-size="22" font-weight="600">%s</text></svg>`,
		pair[0], pair[1], html.EscapeString(label))
	c.Header("Cache-Control", "public, max-age=86400")
	c.Data(http.StatusOK, "image/svg+xml; charset=utf-8", []byte(svg))
}

func (h *Handler) listOrgs(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	items, err := h.orgs.ListOrgs(c.Request.Context(), p.EffectiveTenant())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) getOrgTree(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	var tree []*application.OrgTreeNode
	err := h.authz.WithAuthorizationLock(c.Request.Context(), p.EffectiveTenant(), false, func(ctx context.Context, _ int64) error {
		session, err := h.authz.Session(ctx, p)
		if err != nil {
			return err
		}
		plan, err := session.Plan(application.PersonnelStats)
		if err != nil {
			return err
		}
		tree, err = h.orgs.GetOrgTree(ctx, p.EffectiveTenant(), plan)
		return err
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, tree)
}

func (h *Handler) createOrg(c *gin.Context) {
	var req struct {
		ParentID    *string        `json:"parent_id"`
		Code        string         `json:"code" binding:"required"`
		Name        string         `json:"name" binding:"required"`
		OrgType     string         `json:"org_type"`
		Description string         `json:"description"`
		SortOrder   int            `json:"sort_order"`
		LeaderID    *string        `json:"leader_id"`
		Ext         map[string]any `json:"ext"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	var org *domain.Organization
	err := h.withOrgWrite(c, p, func(ctx context.Context) error {
		var err error
		org, err = h.orgs.CreateOrg(ctx, application.CreateOrgInput{
			TenantID: p.EffectiveTenant(), ParentID: req.ParentID, Code: req.Code, Name: req.Name,
			OrgType: req.OrgType, Description: req.Description, SortOrder: req.SortOrder, LeaderID: req.LeaderID, Ext: req.Ext,
		})
		return err
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, org)
}

func (h *Handler) updateOrg(c *gin.Context) {
	var req struct {
		Name        *string        `json:"name"`
		OrgType     *string        `json:"org_type"`
		Description *string        `json:"description"`
		SortOrder   *int           `json:"sort_order"`
		Status      *domain.Status `json:"status"`
		LeaderID    *string        `json:"leader_id"`
		ClearLeader bool           `json:"clear_leader"`
		ParentID    *string        `json:"parent_id"`
		MoveRoot    bool           `json:"move_root"`
		Ext         map[string]any `json:"ext"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	var org *domain.Organization
	err := h.withOrgWrite(c, p, func(ctx context.Context) error {
		var err error
		org, err = h.orgs.UpdateOrg(ctx, application.UpdateOrgInput{
			TenantID: p.EffectiveTenant(), ID: c.Param("id"), Name: req.Name, OrgType: req.OrgType,
			Description: req.Description, SortOrder: req.SortOrder, Status: req.Status,
			LeaderID: req.LeaderID, ClearLeader: req.ClearLeader, ParentID: req.ParentID, MoveRoot: req.MoveRoot, Ext: req.Ext,
		})
		return err
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, org)
}

func (h *Handler) deleteOrg(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if err := h.withOrgWrite(c, p, func(ctx context.Context) error {
		return h.orgs.DeleteOrg(ctx, p.EffectiveTenant(), c.Param("id"))
	}); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) withOrgWrite(c *gin.Context, p principal.Principal, mutate func(context.Context) error) error {
	return h.authz.WithAuthorizationLock(c.Request.Context(), p.EffectiveTenant(), true, func(ctx context.Context, _ int64) error {
		decision, err := h.authz.Check(ctx, p, "org:org:write", authzdomain.ResourceRef{Type: "org.organization", ID: c.Param("id")})
		if err != nil {
			return err
		}
		if !decision.Allowed {
			return apperr.Forbidden(decision.Reason)
		}
		return mutate(ctx)
	})
}

func (h *Handler) listPositions(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	items, err := h.orgs.ListPositions(c.Request.Context(), p.EffectiveTenant())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) createPosition(c *gin.Context) {
	var req struct {
		Code        string `json:"code" binding:"required"`
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	pos, err := h.orgs.CreatePosition(c.Request.Context(), p.EffectiveTenant(), req.Code, req.Name, req.Description)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, pos)
}

func (h *Handler) updatePosition(c *gin.Context) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Status      string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	pos, err := h.orgs.UpdatePosition(c.Request.Context(), p.EffectiveTenant(), c.Param("id"), req.Name, req.Description, req.Status)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, pos)
}

func (h *Handler) deletePosition(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if err := h.orgs.DeletePosition(c.Request.Context(), p.EffectiveTenant(), c.Param("id")); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type userDTO struct {
	ID             string                 `json:"id"`
	Code           string                 `json:"code"`
	Username       string                 `json:"username"`
	DisplayName    string                 `json:"display_name"`
	Gender         domain.Gender          `json:"gender"`
	Email          *string                `json:"email,omitempty"`
	Phone          *string                `json:"phone,omitempty"`
	Title          string                 `json:"title"`
	AvatarURL      string                 `json:"avatar_url"`
	Status         domain.Status          `json:"status"`
	PrimaryOrgID   *string                `json:"primary_org_id"`
	PrimaryOrgCode string                 `json:"primary_org_code,omitempty"`
	PrimaryOrgName string                 `json:"primary_org_name,omitempty"`
	OrgPathNames   string                 `json:"org_path_names,omitempty"`
	Source         domain.Source          `json:"source"`
	ExternalID     string                 `json:"external_id,omitempty"`
	Ext            map[string]any         `json:"ext,omitempty"`
	Roles          []string               `json:"roles,omitempty"`
	Capabilities   *personnelCapabilities `json:"capabilities,omitempty"`
	LastLoginAt    string                 `json:"last_login_at,omitempty"`
	CreatedAt      string                 `json:"created_at"`
}

func buildOrgLookup(orgs []domain.Organization) map[string]domain.Organization {
	m := make(map[string]domain.Organization, len(orgs))
	for _, o := range orgs {
		m[o.ID] = o
	}
	return m
}

func resolveOrgPathNames(orgMap map[string]domain.Organization, orgID *string) (code, name, fullPath string) {
	if orgID == nil || *orgID == "" {
		return "", "", ""
	}
	o, ok := orgMap[*orgID]
	if !ok {
		return "", "", ""
	}
	parts := strings.Split(strings.Trim(o.Path, "/"), "/")
	names := make([]string, 0, len(parts))
	for _, pid := range parts {
		if po, exists := orgMap[pid]; exists {
			names = append(names, po.Name)
		}
	}
	return o.Code, o.Name, strings.Join(names, " / ")
}

func toUserDTO(u domain.User, roles []string, orgMap map[string]domain.Organization) userDTO {
	if roles == nil {
		roles = []string{}
	}
	avatar := u.AvatarURL
	if avatar == "" {
		seed := u.Code
		if seed == "" {
			seed = u.Username
		}
		avatar = "/api/v1/avatar/" + seed
	}
	orgCode, orgName, orgPath := resolveOrgPathNames(orgMap, u.PrimaryOrgID)
	var lastLogin string
	if u.LastLoginAt != nil {
		lastLogin = u.LastLoginAt.Format("2006-01-02T15:04:05Z07:00")
	}
	return userDTO{
		ID: u.ID, Code: u.Code, Username: u.Username, DisplayName: u.DisplayName,
		Gender: u.Gender, Title: u.Title, AvatarURL: avatar,
		Status: u.Status, PrimaryOrgID: u.PrimaryOrgID, PrimaryOrgCode: orgCode,
		PrimaryOrgName: orgName, OrgPathNames: orgPath, Source: u.Source,
		Roles:       roles,
		LastLoginAt: lastLogin, CreatedAt: u.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}
