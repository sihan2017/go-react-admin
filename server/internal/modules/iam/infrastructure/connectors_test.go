package infrastructure

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zhoujian/go-react-admin/server/internal/modules/iam/domain"
)

// TestOAuth2ConnectorSyncDemoStyle covers the non-standard SyncDemo login flow
// configured purely through connector settings: GET token exchange with query
// params, userinfo token passed as a query param, business envelope check and
// dot-path claim mapping into the wrapped data object.
func TestOAuth2ConnectorSyncDemoStyle(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync-demo-auth/auth/token", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != "cid" || q.Get("client_secret") != "secret" ||
			q.Get("code") != "auth-code" || q.Get("grant_type") != "authorization_code" {
			t.Errorf("unexpected token query: %v", q)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "at-123", "refresh_token": "rt-456", "expires_in": 3600,
		})
	})
	mux.HandleFunc("/api/sync-demo-auth/authz/oauth2/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("access_token") != "at-123" {
			t.Errorf("userinfo token not in query: %v", r.URL)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"data": map[string]any{
				"uniqueNo": "U0001", "username": "zhangsan", "realName": "张三",
				"email": "zhangsan@syncDemo.cn", "mobile": "13800001001",
				"avatar": "https://cdn.syncDemo.cn/a.png",
			},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	conn := domain.SSOConnector{
		Code: "syncDemo", Name: "SyncDemo", Type: "oauth2", Enabled: true,
		Config: map[string]any{
			"client_id":              "cid",
			"client_secret":          "secret",
			"auth_url":               srv.URL + "/idaas/login",
			"token_url":              srv.URL + "/api/sync-demo-auth/auth/token",
			"userinfo_url":           srv.URL + "/api/sync-demo-auth/authz/oauth2/userinfo",
			"token_method":           "GET",
			"userinfo_token_in":      "query",
			"userinfo_success_path":  "code",
			"userinfo_success_value": "0",
			"claim_sub":              "data.uniqueNo",
			"claim_username":         "data.username",
			"claim_name":             "data.realName",
			"claim_email":            "data.email",
			"claim_phone":            "data.mobile",
			"claim_avatar_url":       "data.avatar",
		},
	}
	c, err := BuildConnector(conn)
	if err != nil {
		t.Fatalf("build connector: %v", err)
	}

	authURL, err := c.AuthCodeURL(context.Background(), "state-1", "http://localhost/cb")
	if err != nil {
		t.Fatalf("auth code url: %v", err)
	}
	if !strings.HasPrefix(authURL, srv.URL+"/idaas/login?") || !strings.Contains(authURL, "state=state-1") {
		t.Errorf("unexpected authorize url: %s", authURL)
	}

	info, err := c.Exchange(context.Background(), "auth-code", "http://localhost/cb")
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if info.Subject != "U0001" || info.ExternalID != "U0001" {
		t.Errorf("subject/external id wrong: %+v", info)
	}
	if info.Username != "zhangsan" || info.DisplayName != "张三" {
		t.Errorf("name mapping wrong: %+v", info)
	}
	if info.Email != "zhangsan@syncDemo.cn" || info.Phone != "13800001001" {
		t.Errorf("contact mapping wrong: %+v", info)
	}
	if info.AvatarURL != "https://cdn.syncDemo.cn/a.png" {
		t.Errorf("avatar mapping wrong: %+v", info)
	}
}

func TestOAuth2ConnectorBusinessEnvelopeRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/token"):
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at"})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 401, "message": "token invalid"})
		}
	}))
	defer srv.Close()

	conn := domain.SSOConnector{
		Code: "syncDemo", Type: "oauth2",
		Config: map[string]any{
			"client_id": "cid", "client_secret": "secret",
			"auth_url": srv.URL + "/login", "token_url": srv.URL + "/token",
			"userinfo_url": srv.URL + "/userinfo", "token_method": "GET",
			"userinfo_token_in": "query", "userinfo_success_path": "code",
			"userinfo_success_value": "0", "claim_sub": "data.uniqueNo",
		},
	}
	c, err := BuildConnector(conn)
	if err != nil {
		t.Fatalf("build connector: %v", err)
	}
	if _, err := c.Exchange(context.Background(), "code", "http://localhost/cb"); err == nil ||
		!strings.Contains(err.Error(), "business error") {
		t.Fatalf("expected business envelope rejection, got %v", err)
	}
}
