package bootstrap

import (
	"encoding/json"
	"strconv"

	"github.com/gin-gonic/gin"
	authzhttp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/interfaces/http"
	syncapp "github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/application"
	"github.com/zhoujian/go-react-admin/server/internal/platform/scheduler"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
)

type jobIdentity struct {
	TaskName string `json:"task_name"`
	Payload  struct {
		TenantID   string `json:"tenant_id"`
		ConfigID   string `json:"config_id"`
		ConfigName string `json:"config_name"`
	} `json:"payload"`
}

type jobLabel struct {
	TaskName string `json:"task_name"`
	ConfigID string `json:"config_id,omitempty"`
	Name     string `json:"name,omitempty"`
}

func taskIdentity(args []byte) jobIdentity {
	var value jobIdentity
	_ = json.Unmarshal(args, &value)
	return value
}

func (a *App) registerJobRoutes(api *gin.RouterGroup, authMW gin.HandlerFunc) {
	api.GET("/jobs", authMW, authzhttp.RequirePerm(a.Authz.Service, "audit:read", "audit.log"), a.listJobs)
	api.GET("/jobs/:id", authMW, authzhttp.RequirePerm(a.Authz.Service, "audit:read", "audit.log"), a.jobDetail)
	api.POST("/jobs/:id/retry", authMW, authzhttp.RequirePerm(a.Authz.Service, "orgsync:run", "orgsync.run"), a.changeJob(true))
	api.POST("/jobs/:id/cancel", authMW, authzhttp.RequirePerm(a.Authz.Service, "orgsync:run", "orgsync.run"), a.changeJob(false))
	api.POST("/jobs/trigger", authMW, authzhttp.RequirePerm(a.Authz.Service, "orgsync:run", "orgsync.run"), a.triggerJob)
}

func (a *App) listJobs(c *gin.Context) {
	ctx := c.Request.Context()
	tenant := principal.MustFromContext(ctx).EffectiveTenant()
	var query response.PageQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		response.Fail(c, apperr.Validation("invalid job pagination"))
		return
	}
	query.Normalize()
	query.Page = min(query.Page, 1_000_000)
	jobs, total, err := a.Scheduler.ListJobs(ctx, tenant, c.Query("status"), c.Query("config_id"), query.Offset(), query.PageSize)
	if err != nil {
		response.Fail(c, err)
		return
	}
	configs, err := a.OrgSync.Service.ListConfigs(ctx, tenant)
	if err != nil {
		response.Fail(c, err)
		return
	}
	type taskRow struct {
		jobLabel
		Enabled  bool `json:"enabled"`
		Runnable bool `json:"runnable"`
	}
	tasks := make([]taskRow, 0, len(configs))
	byID := make(map[string]string, len(configs))
	for _, cfg := range configs {
		byID[cfg.ID] = cfg.Name
		label := jobLabel{TaskName: syncapp.TaskOrgSyncRun, ConfigID: cfg.ID, Name: cfg.Name}
		tasks = append(tasks, taskRow{jobLabel: label, Enabled: cfg.Enabled, Runnable: cfg.Enabled && cfg.SourceType == "http"})
	}
	type execution struct {
		scheduler.JobSummary
		jobLabel
	}
	recent := make([]execution, 0, len(jobs))
	for _, job := range jobs {
		identity := taskIdentity(job.Args)
		name := identity.Payload.ConfigName
		if name == "" {
			name = byID[identity.Payload.ConfigID]
		}
		recent = append(recent, execution{JobSummary: job, jobLabel: jobLabel{
			TaskName: identity.TaskName, ConfigID: identity.Payload.ConfigID, Name: name,
		}})
	}
	response.OK(c, gin.H{"registered_tasks": a.Scheduler.ListRegisteredTasks(), "tasks": tasks,
		"recent_jobs": recent, "page": query.Page, "page_size": query.PageSize, "total": total})
}

func (a *App) tenantJob(c *gin.Context) (*scheduler.JobDetail, jobIdentity, error) {
	var identity jobIdentity
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, identity, apperr.BadRequest("invalid job id")
	}
	ctx := c.Request.Context()
	job, err := a.Scheduler.GetJob(ctx, id)
	if err != nil {
		return nil, identity, err
	}
	if job == nil {
		return nil, identity, apperr.NotFound("job not found")
	}
	identity = taskIdentity(job.Args)
	if identity.Payload.TenantID != principal.MustFromContext(ctx).EffectiveTenant() {
		return nil, identity, apperr.NotFound("job not found")
	}
	return job, identity, nil
}

func (a *App) jobDetail(c *gin.Context) {
	job, identity, err := a.tenantJob(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	name := identity.Payload.ConfigName
	if name == "" && identity.TaskName == syncapp.TaskOrgSyncRun {
		cfg, err := a.OrgSync.Service.GetConfig(c.Request.Context(), identity.Payload.TenantID, identity.Payload.ConfigID)
		if err != nil {
			response.Fail(c, err)
			return
		}
		if cfg != nil {
			name = cfg.Name
		}
	}
	response.OK(c, struct {
		*scheduler.JobDetail
		Name string `json:"name,omitempty"`
	}{JobDetail: job, Name: name})
}

func (a *App) changeJob(retry bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		job, identity, err := a.tenantJob(c)
		if err != nil {
			response.Fail(c, err)
			return
		}
		if identity.TaskName != syncapp.TaskOrgSyncRun {
			response.Fail(c, apperr.Forbidden("task is not managed by organization sync"))
			return
		}
		var result string
		if retry {
			err, result = a.Scheduler.RetryJob(c.Request.Context(), job.ID), "retried"
		} else {
			err, result = a.Scheduler.CancelJob(c.Request.Context(), job.ID), "cancelled"
		}
		if err != nil {
			response.Fail(c, apperr.BadRequest(err.Error()))
			return
		}
		response.OK(c, gin.H{result: true, "job_id": job.ID})
	}
}

func (a *App) triggerJob(c *gin.Context) {
	var request struct {
		TaskName string `json:"task_name"`
		ConfigID string `json:"config_id"`
		Payload  struct {
			ConfigID string `json:"config_id"`
		} `json:"payload"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || request.TaskName != syncapp.TaskOrgSyncRun {
		response.Fail(c, apperr.Validation("select a supported task"))
		return
	}
	if request.ConfigID == "" {
		request.ConfigID = request.Payload.ConfigID
	}
	ctx := c.Request.Context()
	id, err := a.OrgSync.Service.EnqueueAsyncRun(ctx, principal.MustFromContext(ctx).EffectiveTenant(), request.ConfigID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"job_id": id, "enqueued": true})
}
