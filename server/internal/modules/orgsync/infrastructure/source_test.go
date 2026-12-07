package infrastructure

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/domain"
)

// syncDemoUpstream simulates the SyncDemo directory APIs:
// ACC token exchange, paged user list, flat org tree and per-department members.
func syncDemoUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()

	mux.HandleFunc("/api/sync-demo-auth/auth/r/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("token parse form: %v", err)
		}
		if r.Form.Get("grant_type") != "client_credentials" || r.Form.Get("protocol_type") != "OAuth2.0" {
			t.Errorf("unexpected token form: %v", r.Form)
		}
		if r.Header.Get("TenantId") != "tenant-1" {
			t.Errorf("missing TenantId header")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"data": map[string]any{"accessToken": "acc-token-abc", "expiresIn": 1800000},
		})
	})

	mux.HandleFunc("/api/syncDemo-user-center/user/inner/user-page", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer acc-token-abc" {
			t.Errorf("users endpoint missing bearer token: %q", r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		if req["userCodeOrName"] != "" || req["showChild"] != true {
			t.Errorf("users request lost fixed body fields: %v", req)
		}
		page, _ := req["pageIndex"].(float64)
		records := []map[string]any{
			{"id": "p-1", "userCode": "E001", "userName": "张三", "userEmail": "zhangsan@syncDemo.cn",
				"userMobilePhone": "13800001001", "userPictureUrl": "https://cdn.syncDemo.cn/a.png", "sex": "1", "userStatus": 1},
			{"id": "p-2", "userCode": "E002", "userName": "李四", "userEmail": "lisi@syncDemo.cn",
				"userMobilePhone": "13800001002", "sex": "2", "userStatus": 1},
		}
		pages := 2
		if int(page) == 2 {
			records = []map[string]any{
				{"id": "p-3", "userCode": "E003", "userName": "王五", "userStatus": 2},
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "0",
			"data": map[string]any{"records": records, "pages": pages, "total": 3},
		})
	})

	mux.HandleFunc("/api/syncDemo-user-center/org/inner/query-org-tree", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("status") != "1" {
			t.Errorf("org tree missing status query")
		}
		if data, err := io.ReadAll(r.Body); err != nil || len(data) != 0 {
			t.Errorf("unpaged SyncDemo organization endpoint received a body: %s (%v)", data, err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"data": []map[string]any{
				{"id": "d-root", "orgCode": "HQ", "orgName": "集团总部", "parentCode": "-1", "status": 1, "displayOrgCode": "D-HQ", "mail": "hq@syncDemo.cn"},
				{"id": "d-rd", "orgCode": "RD", "orgName": "研发中心", "parentCode": "HQ", "status": 1},
			},
		})
	})

	mux.HandleFunc("/api/syncDemo-user-center/org/inner/query-org-users", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		codes, _ := req["orgCodes"].([]any)
		if len(codes) != 1 {
			t.Errorf("members request should carry exactly one orgCode: %v", req)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": []any{}})
			return
		}
		code, _ := codes[0].(string)
		var members []map[string]any
		switch code {
		case "HQ":
			members = []map[string]any{{"userCode": "E001"}, {"userCode": "E003"}}
		case "RD":
			members = []map[string]any{{"userCode": "E001"}, {"userCode": "E002"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": members})
	})

	return httptest.NewServer(mux)
}

func syncDemoSyncConfig(base string) domain.SyncConfig {
	return domain.SyncConfig{
		SourceType: "http",
		HTTPConfig: domain.HTTPConfig{
			Endpoint:           base + "/api/syncDemo-user-center/user/inner/user-page",
			Method:             "POST",
			AuthType:           "oauth2_client_credentials",
			OAuth2TokenURL:     base + "/api/sync-demo-auth/auth/r/token",
			OAuth2ClientID:     "cid",
			OAuth2Secret:       "secret",
			OAuth2GrantType:    "client_credentials",
			OAuth2ExtraForm:    map[string]string{"protocol_type": "OAuth2.0"},
			OAuth2Headers:      map[string]string{"TenantId": "tenant-1"},
			OAuth2TokenPath:    "data.accessToken",
			RequestBody:        map[string]any{"userCodeOrName": "", "showChild": true},
			PaginationType:     "page",
			PaginationInBody:   true,
			PageParam:          "pageIndex",
			SizeParam:          "pageSize",
			PageSize:           2,
			SuccessPath:        "code",
			SuccessValue:       "0",
			RecordsPath:        "data.records",
			TotalPath:          "data.total",
			StatusValues:       map[string]string{"1": "active", "2": "disabled"},
			OrgsEndpoint:       base + "/api/syncDemo-user-center/org/inner/query-org-tree?status=1",
			OrgsMethod:         "GET",
			OrgsRecordsPath:    "data",
			MembersEndpoint:    base + "/api/syncDemo-user-center/org/inner/query-org-users",
			MembersMethod:      "POST",
			MembersRequestBody: map[string]any{"userStatus": 1, "isSelectChild": false},
			MembersRecordsPath: "data",
			MembersOrgField:    "orgCodes",
			MembersOrgInBody:   true,
			MembersOrgAsArray:  true,
		},
		FieldMapping: domain.FieldMapping{
			UserFields: map[string]string{
				"external_id": "id", "code": "userCode", "username": "userCode",
				"display_name": "userName", "email": "userEmail", "phone": "userMobilePhone",
				"avatar_url": "userPictureUrl", "status": "userStatus", "ext.sex": "sex",
			},
			OrgFields: map[string]string{
				"external_id": "id", "code": "orgCode", "name": "orgName",
				"parent_external_id": "parentCode", "status": "status",
				"ext.display_code": "displayOrgCode", "ext.contact_email": "mail",
			},
			MembershipFields: map[string]string{"user_external_id": "userCode"},
		},
	}
}

func TestHTTPSourceSyncDemoStyleMultiEndpoint(t *testing.T) {
	srv := syncDemoUpstream(t)
	defer srv.Close()

	src := NewHTTPSource()
	snap, err := src.Fetch(context.Background(), syncDemoSyncConfig(srv.URL))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}

	if len(snap.Users) != 3 {
		t.Fatalf("expected 3 users, got %d", len(snap.Users))
	}
	byID := map[string]domain.SyncUser{}
	for _, u := range snap.Users {
		byID[u.ExternalID] = u
	}
	zhang := byID["p-1"]
	if zhang.Code != "E001" || zhang.Username != "E001" || zhang.DisplayName != "张三" {
		t.Errorf("user mapping wrong: %+v", zhang)
	}
	if zhang.AvatarURL != "https://cdn.syncDemo.cn/a.png" || zhang.Phone != "13800001001" {
		t.Errorf("user contact/avatar mapping wrong: %+v", zhang)
	}
	if zhang.Status != "active" || byID["p-3"].Status != "disabled" {
		t.Errorf("status mapping wrong: p-1=%q p-3=%q", zhang.Status, byID["p-3"].Status)
	}
	if zhang.Ext["sex"] != "1" {
		t.Errorf("ext passthrough missing: %+v", zhang.Ext)
	}

	if len(snap.Organizations) != 2 {
		t.Fatalf("expected 2 orgs, got %d", len(snap.Organizations))
	}
	orgByExt := map[string]domain.SyncOrg{}
	for _, o := range snap.Organizations {
		orgByExt[o.ExternalID] = o
	}
	rd := orgByExt["d-rd"]
	if rd.ParentExternalID != "d-root" {
		t.Errorf("parent-by-code resolution failed: %+v", rd)
	}
	hq := orgByExt["d-root"]
	if hq.ParentExternalID != "" {
		t.Errorf("root org should have empty parent: %+v", hq)
	}
	if hq.Ext["display_code"] != "D-HQ" || hq.Ext["contact_email"] != "hq@syncDemo.cn" {
		t.Errorf("org ext passthrough missing: %+v", hq.Ext)
	}

	// E001 belongs to HQ and RD, E002 only to RD, E003 only to HQ.
	if len(snap.Memberships) != 4 {
		t.Fatalf("expected 4 memberships, got %d: %+v", len(snap.Memberships), snap.Memberships)
	}
	counts := map[string]int{}
	primary := map[string]string{}
	for _, m := range snap.Memberships {
		counts[m.UserExternalID]++
		if m.IsPrimary {
			primary[m.UserExternalID] = m.OrgExternalID
		}
		if m.OrgExternalID != "d-root" && m.OrgExternalID != "d-rd" {
			t.Errorf("membership org not derived from request: %+v", m)
		}
	}
	if counts["p-1"] != 2 || counts["p-2"] != 1 || counts["p-3"] != 1 {
		t.Errorf("membership counts wrong: %+v", counts)
	}
	if primary["p-2"] != "d-rd" || primary["p-3"] != "d-root" {
		t.Errorf("single-membership primary wrong: %+v", primary)
	}
	if _, has := primary["p-1"]; has {
		t.Errorf("multi-membership user must not get an automatic primary")
	}
	if byID["p-2"].PrimaryOrgExternalID != "d-rd" {
		t.Errorf("user primary org not derived: %+v", byID["p-2"])
	}
}

func TestHTTPSourceEmptyUsersSnapshotRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "0",
			"data": map[string]any{"records": []any{}, "pages": 1, "total": 0},
		})
	}))
	defer srv.Close()

	cfg := domain.SyncConfig{
		HTTPConfig: domain.HTTPConfig{
			Endpoint:     srv.URL,
			Method:       "POST",
			RecordsPath:  "data.records",
			TotalPath:    "data.total",
			OrgsEndpoint: srv.URL, // force multi-endpoint mode
		},
	}
	if _, err := NewHTTPSource().Fetch(context.Background(), cfg); err == nil ||
		!strings.Contains(err.Error(), "empty users snapshot") {
		t.Fatalf("expected empty-snapshot refusal, got %v", err)
	}
}

func TestHTTPSourceBusinessEnvelopeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "500", "message": "boom"})
	}))
	defer srv.Close()

	cfg := domain.SyncConfig{
		HTTPConfig: domain.HTTPConfig{
			Endpoint:     srv.URL,
			SuccessPath:  "code",
			SuccessValue: "0",
			RecordsPath:  "data.records",
			OrgsEndpoint: srv.URL,
		},
	}
	if _, err := NewHTTPSource().Fetch(context.Background(), cfg); err == nil ||
		!strings.Contains(err.Error(), "business error") {
		t.Fatalf("expected envelope error, got %v", err)
	}
}

func TestMultiEndpointIndependentPagination(t *testing.T) {
	var userRequests, orgRequests, memberRequests int
	protect := func(callback http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer test-directory-key" {
				t.Errorf("%s did not use the shared authorization", r.URL.Path)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			callback(w, r)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/people", protect(func(w http.ResponseWriter, r *http.Request) {
		userRequests++
		if r.URL.RawQuery != "" {
			t.Errorf("unpaged people endpoint got query params: %s", r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, `{"result":200,"staff":[{"external_id":"a","username":"emp_a"},{"external_id":"b","username":"emp_b"}]}`)
	}))
	mux.HandleFunc("/organizations", protect(func(w http.ResponseWriter, r *http.Request) {
		orgRequests++
		if r.Method != http.MethodPost || r.URL.RawQuery != "" {
			t.Errorf("organization paging should be in the POST body")
		}
		var body struct {
			Skip int    `json:"skip"`
			Take int    `json:"take"`
			Kind string `json:"kind"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Take != 1 || body.Kind != "active" || body.Skip != (orgRequests-1)%2 {
			t.Errorf("unexpected organization request: %+v (%v)", body, err)
		}
		if body.Skip == 0 {
			_, _ = io.WriteString(w, `{"ok":"yes","count":2,"departments":[{"external_id":"hq","code":"HQ","name":"HQ","state":"enabled"}]}`)
		} else {
			_, _ = io.WriteString(w, `{"ok":"yes","count":2,"departments":[{"external_id":"rd","code":"RD","name":"RD","parent_external_id":"hq","state":"enabled"}]}`)
		}
	}))
	mux.HandleFunc("/members", protect(func(w http.ResponseWriter, r *http.Request) {
		memberRequests++
		q := r.URL.Query()
		if q.Get("max") != "1" || q.Get("department") == "" || r.Method != http.MethodGet {
			t.Errorf("unexpected membership query: %s", r.URL.RawQuery)
		}
		if q.Get("department") == "RD" {
			_, _ = io.WriteString(w, `{"results":[]}`)
			return
		}
		switch q.Get("after") {
		case "":
			_, _ = io.WriteString(w, `{"next":"more","results":[{"user_external_id":"a"}]}`)
		case "more":
			_, _ = io.WriteString(w, `{"results":[{"user_external_id":"b"}]}`)
		default:
			t.Error("wrong membership cursor")
		}
	}))
	upstream := httptest.NewServer(mux)
	t.Cleanup(upstream.Close)
	cfg := domain.SyncConfig{HTTPConfig: domain.HTTPConfig{
		Endpoint: upstream.URL + "/people", AuthType: "bearer", Token: "test-directory-key",
		RecordsPath: "staff", SuccessPath: "result", SuccessValue: "200",
		OrgsEndpoint: upstream.URL + "/organizations", OrgsMethod: "POST", OrgsRecordsPath: "departments",
		OrgsRequestBody: map[string]any{"kind": "active"},
		OrgsOptions:     &domain.EndpointOptions{PaginationType: "offset", PaginationInBody: true, PageParam: "skip", SizeParam: "take", PageSize: 1, TotalPath: "count", SuccessPath: "ok", SuccessValue: "yes", StatusValues: map[string]string{"enabled": "active"}},
		MembersEndpoint: upstream.URL + "/members", MembersMethod: "GET", MembersRecordsPath: "results", MembersOrgField: "department",
		MembersOptions: &domain.EndpointOptions{PaginationType: "cursor", CursorParam: "after", CursorPath: "next", SizeParam: "max", PageSize: 1},
	}, FieldMapping: domain.FieldMapping{OrgFields: map[string]string{"status": "state"}}}

	source := NewHTTPSource()
	snapshot, err := source.Fetch(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Users) != 2 || len(snapshot.Organizations) != 2 || len(snapshot.Memberships) != 2 || snapshot.Organizations[0].Status != "active" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
	if userRequests != 1 || orgRequests != 2 || memberRequests != 3 {
		t.Fatalf("unexpected requests: people=%d orgs=%d members=%d", userRequests, orgRequests, memberRequests)
	}
	preview, err := source.Sample(context.Background(), cfg, 1)
	if err != nil || preview.FullSync || len(preview.Users) != 1 || len(preview.Organizations) != 1 || memberRequests != 3 || userRequests != 2 || orgRequests != 3 {
		t.Fatalf("paging preview produced unexpected result: %+v (%v)", preview, err)
	}
}
