package dsh

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/dsh/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/dsh/infrastructure"
	dshhttp "github.com/zhoujian/go-react-admin/server/internal/modules/dsh/interfaces/http"
	iamapp "github.com/zhoujian/go-react-admin/server/internal/modules/iam/application"
	"github.com/zhoujian/go-react-admin/server/internal/platform/config"
	"github.com/zhoujian/go-react-admin/server/internal/platform/scheduler"
	"gorm.io/gorm"
)

// Module wires the application admission and revocation delivery services.
type Module struct {
	Service *application.Service
	Catalog *application.CatalogService
	Handler *dshhttp.Handler
}

func RegisterPermissions(reg *authzdomain.Registry) {
	reg.RegisterPermission(
		authzdomain.PermissionDef{Code: "app:admin:access", Name: "访问管理应用", Type: authzdomain.PermAction, SortOrder: 10},
		authzdomain.PermissionDef{Code: "app:dsh:access", Name: "访问 DSH 应用", Type: authzdomain.PermAction, SortOrder: 11},
		authzdomain.PermissionDef{Code: "menu:dsh", Name: "DSH 工作台", Type: authzdomain.PermMenu, MenuPath: "/", MenuIcon: "Bot", SortOrder: 40, TitleKey: "nav.dsh", PageRequires: "app:dsh:access"},
		authzdomain.PermissionDef{Code: "dsh:catalog:read", Name: "查看 DSH 资源目录", Type: authzdomain.PermAction, ParentCode: "menu:dsh", SortOrder: 41},
		authzdomain.PermissionDef{Code: "dsh:catalog:write", Name: "管理 DSH 资源目录", Type: authzdomain.PermAction, ParentCode: "menu:dsh", SortOrder: 42},
	)
}

func NewModule(
	cfg *config.Config,
	db *gorm.DB,
	authz *authzapp.AuthzService,
	iam *iamapp.IAMService,
	sched *scheduler.Scheduler,
) (*Module, error) {
	repo := infrastructure.NewGormRevocationRepo(db)
	svc := application.NewService(repo, authz, iam, sched, cfg.DSH)
	catalog := application.NewCatalogService(repo, authz, svc)
	handler, err := dshhttp.NewHandler(svc, catalog, cfg.Auth.AccessCookieName, cfg.Auth.PublicOrigin, cfg.DSH.ServiceCredential)
	if err != nil {
		return nil, err
	}
	sched.RegisterTask(application.TaskDeliverRevocation, svc.HandleDelivery)
	sched.RegisterTask(application.TaskRecoverRevocation, func(ctx context.Context, _ json.RawMessage) error {
		return svc.DeliverPending(ctx)
	})
	if cfg.DSH.RevocationURL != "" {
		if err := sched.AddPeriodic(5*time.Second, application.TaskRecoverRevocation, map[string]string{}); err != nil {
			return nil, fmt.Errorf("register DSH revocation recovery: %w", err)
		}
	}
	return &Module{Service: svc, Catalog: catalog, Handler: handler}, nil
}
