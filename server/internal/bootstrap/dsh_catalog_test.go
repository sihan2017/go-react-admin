package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	dshdomain "github.com/zhoujian/go-react-admin/server/internal/modules/dsh/domain"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

func TestDSHStandardCatalogSeed(t *testing.T) {
	t.Setenv("FDE_DATABASE_DSN", isolatedAuthzSchema(t))
	configPath := filepath.Join(t.TempDir(), "dsh-standard-catalog.yaml")
	if err := os.WriteFile(configPath, []byte(`mode: standalone
server:
  mode: release
web:
  embed: false
auth:
  issuer: https://gra.test
  public_origin: https://gra.test
  op_crypto_secret: '0123456789abcdef0123456789abcdef'
dsh:
  service_credential: 'catalog-integration-test-credential'
`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := NewApp(context.Background(), configPath, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close(context.Background()) })
	ctx := context.Background()
	const password = "DSH-standard-catalog-test-password-42"
	createUser := func(username string) string {
		t.Helper()
		user, err := app.Orgs.Users.CreateUser(ctx, orgapp.CreateUserInput{
			TenantID: "default", Username: username, DisplayName: "Catalog User", Password: password,
		})
		if err != nil {
			t.Fatal(err)
		}
		return user.ID
	}
	rootID := createUser("dsh_standard_root")
	adminID := createUser("dsh_standard_admin")
	ordinaryID := createUser("dsh_standard_user")
	if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, rootID, domain.RoleSuperAdmin); err != nil {
		t.Fatal(err)
	}
	if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, adminID, domain.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Authz.Service.CreateRole(ctx, authzapp.CreateRoleInput{
		TenantID: "default", Code: "dsh_standard_user", Name: "DSH standard user", DataScope: domain.ScopeSelf,
		Permissions: []string{"app:dsh:access"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, ordinaryID, "dsh_standard_user"); err != nil {
		t.Fatal(err)
	}
	actor := principal.Principal{Kind: principal.KindUser, ID: rootID, TenantID: "default"}
	resources, err := app.DSH.Catalog.ListResources(ctx, actor)
	if err != nil || len(resources) != 1 || resources[0].Kind != dshdomain.ResourceAgent || resources[0].ID != "standard" || !resources[0].Enabled {
		t.Fatalf("standard deployment catalog seed: %#v, %v", resources, err)
	}
	login := func(username string) principal.Principal {
		t.Helper()
		response := cookieRequest(t, app, http.MethodPost, "/api/v1/auth/login", map[string]any{
			"username": username, "password": password, "client_id": "admin-web",
		})
		if response.Code != http.StatusOK {
			t.Fatalf("login status %d", response.Code)
		}
		access := namedCookie(t, response.Result().Cookies(), "__Host-gra_admin_access")
		caller, err := app.IAM.Service.Verifier().VerifyToken(ctx, access.Value)
		if err != nil {
			t.Fatal(err)
		}
		return caller
	}
	for _, username := range []string{"dsh_standard_root", "dsh_standard_admin"} {
		decision, err := app.DSH.Catalog.Authorize(ctx, login(username), "use", dshdomain.ResourceAgent, "standard")
		if err != nil || !decision.Allowed {
			t.Fatalf("administrator %s was denied the standard Agent: %#v, %v", username, decision, err)
		}
	}
	bootstrap, err := app.DSH.Catalog.Bootstrap(ctx, login("dsh_standard_root"))
	if err != nil || len(bootstrap.Agents) != 1 || bootstrap.Agents[0].ID != "standard" {
		t.Fatalf("administrator bootstrap omitted the standard Agent: %#v, %v", bootstrap, err)
	}
	ordinaryCaller := login("dsh_standard_user")
	decision, err := app.DSH.Catalog.Authorize(ctx, ordinaryCaller, "use", dshdomain.ResourceAgent, "standard")
	if err != nil || decision.Allowed {
		t.Fatalf("ordinary user without a resource grant was admitted: %#v, %v", decision, err)
	}
	ordinaryBootstrap, err := app.DSH.Catalog.Bootstrap(ctx, ordinaryCaller)
	if err != nil || len(ordinaryBootstrap.Agents) != 0 {
		t.Fatalf("ordinary bootstrap exposed the ungranted Agent: %#v, %v", ordinaryBootstrap, err)
	}
}

func TestDSHCatalogAuthorizationAndPrivateAuthorize(t *testing.T) {
	t.Setenv("FDE_DATABASE_DSN", isolatedAuthzSchema(t))
	configPath := filepath.Join(t.TempDir(), "dsh-catalog.yaml")
	if err := os.WriteFile(configPath, []byte(`mode: standalone
server:
  mode: release
web:
  embed: false
auth:
  issuer: https://gra.test
  public_origin: https://gra.test
  op_crypto_secret: '0123456789abcdef0123456789abcdef'
dsh:
  service_credential: 'catalog-integration-test-credential'
`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := NewApp(context.Background(), configPath, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close(context.Background()) })
	ctx := context.Background()
	const password = "DSH-catalog-test-password-42"
	createUser := func(username string) string {
		t.Helper()
		user, err := app.Orgs.Users.CreateUser(ctx, orgapp.CreateUserInput{
			TenantID: "default", Username: username, DisplayName: "Catalog User", Password: password,
		})
		if err != nil {
			t.Fatal(err)
		}
		return user.ID
	}
	rootID := createUser("dsh_catalog_root")
	userID := createUser("dsh_catalog_user")
	otherID := createUser("dsh_catalog_other")
	if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, rootID, domain.RoleSuperAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Authz.Service.CreateRole(ctx, authzapp.CreateRoleInput{
		TenantID: "default", Code: "dsh_catalog_role", Name: "DSH catalog role", DataScope: domain.ScopeSelf,
		Permissions: []string{"app:dsh:access"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, userID, "dsh_catalog_role"); err != nil {
		t.Fatal(err)
	}
	login := cookieRequest(t, app, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "dsh_catalog_user", "password": password, "client_id": "admin-web",
	})
	access := namedCookie(t, login.Result().Cookies(), "__Host-gra_admin_access")
	caller, err := app.IAM.Service.Verifier().VerifyToken(ctx, access.Value)
	if err != nil {
		t.Fatal(err)
	}
	actor := principal.Principal{Kind: principal.KindUser, ID: rootID, TenantID: "default"}

	decision, err := app.DSH.Catalog.Authorize(ctx, caller, "use", dshdomain.ResourceAgent, "research")
	if err != nil || decision.Allowed {
		t.Fatalf("unknown resource was admitted: %#v, %v", decision, err)
	}
	resource := dshdomain.Resource{
		TenantID: "default", Kind: dshdomain.ResourceAgent, ID: "research",
		DisplayName: "Research Agent", Description: "Bounded research", Enabled: true,
		Metadata: map[string]string{"preset": "research"},
	}
	if err := app.DSH.Catalog.SaveResource(ctx, actor, resource); err != nil {
		t.Fatal(err)
	}
	decision, err = app.DSH.Catalog.Authorize(ctx, caller, "use", dshdomain.ResourceAgent, "research")
	if err != nil || decision.Allowed {
		t.Fatalf("resource without a grant was admitted: %#v, %v", decision, err)
	}
	if err := app.DSH.Catalog.ReplaceGrants(ctx, actor, dshdomain.ResourceAgent, "research", []dshdomain.Grant{
		{SubjectKind: dshdomain.SubjectUser, SubjectID: userID, Action: "use"},
	}); err != nil {
		t.Fatal(err)
	}
	decision, err = app.DSH.Catalog.Authorize(ctx, caller, "use", dshdomain.ResourceAgent, "research")
	if err != nil || !decision.Allowed || decision.PolicyRevision < 1 {
		t.Fatalf("direct user grant was denied: %#v, %v", decision, err)
	}
	if err := app.DSH.Catalog.ReplaceGrants(ctx, actor, dshdomain.ResourceAgent, "research", []dshdomain.Grant{
		{SubjectKind: dshdomain.SubjectRole, SubjectID: "dsh_catalog_role", Action: "use"},
	}); err != nil {
		t.Fatal(err)
	}
	decision, err = app.DSH.Catalog.Authorize(ctx, caller, "use", dshdomain.ResourceAgent, "research")
	if err != nil || !decision.Allowed {
		t.Fatalf("role grant was denied: %#v, %v", decision, err)
	}
	if err := app.DSH.Catalog.ReplaceGrants(ctx, actor, dshdomain.ResourceAgent, "research", []dshdomain.Grant{
		{SubjectKind: dshdomain.SubjectUser, SubjectID: otherID, Action: "use"},
	}); err != nil {
		t.Fatal(err)
	}
	decision, err = app.DSH.Catalog.Authorize(ctx, caller, "use", dshdomain.ResourceAgent, "research")
	if err != nil || decision.Allowed {
		t.Fatalf("another user's grant was admitted: %#v, %v", decision, err)
	}
	if err := app.DSH.Catalog.ReplaceGrants(ctx, actor, dshdomain.ResourceAgent, "research", []dshdomain.Grant{
		{SubjectKind: dshdomain.SubjectRole, SubjectID: "dsh_catalog_role", Action: "use"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.DSH.Catalog.SaveResource(ctx, actor, dshdomain.Resource{
		TenantID: "default", Kind: dshdomain.ResourceSkill, ID: "private-skill",
		DisplayName: "Private Skill", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	bootstrap, err := app.DSH.Catalog.Bootstrap(ctx, caller)
	if err != nil {
		t.Fatal(err)
	}
	if len(bootstrap.Agents) != 1 || bootstrap.Agents[0].ID != "research" || len(bootstrap.Skills) != 0 {
		t.Fatalf("bootstrap did not return the authorized/deployable catalog subset: %#v", bootstrap)
	}
	if len(bootstrap.Applications) != 1 || bootstrap.Applications[0].ID != "dsh" || bootstrap.Applications[0].Href != "/" {
		t.Fatalf("DSH-only bootstrap applications: %#v", bootstrap.Applications)
	}
	resources, err := app.DSH.Catalog.ListResources(ctx, actor)
	if err != nil || len(resources) != 3 {
		t.Fatalf("catalog list: %#v, %v", resources, err)
	}
	grants, err := app.DSH.Catalog.ListGrants(ctx, actor, dshdomain.ResourceAgent, "research")
	if err != nil || len(grants) != 1 || grants[0].SubjectID != "dsh_catalog_role" {
		t.Fatalf("catalog grants: %#v, %v", grants, err)
	}

	privateCall := func(credential string, resourceID string) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(map[string]any{
			"subject": map[string]string{"sub": caller.ID, "sid": caller.SessionID},
			"action":  "use", "resource": map[string]string{"kind": "agent", "id": resourceID},
		})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/internal/dsh/v1/authorize", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+credential)
		resp := httptest.NewRecorder()
		app.Engine.ServeHTTP(resp, req)
		return resp
	}
	if got := privateCall("wrong-test-credential", "research").Code; got != http.StatusUnauthorized {
		t.Fatalf("wrong service credential returned %d", got)
	}
	resp := privateCall("catalog-integration-test-credential", "research")
	if resp.Code != http.StatusOK {
		t.Fatalf("private authorize returned %d: %s", resp.Code, resp.Body.String())
	}
	var wire struct {
		Data struct {
			Allowed        bool  `json:"allowed"`
			PolicyRevision int64 `json:"policy_revision"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &wire); err != nil || !wire.Data.Allowed || wire.Data.PolicyRevision < 1 {
		t.Fatalf("private authorize decision: %#v, %v", wire, err)
	}
	resp = privateCall("catalog-integration-test-credential", "missing")
	if resp.Code != http.StatusOK {
		t.Fatalf("denied private authorize returned %d", resp.Code)
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &wire); err != nil || wire.Data.Allowed {
		t.Fatalf("missing resource was admitted: %#v, %v", wire, err)
	}
	if err := app.DSH.Catalog.DeleteResource(ctx, actor, dshdomain.ResourceSkill, "private-skill"); err != nil {
		t.Fatal(err)
	}
	resources, err = app.DSH.Catalog.ListResources(ctx, actor)
	if err != nil || len(resources) != 2 || resources[0].ID != "research" {
		t.Fatalf("catalog delete: %#v, %v", resources, err)
	}
}
