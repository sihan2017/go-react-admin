package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	orgapp "github.com/zhoujian/go-react-admin/server/internal/modules/org/application"
)

func newCookieTestApp(t *testing.T) (*App, string) {
	t.Helper()
	dsn := isolatedAuthzSchema(t)
	t.Setenv("FDE_DATABASE_DSN", dsn)
	configPath := filepath.Join(t.TempDir(), "cookies.yaml")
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
	user, err := app.Orgs.Users.CreateUser(context.Background(), orgapp.CreateUserInput{
		TenantID: "default", Username: "cookie_user", DisplayName: "Cookie User", Password: "Cookie-test-password-42",
	})
	if err != nil {
		t.Fatal(err)
	}
	return app, user.Username
}

func cookieRequest(t *testing.T, app *App, method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var input *bytes.Reader
	if body == nil {
		input = bytes.NewReader(nil)
	} else {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		input = bytes.NewReader(encoded)
	}
	req := httptest.NewRequest(method, "https://gra.test"+path, input)
	req.Header.Set("Content-Type", "application/json")
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	resp := httptest.NewRecorder()
	app.Engine.ServeHTTP(resp, req)
	return resp
}

func namedCookie(t *testing.T, cookies []*http.Cookie, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("cookie %q not found in response", name)
	return nil
}

func TestAdminWebCookieLoginRefreshSessionAndLogout(t *testing.T) {
	app, username := newCookieTestApp(t)
	login := cookieRequest(t, app, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": username, "password": "Cookie-test-password-42", "client_id": "admin-web",
	})
	if login.Code != http.StatusOK {
		t.Fatalf("login status %d: %s", login.Code, login.Body.String())
	}
	if strings.Contains(login.Body.String(), "access_token") || strings.Contains(login.Body.String(), "refresh_token") {
		t.Fatalf("browser login exposed tokens to JavaScript: %s", login.Body.String())
	}
	access := namedCookie(t, login.Result().Cookies(), "__Host-gra_admin_access")
	refresh := namedCookie(t, login.Result().Cookies(), "__Http-gra_admin_refresh")
	if !access.HttpOnly || !access.Secure || access.Path != "/" || access.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected access cookie attributes: %+v", access)
	}
	if !refresh.HttpOnly || !refresh.Secure || refresh.Path != "/api/v1/auth" || refresh.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected refresh cookie attributes: %+v", refresh)
	}

	session := cookieRequest(t, app, http.MethodGet, "/auth/session", nil, access)
	if session.Code != http.StatusOK || !strings.Contains(session.Body.String(), `"active":true`) || !strings.Contains(session.Body.String(), `"userId":"`) {
		t.Fatalf("unexpected login state: %d %s", session.Code, session.Body.String())
	}
	refreshed := cookieRequest(t, app, http.MethodPost, "/api/v1/auth/refresh", nil, refresh)
	if refreshed.Code != http.StatusOK || strings.Contains(refreshed.Body.String(), "access_token") {
		t.Fatalf("unexpected cookie refresh: %d %s", refreshed.Code, refreshed.Body.String())
	}
	newAccess := namedCookie(t, refreshed.Result().Cookies(), "__Host-gra_admin_access")
	if newAccess.Value == access.Value {
		t.Fatal("cookie refresh did not rotate the access token")
	}

	logout := cookieRequest(t, app, http.MethodPost, "/logout", nil, newAccess)
	if logout.Code != http.StatusOK {
		t.Fatalf("logout status %d: %s", logout.Code, logout.Body.String())
	}
	afterLogout := cookieRequest(t, app, http.MethodGet, "/auth/session", nil, newAccess)
	if afterLogout.Code != http.StatusUnauthorized || !strings.Contains(afterLogout.Body.String(), `"active":false`) {
		t.Fatalf("revoked cookie still has a session: %d %s", afterLogout.Code, afterLogout.Body.String())
	}

	apiLogin := cookieRequest(t, app, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": username, "password": "Cookie-test-password-42", "client_id": "api-client",
	})
	if apiLogin.Code != http.StatusOK || !strings.Contains(apiLogin.Body.String(), "access_token") {
		t.Fatalf("non-browser bearer login changed: %d %s", apiLogin.Code, apiLogin.Body.String())
	}
	if len(apiLogin.Result().Cookies()) != 0 {
		t.Fatal("non-browser bearer login unexpectedly set cookies")
	}
}

func TestInteractiveCookieRejectsConflictingBearerCredential(t *testing.T) {
	app, username := newCookieTestApp(t)
	browserLogin := cookieRequest(t, app, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": username, "password": "Cookie-test-password-42", "client_id": "admin-web",
	})
	access := namedCookie(t, browserLogin.Result().Cookies(), "__Host-gra_admin_access")
	apiLogin := cookieRequest(t, app, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": username, "password": "Cookie-test-password-42", "client_id": "api-client",
	})
	var envelope struct {
		Data struct {
			Tokens struct {
				AccessToken string `json:"access_token"`
			} `json:"tokens"`
		} `json:"data"`
	}
	if err := json.Unmarshal(apiLogin.Body.Bytes(), &envelope); err != nil || envelope.Data.Tokens.AccessToken == "" {
		t.Fatalf("read bearer login: %v %s", err, apiLogin.Body.String())
	}
	req := httptest.NewRequest(http.MethodGet, "https://gra.test/api/v1/me", nil)
	req.AddCookie(access)
	req.Header.Set("Authorization", "Bearer "+envelope.Data.Tokens.AccessToken)
	resp := httptest.NewRecorder()
	app.Engine.ServeHTTP(resp, req)
	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("conflicting credentials returned %d: %s", resp.Code, resp.Body.String())
	}
}
