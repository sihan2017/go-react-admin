package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	authzhttp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/events"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
)

type AuditLog struct {
	ID            string         `json:"id"`
	TenantID      string         `json:"tenant_id"`
	PrincipalKind string         `json:"principal_kind"`
	PrincipalID   string         `json:"principal_id"`
	ActorID       string         `json:"actor_id,omitempty"`
	Action        string         `json:"action"`
	ResourceType  string         `json:"resource_type"`
	ResourceID    string         `json:"resource_id"`
	Method        string         `json:"method"`
	Path          string         `json:"path"`
	StatusCode    int            `json:"status_code"`
	IP            string         `json:"ip"`
	RequestID     string         `json:"request_id"`
	Detail        map[string]any `json:"detail,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
}

type auditPO struct {
	ID            string    `gorm:"column:id;primaryKey"`
	TenantID      string    `gorm:"column:tenant_id"`
	PrincipalKind string    `gorm:"column:principal_kind"`
	PrincipalID   string    `gorm:"column:principal_id"`
	ActorID       string    `gorm:"column:actor_id"`
	Action        string    `gorm:"column:action"`
	ResourceType  string    `gorm:"column:resource_type"`
	ResourceID    string    `gorm:"column:resource_id"`
	Method        string    `gorm:"column:method"`
	Path          string    `gorm:"column:path"`
	StatusCode    int       `gorm:"column:status_code"`
	IP            string    `gorm:"column:ip"`
	RequestID     string    `gorm:"column:request_id"`
	Detail        []byte    `gorm:"column:detail;type:jsonb"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (auditPO) TableName() string { return "sys_audit_logs" }

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB, bus events.Bus) *Service {
	s := &Service{db: db}
	if bus != nil {
		bus.Subscribe("iam.login", func(ctx context.Context, evt events.Event) error {
			var p map[string]any
			_ = json.Unmarshal(evt.Payload, &p)
			uid, _ := p["user_id"].(string)
			return s.Record(ctx, AuditLog{
				TenantID: evt.TenantID, PrincipalKind: "user", PrincipalID: uid,
				Action: "iam.login", ResourceType: "iam.session", ResourceID: uid,
				StatusCode: 200, Detail: p,
			})
		})
		bus.Subscribe("authz.role.updated", func(ctx context.Context, evt events.Event) error {
			var p map[string]any
			_ = json.Unmarshal(evt.Payload, &p)
			rid, _ := p["role_id"].(string)
			return s.Record(ctx, AuditLog{
				TenantID: evt.TenantID, Action: "authz.role.updated",
				ResourceType: "authz.role", ResourceID: rid, StatusCode: 200, Detail: p,
			})
		})
		bus.Subscribe("iam.token_exchange", func(ctx context.Context, evt events.Event) error {
			var p map[string]any
			_ = json.Unmarshal(evt.Payload, &p)
			callerID, _ := p["caller_id"].(string)
			subjectID, _ := p["subject_id"].(string)
			return s.Record(ctx, AuditLog{
				TenantID: evt.TenantID, PrincipalKind: "user", PrincipalID: callerID,
				Action: "iam.token_exchange", ResourceType: "iam.token", ResourceID: subjectID,
				StatusCode: 200, Detail: p,
			})
		})
	}
	return s
}

func (s *Service) Record(ctx context.Context, entry AuditLog) error {
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.TenantID == "" {
		entry.TenantID = "default"
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	b, _ := json.Marshal(entry.Detail)
	if len(b) == 0 || string(b) == "null" {
		b = []byte("{}")
	}
	return uow.DBFromContext(ctx, s.db).Create(&auditPO{
		ID: entry.ID, TenantID: entry.TenantID, PrincipalKind: entry.PrincipalKind,
		PrincipalID: entry.PrincipalID, ActorID: entry.ActorID, Action: entry.Action,
		ResourceType: entry.ResourceType, ResourceID: entry.ResourceID,
		Method: entry.Method, Path: entry.Path, StatusCode: entry.StatusCode,
		IP: entry.IP, RequestID: entry.RequestID, Detail: b, CreatedAt: entry.CreatedAt,
	}).Error
}

type ListFilter struct {
	TenantID      string
	Keyword       string
	Method        string
	StatusGroup   string // 2xx | 4xx | 5xx
	PrincipalKind string
	StartTime     *time.Time // inclusive lower bound on created_at
	EndTime       *time.Time // exclusive upper bound on created_at
	Page          int
	PageSize      int
}

func (s *Service) List(ctx context.Context, f ListFilter) ([]AuditLog, int64, error) {
	q := s.db.WithContext(ctx).Model(&auditPO{}).Where("tenant_id = ?", f.TenantID)
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(action ILIKE ? OR path ILIKE ? OR principal_id ILIKE ? OR request_id ILIKE ?)", like, like, like, like)
	}
	if f.Method != "" {
		q = q.Where("method = ?", f.Method)
	}
	if f.PrincipalKind != "" {
		q = q.Where("principal_kind = ?", f.PrincipalKind)
	}
	if f.StartTime != nil {
		q = q.Where("created_at >= ?", *f.StartTime)
	}
	if f.EndTime != nil {
		q = q.Where("created_at < ?", *f.EndTime)
	}
	switch f.StatusGroup {
	case "2xx":
		q = q.Where("status_code >= 200 AND status_code < 300")
	case "4xx":
		q = q.Where("status_code >= 400 AND status_code < 500")
	case "5xx":
		q = q.Where("status_code >= 500")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []auditPO
	if err := q.Order("created_at DESC").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]AuditLog, 0, len(rows))
	for _, r := range rows {
		d := make(map[string]any)
		_ = json.Unmarshal(r.Detail, &d)
		out = append(out, AuditLog{
			ID: r.ID, TenantID: r.TenantID, PrincipalKind: r.PrincipalKind, PrincipalID: r.PrincipalID,
			ActorID: r.ActorID, Action: r.Action, ResourceType: r.ResourceType, ResourceID: r.ResourceID,
			Method: r.Method, Path: r.Path, StatusCode: r.StatusCode, IP: r.IP, RequestID: r.RequestID,
			Detail: d, CreatedAt: r.CreatedAt,
		})
	}
	return out, total, nil
}

// Middleware automatically records mutating API calls with full Principal & Delegation Actor traceability.
func (s *Service) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		m := c.Request.Method
		if m == "GET" || m == "HEAD" || m == "OPTIONS" {
			c.Next()
			return
		}
		c.Next()
		p, _ := principal.FromContext(c.Request.Context())
		var actorID string
		if p.Actor != nil {
			actorID = p.Actor.ID
		}
		// Detach from the request lifecycle: the audit write must survive early
		// client disconnects, which cancel the request context.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 5*time.Second)
		defer cancel()
		if err := s.Record(ctx, AuditLog{
			TenantID:      p.EffectiveTenant(),
			PrincipalKind: string(p.Kind),
			PrincipalID:   p.ID,
			ActorID:       actorID,
			Action:        m + " " + c.FullPath(),
			Method:        m,
			Path:          c.Request.URL.Path,
			StatusCode:    c.Writer.Status(),
			IP:            c.ClientIP(),
			RequestID:     response.GetRequestID(c),
		}); err != nil {
			slog.Warn("audit record failed", "method", m, "path", c.Request.URL.Path, "error", err)
		}
	}
}

func RegisterPermissions(reg *authzdomain.Registry) {
	reg.RegisterResourceType(authzdomain.ResourceTypeDef{Name: "audit.log", DisplayName: "审计日志"})
	reg.RegisterPermission(
		authzdomain.PermissionDef{Code: "menu:system", Name: "系统运维", Type: authzdomain.PermMenu, MenuIcon: "Activity", SortOrder: 50, TitleKey: "nav.systemGroup"},
		authzdomain.PermissionDef{Code: "menu:audit", Name: "审计日志", Type: authzdomain.PermMenu, ResourceType: "audit.log", ParentCode: "menu:system", MenuPath: "/audit", MenuIcon: "ScrollText", SortOrder: 41, TitleKey: "nav.audit", PageRequires: "api:audit.log.list"},
		authzdomain.PermissionDef{Code: "menu:jobs", Name: "后台任务", Type: authzdomain.PermMenu, ResourceType: "audit.log", ParentCode: "menu:system", MenuPath: "/jobs", MenuIcon: "Clock", SortOrder: 42, TitleKey: "nav.jobs", PageRequires: "api:platform.jobs.list"},
		authzdomain.PermissionDef{Code: "audit:read", Name: "查看审计日志与任务", Type: authzdomain.PermAction, ResourceType: "audit.log", ParentCode: "menu:audit", SortOrder: 501},
	)
	registerPageResources(reg)
}

func RegisterRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc, svc *Service, authz *authzapp.AuthzService) {
	rg.GET("/audit-logs", authMW, authzhttp.RequirePerm(authz, "audit:read", "audit.log"), func(c *gin.Context) {
		var q response.PageQuery
		_ = c.ShouldBindQuery(&q)
		q.Normalize()
		p := principal.MustFromContext(c.Request.Context())
		startTime, ok := parseTimeParam(c, "start_time")
		if !ok {
			return
		}
		endTime, ok := parseTimeParam(c, "end_time")
		if !ok {
			return
		}
		if startTime != nil && endTime != nil && !endTime.After(*startTime) {
			response.Fail(c, apperr.Validation("end_time must be after start_time"))
			return
		}
		items, total, err := svc.List(c.Request.Context(), ListFilter{
			TenantID:      p.EffectiveTenant(),
			Keyword:       q.Keyword,
			Method:        c.Query("method"),
			StatusGroup:   c.Query("status_group"),
			PrincipalKind: c.Query("principal_kind"),
			StartTime:     startTime,
			EndTime:       endTime,
			Page:          q.Page,
			PageSize:      q.PageSize,
		})
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, response.PageResult[AuditLog]{
			Items: items, Total: total, Page: q.Page, PageSize: q.PageSize,
		})
	})
}

// parseTimeParam reads an RFC3339 query parameter. It reports false and writes a
// validation error when the value is malformed, so the caller can return early.
func parseTimeParam(c *gin.Context, name string) (*time.Time, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return nil, true
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		response.Fail(c, apperr.Validation(name+" must be an RFC3339 timestamp, e.g. 2026-01-02T15:04:05Z"))
		return nil, false
	}
	return &parsed, true
}
