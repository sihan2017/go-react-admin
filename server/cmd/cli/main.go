package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/zhoujian/go-react-admin/server/internal/bootstrap"
	authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	orgsyncdomain "github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/domain"
	"github.com/zhoujian/go-react-admin/server/internal/platform/config"
	"github.com/zhoujian/go-react-admin/server/internal/platform/db"
	"github.com/zhoujian/go-react-admin/server/internal/platform/migrate"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

func main() {
	cfgPath := flag.String("config", "configs/config.yaml", "path to yaml config")
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		fmt.Println("usage: cli [-config path] <migrate|bootstrap-admin|seed|seed-scale|orgsync [config_id]>")
		os.Exit(1)
	}

	ctx := context.Background()
	cmd := args[0]

	if cmd == "migrate" {
		cfg, err := config.Load(*cfgPath)
		if err != nil {
			fatal(err)
		}
		database, err := db.NewPostgres(ctx, cfg.Database, cfg.Server.Mode)
		if err != nil {
			fatal(err)
		}
		defer database.Close()
		if err := migrate.Up(ctx, database.Pool); err != nil {
			fatal(err)
		}
		slog.Info("migrations applied successfully")
		return
	}

	app, err := bootstrap.NewApp(ctx, *cfgPath, false)
	if err != nil {
		fatal(err)
	}
	defer app.Close(ctx)

	switch cmd {
	case "bootstrap-admin":
		if err := bootstrap.BootstrapInitialAdmin(ctx, app, bootstrap.InitialAdminInput{
			Username: os.Getenv("GRA_BOOTSTRAP_ADMIN_USERNAME"), DisplayName: os.Getenv("GRA_BOOTSTRAP_ADMIN_DISPLAY_NAME"),
			Email: os.Getenv("GRA_BOOTSTRAP_ADMIN_EMAIL"), Password: os.Getenv("GRA_BOOTSTRAP_ADMIN_PASSWORD"),
		}); err != nil {
			fatal(err)
		}
		slog.Info("initial administrator bootstrap completed")
	case "seed":
		if err := seed(ctx, app); err != nil {
			fatal(err)
		}
		slog.Info("seed completed successfully")
	case "seed-scale":
		if err := seed(ctx, app); err != nil {
			fatal(err)
		}
		if err := seedScale(ctx, app); err != nil {
			fatal(err)
		}
	case "orgsync":
		configs, err := app.OrgSync.Service.ListConfigs(ctx, "default")
		if err != nil {
			fatal(err)
		}
		if len(configs) == 0 {
			fatal(fmt.Errorf("no orgsync configs found"))
		}
		cid := configs[0].ID
		if len(args) > 1 {
			cid = args[1]
		}
		run, err := app.OrgSync.Service.Run(ctx, "default", cid, "cli", false, nil)
		if err != nil {
			fatal(err)
		}
		slog.Info("orgsync completed", "run_id", run.ID, "status", run.Status)
	default:
		fatal(fmt.Errorf("unknown command %q", cmd))
	}
}

func seed(ctx context.Context, app *bootstrap.App) error {
	// 1. Seed default root organization
	orgs, err := app.Orgs.Orgs.ListOrgs(ctx, "default")
	if err != nil {
		return err
	}
	var rootOrgID string
	if len(orgs) == 0 {
		root, err := app.Orgs.Orgs.CreateOrg(ctx, orgapp.CreateOrgInput{
			TenantID: "default", Code: "ROOT", Name: "默认总公司", SortOrder: 1,
		})
		if err != nil {
			return err
		}
		rootOrgID = root.ID
		_, _ = app.Orgs.Orgs.CreateOrg(ctx, orgapp.CreateOrgInput{
			TenantID: "default", ParentID: &root.ID, Code: "FDE", Name: "前线工程交付组", SortOrder: 10,
		})
		_, _ = app.Orgs.Orgs.CreatePosition(ctx, "default", "SYS_ADMIN", "平台管理员", "负责平台配置与授权管理")
	} else {
		rootOrgID = orgs[0].ID
	}

	// 2. Seed super_admin user (admin / Admin@123456)
	adminUser, err := app.Orgs.Users.FindByUsername(ctx, "default", "admin")
	if err != nil {
		return err
	}
	if adminUser == nil {
		adminUser, err = app.Orgs.Users.CreateUser(ctx, orgapp.CreateUserInput{
			TenantID:     "default",
			Username:     "admin",
			DisplayName:  "系统超级管理员",
			Email:        "admin@fde.local",
			Password:     "Admin@123456",
			PrimaryOrgID: &rootOrgID,
		})
		if err != nil {
			return err
		}
	}
	if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, adminUser.ID, authzdomain.RoleSuperAdmin); err != nil {
		return err
	}

	// 3. Seed demo regular user (demo / Demo@123456)
	demoUser, err := app.Orgs.Users.FindByUsername(ctx, "default", "demo")
	if err != nil {
		return err
	}
	if demoUser == nil {
		demoUser, err = app.Orgs.Users.CreateUser(ctx, orgapp.CreateUserInput{
			TenantID:     "default",
			Username:     "demo",
			DisplayName:  "普通测试用户",
			Email:        "demo@fde.local",
			Password:     "Demo@123456",
			PrimaryOrgID: &rootOrgID,
		})
		if err != nil {
			return err
		}
		_ = app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, demoUser.ID, authzdomain.RoleUser)
	}

	// 4. Seed demo OrgSync HTTP configuration pointing to built-in mock-upstream
	syncCfgs, err := app.OrgSync.Service.ListConfigs(ctx, "default")
	if err == nil && len(syncCfgs) == 0 {
		if err := app.OrgSync.Service.SaveConfig(ctx, &orgsyncdomain.SyncConfig{
			TenantID:        "default",
			Name:            "集团主数据 HTTP 同步 (示例)",
			SourceType:      "http",
			Enabled:         true,
			CronExpr:        "0 */6 * * *",
			DefaultRole:     authzdomain.RoleUser,
			SafetyThreshold: 0.20,
			HTTPConfig: orgsyncdomain.HTTPConfig{
				Endpoint:       app.Config.Auth.Issuer + "/api/v1/orgsync/mock-upstream",
				Method:         "GET",
				AuthType:       "none",
				PaginationType: "none",
				TimeoutSeconds: 15,
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

func fatal(err error) {
	slog.Error("cli error", "error", err)
	os.Exit(1)
}
