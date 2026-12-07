package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authz "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	meta "github.com/zhoujian/go-react-admin/server/internal/modules/meta/domain"
	org "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

func TestEnterpriseDynamicLedgerAuthorization(t *testing.T) {
	t.Setenv("FDE_DATABASE_DSN", isolatedAuthzSchema(t))
	ctx := context.Background()
	configPath := filepath.Join(t.TempDir(), "ledger.yaml")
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
	call := func(token, method, path string, body any, want int, out any) {
		t.Helper()
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(encoded))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		app.Engine.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: HTTP %d want %d: %s", method, path, res.Code, want, res.Body)
		}
		if out != nil {
			if err := json.Unmarshal(res.Body.Bytes(), &struct {
				Data any `json:"data"`
			}{Data: out}); err != nil {
				t.Fatalf("decode %s: %v", path, err)
			}
		}
	}
	newOrg := func(code string) string {
		t.Helper()
		unit, err := app.Orgs.Orgs.CreateOrg(ctx, org.CreateOrgInput{TenantID: "default", Code: code, Name: code})
		if err != nil {
			t.Fatal(err)
		}
		return unit.ID
	}
	east, west := newOrg("EAST"), newOrg("WEST")
	newUser := func(name string, role string) (principal.Principal, string) {
		t.Helper()
		const password = "Ledger-test-password-42"
		user, err := app.Orgs.Users.CreateUser(ctx, org.CreateUserInput{TenantID: "default", Username: name, DisplayName: name, Password: password, PrimaryOrgID: &east})
		if err != nil {
			t.Fatal(err)
		}
		p := principal.Principal{Kind: principal.KindUser, ID: user.ID, TenantID: "default"}
		if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", p.Kind, p.ID, role); err != nil {
			t.Fatal(err)
		}
		var loggedIn struct {
			Tokens struct {
				Access string `json:"access_token"`
			} `json:"tokens"`
		}
		call("", "POST", "/auth/login", map[string]string{"username": name, "password": password}, 200, &loggedIn)
		return p, loggedIn.Tokens.Access
	}
	admin, adminToken := newUser("ledger_admin", authz.RoleSuperAdmin)
	operator, operatorToken := newUser("ledger_operator", authz.RoleUser)
	const model = "test_customer"
	const resource = "dyn." + model
	const endpoint = "/dyn/" + model
	var def meta.ModelDef
	call(adminToken, "POST", "/meta/models", meta.ModelDef{
		Name: model, DisplayName: "Test Customer", StorageStrategy: meta.StorageJSONB,
		Fields: []meta.FieldDef{{Name: "title", Label: "Title", Type: meta.FieldString, Required: true}},
	}, 200, &def)
	api := func(op string) string { return "api:" + resource + "." + def.ID + "." + op }
	if _, ok := app.Authz.Service.Registry().Endpoint(api("list")[4:]); ok {
		t.Fatal("draft model already registered endpoints")
	}
	call(adminToken, "POST", "/meta/models/"+model+"/publish", nil, 200, &def)
	def.DisplayName = "Customer Records"
	call(adminToken, "PUT", "/meta/models/"+model, def, 200, &def)

	record := func(title, orgID string) any {
		return map[string]any{"org_id": orgID, "data": map[string]string{"title": title}}
	}
	var first, second, outside meta.Record
	call(adminToken, "POST", endpoint, record("customer A", east), 201, &first)
	call(adminToken, "POST", endpoint, record("customer B", east), 201, &second)
	call(adminToken, "POST", endpoint, record("customer C", west), 201, &outside)

	newRole := func(code string) *authz.Role {
		t.Helper()
		role, err := app.Authz.Service.CreateRole(ctx, authzapp.CreateRoleInput{TenantID: "default", Code: code, Name: code})
		if err != nil {
			t.Fatal(err)
		}
		if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", operator.Kind, operator.ID, role.Code); err != nil {
			t.Fatal(err)
		}
		return role
	}
	setPolicy := func(role *authz.Role, codes []string, rules ...authz.DataRule) {
		t.Helper()
		current, err := app.Authz.Service.GetRolePolicy(ctx, "default", role.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := app.Authz.Service.SaveRolePolicy(ctx, admin, role.ID, current.Version, authz.RolePolicy{Permissions: codes, DataRules: rules}); err != nil {
			t.Fatal(err)
		}
	}
	read := authz.DataRule{ResourceType: resource, Action: resource + ":read", Scope: authz.ScopeOrgOnly}
	write := authz.DataRule{ResourceType: resource, Action: resource + ":write", Scope: authz.ScopeOrgOnly}
	role := newRole("ledger_reader")
	broader := read
	broader.Scope = authz.ScopeAll
	setPolicy(newRole("without_list_api"), []string{read.Action}, broader)
	base := []string{"menu:dyn_data", read.Action, api("list")}
	setPolicy(role, base, read)
	var models []meta.ModelDef
	call(operatorToken, "GET", "/dyn/_models", nil, 200, &models)
	if len(models) != 1 || models[0].Name != model || models[0].RecordCount != 0 {
		t.Fatalf("unexpected ledger models: %+v", models)
	}
	var list struct {
		Items []meta.Record `json:"items"`
		Total int           `json:"total"`
	}
	call(operatorToken, "GET", endpoint+"?page_size=1", nil, 200, &list)
	if list.Total != 2 || len(list.Items) != 1 || list.Items[0].ID == outside.ID {
		t.Fatalf("incorrectly scoped pagination: %+v", list)
	}
	call(operatorToken, "GET", "/meta/models", nil, 403, nil)
	call(operatorToken, "GET", "/dyn/project_delivery", nil, 403, nil)
	call(operatorToken, "GET", endpoint+"/"+first.ID, nil, 403, nil)
	call(operatorToken, "GET", endpoint+"/schema", nil, 403, nil)

	setPolicy(role, append(base, api("detail"), api("schema"), write.Action, api("create")), read, write)
	call(operatorToken, "GET", endpoint+"/schema", nil, 200, nil)
	call(operatorToken, "GET", endpoint+"/"+first.ID, nil, 200, nil)
	call(operatorToken, "GET", endpoint+"/"+outside.ID, nil, 404, nil)
	call(operatorToken, "POST", endpoint, record("outside", west), 403, nil)
	var created meta.Record
	call(operatorToken, "POST", endpoint, record("operator record", east), 201, &created)
	call(operatorToken, "PUT", endpoint+"/"+created.ID, record("edit", east), 403, nil)

	read.Scope = authz.ScopeSelf
	setPolicy(role, append(base, write.Action, api("update")), read, write)
	call(operatorToken, "GET", endpoint, nil, 200, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != created.ID {
		t.Fatalf("SELF must filter by owner: %+v", list)
	}
	call(operatorToken, "POST", endpoint, record("another", east), 403, nil)
	call(operatorToken, "PUT", endpoint+"/"+created.ID, record("moved", west), 403, nil)
	call(operatorToken, "PUT", endpoint+"/"+created.ID, record("edited", east), 200, nil)
	call(operatorToken, "DELETE", endpoint+"/"+created.ID, nil, 403, nil)
}
