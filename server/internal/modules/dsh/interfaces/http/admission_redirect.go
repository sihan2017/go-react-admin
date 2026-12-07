package http

import (
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

// AdmissionAuthentication preserves the authentication middleware's JSON
// failures for APIs. Only an unauthenticated top-level DSH navigation becomes
// a same-origin sign-in redirect with a validated local return target.
func AdmissionAuthentication(authMiddleware gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Writer = &admissionResponseWriter{ResponseWriter: c.Writer, request: c.Request}
		authMiddleware(c)
	}
}

type admissionResponseWriter struct {
	gin.ResponseWriter
	request     *http.Request
	discardBody bool
}

func (w *admissionResponseWriter) WriteHeader(status int) {
	if status == http.StatusUnauthorized {
		if target, ok := dshNavigationTarget(w.request); ok {
			header := w.ResponseWriter.Header()
			header.Set("Location", "/admin/sign-in?return_to="+url.QueryEscape(target))
			header.Del("Content-Type")
			header.Del("Content-Length")
			w.discardBody = true
			status = http.StatusFound
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *admissionResponseWriter) Write(body []byte) (int, error) {
	if w.discardBody {
		return len(body), nil
	}
	return w.ResponseWriter.Write(body)
}

func (w *admissionResponseWriter) WriteString(body string) (int, error) {
	if w.discardBody {
		return len(body), nil
	}
	return w.ResponseWriter.WriteString(body)
}

func dshNavigationTarget(request *http.Request) (string, bool) {
	method := request.Header.Get("X-Forwarded-Method")
	if method == "" {
		method = request.Method
	}
	if method != http.MethodGet {
		return "", false
	}
	if request.Header.Get("Sec-Fetch-Mode") != "navigate" && !strings.Contains(request.Header.Get("Accept"), "text/html") {
		return "", false
	}
	raw := request.Header.Get("X-Forwarded-Uri")
	if raw == "" || strings.Contains(raw, "\\") {
		return "", false
	}
	target, err := url.ParseRequestURI(raw)
	if err != nil || target.IsAbs() || target.Host != "" || path.Clean(target.Path) != target.Path {
		return "", false
	}
	if reservedAdminPath(target.Path) {
		return "", false
	}
	return raw, true
}

func reservedAdminPath(target string) bool {
	reserved := []string{
		"/admin", "/api", "/auth", "/logout", "/oauth", "/oidc", "/.well-known",
		"/authorize", "/userinfo", "/revoke", "/end_session", "/keys", "/healthz",
		"/config.js", "/sign-in", "/error", "/apps/dsh",
	}
	for _, prefix := range reserved {
		if target == prefix || strings.HasPrefix(target, prefix+"/") {
			return true
		}
	}
	return false
}
