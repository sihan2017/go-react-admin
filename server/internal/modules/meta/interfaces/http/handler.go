package http

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzhttp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/modules/meta/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/meta/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

type Handler struct {
	svc   *application.MetaService
	authz *authzapp.AuthzService
}

func NewHandler(svc *application.MetaService, authz *authzapp.AuthzService) *Handler {
	return &Handler{svc: svc, authz: authz}
}

func (h *Handler) RegisterRoutes(api *gin.RouterGroup, authMW gin.HandlerFunc) {
	authed := api.Group("", authMW)

	// Model Studio / Metadata Registry APIs
	m := authed.Group("/meta/models")
	m.GET("", authzhttp.RequirePerm(h.authz, "meta:model:read", "meta.model"), h.listModels)
	m.POST("", authzhttp.RequirePerm(h.authz, "meta:model:write", "meta.model"), h.saveModel)
	m.GET("/:name", authzhttp.RequirePerm(h.authz, "meta:model:read", "meta.model"), h.getModel)
	m.PUT("/:name", authzhttp.RequirePerm(h.authz, "meta:model:write", "meta.model"), h.saveModel)
	m.DELETE("/:name", authzhttp.RequirePerm(h.authz, "meta:model:write", "meta.model"), h.deleteModel)
	m.POST("/:name/publish", authzhttp.RequirePerm(h.authz, "meta:model:write", "meta.model"), h.publishModel)
	m.POST("/:name/materialize", authzhttp.RequirePerm(h.authz, "meta:model:write", "meta.model"), h.materializeModel)
	m.GET("/:name/ddl", authzhttp.RequirePerm(h.authz, "meta:model:read", "meta.model"), h.previewDDL)

	// Dynamic Data APIs (authz enforced per dyn.<model> inside MetaService)
	authed.GET("/dyn/_models", h.listLedgerModels)
	d := authed.Group("/dyn/:model")
	d.GET("/schema", h.getSchema)
	d.GET("", h.queryRecords)
	d.POST("", h.createRecord)
	d.GET("/:id", h.getRecord)
	d.PUT("/:id", h.updateRecord)
	d.DELETE("/:id", h.deleteRecord)
}

func (h *Handler) listModels(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	models, err := h.svc.ListModels(c.Request.Context(), p.EffectiveTenant())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, models)
}

func (h *Handler) getModel(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	m, err := h.svc.GetModel(c.Request.Context(), p.EffectiveTenant(), c.Param("name"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, m)
}

func (h *Handler) saveModel(c *gin.Context) {
	var req domain.ModelDef
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	p := principal.MustFromContext(c.Request.Context())
	ctx, tenant := c.Request.Context(), p.EffectiveTenant()
	var saved *domain.ModelDef
	var err error
	if c.Request.Method == http.MethodPost {
		saved, err = h.svc.CreateModel(ctx, tenant, req)
	} else {
		name := c.Param("name")
		if req.Name != "" && req.Name != name {
			response.Fail(c, apperr.Validation("model name must match the request path"))
			return
		}
		saved, err = h.svc.UpdateModel(ctx, tenant, name, req)
	}
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, saved)
}

func (h *Handler) publishModel(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	m, err := h.svc.PublishModel(c.Request.Context(), p.EffectiveTenant(), c.Param("name"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, m)
}

func (h *Handler) materializeModel(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	m, migrated, err := h.svc.MaterializeModel(c.Request.Context(), p.EffectiveTenant(), c.Param("name"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"model":         m,
		"migrated_rows": migrated,
	})
}

func (h *Handler) previewDDL(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	ddl, err := h.svc.PreviewDDL(c.Request.Context(), p.EffectiveTenant(), c.Param("name"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"ddl": ddl})
}

func (h *Handler) deleteModel(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if err := h.svc.DeleteModel(c.Request.Context(), p.EffectiveTenant(), c.Param("name")); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) getSchema(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	m, err := h.svc.GetLedgerSchema(c.Request.Context(), p, c.Param("model"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, m)
}

func (h *Handler) listLedgerModels(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	models, err := h.svc.ListLedgerModels(c.Request.Context(), p)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, models)
}

func (h *Handler) queryRecords(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	filters := make(map[string]string)
	for k, vals := range c.Request.URL.Query() {
		if strings.HasPrefix(k, "f_") && len(vals) > 0 && vals[0] != "" {
			filters[strings.TrimPrefix(k, "f_")] = vals[0]
		}
	}
	items, total, def, err := h.svc.QueryRecords(c.Request.Context(), p, c.Param("model"), domain.RecordQuery{
		Keyword:  c.Query("keyword"),
		OrgID:    c.Query("org_id"),
		Filters:  filters,
		SortBy:   c.Query("sort_by"),
		SortDesc: c.DefaultQuery("sort_desc", "true") != "false",
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"model":     def,
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *Handler) getRecord(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	rec, def, err := h.svc.GetRecord(c.Request.Context(), p, c.Param("model"), c.Param("id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"model":  def,
		"record": rec,
	})
}

func (h *Handler) createRecord(c *gin.Context) {
	var req struct {
		OrgID *string        `json:"org_id"`
		Data  map[string]any `json:"data"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	if req.Data == nil {
		req.Data = map[string]any{}
	}
	p := principal.MustFromContext(c.Request.Context())
	rec, err := h.svc.CreateRecord(c.Request.Context(), p, c.Param("model"), req.OrgID, req.Data)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, rec)
}

func (h *Handler) updateRecord(c *gin.Context) {
	var req struct {
		OrgID *string        `json:"org_id"`
		Data  map[string]any `json:"data"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperr.BadRequest(err.Error()))
		return
	}
	if req.Data == nil {
		req.Data = map[string]any{}
	}
	p := principal.MustFromContext(c.Request.Context())
	rec, err := h.svc.UpdateRecord(c.Request.Context(), p, c.Param("model"), c.Param("id"), req.OrgID, req.Data)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, rec)
}

func (h *Handler) deleteRecord(c *gin.Context) {
	p := principal.MustFromContext(c.Request.Context())
	if err := h.svc.DeleteRecord(c.Request.Context(), p, c.Param("model"), c.Param("id")); err != nil {
		response.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
