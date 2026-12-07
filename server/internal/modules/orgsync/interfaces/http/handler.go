package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzhttp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

type Handler struct {
	svc        *application.OrgSyncService
	authz      *authzapp.AuthzService
	enableMock bool
}

func NewHandler(svc *application.OrgSyncService, authz *authzapp.AuthzService, enableMock bool) *Handler {
	return &Handler{svc: svc, authz: authz, enableMock: enableMock}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	if h.enableMock {
		rg.GET("/orgsync/mock-upstream", h.mockUpstream)
	}

	g := rg.Group("/orgsync", authMW)
	g.GET("/configs", authzhttp.RequirePerm(h.authz, "orgsync:read", "orgsync.config"), h.listConfigs)
	g.POST("/configs", authzhttp.RequirePerm(h.authz, "orgsync:write", "orgsync.config"), h.saveConfig)
	g.PUT("/configs/:id", authzhttp.RequirePerm(h.authz, "orgsync:write", "orgsync.config"), h.saveConfig)
	g.DELETE("/configs/:id", authzhttp.RequirePerm(h.authz, "orgsync:write", "orgsync.config"), h.deleteConfig)

	g.POST("/configs/:id/preview", authzhttp.RequirePerm(h.authz, "orgsync:run", "orgsync.run"), h.previewConfig)
	g.POST("/configs/:id/run", authzhttp.RequirePerm(h.authz, "orgsync:run", "orgsync.run"), h.runConfig)
	g.POST("/configs/:id/enqueue", authzhttp.RequirePerm(h.authz, "orgsync:run", "orgsync.run"), h.enqueueRun)
	g.GET("/runs", authzhttp.RequirePerm(h.authz, "orgsync:read", "orgsync.run"), h.listRuns)
	g.POST("/runs/:id/approve", authzhttp.RequirePerm(h.authz, "orgsync:run", "orgsync.run"), h.approveRun)
}

func (h *Handler) listConfigs(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	list, err := h.svc.ListConfigs(c.Request.Context(), p.EffectiveTenant())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, list)
}

func (h *Handler) saveConfig(c *gin.Context) {
	var cfg domain.SyncConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	cfg.TenantID = p.EffectiveTenant()
	if id := c.Param("id"); id != "" {
		cfg.ID = id
	}
	if err := h.svc.SaveConfig(c.Request.Context(), &cfg); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, cfg)
}

func (h *Handler) deleteConfig(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if err := h.svc.DeleteConfig(c.Request.Context(), p.EffectiveTenant(), c.Param("id")); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) previewConfig(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	result, err := h.svc.Preview(c.Request.Context(), p.EffectiveTenant(), c.Param("id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) runConfig(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	dryRun := c.Query("dry_run") == "true" || c.Query("dry_run") == "1"
	var body struct {
		Snapshot *domain.SyncSnapshot `json:"snapshot"`
	}
	_ = c.ShouldBindJSON(&body)

	trigger := "manual"
	if body.Snapshot != nil {
		trigger = "upload"
	}
	run, err := h.svc.Run(c.Request.Context(), p.EffectiveTenant(), c.Param("id"), trigger, dryRun, body.Snapshot)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, run)
}

func (h *Handler) enqueueRun(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	jobID, err := h.svc.EnqueueAsyncRun(c.Request.Context(), p.EffectiveTenant(), c.Param("id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"job_id": jobID, "enqueued": true})
}

func (h *Handler) listRuns(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	runs, err := h.svc.ListRuns(c.Request.Context(), p.EffectiveTenant(), c.Query("config_id"), 30)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, runs)
}

func (h *Handler) approveRun(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	run, err := h.svc.ApproveRun(c.Request.Context(), p.EffectiveTenant(), c.Param("id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, run)
}

// mockUpstream simulates a Group HQ directory HTTP API for local FDE testing & dry-runs.
func (h *Handler) mockUpstream(c *gin.Context) {
	snap := domain.SyncSnapshot{
		Version:  "1.0",
		FullSync: true,
		Organizations: []domain.SyncOrg{
			{ExternalID: "hq-root", Code: "HQ", Name: "集团总部", SortOrder: 1, Status: "active"},
			{ExternalID: "hq-rd", ParentExternalID: "hq-root", Code: "RD", Name: "研发中心", SortOrder: 10, Status: "active"},
			{ExternalID: "hq-fde", ParentExternalID: "hq-rd", Code: "HQ_FDE", Name: "前线交付部 (FDE)", SortOrder: 11, Status: "active"},
			{ExternalID: "hq-sales", ParentExternalID: "hq-root", Code: "SALES", Name: "政企客户部", SortOrder: 20, Status: "active"},
		},
		Positions: []domain.SyncPosition{
			{ExternalID: "pos-fde-lead", Code: "FDE_LEAD", Name: "交付架构师"},
			{ExternalID: "pos-eng", Code: "ENGINEER", Name: "研发工程师"},
		},
		Users: []domain.SyncUser{
			{ExternalID: "emp-1001", Username: "zhangsan", DisplayName: "张三", Email: "zhangsan@example.com", Phone: "13800001001", PrimaryOrgExternalID: "hq-fde", Status: "active"},
			{ExternalID: "emp-1002", Username: "lisi", DisplayName: "李四", Email: "lisi@example.com", Phone: "13800001002", PrimaryOrgExternalID: "hq-sales", Status: "active"},
			{ExternalID: "emp-1003", Username: "wangwu", DisplayName: "王五", Email: "wangwu@example.com", Phone: "13800001003", PrimaryOrgExternalID: "hq-rd", Status: "active"},
		},
		Memberships: []domain.SyncMembership{
			{UserExternalID: "emp-1001", OrgExternalID: "hq-fde", PositionExternalID: "pos-fde-lead", IsPrimary: true, IsLeader: true},
			{UserExternalID: "emp-1002", OrgExternalID: "hq-sales", PositionExternalID: "pos-eng", IsPrimary: true, IsLeader: false},
			{UserExternalID: "emp-1003", OrgExternalID: "hq-rd", PositionExternalID: "pos-eng", IsPrimary: true, IsLeader: false},
		},
	}
	c.JSON(http.StatusOK, snap)
}
