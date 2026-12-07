package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/zhoujian/go-react-admin/server/internal/modules/audit"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	authzhttp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/modules/dsh"
	dshhttp "github.com/zhoujian/go-react-admin/server/internal/modules/dsh/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam"
	"github.com/zhoujian/go-react-admin/server/internal/modules/meta"
	metadomain "github.com/zhoujian/go-react-admin/server/internal/modules/meta/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/org"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync"
	"github.com/zhoujian/go-react-admin/server/internal/platform/cache"
	"github.com/zhoujian/go-react-admin/server/internal/platform/config"
	"github.com/zhoujian/go-react-admin/server/internal/platform/db"
	"github.com/zhoujian/go-react-admin/server/internal/platform/eventbus"
	"github.com/zhoujian/go-react-admin/server/internal/platform/kvstore"
	"github.com/zhoujian/go-react-admin/server/internal/platform/locker"
	"github.com/zhoujian/go-react-admin/server/internal/platform/logger"
	"github.com/zhoujian/go-react-admin/server/internal/platform/migrate"
	"github.com/zhoujian/go-react-admin/server/internal/platform/ratelimit"
	"github.com/zhoujian/go-react-admin/server/internal/platform/scheduler"
	"github.com/zhoujian/go-react-admin/server/internal/platform/web"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/response"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"github.com/zhoujian/go-react-admin/server/pkg/authsdk"
)

type App struct {
	Config    *config.Config
	Logger    *slog.Logger
	DB        *db.Database
	Redis     *redis.Client
	Cache     cache.Cache
	KV        kvstore.Store
	RateLimit ratelimit.Limiter
	EventBus  eventbus.Driver
	Locker    locker.Locker
	Scheduler *scheduler.Scheduler

	Orgs          *org.Module
	Authz         *authz.Module
	IAM           *iam.Module
	OrgSync       *orgsync.Module
	Meta          *meta.Module
	DSH           *dsh.Module
	Audit         *audit.Service

	Engine *gin.Engine
}

type orgHierarchyAdapter struct {
	orgs  *orgapp.OrgService
	users *orgapp.UserService
}

func (a orgHierarchyAdapter) ListSubtreeIDs(ctx context.Context, tenantID, orgID string) ([]string, error) {
	return a.orgs.ListSubtreeIDs(ctx, tenantID, orgID)
}

func (a orgHierarchyAdapter) IsOrgLeader(ctx context.Context, tenantID, userID, orgID string) (bool, error) {
	return a.users.IsOrgLeader(ctx, tenantID, userID, orgID)
}

func (a orgHierarchyAdapter) AuthorizationUser(ctx context.Context, tenant, id string) (authzdomain.UserState, error) {
	user, err := a.users.GetByID(ctx, tenant, id)
	if err != nil || user == nil {
		return authzdomain.UserState{}, err
	}
	return authzdomain.UserState{Exists: true, Active: user.IsActive(), PrimaryOrgID: orgapp.UserRecord(user).OrgID}, nil
}

func (a orgHierarchyAdapter) AuthorizationSubtreeIDs(ctx context.Context, tenant, id string) ([]string, error) {
	return a.orgs.AuthorizationSubtreeIDs(ctx, tenant, id)
}

func (a orgHierarchyAdapter) AuthorizationOrg(ctx context.Context, tenant, id string) (authzdomain.OrgState, error) {
	org, err := a.orgs.FindOrganization(ctx, tenant, id)
	if err != nil || org == nil {
		return authzdomain.OrgState{}, err
	}
	return authzdomain.OrgState{Exists: true, Active: string(org.Status) == "active"}, nil
}

type bindingLookupAdapter struct {
	orgs  *orgapp.OrgService
	users *orgapp.UserService
}

func (b bindingLookupAdapter) LookupUsers(ctx context.Context, tenantID string, userIDs []string) (map[string]authzdomain.SubjectSummary, error) {
	m, err := b.users.FindUsersBasicByIDs(ctx, tenantID, userIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]authzdomain.SubjectSummary, len(m))
	for id, u := range m {
		out[id] = authzdomain.SubjectSummary{Code: u.Code, Name: u.DisplayName, Username: u.Username}
	}
	return out, nil
}

func (b bindingLookupAdapter) LookupOrgs(ctx context.Context, tenantID string, orgIDs []string) (map[string]authzdomain.SubjectSummary, error) {
	out := make(map[string]authzdomain.SubjectSummary)
	if len(orgIDs) == 0 {
		return out, nil
	}
	all, err := b.orgs.ListOrgs(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(orgIDs))
	for _, id := range orgIDs {
		want[id] = true
	}
	for _, o := range all {
		if want[o.ID] {
			out[o.ID] = authzdomain.SubjectSummary{Code: o.Code, Name: o.Name}
		}
	}
	return out, nil
}

func (b bindingLookupAdapter) LookupUserNames(ctx context.Context, tenantID string, userIDs []string) (map[string]string, error) {
	m, err := b.users.FindUsersBasicByIDs(ctx, tenantID, userIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(m))
	for id, u := range m {
		if u.DisplayName != "" {
			out[id] = u.DisplayName
		} else {
			out[id] = u.Username
		}
	}
	return out, nil
}

func (b bindingLookupAdapter) LookupOrgNames(ctx context.Context, tenantID string, orgIDs []string) (map[string]string, error) {
	m, err := b.LookupOrgs(ctx, tenantID, orgIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(m))
	for id, s := range m {
		out[id] = s.Name
	}
	return out, nil
}

func NewApp(ctx context.Context, cfgPath string, startScheduler bool) (*App, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, err
	}
	log := logger.Init(cfg.Server.Mode)

	database, err := db.NewPostgres(ctx, cfg.Database, cfg.Server.Mode)
	if err != nil {
		return nil, err
	}

	var rdb *redis.Client
	if cfg.NeedRedis() {
		rdb, err = db.NewRedis(ctx, cfg.Redis)
		if err != nil {
			database.Close()
			return nil, err
		}
	}
	// closeStarted releases every resource opened so far; used by all failure
	// paths below so startup errors never leak connections.
	closeStarted := func() {
		if rdb != nil {
			_ = rdb.Close()
		}
		database.Close()
	}

	// Build dual-mode infrastructure drivers
	var c cache.Cache = cache.NewMemory()
	if cfg.Cache.Driver == "redis" {
		c = cache.NewRedis(rdb, "fde:cache:")
	}

	var kv kvstore.Store = kvstore.NewPostgres(database.GORM)
	if cfg.KV.Driver == "redis" {
		kv = kvstore.NewRedis(rdb, "fde:kv:")
	}

	var rl ratelimit.Limiter = ratelimit.NewMemory(cfg.RateLimit.RequestsPerSec, cfg.RateLimit.Burst)
	if cfg.RateLimit.Driver == "redis" {
		rl = ratelimit.NewRedis(rdb, "fde:rl:", cfg.RateLimit.RequestsPerSec, cfg.RateLimit.Burst)
	}

	var bus eventbus.Driver = eventbus.NewMemory()
	if cfg.EventBus.Driver == "redis" {
		bus = eventbus.NewRedis(ctx, rdb, "fde:events")
	}

	var lck locker.Locker = locker.NewPostgres(database.Pool)
	if cfg.Locker.Driver == "redis" {
		lck = locker.NewRedis(rdb, "fde:lock:")
	}

	// Ensure schema is up-to-date
	if err := migrate.Up(ctx, database.Pool); err != nil {
		closeStarted()
		return nil, err
	}

	unitOfWork := uow.NewGormUnitOfWork(database.GORM)
	sched := scheduler.New(database.Pool)

	// 1. Wire Org & Authz
	orgSvc, userSvc := org.NewModule(database.GORM, unitOfWork)
	orgReader := orgHierarchyAdapter{orgs: orgSvc, users: userSvc}
	authzMod := authz.NewModule(database.GORM, orgReader, unitOfWork, bus)
	authzMod.Service.SetIdentityReader(orgReader)

	// Register all module permissions into Authz Registry before Bootstrap
	org.RegisterPermissions(authzMod.Service.Registry())
	iam.RegisterPermissions(authzMod.Service.Registry())
	dsh.RegisterPermissions(authzMod.Service.Registry())
	orgsync.RegisterPermissions(authzMod.Service.Registry())
	audit.RegisterPermissions(authzMod.Service.Registry())
	meta.RegisterPermissions(authzMod.Service.Registry())
	registerPageResources(authzMod.Service.Registry())

	if err := authzMod.Service.Bootstrap(ctx, "default"); err != nil {
		closeStarted()
		return nil, fmt.Errorf("bootstrap authz: %w", err)
	}

	orgMod := &org.Module{
		Orgs:    orgSvc,
		Users:   userSvc,
		Handler: org.NewHTTPHandler(orgSvc, userSvc, authzMod.Service),
	}
	lookup := bindingLookupAdapter{orgs: orgSvc, users: userSvc}
	authzMod.Handler.SetBindingLookup(lookup)

	// 2. Wire IAM (with embedded zitadel/oidc OP + Enterprise SSO RP)
	iamMod := iam.NewModule(cfg, database.GORM, userSvc, authzMod.Service, kv, bus, unitOfWork)
	if err := iamMod.Service.Bootstrap(ctx); err != nil {
		closeStarted()
		return nil, fmt.Errorf("bootstrap iam: %w", err)
	}

	// 3. Wire DSH admission and its durable revocation outbox before River starts.
	dshMod, err := dsh.NewModule(cfg, database.GORM, authzMod.Service, iamMod.Service, sched)
	if err != nil {
		closeStarted()
		return nil, fmt.Errorf("bootstrap dsh: %w", err)
	}
	iamMod.Service.SetSessionRevocationSink(dshMod.Service)
	authzMod.Service.SetAuthorizationRevisionSink(dshMod.Service.PublishAuthorizationRevision)

	// 4. Wire OrgSync, Audit & Phase 2 Dynamic Model Engine
	syncMod := orgsync.NewModule(database.GORM, orgSvc, userSvc, authzMod.Service, unitOfWork, bus, sched, cfg.Auth.DevMockUpstream)
	iamMod.Service.SetSyncDirectoryReader(syncDirectoryAdapter{service: syncMod.Service})
	auditSvc := audit.NewService(database.GORM, bus)
	orgMod.Handler.SetSessionRevoker(iamMod.Service.RevokeUserSessions)
	authzMod.Service.SetChangeAudit(func(ctx context.Context, p principal.Principal, change authzdomain.AuditChange) error {
		return auditSvc.Record(ctx, audit.AuditLog{TenantID: p.EffectiveTenant(), PrincipalKind: string(p.Kind), PrincipalID: p.ID,
			Action: change.Action, ResourceType: change.ResourceType, ResourceID: change.ResourceID, StatusCode: 200,
			IP: p.SourceIP, RequestID: response.RequestIDFromContext(ctx), Detail: map[string]any{"before": change.Before, "after": change.After, "authorization_revision": change.Revision}})
	})
	metaMod := meta.NewModule(database.Pool, authzMod.Service, bus)
	var _ metadomain.SubjectLookup = lookup
	metaMod.Service.SetLookup(lookup)
	if err := metaMod.Service.Bootstrap(ctx, "default"); err != nil {
		closeStarted()
		return nil, fmt.Errorf("bootstrap meta: %w", err)
	}

	if startScheduler {
		if err := sched.Start(ctx); err != nil {
			closeStarted()
			return nil, fmt.Errorf("start scheduler: %w", err)
		}
	}

	app := &App{
		Config:        cfg,
		Logger:        log,
		DB:            database,
		Redis:         rdb,
		Cache:         c,
		KV:            kv,
		RateLimit:     rl,
		EventBus:      bus,
		Locker:        lck,
		Scheduler:     sched,
		Orgs:          orgMod,
		Authz:         authzMod,
		IAM:           iamMod,
		OrgSync:       syncMod,
		Meta:          metaMod,
		DSH:           dshMod,
		Audit:         auditSvc,
	}
	app.Engine = app.buildRouter()
	routes := map[string]bool{}
	for _, route := range app.Engine.Routes() {
		routes[route.Method+" "+route.Path] = true
	}
	for _, endpoint := range app.Authz.Service.Registry().Endpoints() {
		if !routes[endpoint.Method+" "+endpoint.RoutePath()] {
			app.Close(ctx)
			return nil, fmt.Errorf("permission catalog endpoint %s has no matching route (%s %s)", endpoint.Key, endpoint.Method, endpoint.Path)
		}
	}
	return app, nil
}

func (a *App) buildRouter() *gin.Engine {
	if a.Config.Server.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(response.RequestIDMiddleware(), response.RecoveryMiddleware(), corsMiddleware(a.Config.Server.CORSOrigins))

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
			"mode":   a.Config.Mode,
			"time":   time.Now().UTC(),
		})
	})

	authMW := authsdk.GinMiddleware(
		a.IAM.Service.Verifier(),
		a.IAM.Service.IsCredentialRevoked,
		a.IAM.Service.ResolveAPIKey,
	)

	r.GET("/internal/dsh/v1/admission", dshhttp.AdmissionAuthentication(authMW), a.DSH.Handler.Admission)
	r.POST("/internal/dsh/v1/authorize", a.DSH.Handler.Authorize)

	api := r.Group("/api/v1")
	api.Use(rateLimitMiddleware(a.RateLimit), a.Audit.Middleware())

	a.IAM.Handler.RegisterRoutes(r, api, authMW)
	api.GET("/apps/dsh/bootstrap", authMW, a.DSH.Handler.Bootstrap)
	a.Orgs.Handler.RegisterRoutes(api, authMW)
	a.Authz.Handler.RegisterRoutes(api, authMW)
	a.OrgSync.Handler.RegisterRoutes(api, authMW)
	a.Meta.Handler.RegisterRoutes(api, authMW)
	audit.RegisterRoutes(api, authMW, a.Audit, a.Authz.Service)

	// System info & River Jobs endpoints
	api.GET("/system/info", authMW, authzhttp.RequirePerm(a.Authz.Service, "org:user:read", "org.user"), func(c *gin.Context) {
		c.JSON(http.StatusOK, response.Envelope{
			Code:    "OK",
			Message: "success",
			Data: gin.H{
				"mode": a.Config.Mode,
				"drivers": gin.H{
					"cache":     a.Cache.Driver(),
					"kv":        a.KV.Driver(),
					"ratelimit": a.RateLimit.Driver(),
					"eventbus":  a.EventBus.Driver(),
					"locker":    a.Locker.Driver(),
					"scheduler": "river(postgres)",
					"web_embed": a.Config.EmbedWeb(),
					"gateway":   a.Config.Gateway.Enabled,
					"verify":    a.Config.Gateway.VerifyMode,
				},
				"issuer": a.Config.Auth.Issuer,
			},
			RequestID: response.GetRequestID(c),
		})
	})

	api.GET("/stats/overview", authMW, authzhttp.RequirePerm(a.Authz.Service, "platform:overview:read", "platform.overview"), func(c *gin.Context) {
		p := principal.MustFromContext(c.Request.Context())
		tid := p.EffectiveTenant()
		ctx := c.Request.Context()

		var usersTotal, usersActive, orgsTotal, maxDepth, positionsTotal, rolesTotal, auditTotal int64
		count := func(name, query string, dest ...any) {
			if err := a.DB.Pool.QueryRow(ctx, query, tid).Scan(dest...); err != nil {
				slog.Warn("stats overview query failed", "query", name, "error", err)
			}
		}
		count("users", `SELECT COUNT(*), COUNT(*) FILTER (WHERE status = 'active') FROM sys_users WHERE tenant_id = $1`, &usersTotal, &usersActive)
		count("orgs", `SELECT COUNT(*), COALESCE(MAX(depth), 0) FROM sys_organizations WHERE tenant_id = $1`, &orgsTotal, &maxDepth)
		count("positions", `SELECT COUNT(*) FROM sys_positions WHERE tenant_id = $1`, &positionsTotal)
		count("roles", `SELECT COUNT(*) FROM authz_roles WHERE tenant_id = $1`, &rolesTotal)
		count("audit", `SELECT COUNT(*) FROM sys_audit_logs WHERE tenant_id = $1`, &auditTotal)

		type bucket struct {
			Key   string `json:"key"`
			Count int64  `json:"count"`
		}
		collect := func(name, query string) []bucket {
			var out []bucket
			rows, err := a.DB.Pool.Query(ctx, query, tid)
			if err != nil {
				slog.Warn("stats overview query failed", "query", name, "error", err)
				return out
			}
			defer rows.Close()
			for rows.Next() {
				var b bucket
				if rows.Scan(&b.Key, &b.Count) == nil {
					out = append(out, b)
				}
			}
			return out
		}
		orgsByDepth := collect("orgs_by_depth", `SELECT ('L' || depth::text) AS k, COUNT(*) FROM sys_organizations WHERE tenant_id = $1 GROUP BY depth ORDER BY depth`)
		usersByGender := collect("users_by_gender", `SELECT gender, COUNT(*) FROM sys_users WHERE tenant_id = $1 GROUP BY gender ORDER BY COUNT(*) DESC`)
		usersBySource := collect("users_by_source", `SELECT source, COUNT(*) FROM sys_users WHERE tenant_id = $1 GROUP BY source ORDER BY COUNT(*) DESC`)

		response.OK(c, gin.H{
			"users_total":     usersTotal,
			"users_active":    usersActive,
			"orgs_total":      orgsTotal,
			"org_levels":      maxDepth + 1,
			"positions_total": positionsTotal,
			"roles_total":     rolesTotal,
			"audit_total":     auditTotal,
			"orgs_by_depth":   orgsByDepth,
			"users_by_gender": usersByGender,
			"users_by_source": usersBySource,
		})
	})

	a.registerJobRoutes(api, authMW)

	web.RegisterStatic(r, a.Config)
	return r
}

func (a *App) Close(ctx context.Context) {
	if a.Scheduler != nil {
		_ = a.Scheduler.Stop(ctx)
	}
	if a.EventBus != nil {
		_ = a.EventBus.Close()
	}
	if a.Redis != nil {
		_ = a.Redis.Close()
	}
	if a.DB != nil {
		a.DB.Close()
	}
}

func corsMiddleware(origins []string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(origins))
	for _, o := range origins {
		allowed[o] = true
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if allowed["*"] {
				// Wildcard is served without credentials: reflecting an arbitrary
				// origin with Access-Control-Allow-Credentials would be unsafe.
				c.Header("Access-Control-Allow-Origin", "*")
				c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,X-API-Key,X-Request-ID")
				c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			} else if allowed[origin] {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Access-Control-Allow-Credentials", "true")
				c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,X-API-Key,X-Request-ID")
				c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			}
			// An empty allow-list means cross-origin requests are not served at all.
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func rateLimitMiddleware(lim ratelimit.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, err := lim.Allow(c.Request.Context(), c.ClientIP())
		if err == nil && !ok {
			response.Fail(c, apperr.TooManyRequests("rate limit exceeded"))
			return
		}
		c.Next()
	}
}
