package org

import (
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/org/infrastructure"
	orghttp "github.com/zhoujian/go-react-admin/server/internal/modules/org/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
)

type Module struct {
	Orgs    *application.OrgService
	Users   *application.UserService
	Handler *orghttp.Handler
}

func RegisterPermissions(reg *authzdomain.Registry) {
	reg.RegisterResourceType(
		authzdomain.ResourceTypeDef{Name: "org.user", DisplayName: "用户"},
		authzdomain.ResourceTypeDef{Name: "org.organization", DisplayName: "组织架构"},
		authzdomain.ResourceTypeDef{Name: "org.position", DisplayName: "岗位"},
	)
	reg.RegisterPermission(
		authzdomain.PermissionDef{Code: "menu:dashboard", Name: "工作台", Type: authzdomain.PermMenu, MenuPath: "/", MenuIcon: "LayoutDashboard", SortOrder: 1, TitleKey: "nav.dashboard", ParentCode: "menu:workspace"},
		authzdomain.PermissionDef{Code: "menu:org", Name: "组织与人员", Type: authzdomain.PermMenu, MenuIcon: "Building2", SortOrder: 10, TitleKey: "nav.orgGroup"},
		authzdomain.PermissionDef{Code: "menu:users", Name: "用户管理", Type: authzdomain.PermMenu, ResourceType: "org.user", ParentCode: "menu:org", MenuPath: "/users", MenuIcon: "Users", SortOrder: 11, TitleKey: "nav.users", PageRequires: "api:org.user.list"},
		authzdomain.PermissionDef{Code: "menu:orgs", Name: "组织架构", Type: authzdomain.PermMenu, ResourceType: "org.organization", ParentCode: "menu:org", MenuPath: "/orgs", MenuIcon: "Network", SortOrder: 12, TitleKey: "nav.orgs", PageRequires: "api:org.organization.tree"},
		authzdomain.PermissionDef{Code: "org:user:write", Name: "管理用户", Type: authzdomain.PermAction, ResourceType: "org.user", ParentCode: "menu:users", SortOrder: 102},
		authzdomain.PermissionDef{Code: "org:org:read", Name: "查看组织与岗位", Type: authzdomain.PermAction, ResourceType: "org.organization", ParentCode: "menu:orgs", SortOrder: 103},
		authzdomain.PermissionDef{Code: "org:org:write", Name: "管理组织与岗位", Type: authzdomain.PermAction, ResourceType: "org.organization", ParentCode: "menu:orgs", SortOrder: 104},
	)
	registerPersonnelPermissions(reg)
	registerPageResources(reg)
}

func NewModule(db *gorm.DB, u uow.UnitOfWork) (*application.OrgService, *application.UserService) {
	orgRepo := infrastructure.NewGormOrgRepo(db)
	posRepo := infrastructure.NewGormPositionRepo(db)
	userRepo := infrastructure.NewGormUserRepo(db)
	return application.NewOrgService(orgRepo, posRepo, userRepo, u), application.NewUserService(userRepo, u)
}

func NewHTTPHandler(orgs *application.OrgService, users *application.UserService, authz *authzapp.AuthzService) *orghttp.Handler {
	return orghttp.NewHandler(orgs, users, authz)
}
