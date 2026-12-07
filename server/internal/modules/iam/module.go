package iam

import (
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/infrastructure"
	iamhttp "github.com/zhoujian/go-react-admin/server/internal/modules/iam/interfaces/http"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	"github.com/zhoujian/go-react-admin/server/internal/platform/config"
	"github.com/zhoujian/go-react-admin/server/internal/platform/kvstore"
	"github.com/zhoujian/go-react-admin/server/internal/shared/events"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
)

type Module struct {
	Service *application.IAMService
	Handler *iamhttp.Handler
}

func RegisterPermissions(reg *authzdomain.Registry) {
	reg.RegisterResourceType(
		authzdomain.ResourceTypeDef{Name: "iam.sso", DisplayName: "企业 SSO 连接器"},
		authzdomain.ResourceTypeDef{Name: "iam.api_key", DisplayName: "API 密钥与服务账号"},
		authzdomain.ResourceTypeDef{Name: "iam.client", DisplayName: "OIDC 应用客户端"},
		authzdomain.ResourceTypeDef{Name: "iam.token", DisplayName: "委托令牌"},
	)
	reg.RegisterPermission(
		authzdomain.PermissionDef{Code: "auth:me:read", Name: "查看个人信息", Type: authzdomain.PermAction, SortOrder: 300, ParentCode: "menu:settings"},
		authzdomain.PermissionDef{Code: "auth:profile:write", Name: "更新个人资料", Type: authzdomain.PermAction, SortOrder: 301, ParentCode: "menu:settings"},
		authzdomain.PermissionDef{Code: "menu:iam", Name: "身份与接入", Type: authzdomain.PermMenu, MenuIcon: "Fingerprint", SortOrder: 30, TitleKey: "access.identity"},
		authzdomain.PermissionDef{Code: "menu:sso", Name: "企业 SSO", Type: authzdomain.PermMenu, ResourceType: "iam.sso", ParentCode: "menu:iam", MenuPath: "/sso", MenuIcon: "Link2", SortOrder: 31, TitleKey: "nav.sso", PageRequires: "api:iam.sso.list"},
		authzdomain.PermissionDef{Code: "menu:apikeys", Name: "访问凭据", Type: authzdomain.PermMenu, ResourceType: "iam.api_key", ParentCode: "menu:authz", MenuPath: "/api-keys", MenuIcon: "Key", SortOrder: 32, TitleKey: "nav.apiKeys", PageRequiresAny: []string{"api:iam.api_key.list", "api:iam.token.issue"}},
		authzdomain.PermissionDef{Code: "iam:sso:read", Name: "查看 SSO 与 OIDC 配置", Type: authzdomain.PermAction, ResourceType: "iam.sso", ParentCode: "menu:sso", SortOrder: 302},
		authzdomain.PermissionDef{Code: "iam:sso:write", Name: "管理 SSO 与 OIDC 配置", Type: authzdomain.PermAction, ResourceType: "iam.sso", ParentCode: "menu:sso", SortOrder: 303},
		authzdomain.PermissionDef{Code: "iam:apikey:read", Name: "查看 API 密钥", Type: authzdomain.PermAction, ResourceType: "iam.api_key", ParentCode: "menu:apikeys", SortOrder: 304},
		authzdomain.PermissionDef{Code: "iam:apikey:write", Name: "管理 API 密钥", Type: authzdomain.PermAction, ResourceType: "iam.api_key", ParentCode: "menu:apikeys", SortOrder: 305},
		authzdomain.PermissionDef{Code: "iam:token-exchange:write", Name: "签发委托令牌", Type: authzdomain.PermAction, ResourceType: "iam.token", ParentCode: "menu:apikeys", SortOrder: 306},
	)
	registerPageResources(reg)
}

func NewModule(
	cfg *config.Config,
	db *gorm.DB,
	users *orgapp.UserService,
	authz *authzapp.AuthzService,
	kv kvstore.Store,
	bus events.Bus,
	u uow.UnitOfWork,
) *Module {
	repo := infrastructure.NewGormIAMRepo(db)
	svc := application.NewIAMService(cfg, repo, users, authz, kv, bus, u)
	return &Module{
		Service: svc,
		Handler: iamhttp.NewHandler(svc, users, authz, cfg),
	}
}
