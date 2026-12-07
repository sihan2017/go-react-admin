package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	orgdomain "github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
)

func TestBootstrapInitialAdmin(t *testing.T) {
	dsn := isolatedAuthzSchema(t)
	t.Setenv("FDE_DATABASE_DSN", dsn)
	configPath := filepath.Join(t.TempDir(), "bootstrap-admin.yaml")
	if err := os.WriteFile(configPath, []byte(`mode: standalone
server:
  mode: release
web:
  embed: false
auth:
  issuer: https://gra.test
  op_crypto_secret: '0123456789abcdef0123456789abcdef'
`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := NewApp(context.Background(), configPath, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close(context.Background()) })

	if err := BootstrapInitialAdmin(context.Background(), app, InitialAdminInput{
		Username: "first_admin", DisplayName: "First Administrator", Email: "first@example.test", Password: "first-admin-test-password-42",
	}); err != nil {
		t.Fatalf("bootstrap initial administrator: %v", err)
	}
	user, err := app.Orgs.Users.FindByUsername(context.Background(), "default", "first_admin")
	if err != nil || user == nil || !user.CheckPassword("first-admin-test-password-42") {
		t.Fatalf("initial administrator was not created with the supplied password: %v", err)
	}
	var superAdminBindings int
	if err := app.DB.GORM.WithContext(context.Background()).Raw(`
SELECT COUNT(*)
FROM authz_role_bindings b
JOIN authz_roles r ON r.id = b.role_id
WHERE b.subject_id = ? AND r.code = 'super_admin'
`, user.ID).Scan(&superAdminBindings).Error; err != nil || superAdminBindings != 1 {
		t.Fatalf("super_admin bindings = %d, err = %v", superAdminBindings, err)
	}
	demo, err := app.Orgs.Users.FindByUsername(context.Background(), "default", "demo")
	if err != nil || demo != nil {
		t.Fatalf("controlled bootstrap created a demo user: %v", err)
	}
	configs, err := app.OrgSync.Service.ListConfigs(context.Background(), "default")
	if err != nil || len(configs) != 0 {
		t.Fatalf("controlled bootstrap created OrgSync fixtures: %v", err)
	}
	orgs, err := app.Orgs.Orgs.ListOrgs(context.Background(), "default")
	if err != nil || len(orgs) != 1 || orgs[0].Code != "ROOT" {
		t.Fatalf("controlled bootstrap root organization = %+v, err = %v", orgs, err)
	}

	if err := BootstrapInitialAdmin(context.Background(), app, InitialAdminInput{
		Username: "second_admin", Password: "second-admin-test-password-42",
	}); err == nil {
		t.Fatal("second initial administrator bootstrap unexpectedly succeeded")
	}
	_, total, err := app.Orgs.Users.ListUsers(context.Background(), orgdomain.UserFilter{TenantID: "default", Limit: 10})
	if err != nil || total != 1 {
		t.Fatalf("user count after repeated bootstrap = %d, err = %v", total, err)
	}
}
