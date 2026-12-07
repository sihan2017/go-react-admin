package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	iamdomain "github.com/zhoujian/go-react-admin/server/internal/modules/iam/domain"
	metadomain "github.com/zhoujian/go-react-admin/server/internal/modules/meta/domain"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	syncdomain "github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/migrations"
)

func isolatedAuthzSchema(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("GRA_AUTHZ_TEST_DSN")
	if dsn == "" {
		t.Skip("set GRA_AUTHZ_TEST_DSN to run PostgreSQL authorization integration tests")
	}
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		t.Fatal("GRA_AUTHZ_TEST_DSN must be a PostgreSQL URL")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "authz_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	name := pgx.Identifier{schema}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		_ = conn.Close(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(ctx, "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Errorf("clean test schema: %v", err)
		}
		_ = conn.Close(ctx)
	})
	params := parsed.Query()
	params.Set("search_path", schema)
	parsed.RawQuery = params.Encode()
	return parsed.String()
}

func TestEnterpriseAuthorizationMigration(t *testing.T) {
	dsn := isolatedAuthzSchema(t)
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	goose.SetBaseFS(migrations.Files)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := goose.UpToContext(ctx, db, ".", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
INSERT INTO authz_permissions(code, name, type) VALUES ('org:user:read','Read','action'), ('menu:users','Users','menu');
INSERT INTO authz_roles(id,code,name,data_scope) VALUES
    ('reader','admin','Narrowed admin','ORG_AND_CHILDREN'), ('wild','wild','Legacy wildcard','ORG_ONLY');
INSERT INTO authz_role_permissions(role_id,permission_code) VALUES ('reader','org:user:read'), ('wild','*');
INSERT INTO meta_models(id, name, display_name, status) VALUES
    ('legacy-customer', 'legacy_customer', 'Customer', 'published'), ('legacy-draft', 'legacy_draft', 'Draft', 'draft');
INSERT INTO authz_role_permissions(role_id,permission_code) VALUES
    ('reader','dyn.legacy_customer:read'), ('reader','dyn.legacy_customer:write'), ('reader','dyn.legacy_draft:read');
INSERT INTO authz_role_bindings(id,subject_id,role_id,scope_org_id,include_children) VALUES ('legacy-binding','staff','reader','east',FALSE);
`); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatal(err)
	}
	var scope, source, boundOrg string
	if err := db.QueryRow(`SELECT scope_kind FROM authz_role_data_rules WHERE role_id='reader' AND action_code='org:user:read'`).Scan(&scope); err != nil || scope != "ORG_AND_CHILDREN" {
		t.Fatalf("reader scope %q: %v", scope, err)
	}
	if err := db.QueryRow(`SELECT source,scope_org_id FROM authz_role_bindings WHERE id='legacy-binding' AND include_children=false`).Scan(&source, &boundOrg); err != nil || source != "legacy_unknown" || boundOrg != "east" {
		t.Fatalf("binding %q %q: %v", source, boundOrg, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM authz_role_permissions WHERE role_id='reader' AND permission_code IN ('api:org.user.list','api:org.user.detail','api:org.user.stats','ui:dashboard:user_stats')`).Scan(&count); err != nil || count != 4 {
		t.Fatalf("read-related grants: %d %v", count, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM authz_role_permissions WHERE permission_code IN ('platform:overview:read', 'api:org.user.transfer', '*') OR (role_id='reader' AND permission_code='api:org.user.update')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("unintended grants: %d %v", count, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM authz_role_permissions WHERE role_id = 'reader' AND permission_code LIKE 'api:dyn.legacy_customer.legacy-customer.%' AND permission_code NOT LIKE '%.delete'`).Scan(&count); err != nil || count != 5 {
		t.Fatalf("legacy ledger grants: %d %v", count, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM authz_role_permissions WHERE permission_code LIKE 'api:dyn.legacy_draft.%' OR permission_code = 'api:dyn.legacy_customer.legacy-customer.delete'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("unintended ledger grants: %d %v", count, err)
	}
	if err := db.QueryRow(`SELECT scope_kind FROM authz_role_data_rules WHERE role_id='reader' AND action_code='dyn.legacy_customer:read'`).Scan(&scope); err != nil || scope != "ORG_AND_CHILDREN" {
		t.Fatalf("legacy ledger scope %q: %v", scope, err)
	}
	if err := goose.DownContext(ctx, db, "."); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM authz_role_bindings WHERE id='legacy-binding'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("binding after Down: %d %v", count, err)
	}
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatal(err)
	}
}

func TestEnterprisePersonnelAuthorization(t *testing.T) {
	dsn := isolatedAuthzSchema(t)
	t.Setenv("FDE_DATABASE_DSN", dsn)
	ctx := context.Background()
	configPath := filepath.Join(t.TempDir(), "authz.yaml")
	if err := os.WriteFile(configPath, []byte(`mode: standalone
server:
  mode: release
web:
  embed: false
auth:
  issuer: http://localhost:18024
  op_crypto_secret: '0123456789-test-authorization-v4'
`), 0600); err != nil {
		t.Fatal(err)
	}
	app, err := NewApp(ctx, configPath, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close(ctx) })
	const password = "Example-test-password-42"
	makeOrg := func(code, name string, parent *string) string {
		t.Helper()
		org, err := app.Orgs.Orgs.CreateOrg(ctx, orgapp.CreateOrgInput{TenantID: "default", Code: code, Name: name, ParentID: parent})
		if err != nil {
			t.Fatal(err)
		}
		return org.ID
	}
	root := makeOrg("ROOT", "总部", nil)
	east := makeOrg("EAST", "华东销售部", &root)
	shanghai := makeOrg("SH1", "上海一组", &east)
	north := makeOrg("NORTH", "华北销售部", &root)
	makeUser := func(username, name string, orgID *string) string {
		t.Helper()
		user, err := app.Orgs.Users.CreateUser(ctx, orgapp.CreateUserInput{TenantID: "default", Username: username, DisplayName: name, Password: password, PrimaryOrgID: orgID, Phone: "13800001234", Email: "person@example.test"})
		if err != nil {
			t.Fatal(err)
		}
		return user.ID
	}
	rootUser := makeUser("review_admin", "验收超管", &root)
	chen := makeUser("chen_jia", "陈佳", &east)
	a := makeUser("person_a", "甲", &east)
	b := makeUser("person_b", "乙", &shanghai)
	c := makeUser("person_c", "丙", &north)
	d := makeUser("person_d", "丁", nil)
	for user, role := range map[string]string{rootUser: domain.RoleSuperAdmin, chen: domain.RoleUser} {
		if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, user, role); err != nil {
			t.Fatal(err)
		}
	}

	call := func(token, method, path string, body any, expected int, dest any) string {
		t.Helper()
		var reqBody io.Reader
		if body != nil {
			encoded, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reqBody = bytes.NewReader(encoded)
		}
		req := httptest.NewRequest(method, "/api/v1"+path, reqBody)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		recorder := httptest.NewRecorder()
		app.Engine.ServeHTTP(recorder, req)
		if recorder.Code != expected {
			t.Fatalf("%s %s: got HTTP %d, want %d (%s)", method, path, recorder.Code, expected, recorder.Body.String())
		}
		if dest != nil {
			if err := json.Unmarshal(recorder.Body.Bytes(), &struct {
				Data any `json:"data"`
			}{Data: dest}); err != nil {
				t.Fatalf("decode %s: %v", path, err)
			}
		}
		return recorder.Header().Get("X-Request-ID")
	}
	login := func(name string) string {
		var result struct {
			Tokens struct {
				Access string `json:"access_token"`
			} `json:"tokens"`
		}
		call("", "POST", "/auth/login", map[string]string{"username": name, "password": password}, 200, &result)
		return result.Tokens.Access
	}
	admin := login("review_admin")
	operator := login("chen_jia")
	createRole := func(code string) string {
		var role domain.Role
		call(admin, "POST", "/roles", map[string]string{"code": code, "name": code, "data_scope": "SELF"}, 201, &role)
		return role.ID
	}
	maint := createRole("east_maintenance")
	hr := createRole("hr_readonly")
	var current domain.RolePolicy
	call(admin, "GET", "/roles/"+maint+"/policy", nil, 200, &current)
	rule := func(action string, scope domain.DataScope) domain.DataRule {
		return domain.DataRule{ResourceType: "org.user", Action: "org:user:" + action, Scope: scope}
	}
	maintPolicy := map[string]any{
		"expected_version": current.Version,
		"permission_codes": []string{"menu:users", "org:org:read", "org:user:read", "api:org.user.list", "org:user:update", "api:org.user.update", "ui:users:edit_button", "org:user:stats", "api:org.user.stats", "ui:dashboard:user_stats", "org:user:change_status", "api:org.user.batch_status", "org:user:transfer", "api:org.user.transfer", authzapp.BindingRead, "api:" + authzapp.BindingListEndpoint},
		"data_rules":       []domain.DataRule{rule("read", domain.ScopeOrgAndChildren), rule("update", domain.ScopeOrgOnly), rule("stats", domain.ScopeOrgAndChildren), rule("change_status", domain.ScopeOrgOnly), rule("transfer", domain.ScopeOrgAndChildren), {ResourceType: "authz.binding", Action: authzapp.BindingRead, Scope: domain.ScopeOrgAndChildren}},
		"field_rules":      []domain.FieldRule{{Key: "org.user.phone", ReadMode: domain.FieldPlain, WriteActions: []string{"org:user:update"}}},
	}
	requestID := call(admin, "PUT", "/roles/"+maint+"/policy", maintPolicy, 200, &current)
	call(admin, "PUT", "/roles/"+maint+"/policy", maintPolicy, 409, nil)
	var changes int
	if err := app.DB.Pool.QueryRow(ctx, `SELECT count(*) FROM sys_audit_logs WHERE request_id = $1 AND action = 'authz.role_policy.updated' AND resource_id = $2 AND (detail->>'authorization_revision')::int > 1`, requestID, maint).Scan(&changes); err != nil || requestID == "" || changes != 1 {
		t.Fatalf("transactional audit count %d: %v", changes, err)
	}
	grant := func(role string, extras map[string]any) domain.RoleBinding {
		t.Helper()
		body := map[string]any{"role_id": role, "subject_kind": "user", "subject_id": chen}
		for key, value := range extras {
			body[key] = value
		}
		var binding domain.RoleBinding
		call(admin, "POST", "/role-bindings", body, 201, &binding)
		return binding
	}
	grant(maint, map[string]any{"scope_org_id": east, "include_children": true})
	for _, target := range []struct{ subject, org string }{{b, shanghai}, {c, north}} {
		call(admin, "POST", "/role-bindings", map[string]any{
			"role_id": hr, "subject_id": target.subject, "scope_org_id": target.org,
		}, 201, nil)
	}
	var visibleGrants struct {
		Total int `json:"total"`
		Items []struct {
			SubjectID string `json:"subject_id"`
			OrgCode   string `json:"scope_org_code"`
		} `json:"items"`
	}
	call(operator, "GET", "/role-bindings?page=2&page_size=1", nil, 200, &visibleGrants)
	if visibleGrants.Total != 2 || len(visibleGrants.Items) != 1 {
		t.Fatalf("binding count must use the scope before pagination: %+v", visibleGrants)
	}
	call(operator, "GET", "/role-bindings?page_size=1&status=active&role_id="+hr, nil, 200, &visibleGrants)
	if visibleGrants.Total != 1 || len(visibleGrants.Items) != 1 || visibleGrants.Items[0].SubjectID != b || visibleGrants.Items[0].OrgCode != "SH1" {
		t.Fatalf("unexpected filtered grants: %+v", visibleGrants)
	}
	type projected struct {
		ID    string  `json:"id"`
		Email *string `json:"email"`
		Phone *string `json:"phone"`
		Caps  struct {
			Update bool `json:"update"`
		} `json:"capabilities"`
	}
	list := func(ids ...string) map[string]projected {
		t.Helper()
		var page struct {
			Total int         `json:"total"`
			Items []projected `json:"items"`
		}
		call(operator, "GET", "/users?page_size=20", nil, 200, &page)
		got := make(map[string]projected, len(page.Items))
		for _, row := range page.Items {
			got[row.ID] = row
		}
		if page.Total != len(ids) || len(got) != len(ids) {
			t.Fatalf("expected %d rows, got %d/%d", len(ids), len(got), page.Total)
		}
		for _, id := range ids {
			if _, ok := got[id]; !ok {
				t.Fatalf("missing row %s", id)
			}
		}
		return got
	}
	rows := list(chen, a, b)
	if !rows[a].Caps.Update || rows[b].Caps.Update || rows[a].Phone == nil || *rows[a].Phone != "13800001234" || rows[a].Email != nil {
		t.Fatalf("unexpected regional field or write permissions: %+v %+v", rows[a], rows[b])
	}
	call(operator, "GET", "/users/"+a, nil, 403, nil) // list grant is independent
	call(operator, "PUT", "/users/"+a, map[string]string{"email": "updated@example.test"}, 403, nil)
	call(operator, "PUT", "/users/"+a, map[string]string{"phone": "13800005678"}, 200, nil)
	call(operator, "PUT", "/users/"+b, map[string]string{"title": "outside"}, 404, nil)
	call(operator, "POST", "/users/"+a+"/transfer", map[string]string{"primary_org_id": north}, 403, nil)
	call(operator, "POST", "/users/batch-status", map[string]any{"ids": []string{a, c}, "status": "disabled"}, 404, nil)
	var status string
	if err := app.DB.Pool.QueryRow(ctx, `SELECT status FROM sys_users WHERE id=$1`, a).Scan(&status); err != nil || status != "active" {
		t.Fatalf("batch status was not atomic: %s %v", status, err)
	}
	var stats struct {
		Total int `json:"users_total"`
	}
	call(operator, "GET", "/stats/users", nil, 200, &stats)
	if stats.Total != 3 {
		t.Fatalf("regional stats: %d", stats.Total)
	}
	call(operator, "GET", "/stats/overview", nil, 403, nil)
	call(operator, "POST", "/role-bindings", map[string]string{"role_id": hr, "subject_id": chen}, 403, nil)
	call(operator, "PUT", "/users/"+a+"/roles", map[string]any{"role_codes": []string{"super_admin"}}, 409, nil)
	call(admin, "GET", "/roles/"+hr+"/policy", nil, 200, &current)
	call(admin, "PUT", "/roles/"+hr+"/policy", map[string]any{
		"expected_version": current.Version,
		"permission_codes": []string{"org:user:read", "api:org.user.list", "api:org.user.detail"},
		"data_rules":       []domain.DataRule{rule("read", domain.ScopeAll)},
		"field_rules":      []domain.FieldRule{{Key: "org.user.phone", ReadMode: domain.FieldMasked}},
	}, 200, nil)
	hold := grant(hr, nil)
	rows = list(rootUser, chen, a, b, c, d)
	if rows[c].Phone == nil || *rows[c].Phone != "138****1234" || rows[c].Caps.Update || rows[d].Caps.Update || rows[a].Phone == nil || *rows[a].Phone != "13800005678" {
		t.Fatalf("unexpected projected access after company-wide read")
	}
	call(operator, "GET", "/users/"+c, nil, 200, nil)
	call(operator, "PUT", "/users/"+c, map[string]string{"phone": "13800009999"}, 404, nil)
	var preview authzapp.PreviewResult
	call(admin, "POST", "/authz/simulate", authzapp.PreviewInput{SubjectID: chen, EndpointKey: "org.user.list", ResourceID: c}, 200, &preview)
	if !preview.Admitted || preview.RecordAllowed == nil || !*preview.RecordAllowed || preview.Fields["org.user.phone"].ReadMode != domain.FieldMasked || !slices.Equal(preview.BindingIDs, []string{hold.ID}) {
		t.Fatalf("preview disagrees with list projection: %+v", preview)
	}

	var menu authzapp.MenuConfig
	call(admin, "GET", "/authz/menus", nil, 200, &menu)
	usersMenu := slices.IndexFunc(menu.Nodes, func(node authzapp.MenuConfigNode) bool { return node.Code == "menu:users" })
	if usersMenu < 0 || menu.Nodes[usersMenu].TitleKey != "nav.users" || menu.Nodes[usersMenu].RequiredPermission != "api:org.user.list" {
		t.Fatal("personnel menu is missing its bilingual title key or page requirement")
	}
	menu.Nodes[usersMenu].Enabled = false
	menu.Nodes[usersMenu].Titles = map[string]string{"zh-CN": " ", "en-US": "  User directory  "}
	menuBody := map[string]any{"expected_revision": menu.Revision, "nodes": menu.Nodes}
	var published authzapp.MenuConfig
	call(admin, "PUT", "/authz/menus", menuBody, 200, &published)
	usersMenu = slices.IndexFunc(published.Nodes, func(node authzapp.MenuConfigNode) bool { return node.Code == "menu:users" })
	if usersMenu < 0 || len(published.Nodes[usersMenu].Titles) != 1 || published.Nodes[usersMenu].Titles["en-US"] != "User directory" {
		t.Fatal("menu title overrides were not normalized on publish")
	}
	call(admin, "PUT", "/authz/menus", menuBody, 409, nil)
	var caps authzapp.SubjectCapabilities
	call(operator, "GET", "/me/permissions", nil, 200, &caps)
	encoded, _ := json.Marshal(caps.Menus)
	if bytes.Contains(encoded, []byte(`"route_key":"users"`)) || !slices.Contains(caps.PageAccess, "users") {
		t.Fatal("menu publish modified route authorization or left a hidden link")
	}
	list(rootUser, chen, a, b, c, d)

	call(admin, "DELETE", "/role-bindings/"+hold.ID, nil, 204, nil)
	list(chen, a, b)
	expires := time.Now().Add(1500 * time.Millisecond)
	grant(hr, map[string]any{"expires_at": expires})
	list(rootUser, chen, a, b, c, d)
	call(operator, "GET", "/me/permissions", nil, 200, &caps)
	if caps.ValidUntil == nil || !caps.ValidUntil.Equal(expires.Truncate(time.Microsecond)) {
		t.Fatalf("expected expiry %s, got %v", expires, caps.ValidUntil)
	}
	time.Sleep(time.Until(expires) + 20*time.Millisecond)
	list(chen, a, b)
	call(admin, "PUT", "/orgs/"+shanghai, map[string]string{"status": "disabled"}, 200, nil)
	list(chen, a)
	var super []domain.BindingWithRole
	call(admin, "GET", "/role-bindings?subject_id="+rootUser, nil, 200, &super)
	call(admin, "DELETE", "/role-bindings/"+super[0].Binding.ID, nil, 409, nil)
	call(admin, "POST", "/users", map[string]any{"username": "new_operator", "password": password, "primary_org_id": east, "role_codes": []string{"super_admin"}}, 400, nil)
	var created struct {
		ID string `json:"id"`
	}
	call(admin, "POST", "/users", map[string]any{"username": "new_operator", "password": password, "primary_org_id": east}, 201, &created)
	var base []domain.BindingWithRole
	call(admin, "GET", "/role-bindings?subject_id="+created.ID, nil, 200, &base)
	if len(base) != 1 || base[0].Role.Code != domain.RoleUser || base[0].Binding.Source != "account_creation" {
		t.Fatalf("unexpected default assignments: %+v", base)
	}

	t.Run("model endpoints", func(t *testing.T) {
		model := metadomain.ModelDef{Name: "acl_model", DisplayName: "Policy test model", Status: "published",
			Fields: []metadomain.FieldDef{{Name: "title", Type: metadomain.FieldString}}}
		var saved metadomain.ModelDef
		call(admin, "POST", "/meta/models", model, 200, &saved)
		if saved.Status != "draft" {
			t.Fatalf("new definitions must go through publication, got %s", saved.Status)
		}
		call(admin, "POST", "/meta/models", model, 409, nil)
		call(admin, "PUT", "/meta/models/customer", model, 422, nil)
		call(admin, "PUT", "/meta/models/acl_model", model, 200, &saved)
		if saved.Version != 2 || saved.Status != "draft" {
			t.Fatalf("unexpected metadata after edit: version=%d status=%s", saved.Version, saved.Status)
		}
		call(admin, "POST", "/meta/models/acl_model/publish", nil, 200, &saved)
		if saved.Status != "published" {
			t.Fatalf("unexpected publication status %s", saved.Status)
		}
	})

	t.Run("sample and SSO directory", func(t *testing.T) {
		ctx := context.Background()
		mux := http.NewServeMux()
		directory := syncdomain.SyncSnapshot{Users: []syncdomain.SyncUser{
			{ExternalID: "employee-a", Username: "directory_employee", DisplayName: "Directory employee"},
			{ExternalID: "employee-b", Username: "directory_peer", DisplayName: "Directory peer"},
		}}
		mux.HandleFunc("/directory", func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(directory)
		})
		mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": r.FormValue("code"), "token_type": "Bearer"})
		})
		mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
			name, id := "directory_employee", "employee-a"
			if r.URL.Query().Get("access_token") == "invite" {
				name, id = "opt_in_employee", "employee-not-synced"
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"sub": id, "preferred_username": name, "name": name})
		})
		upstream := httptest.NewServer(mux)
		t.Cleanup(upstream.Close)
		cfg := syncdomain.SyncConfig{TenantID: "default", Name: "Enterprise directory", Enabled: true,
			HTTPConfig: syncdomain.HTTPConfig{Endpoint: upstream.URL + "/directory", PreviewLimit: 2, PageSize: 1}}
		if err := app.OrgSync.Service.SaveConfig(ctx, &cfg); err != nil {
			t.Fatal(err)
		}
		var sample syncdomain.Preview
		call(admin, "POST", "/orgsync/configs/"+cfg.ID+"/preview", nil, 200, &sample)
		if sample.Limit != 1 || len(sample.Users) != 1 || sample.Users[0].Code != "employee-a" {
			t.Fatalf("preview must obey configured page size: %+v", sample)
		}
		runs, err := app.OrgSync.Service.ListRuns(ctx, "default", cfg.ID, 5)
		if err != nil || len(runs) != 0 {
			t.Fatalf("sampling must not start a sync run: %d %v", len(runs), err)
		}
		connector := iamdomain.SSOConnector{TenantID: "default", Code: "directory-login", Name: "Directory login", Type: "oauth2", Enabled: true,
			SyncConfigID: cfg.ID, Config: map[string]any{"client_id": "test-client", "auth_url": upstream.URL + "/authorize",
				"token_url": upstream.URL + "/token", "userinfo_url": upstream.URL + "/userinfo",
				"userinfo_token_in": "query", "claim_username": "preferred_username"}}
		if err := app.IAM.Service.SaveSSOConnector(ctx, &connector); err != nil {
			t.Fatal(err)
		}
		loginThroughDirectory := func(authCode string, allowed bool) string {
			t.Helper()
			const callback = "http://localhost:18024/callback"
			start, err := app.IAM.Service.StartSSOLogin(ctx, "default", connector.Code, callback)
			if err != nil {
				t.Fatal(err)
			}
			location, err := url.Parse(start)
			if err != nil {
				t.Fatal(err)
			}
			pair, user, err := app.IAM.Service.CompleteSSOCallback(ctx, "default", connector.Code, location.Query().Get("state"), authCode, callback)
			if allowed {
				if err != nil || pair == nil || user == nil {
					t.Fatalf("expected directory login: %v", err)
				}
				return user.ID
			}
			if pair != nil || user != nil || err == nil || apperr.From(err).Code != apperr.CodeForbidden {
				t.Fatalf("expected strict directory rejection, got %v", err)
			}
			return ""
		}
		loginThroughDirectory("known", false)
		call(admin, "POST", "/orgsync/configs/"+cfg.ID+"/run", nil, 200, nil)
		accountID := loginThroughDirectory("known", true)
		if loginThroughDirectory("known", true) != accountID {
			t.Fatal("repeat login did not keep the same account binding")
		}
		// A legacy sync row must regain its directory provenance even if it already has a login binding.
		unassignedDirectory := ""
		if _, err := app.Orgs.Users.UpdateUser(ctx, orgapp.UpdateUserInput{
			TenantID: "default", ID: accountID, SyncConfigID: &unassignedDirectory,
		}); err != nil {
			t.Fatal(err)
		}
		loginThroughDirectory("known", false)
		call(admin, "POST", "/orgsync/configs/"+cfg.ID+"/run", nil, 200, nil)
		if loginThroughDirectory("known", true) != accountID {
			t.Fatal("resync did not restore login to the original account")
		}

		otherDirectory := syncdomain.SyncConfig{TenantID: "default", Name: "Other directory", SourceType: "file", Enabled: true}
		if err := app.OrgSync.Service.SaveConfig(ctx, &otherDirectory); err != nil {
			t.Fatal(err)
		}
		connector.SyncConfigID = otherDirectory.ID
		if err := app.IAM.Service.SaveSSOConnector(ctx, &connector); err != nil {
			t.Fatal(err)
		}
		loginThroughDirectory("known", false)
		loginThroughDirectory("invite", false)
		connector.SyncConfigID = cfg.ID
		connector.AutoCreateUser = true
		if err := app.IAM.Service.SaveSSOConnector(ctx, &connector); err != nil {
			t.Fatal(err)
		}
		createdID := loginThroughDirectory("invite", true)
		if createdID == accountID || loginThroughDirectory("invite", true) != createdID {
			t.Fatal("self-registration did not preserve its own account binding")
		}
	})

	t.Run("access credential examples", func(t *testing.T) {
		roleID := createRole("integration_org_reader")
		var policy domain.RolePolicy
		call(admin, "GET", "/roles/"+roleID+"/policy", nil, 200, &policy)
		call(admin, "PUT", "/roles/"+roleID+"/policy", map[string]any{
			"expected_version": policy.Version,
			"permission_codes": []string{"org:org:read", "api:org.organization.list"},
		}, 200, nil)

		request := func(path, header, value string, expected int) *httptest.ResponseRecorder {
			t.Helper()
			req := httptest.NewRequest("GET", "/api/v1"+path, nil)
			req.Header.Set(header, value)
			rec := httptest.NewRecorder()
			app.Engine.ServeHTTP(rec, req)
			if rec.Code != expected {
				t.Fatalf("GET %s with %s returned %d, expected %d", path, header, rec.Code, expected)
			}
			return rec
		}
		assertCredential := func(kind, header, value string) {
			t.Helper()
			rec := request("/me", header, value, 200)
			var response struct {
				Data struct{ Principal principal.Principal }
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || string(response.Data.Principal.Kind) != kind {
				t.Fatalf("expected principal kind %q, got %q (%v)", kind, response.Data.Principal.Kind, err)
			}
			request("/orgs", header, value, 200)
			request("/users", header, value, 403)
		}
		for _, kind := range []string{"api_key", "service"} {
			var issued struct {
				APIKey iamdomain.APIKey `json:"api_key"`
				Secret string           `json:"secret"`
			}
			call(admin, "POST", "/api-keys", map[string]any{
				"name": kind, "kind": kind, "scopes": []string{"org:org:read"}, "role_codes": []string{"integration_org_reader"},
			}, 201, &issued)
			assertCredential(kind, "X-API-Key", issued.Secret)
			call(admin, "DELETE", "/api-keys/"+issued.APIKey.ID, nil, 204, nil)
			request("/me", "X-API-Key", issued.Secret, 401)
		}
		for _, kind := range []string{"agent", "scoped_token"} {
			var issued struct {
				Tokens struct {
					Access string `json:"access_token"`
				} `json:"tokens"`
			}
			call(admin, "POST", "/auth/token-exchange", map[string]any{
				"target_kind": kind, "subject_id": "integration-" + kind,
				"scopes": []string{"org:org:read"}, "allowed_resources": []string{"org.organization:*"}, "ttl_seconds": 300,
			}, 200, &issued)
			assertCredential(kind, "Authorization", "Bearer "+issued.Tokens.Access)
		}
	})
}
