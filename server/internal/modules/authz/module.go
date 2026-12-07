package authz

import (
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/infrastructure"
	authzhttp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/shared/events"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
)

type Module struct {
	Service *application.AuthzService
	Handler *authzhttp.Handler
}

func RegisterPermissions(reg *authzdomain.Registry) {
	reg.RegisterResourceType(
		authzdomain.ResourceTypeDef{Name: "authz.role", DisplayName: "角色"},
		authzdomain.ResourceTypeDef{Name: "authz.permission", DisplayName: "权限点"},
		authzdomain.ResourceTypeDef{Name: "authz.binding", DisplayName: "授权绑定"},
		authzdomain.ResourceTypeDef{Name: "authz.simulator", DisplayName: "权限模拟器"},
	)
	reg.RegisterPermission(
		authzdomain.PermissionDef{Code: "menu:authz", Name: "权限中心", Type: authzdomain.PermMenu, MenuIcon: "ShieldCheck", SortOrder: 20, TitleKey: "access.center"},
		authzdomain.PermissionDef{Code: "menu:roles", Name: "角色与权限", Type: authzdomain.PermMenu, ResourceType: "authz.role", ParentCode: "menu:authz", MenuPath: "/roles", MenuIcon: "KeyRound", SortOrder: 21, TitleKey: "access.rolePolicies", PageRequires: "api:authz.role.list"},
		authzdomain.PermissionDef{Code: "menu:simulator", Name: "权限模拟器", Type: authzdomain.PermMenu, ResourceType: "authz.simulator", ParentCode: "menu:authz", MenuPath: "/simulator", MenuIcon: "FlaskConical", SortOrder: 22, TitleKey: "nav.simulator", PageRequires: "api:authz.simulator.run"},
		authzdomain.PermissionDef{Code: "authz:role:read", Name: "查看角色与授权", Type: authzdomain.PermAction, ResourceType: "authz.role", ParentCode: "menu:roles", SortOrder: 201},
		authzdomain.PermissionDef{Code: "authz:role:write", Name: "管理角色与授权", Type: authzdomain.PermAction, ResourceType: "authz.role", ParentCode: "menu:roles", SortOrder: 202},
		authzdomain.PermissionDef{Code: "authz:simulate", Name: "运行权限模拟", Type: authzdomain.PermAction, ResourceType: "authz.simulator", ParentCode: "menu:simulator", SortOrder: 203},
		authzdomain.PermissionDef{Code: application.BindingRead, Name: "查看角色绑定", Type: authzdomain.PermAction, ResourceType: "authz.binding", ParentCode: "menu:roles", SortOrder: 204, ScopeOptions: []authzdomain.DataScope{authzdomain.ScopeSelf, authzdomain.ScopeOrgOnly, authzdomain.ScopeOrgAndChildren, authzdomain.ScopeCustomOrgs, authzdomain.ScopeAll}},
		authzdomain.PermissionDef{Code: application.BindingGrant, Name: "授予用户角色", Type: authzdomain.PermAction, ResourceType: "authz.binding", ParentCode: "menu:roles", SortOrder: 205},
		authzdomain.PermissionDef{Code: application.BindingRevoke, Name: "撤销用户角色", Type: authzdomain.PermAction, ResourceType: "authz.binding", ParentCode: "menu:roles", SortOrder: 206},
		authzdomain.PermissionDef{Code: application.MenuWrite, Name: "发布侧栏菜单", Type: authzdomain.PermAction, ResourceType: "authz.menu", ParentCode: "menu:roles", SortOrder: 207},
		authzdomain.PermissionDef{Code: "platform:overview:read", Name: "查看全租户统计", Type: authzdomain.PermAction, ResourceType: "platform.overview", ParentCode: "menu:dashboard", SortOrder: 208},
	)
	reg.RegisterEndpoint(authzdomain.Endpoint{Key: application.BindingListEndpoint, Method: "GET", Path: "/api/v1/role-bindings", Action: application.BindingRead, ResourceType: "authz.binding", ScopeManaged: true}, "人员授权列表", "menu:roles")
	registerPageResources(reg)
}

func NewModule(db *gorm.DB, orgReader authzdomain.OrgHierarchyReader, u uow.UnitOfWork, bus events.Bus) *Module {
	reg := authzdomain.NewRegistry()
	RegisterPermissions(reg)
	repo := infrastructure.NewGormRoleRepo(db)
	auth := authzdomain.NewPipelineAuthorizer(repo, orgReader,
		authzdomain.OwnerRelationRule{},
		authzdomain.NewOrgLeaderRelationRule(orgReader),
	)
	svc := application.NewAuthzService(repo, reg, auth, u, bus)
	return &Module{
		Service: svc,
		Handler: authzhttp.NewHandler(svc),
	}
}
