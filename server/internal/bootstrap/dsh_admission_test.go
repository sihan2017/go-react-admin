package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	iamapp "github.com/zhoujian/go-react-admin/server/internal/modules/iam/application"
	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
	orgdomain "github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

func admissionRequest(t *testing.T, app *App, application string, access *http.Cookie, bearer string, origin string, mutations ...func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "https://gra.test/internal/dsh/v1/admission?application="+application, nil)
	req.Header.Set("X-Forwarded-Host", "gra.test")
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Method", http.MethodGet)
	if origin != "" {
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Forwarded-Method", http.MethodPost)
	}
	if access != nil {
		req.AddCookie(access)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for _, mutate := range mutations {
		mutate(req)
	}
	resp := httptest.NewRecorder()
	app.Engine.ServeHTTP(resp, req)
	return resp
}

func TestDSHAdmissionAndReliableSessionRevocation(t *testing.T) {
	dsn := isolatedAuthzSchema(t)
	t.Setenv("FDE_DATABASE_DSN", dsn)
	var sinkStatus atomic.Int32
	sinkStatus.Store(http.StatusInternalServerError)
	received := make(chan map[string]any, 4)
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer integration-test-credential" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var event map[string]any
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- event
		w.WriteHeader(int(sinkStatus.Load()))
	}))
	defer sink.Close()
	configPath := filepath.Join(t.TempDir(), "dsh-admission.yaml")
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
  revocation_url: '`+sink.URL+`'
  service_credential: 'integration-test-credential'
`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := NewApp(context.Background(), configPath, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close(context.Background()) })
	ctx := context.Background()
	const password = "DSH-admission-test-password-42"
	user, err := app.Orgs.Users.CreateUser(ctx, orgapp.CreateUserInput{
		TenantID: "default", Username: "dsh_user", DisplayName: "DSH User", Password: password,
	})
	if err != nil {
		t.Fatal(err)
	}
	login := cookieRequest(t, app, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": user.Username, "password": password, "client_id": "admin-web",
	})
	access := namedCookie(t, login.Result().Cookies(), "__Host-gra_admin_access")
	if got := admissionRequest(t, app, "dsh", access, "", "").Code; got != http.StatusForbidden {
		t.Fatalf("ungranted DSH application returned %d", got)
	}
	if _, err := app.Authz.Service.CreateRole(ctx, authzapp.CreateRoleInput{
		TenantID: "default", Code: "dsh_only", Name: "DSH only", DataScope: domain.ScopeSelf,
		Permissions: []string{"app:dsh:access", "menu:dsh"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, user.ID, "dsh_only"); err != nil {
		t.Fatal(err)
	}
	if got := admissionRequest(t, app, "dsh", access, "", "").Code; got != http.StatusOK {
		t.Fatalf("granted DSH application returned %d", got)
	}
	if got := admissionRequest(t, app, "session", access, "", "").Code; got != http.StatusOK {
		t.Fatalf("DSH-only user entered shared session admission: %d", got)
	}
	for _, host := range []string{"evil.example", "gra.test:443"} {
		if got := admissionRequest(t, app, "dsh", access, "", "", func(req *http.Request) { req.Host = host }).Code; got != http.StatusForbidden {
			t.Fatalf("admission accepted untrusted original Host %q: %d", host, got)
		}
	}
	navigation := func(req *http.Request) {
		req.Header.Set("Accept", "text/html")
		req.Header.Set("Sec-Fetch-Mode", "navigate")
		req.Header.Set("X-Forwarded-Uri", "/workspaces/alpha?tab=activity")
	}
	unauthenticated := admissionRequest(t, app, "dsh", nil, "", "", navigation)
	if unauthenticated.Code != http.StatusFound || unauthenticated.Header().Get("Location") != "/admin/sign-in?return_to=%2Fworkspaces%2Falpha%3Ftab%3Dactivity" {
		t.Fatalf("DSH navigation returned %d Location %q", unauthenticated.Code, unauthenticated.Header().Get("Location"))
	}
	if unauthenticated.Header().Get("Cache-Control") != "no-store" || unauthenticated.Body.Len() != 0 {
		t.Fatalf("DSH login redirect exposed a response body or cache policy: %#v", unauthenticated.Header())
	}
	rootNavigation := func(req *http.Request) {
		req.Header.Set("Accept", "text/html")
		req.Header.Set("Sec-Fetch-Mode", "navigate")
		req.Header.Set("X-Forwarded-Uri", "/")
	}
	unauthenticatedRoot := admissionRequest(t, app, "dsh", nil, "", "", rootNavigation)
	if unauthenticatedRoot.Code != http.StatusFound || unauthenticatedRoot.Header().Get("Location") != "/admin/sign-in?return_to=%2F" {
		t.Fatalf("DSH root navigation returned %d Location %q", unauthenticatedRoot.Code, unauthenticatedRoot.Header().Get("Location"))
	}
	for _, target := range []string{"https://evil.example/session/abc", "/session/../admin"} {
		if got := admissionRequest(t, app, "dsh", nil, "", "", func(req *http.Request) {
			req.Header.Set("Accept", "text/html")
			req.Header.Set("Sec-Fetch-Mode", "navigate")
			req.Header.Set("X-Forwarded-Uri", target)
		}); got.Code != http.StatusUnauthorized || got.Header().Get("Location") != "" {
			t.Fatalf("unsafe return target %q returned %d Location %q", target, got.Code, got.Header().Get("Location"))
		}
	}
	if got := admissionRequest(t, app, "dsh", nil, "", "", func(req *http.Request) {
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-Forwarded-Uri", "/api/session/follow")
	}); got.Code != http.StatusUnauthorized || got.Header().Get("Location") != "" {
		t.Fatalf("JSON admission returned %d Location %q", got.Code, got.Header().Get("Location"))
	}
	if got := admissionRequest(t, app, "admin", access, "", "").Code; got != http.StatusForbidden {
		t.Fatalf("DSH-only user entered admin application: %d", got)
	}
	if got := admissionRequest(t, app, "dsh", access, "", "https://evil.example").Code; got != http.StatusForbidden {
		t.Fatalf("cross-origin cookie write returned %d", got)
	}
	machine, _, err := app.IAM.Service.TokenExchange(ctx, principal.Principal{
		Kind: principal.KindUser, ID: user.ID, TenantID: "default", ClientID: "admin-web",
	}, iamapp.TokenExchangeInput{TargetKind: principal.KindAgent, SubjectID: "admission-machine"})
	if err != nil {
		t.Fatal(err)
	}
	if got := admissionRequest(t, app, "dsh", nil, machine.AccessToken, "").Code; got != http.StatusUnauthorized {
		t.Fatalf("machine credential entered interactive admission: %d", got)
	}

	verified, err := app.IAM.Service.Verifier().VerifyToken(ctx, access.Value)
	if err != nil {
		t.Fatal(err)
	}
	logout := cookieRequest(t, app, http.MethodPost, "/logout", nil, access)
	if logout.Code != http.StatusOK {
		t.Fatalf("logout returned %d: %s", logout.Code, logout.Body.String())
	}
	// Repeating the service operation reuses the deterministic revocation event and unique River job.
	time.Sleep(2 * time.Millisecond)
	if err := app.IAM.Service.Logout(ctx, verified.TokenID, verified.SessionID, ""); err != nil {
		t.Fatal(err)
	}
	if got := admissionRequest(t, app, "dsh", access, "", "").Code; got != http.StatusUnauthorized {
		t.Fatalf("revoked session returned admission %d", got)
	}
	var jobs int
	if err := app.DB.Pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE args->'payload'->>'event_id' LIKE 'session.revoked:%'`).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if jobs != 1 {
		t.Fatalf("revocation created %d River jobs, want exactly one", jobs)
	}
	var pending int
	if err := app.DB.Pool.QueryRow(ctx, `SELECT count(*) FROM dsh_revocation_events WHERE delivery_state = 'pending'`).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 1 {
		t.Fatalf("failed HTTP delivery left %d pending events", pending)
	}
	sinkStatus.Store(http.StatusNoContent)
	if err := app.DSH.Service.DeliverPending(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-received:
		if event["type"] != "session.revoked" || event["user_id"] != user.ID || event["login_session_id"] == "" {
			t.Fatalf("unexpected revocation event: %#v", event)
		}
		if strings.Contains(string(mustJSON(t, event)), "access_token") {
			t.Fatal("revocation event carried an access token")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("revocation delivery was not received")
	}

	if _, err := app.Orgs.Users.BatchUpdateStatus(ctx, "default", []string{user.ID}, orgdomain.StatusDisabled, ""); err != nil {
		t.Fatal(err)
	}
	if got := admissionRequest(t, app, "dsh", access, "", "").Code; got != http.StatusUnauthorized {
		t.Fatalf("disabled user returned admission %d", got)
	}
}

func TestDSHAuthorizationRevisionTargetsAffectedUsers(t *testing.T) {
	dsn := isolatedAuthzSchema(t)
	t.Setenv("FDE_DATABASE_DSN", dsn)
	configPath := filepath.Join(t.TempDir(), "dsh-authorization.yaml")
	if err := os.WriteFile(configPath, []byte(`mode: standalone
server:
  mode: release
web:
  embed: false
auth:
  issuer: https://gra.test
  public_origin: https://gra.test
  op_crypto_secret: '0123456789abcdef0123456789abcdef'
`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := NewApp(context.Background(), configPath, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close(context.Background()) })
	ctx := context.Background()
	const password = "DSH-authorization-test-password-42"
	createUser := func(username string) *orgdomain.User {
		t.Helper()
		user, err := app.Orgs.Users.CreateUser(ctx, orgapp.CreateUserInput{
			TenantID: "default", Username: username, DisplayName: username, Password: password,
		})
		if err != nil {
			t.Fatal(err)
		}
		return user
	}
	root := createUser("dsh_revision_root")
	member := createUser("dsh_revision_member")
	createUser("dsh_revision_outsider")
	if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, root.ID, domain.RoleSuperAdmin); err != nil {
		t.Fatal(err)
	}
	role, err := app.Authz.Service.CreateRole(ctx, authzapp.CreateRoleInput{
		TenantID: "default", Code: "dsh_revision", Name: "DSH revision", DataScope: domain.ScopeSelf,
		Permissions: []string{"app:dsh:access"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Authz.Service.EnsureSubjectHasRoleCode(ctx, "default", principal.KindUser, member.ID, role.Code); err != nil {
		t.Fatal(err)
	}
	actor := principal.Principal{Kind: principal.KindUser, ID: root.ID, TenantID: "default"}
	if err := app.Authz.Service.ManageRole(ctx, actor, "authz.role.updated", role.ID, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var userID string
	var revision int64
	if err := app.DB.Pool.QueryRow(ctx, `SELECT payload->>'user_id', (payload->>'policy_revision')::bigint FROM dsh_revocation_events WHERE event_type = 'authorization.changed'`).Scan(&userID, &revision); err != nil {
		t.Fatal(err)
	}
	if userID != member.ID || revision < 2 {
		t.Fatalf("role change targeted user %q at revision %d", userID, revision)
	}

	menu, err := app.Authz.Service.MenuConfiguration(ctx, "default")
	if err != nil {
		t.Fatal(err)
	}
	overrides := make([]domain.MenuOverride, 0, len(menu.Nodes))
	for _, node := range menu.Nodes {
		overrides = append(overrides, node.MenuOverride)
	}
	if _, err := app.Authz.Service.SaveMenuConfiguration(ctx, actor, menu.Revision, overrides); err != nil {
		t.Fatal(err)
	}
	var eventCount int
	if err := app.DB.Pool.QueryRow(ctx, `SELECT count(*) FROM dsh_revocation_events WHERE event_type = 'authorization.changed'`).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 1 {
		t.Fatalf("menu-only update created %d peer revocation events", eventCount-1)
	}

	if err := app.Authz.Service.WithAuthorizationLock(ctx, "default", true, func(context.Context, int64) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := app.DB.Pool.QueryRow(ctx, `SELECT count(*) FROM dsh_revocation_events WHERE event_type = 'authorization.changed' AND COALESCE(payload->>'user_id', '') = ''`).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 1 {
		t.Fatalf("unknown authorization scope created %d tenant-wide events", eventCount)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
