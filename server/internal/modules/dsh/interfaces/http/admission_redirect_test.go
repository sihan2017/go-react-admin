package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAdmissionNavigationTarget(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		target string
		ok     bool
	}{
		{name: "root", raw: "/", target: "/", ok: true},
		{name: "deep link", raw: "/session/abc?tab=log", target: "/session/abc?tab=log", ok: true},
		{name: "admin root", raw: "/admin", ok: false},
		{name: "admin page", raw: "/admin/users", ok: false},
		{name: "DSH API", raw: "/api/session/list", ok: false},
		{name: "Admin API", raw: "/api/v1/users", ok: false},
		{name: "login state", raw: "/auth/session", ok: false},
		{name: "logout", raw: "/logout", ok: false},
		{name: "OIDC", raw: "/oidc/login", ok: false},
		{name: "OIDC discovery", raw: "/.well-known/jwks.json", ok: false},
		{name: "OAuth", raw: "/oauth/token", ok: false},
		{name: "health", raw: "/healthz", ok: false},
		{name: "runtime config", raw: "/config.js", ok: false},
		{name: "absolute", raw: "https://evil.example/session/abc", ok: false},
		{name: "protocol relative", raw: "//evil.example/session/abc", ok: false},
		{name: "backslash", raw: "/session\\@evil.example", ok: false},
		{name: "unclean", raw: "/session/../admin", ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Header.Set("X-Forwarded-Uri", test.raw)
			request.Header.Set("Accept", "text/html")
			request.Header.Set("Sec-Fetch-Mode", "navigate")
			target, ok := dshNavigationTarget(request)
			if target != test.target || ok != test.ok {
				t.Fatalf("dshNavigationTarget(%q) = %q, %v; want %q, %v", test.raw, target, ok, test.target, test.ok)
			}
		})
	}
}

func TestAdmissionAuthenticationRedirectsToAdminSignIn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	context.Request.Header.Set("X-Forwarded-Uri", "/session/abc?tab=log")
	context.Request.Header.Set("Accept", "text/html")
	context.Request.Header.Set("Sec-Fetch-Mode", "navigate")
	AdmissionAuthentication(func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) })(context)
	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", recorder.Code)
	}
	want := "/admin/sign-in?return_to=%2Fsession%2Fabc%3Ftab%3Dlog"
	if location := recorder.Header().Get("Location"); location != want {
		t.Fatalf("Location = %q, want %q", location, want)
	}
}
