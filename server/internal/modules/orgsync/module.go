package orgsync

import (
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/infrastructure"
	synchttp "github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/platform/scheduler"
	"github.com/zhoujian/go-react-admin/server/internal/shared/events"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
)

type Module struct {
	Service *application.OrgSyncService
	Handler *synchttp.Handler
}

func RegisterPermissions(reg *authzdomain.Registry) {
	reg.RegisterResourceType(
		authzdomain.ResourceTypeDef{Name: "orgsync.config", DisplayName: "组织同步配置"},
		authzdomain.ResourceTypeDef{Name: "orgsync.run", DisplayName: "组织同步记录"},
	)
	reg.RegisterPermission(
		authzdomain.PermissionDef{Code: "menu:orgsync", Name: "组织同步", Type: authzdomain.PermMenu, ResourceType: "orgsync.config", ParentCode: "menu:org", MenuPath: "/orgsync", MenuIcon: "RefreshCw", SortOrder: 13, TitleKey: "nav.orgsync", PageRequires: "api:orgsync.config.list"},
		authzdomain.PermissionDef{Code: "orgsync:read", Name: "查看同步配置与记录", Type: authzdomain.PermAction, ResourceType: "orgsync.config", ParentCode: "menu:orgsync", SortOrder: 401},
		authzdomain.PermissionDef{Code: "orgsync:write", Name: "管理同步配置", Type: authzdomain.PermAction, ResourceType: "orgsync.config", ParentCode: "menu:orgsync", SortOrder: 402},
		authzdomain.PermissionDef{Code: "orgsync:run", Name: "执行与审批同步", Type: authzdomain.PermAction, ResourceType: "orgsync.run", ParentCode: "menu:orgsync", SortOrder: 403},
	)
	registerPageResources(reg)
}

func NewModule(
	db *gorm.DB,
	orgs *orgapp.OrgService,
	users *orgapp.UserService,
	authz *authzapp.AuthzService,
	u uow.UnitOfWork,
	bus events.Bus,
	sched *scheduler.Scheduler,
	enableMock bool,
) *Module {
	repo := infrastructure.NewGormOrgSyncRepo(db)
	svc := application.NewOrgSyncService(repo, orgs, users, authz, u, bus, sched)
	return &Module{
		Service: svc,
		Handler: synchttp.NewHandler(svc, authz, enableMock),
	}
}
