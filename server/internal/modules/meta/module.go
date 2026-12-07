package meta

import (
	"github.com/jackc/pgx/v5/pgxpool"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/meta/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/meta/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/meta/infrastructure"
	metahttp "github.com/zhoujian/go-react-admin/server/internal/modules/meta/interfaces/http"
	"github.com/zhoujian/go-react-admin/server/internal/shared/events"
)

type Module struct {
	Service *application.MetaService
	Handler *metahttp.Handler
}

func NewModule(pool *pgxpool.Pool, authzSvc *authzapp.AuthzService, bus events.Bus) *Module {
	repo := infrastructure.NewPgDynamicRepository(pool)
	svc := application.NewMetaService(repo, authzSvc, bus)
	handler := metahttp.NewHandler(svc, authzSvc)
	return &Module{
		Service: svc,
		Handler: handler,
	}
}

// RegisterPermissions declares static menu & studio permissions for the dynamic model engine.
func RegisterPermissions(reg *authzdomain.Registry) {
	reg.RegisterResourceType(authzdomain.ResourceTypeDef{
		Name:        "meta.model",
		DisplayName: "动态模型定义",
		Description: "Phase 2 Clean Core 元数据模型与物理表固化管理",
	})
	reg.RegisterPermission(
		authzdomain.PermissionDef{Code: "menu:models", Name: "模型设计器", Type: authzdomain.PermMenu, MenuPath: "/models", MenuIcon: "Boxes", SortOrder: 35, TitleKey: "nav.models", ParentCode: "menu:meta", PageRequires: "api:meta.model.list"},
		authzdomain.PermissionDef{Code: "menu:dyn_data", Name: "业务数据台账", Type: authzdomain.PermMenu, MenuPath: "/data", MenuIcon: "Table2", SortOrder: 36, TitleKey: "nav.dynData", ParentCode: "menu:meta"},
		authzdomain.PermissionDef{Code: "meta:model:read", Name: "查看模型定义", Type: authzdomain.PermAction, ResourceType: "meta.model", ParentCode: "menu:models"},
		authzdomain.PermissionDef{Code: "meta:model:write", Name: "维护/发布/固化模型", Type: authzdomain.PermAction, ResourceType: "meta.model", ParentCode: "menu:models"},
	)
	registerPageResources(reg)
}

// RegisterModelPermissions preserves backwards-compatible Phase 2 helper signature.
func RegisterModelPermissions(reg *authzdomain.Registry, def domain.ModelDef) {
	application.RegisterDynamicModelAuthz(reg, def)
}
