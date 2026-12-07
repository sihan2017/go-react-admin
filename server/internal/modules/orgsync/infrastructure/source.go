package infrastructure

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/modules/orgsync/domain"
)

// maxSyncPageBytes caps a single upstream page so a misbehaving or malicious
// source cannot exhaust service memory.
const maxSyncPageBytes = 50 << 20 // 50 MiB

// HTTPSource pulls directory snapshots from a group HQ HTTP API with auth,
// pagination, incremental cursor and field mapping.
//
// Two modes are supported, both fully configuration-driven:
//   - Single-endpoint mode (default): Endpoint returns the whole snapshot
//     (canonical SyncSnapshot JSON or a field-mapped envelope).
//   - Multi-endpoint mode: when OrgsEndpoint / MembersEndpoint are set, users
//     are fetched (paged) from Endpoint, departments from OrgsEndpoint and
//     memberships are fanned out per department against MembersEndpoint. This
//     matches OA directories such as SyncDemo / WeCom / DingTalk.
type HTTPSource struct{}

func NewHTTPSource() *HTTPSource {
	return &HTTPSource{}
}

type sampleHTTPKey struct{}

func (s *HTTPSource) Fetch(ctx context.Context, cfg domain.SyncConfig) (*domain.SyncSnapshot, error) {
	return s.fetch(ctx, cfg, 0)
}

func (s *HTTPSource) Sample(ctx context.Context, cfg domain.SyncConfig, limit int) (*domain.SyncSnapshot, error) {
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("invalid preview size")
	}
	ctx, cancel := context.WithTimeout(context.WithValue(ctx, sampleHTTPKey{}, true), 10*time.Second)
	defer cancel()
	cfg.LastCursor = ""
	cfg.LastSyncedAt = nil
	if cfg.HTTPConfig.PageSize > 0 {
		limit = min(limit, cfg.HTTPConfig.PageSize)
	}
	cfg.HTTPConfig.PageSize = limit
	return s.fetch(ctx, cfg, limit)
}

func (s *HTTPSource) fetch(ctx context.Context, cfg domain.SyncConfig, sampleLimit int) (*domain.SyncSnapshot, error) {
	hc := cfg.HTTPConfig
	if hc.Endpoint == "" {
		return nil, fmt.Errorf("http endpoint is required")
	}
	timeout := 30 * time.Second
	if hc.TimeoutSeconds > 0 {
		timeout = time.Duration(hc.TimeoutSeconds) * time.Second
	}
	client := &http.Client{Timeout: timeout}

	token, err := s.clientCredentialsToken(ctx, client, hc)
	if err != nil {
		return nil, err
	}

	if hc.OrgsEndpoint != "" || hc.MembersEndpoint != "" {
		return s.fetchMultiEndpoint(ctx, cfg, client, token, sampleLimit)
	}
	return s.fetchSingleEndpoint(ctx, cfg, client, token, sampleLimit)
}

// clientCredentialsToken performs the OAuth2 client-credentials exchange. It
// tolerates non-standard enterprise endpoints: custom grant_type, extra form
// fields (e.g. protocol_type), extra headers (e.g. TenantId) and wrapped
// response envelopes (e.g. data.accessToken / data.expiresIn in milliseconds).
func (s *HTTPSource) clientCredentialsToken(ctx context.Context, client *http.Client, hc domain.HTTPConfig) (string, error) {
	if hc.AuthType != "oauth2_client_credentials" || hc.OAuth2TokenURL == "" {
		return "", nil
	}
	grant := hc.OAuth2GrantType
	if grant == "" {
		grant = "client_credentials"
	}
	form := url.Values{
		"grant_type":    {grant},
		"client_id":     {hc.OAuth2ClientID},
		"client_secret": {hc.OAuth2Secret},
	}
	if hc.OAuth2Scope != "" {
		form.Set("scope", hc.OAuth2Scope)
	}
	for k, v := range hc.OAuth2ExtraForm {
		form.Set(k, v)
	}

	body, err := s.doWithRetry(ctx, client, http.MethodPost, hc.OAuth2TokenURL, domain.HTTPConfig{}, "",
		func() (io.Reader, map[string]string, error) {
			headers := map[string]string{
				"Content-Type": "application/x-www-form-urlencoded",
				"Accept":       "application/json",
			}
			for k, v := range hc.OAuth2Headers {
				headers[k] = v
			}
			return strings.NewReader(form.Encode()), headers, nil
		})
	if err != nil {
		return "", fmt.Errorf("oauth2 token exchange %s: %w", hc.OAuth2TokenURL, err)
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", fmt.Errorf("oauth2 token response: invalid json: %w", err)
	}
	tokenPath := hc.OAuth2TokenPath
	if tokenPath == "" {
		tokenPath = "access_token"
	}
	token := dotPathString(raw, tokenPath)
	if token == "" {
		return "", fmt.Errorf("oauth2 token response: missing %q", tokenPath)
	}
	return token, nil
}

// ---------------------------------------------------------------------------
// Single-endpoint mode (canonical snapshot or field-mapped envelope)
// ---------------------------------------------------------------------------

func (s *HTTPSource) fetchSingleEndpoint(ctx context.Context, cfg domain.SyncConfig, client *http.Client, token string, sampleLimit int) (*domain.SyncSnapshot, error) {
	hc := cfg.HTTPConfig
	method := strings.ToUpper(hc.Method)
	if method == "" {
		method = http.MethodGet
	}

	combined := &domain.SyncSnapshot{Version: "1.0", FullSync: true}
	page := 1
	offset := 0
	cursor := cfg.LastCursor
	pageSize := hc.PageSize
	if pageSize <= 0 {
		pageSize = 200
	}

	for iter := 0; iter < 50; iter++ {
		reqURL, err := buildRequestURL(hc, page, offset, pageSize, cursor, cfg.LastSyncedAt)
		if err != nil {
			return nil, err
		}
		pageNo, off := page, offset
		body, err := s.doWithRetry(ctx, client, method, reqURL, hc, token, func() (io.Reader, map[string]string, error) {
			return requestBody(hc, hc.RequestBody, pageNo, off, pageSize, cursor)
		})
		if err != nil {
			return nil, fmt.Errorf("http sync fetch %s: %w", reqURL, err)
		}

		snap, nextCursor, hasMore, err := parseSnapshotResponse(body, cfg.FieldMapping, hc)
		if err != nil {
			return nil, err
		}
		combined.FullSync = snap.FullSync
		combined.Organizations = append(combined.Organizations, snap.Organizations...)
		combined.Positions = append(combined.Positions, snap.Positions...)
		combined.Users = append(combined.Users, snap.Users...)
		combined.Memberships = append(combined.Memberships, snap.Memberships...)
		if sampleLimit > 0 {
			combined.FullSync = false
			combined.Organizations = combined.Organizations[:min(sampleLimit, len(combined.Organizations))]
			combined.Positions = combined.Positions[:min(sampleLimit, len(combined.Positions))]
			combined.Users = combined.Users[:min(sampleLimit, len(combined.Users))]
			combined.Memberships = nil
			return combined, nil
		}
		if nextCursor != "" {
			combined.NextCursor = nextCursor
			cursor = nextCursor
		}

		switch hc.PaginationType {
		case "page":
			if !hasMore && len(snap.Users) < pageSize {
				return finalizeSnapshot(combined), nil
			}
			page++
		case "offset":
			if !hasMore && len(snap.Users) < pageSize {
				return finalizeSnapshot(combined), nil
			}
			offset += pageSize
		case "cursor":
			if nextCursor == "" || !hasMore {
				return finalizeSnapshot(combined), nil
			}
		default:
			return finalizeSnapshot(combined), nil
		}
	}
	return nil, fmt.Errorf("incomplete directory snapshot: exceeded 50 pages")
}

// ---------------------------------------------------------------------------
// Multi-endpoint mode (users + departments + per-department memberships)
// ---------------------------------------------------------------------------

func (s *HTTPSource) fetchMultiEndpoint(ctx context.Context, cfg domain.SyncConfig, client *http.Client, token string, sampleLimit int) (*domain.SyncSnapshot, error) {
	hc := cfg.HTTPConfig
	fm := cfg.FieldMapping
	snap := &domain.SyncSnapshot{Version: "1.0", FullSync: true}

	// 1. Users from the primary endpoint with pagination.
	userRecords, err := s.fetchPagedRecords(ctx, client, token, hc, sampleLimit)
	if err != nil {
		return nil, err
	}
	if len(userRecords) == 0 && sampleLimit == 0 {
		return nil, fmt.Errorf("upstream returned an empty users snapshot; refusing to sync")
	}
	for _, rec := range userRecords {
		snap.Users = append(snap.Users, mapUser(rec, fm.UserFields, hc.StatusValues))
	}

	// 2. Departments from the org-tree endpoint (flat records with parent codes).
	if hc.OrgsEndpoint != "" {
		orgs := secondaryEndpoint(hc, hc.OrgsEndpoint, firstNonEmpty(hc.OrgsMethod, http.MethodGet), hc.OrgsRecordsPath, hc.OrgsRequestBody, hc.OrgsOptions)
		records, err := s.fetchPagedRecords(ctx, client, token, orgs, sampleLimit)
		if err != nil {
			return nil, fmt.Errorf("orgs endpoint: %w", err)
		}
		for _, rec := range records {
			snap.Organizations = append(snap.Organizations, mapOrg(rec, fm.OrgFields, orgs.StatusValues))
		}
		for i := range snap.Organizations {
			snap.Organizations[i].SortOrder = i + 1
		}
		resolveOrgParents(snap.Organizations)
		reconcileOrgLeaders(snap.Organizations, snap.Users)
	}

	if sampleLimit > 0 {
		snap.FullSync = false
		return snap, nil
	}

	// 3. Memberships fanned out per department; the department is derived from
	// the request when the membership mapping does not provide one.
	if hc.MembersEndpoint != "" && len(snap.Organizations) > 0 {
		members := secondaryEndpoint(hc, hc.MembersEndpoint, firstNonEmpty(hc.MembersMethod, http.MethodPost), hc.MembersRecordsPath, hc.MembersRequestBody, hc.MembersOptions)
		orgField := firstNonEmpty(hc.MembersOrgField, "org_code")
		seen := make(map[string]struct{})
		for _, org := range snap.Organizations {
			ref := firstNonEmpty(org.Code, org.ExternalID)
			request, err := membershipEndpoint(members, orgField, ref, hc.MembersOrgInBody, hc.MembersOrgAsArray)
			if err != nil {
				return nil, err
			}
			records, err := s.fetchPagedRecords(ctx, client, token, request, 0)
			if err != nil {
				return nil, fmt.Errorf("members endpoint (%s): %w", ref, err)
			}
			for _, rec := range records {
				m := mapMembership(rec, fm.MembershipFields)
				if m.OrgExternalID == "" {
					m.OrgExternalID = org.ExternalID
				}
				if m.UserExternalID == "" || m.OrgExternalID == "" {
					continue
				}
				key := m.UserExternalID + "\x00" + m.OrgExternalID
				if _, dup := seen[key]; dup {
					continue
				}
				seen[key] = struct{}{}
				snap.Memberships = append(snap.Memberships, m)
			}
		}
		reconcileMembershipUsers(snap)
		computePrimaryMemberships(snap)
	}

	return finalizeSnapshot(snap), nil
}

// secondaryEndpoint reuses the connection's authentication and headers. All
// other HTTP settings are scoped to the endpoint being fetched.
func secondaryEndpoint(shared domain.HTTPConfig, endpoint, method, recordsPath string, body map[string]any, options *domain.EndpointOptions) domain.HTTPConfig {
	cfg := shared
	cfg.Endpoint, cfg.Method, cfg.RecordsPath, cfg.RequestBody = endpoint, method, recordsPath, body
	cfg.UpdatedSinceParam = ""
	if options == nil {
		options = &domain.EndpointOptions{SuccessPath: shared.SuccessPath, SuccessValue: shared.SuccessValue, StatusValues: shared.StatusValues}
	}
	cfg.SuccessPath, cfg.SuccessValue, cfg.StatusValues = options.SuccessPath, options.SuccessValue, options.StatusValues
	cfg.PaginationType, cfg.PaginationInBody = options.PaginationType, options.PaginationInBody
	cfg.PageParam, cfg.SizeParam, cfg.PageSize = options.PageParam, options.SizeParam, options.PageSize
	cfg.TotalPath, cfg.CursorParam, cfg.CursorPath = options.TotalPath, options.CursorParam, options.CursorPath
	return cfg
}

func membershipEndpoint(cfg domain.HTTPConfig, orgField, ref string, inBody, asArray bool) (domain.HTTPConfig, error) {
	if inBody {
		body := make(map[string]any, len(cfg.RequestBody)+1)
		for key, value := range cfg.RequestBody {
			body[key] = value
		}
		if asArray {
			body[orgField] = []string{ref}
		} else {
			body[orgField] = ref
		}
		cfg.RequestBody = body
		return cfg, nil
	}
	endpoint, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return cfg, err
	}
	query := endpoint.Query()
	query.Set(orgField, ref)
	endpoint.RawQuery = query.Encode()
	cfg.Endpoint = endpoint.String()
	return cfg, nil
}

// fetchPagedRecords also serves unpaged endpoints and stops at the first
// response for previews. An incomplete run never reaches snapshot application.
func (s *HTTPSource) fetchPagedRecords(ctx context.Context, client *http.Client, token string, hc domain.HTTPConfig, sampleLimit int) ([]map[string]any, error) {
	method := strings.ToUpper(firstNonEmpty(hc.Method, http.MethodGet))
	pageSize := hc.PageSize
	if pageSize <= 0 {
		pageSize = 200
	}
	if sampleLimit > 0 {
		pageSize = min(pageSize, sampleLimit)
	}
	recordsPath := firstNonEmpty(hc.RecordsPath, "data")
	cursorPath := firstNonEmpty(hc.CursorPath, "next_cursor")
	var all []map[string]any
	var cursor string
	seenCursors := make(map[string]bool)
	total := -1
	for page := 1; page <= 1000; page++ {
		offset := (page - 1) * pageSize
		requestURL, err := buildRequestURL(hc, page, offset, pageSize, cursor, nil)
		if err != nil {
			return nil, err
		}
		body, err := s.doWithRetry(ctx, client, method, requestURL, hc, token, func() (io.Reader, map[string]string, error) {
			return requestBody(hc, hc.RequestBody, page, offset, pageSize, cursor)
		})
		if err != nil {
			return nil, err
		}
		var raw map[string]any
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, fmt.Errorf("invalid response json: %w", err)
		}
		if err := checkEnvelope(raw, hc); err != nil {
			return nil, err
		}
		records := extractSlice(raw, recordsPath)
		if sampleLimit > 0 {
			return records[:min(sampleLimit, len(records))], nil
		}
		all = append(all, records...)
		if count, err := strconv.Atoi(dotPathString(raw, hc.TotalPath)); err == nil && count >= 0 {
			total = count
		}
		if total >= 0 && hc.PaginationType != "cursor" && len(all) >= total {
			return all, nil
		}
		switch hc.PaginationType {
		case "page", "offset":
			if len(records) > 0 && (total >= 0 || len(records) >= pageSize) {
				continue
			}
		case "cursor":
			if cursor = dotPathString(raw, cursorPath); cursor != "" {
				if seenCursors[cursor] {
					return nil, fmt.Errorf("incomplete snapshot: upstream repeated a page cursor")
				}
				seenCursors[cursor] = true
				continue
			}
		}
		if total > len(all) {
			return nil, fmt.Errorf("incomplete snapshot: fetched %d of %d records", len(all), total)
		}
		return all, nil
	}
	return nil, fmt.Errorf("incomplete snapshot: exceeded 1000 pages")
}

// requestBody merges fixed config body fields with pagination params when
// pagination lives in the body. Returns nil reader for body-less requests.
func requestBody(hc domain.HTTPConfig, extra map[string]any, page, offset, pageSize int, cursor string) (io.Reader, map[string]string, error) {
	method := strings.ToUpper(hc.Method)
	hasPaginationBody := hc.PaginationInBody && hc.PaginationType != "" && hc.PaginationType != "none"
	if len(extra) == 0 && !hasPaginationBody {
		if method == http.MethodPost {
			return strings.NewReader("{}"), map[string]string{"Content-Type": "application/json"}, nil
		}
		return nil, nil, nil
	}
	payload := make(map[string]any, len(extra)+3)
	for k, v := range extra {
		payload[k] = v
	}
	if hasPaginationBody {
		pp := hc.PageParam
		if pp == "" {
			pp = "page"
		}
		sp := hc.SizeParam
		if sp == "" {
			sp = "page_size"
		}
		switch hc.PaginationType {
		case "page":
			payload[pp] = page
			payload[sp] = pageSize
		case "offset":
			payload[firstNonEmpty(hc.PageParam, "offset")] = offset
			payload[firstNonEmpty(hc.SizeParam, "limit")] = pageSize
		case "cursor":
			if hc.SizeParam != "" {
				payload[hc.SizeParam] = pageSize
			}
			cp := hc.CursorParam
			if cp == "" {
				cp = "cursor"
			}
			if cursor != "" {
				payload[cp] = cursor
			}
		}
	}
	buf, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	return bytes.NewReader(buf), map[string]string{"Content-Type": "application/json"}, nil
}

func (s *HTTPSource) doWithRetry(
	ctx context.Context,
	client *http.Client,
	method, rawURL string,
	hc domain.HTTPConfig,
	bearer string,
	build func() (io.Reader, map[string]string, error),
) ([]byte, error) {
	var lastErr error
	tries, byteLimit := 3, int64(maxSyncPageBytes)
	if sample, _ := ctx.Value(sampleHTTPKey{}).(bool); sample {
		tries, byteLimit = 1, 4<<20
	}
	backoff := [2]time.Duration{100 * time.Millisecond, 200 * time.Millisecond}
	for attempt := 0; attempt < tries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff[attempt-1]):
			}
		}
		bodyReader, headers, err := build()
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		applyAuthHeader(req, hc)
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue // transport-level failure: retry
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, byteLimit+1))
		_ = resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if int64(len(body)) > byteLimit {
			return nil, fmt.Errorf("upstream page exceeds %d bytes limit", byteLimit)
		}
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("upstream returned status %d: %s", resp.StatusCode, truncate(string(body), 512))
		}
		return body, nil
	}
	return nil, lastErr
}

func buildRequestURL(hc domain.HTTPConfig, page, offset, pageSize int, cursor string, lastSync *time.Time) (string, error) {
	u, err := url.Parse(hc.Endpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	if !hc.PaginationInBody {
		switch hc.PaginationType {
		case "page":
			pp := hc.PageParam
			if pp == "" {
				pp = "page"
			}
			sp := hc.SizeParam
			if sp == "" {
				sp = "page_size"
			}
			q.Set(pp, strconv.Itoa(page))
			q.Set(sp, strconv.Itoa(pageSize))
		case "offset":
			q.Set(firstNonEmpty(hc.PageParam, "offset"), strconv.Itoa(offset))
			q.Set(firstNonEmpty(hc.SizeParam, "limit"), strconv.Itoa(pageSize))
		case "cursor":
			if hc.SizeParam != "" {
				q.Set(hc.SizeParam, strconv.Itoa(pageSize))
			}
			cp := hc.CursorParam
			if cp == "" {
				cp = "cursor"
			}
			if cursor != "" {
				q.Set(cp, cursor)
			}
		}
	}
	if hc.UpdatedSinceParam != "" && lastSync != nil {
		q.Set(hc.UpdatedSinceParam, lastSync.UTC().Format(time.RFC3339))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func applyAuthHeader(req *http.Request, hc domain.HTTPConfig) {
	switch hc.AuthType {
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+hc.Token)
	case "api_key":
		hdr := hc.HeaderName
		if hdr == "" {
			hdr = "X-API-Key"
		}
		req.Header.Set(hdr, hc.Token)
	case "basic":
		req.SetBasicAuth(hc.Username, hc.Password)
	case "hmac":
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(hc.HMACSecret))
		_, _ = mac.Write([]byte(ts + "\n" + req.Method + "\n" + req.URL.RequestURI()))
		req.Header.Set("X-Timestamp", ts)
		req.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))
	}
}

// checkEnvelope validates the upstream business success code when configured.
func checkEnvelope(raw map[string]any, hc domain.HTTPConfig) error {
	if hc.SuccessPath == "" {
		return nil
	}
	got := dotPathString(raw, hc.SuccessPath)
	want := hc.SuccessValue
	if want == "" {
		want = "0"
	}
	if got != want {
		return fmt.Errorf("upstream business error: %s=%q (expected %q)", hc.SuccessPath, got, want)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Record mapping
// ---------------------------------------------------------------------------

func mapUser(item map[string]any, fields, statusValues map[string]string) domain.SyncUser {
	return domain.SyncUser{
		ExternalID:           mappedStr(item, fields, "external_id", "external_id"),
		Code:                 mappedStr(item, fields, "code", "code"),
		Username:             mappedStr(item, fields, "username", "username"),
		DisplayName:          mappedStr(item, fields, "display_name", "display_name"),
		Email:                mappedStr(item, fields, "email", "email"),
		Phone:                mappedStr(item, fields, "phone", "phone"),
		AvatarURL:            mappedStr(item, fields, "avatar_url", "avatar_url"),
		PrimaryOrgExternalID: mappedStr(item, fields, "primary_org_external_id", "primary_org_external_id"),
		Status:               mapStatus(mappedStr(item, fields, "status", "status"), statusValues),
		Ext:                  extractExt(item, fields),
	}
}

func mapOrg(item map[string]any, fields, statusValues map[string]string) domain.SyncOrg {
	return domain.SyncOrg{
		ExternalID:       mappedStr(item, fields, "external_id", "external_id"),
		ParentExternalID: mappedStr(item, fields, "parent_external_id", "parent_external_id"),
		Code:             mappedStr(item, fields, "code", "code"),
		Name:             mappedStr(item, fields, "name", "name"),
		Status:           mapStatus(mappedStr(item, fields, "status", "status"), statusValues),
		LeaderExternalID: mappedStr(item, fields, "leader_external_id", "leader_external_id"),
		Ext:              extractExt(item, fields),
	}
}

func mapMembership(item map[string]any, fields map[string]string) domain.SyncMembership {
	return domain.SyncMembership{
		UserExternalID:     mappedStr(item, fields, "user_external_id", "user_external_id"),
		OrgExternalID:      mappedStr(item, fields, "org_external_id", "org_external_id"),
		PositionExternalID: mappedStr(item, fields, "position_external_id", "position_external_id"),
		IsPrimary:          mappedBool(item, fields, "is_primary", "is_primary"),
		IsLeader:           mappedBool(item, fields, "is_leader", "is_leader"),
	}
}

func mapStatus(v string, statusValues map[string]string) string {
	if v == "" {
		return ""
	}
	if mapped, ok := statusValues[v]; ok {
		return mapped
	}
	return v
}

// extractExt collects mapping targets with the "ext." prefix into the Ext map,
// preserving the raw source value (string, number, bool, object or array).
func extractExt(item map[string]any, fields map[string]string) map[string]any {
	var ext map[string]any
	for target, source := range fields {
		if !strings.HasPrefix(target, "ext.") || source == "" {
			continue
		}
		if v, ok := item[source]; ok && v != nil {
			if ext == nil {
				ext = make(map[string]any)
			}
			ext[strings.TrimPrefix(target, "ext.")] = v
		}
	}
	return ext
}

// resolveOrgParents repairs parent references expressed as department codes:
// when a ParentExternalID matches no external_id but matches another org's
// code, it is rewritten to that org's external_id. "-1" marks a root.
func resolveOrgParents(orgs []domain.SyncOrg) {
	byExt := make(map[string]struct{}, len(orgs))
	byCode := make(map[string]string, len(orgs))
	for _, o := range orgs {
		byExt[o.ExternalID] = struct{}{}
		if o.Code != "" {
			byCode[o.Code] = o.ExternalID
		}
	}
	for i := range orgs {
		p := orgs[i].ParentExternalID
		if p == "" || p == "-1" {
			orgs[i].ParentExternalID = ""
			continue
		}
		if _, ok := byExt[p]; ok {
			continue
		}
		if ext, ok := byCode[p]; ok {
			orgs[i].ParentExternalID = ext
		}
	}
}

// reconcileOrgLeaders resolves leader references given as employee codes or
// usernames against the synced users' external ids.
func reconcileOrgLeaders(orgs []domain.SyncOrg, users []domain.SyncUser) {
	byCode, byUsername := userIndexes(users)
	for i := range orgs {
		ref := orgs[i].LeaderExternalID
		if ref == "" {
			continue
		}
		if _, ok := byCode[ref]; !ok {
			if id, ok := byUsername[ref]; ok {
				orgs[i].LeaderExternalID = id
			}
			continue
		}
		orgs[i].LeaderExternalID = byCode[ref]
	}
}

// reconcileMembershipUsers resolves membership user references given as
// employee codes or usernames (common in per-department member lists).
func reconcileMembershipUsers(snap *domain.SyncSnapshot) {
	byCode, byUsername := userIndexes(snap.Users)
	byExt := make(map[string]struct{}, len(snap.Users))
	for _, u := range snap.Users {
		byExt[u.ExternalID] = struct{}{}
	}
	for i := range snap.Memberships {
		ref := snap.Memberships[i].UserExternalID
		if _, ok := byExt[ref]; ok {
			continue
		}
		if id, ok := byCode[ref]; ok {
			snap.Memberships[i].UserExternalID = id
		} else if id, ok := byUsername[ref]; ok {
			snap.Memberships[i].UserExternalID = id
		}
	}
}

func userIndexes(users []domain.SyncUser) (byCode, byUsername map[string]string) {
	byCode = make(map[string]string, len(users))
	byUsername = make(map[string]string, len(users))
	for _, u := range users {
		if u.Code != "" {
			if _, exists := byCode[u.Code]; !exists {
				byCode[u.Code] = u.ExternalID
			}
		}
		if u.Username != "" {
			if _, exists := byUsername[u.Username]; !exists {
				byUsername[u.Username] = u.ExternalID
			}
		}
	}
	return byCode, byUsername
}

// computePrimaryMemberships marks the only membership of a user as primary and
// derives the user's primary org from it.
func computePrimaryMemberships(snap *domain.SyncSnapshot) {
	count := make(map[string]int, len(snap.Users))
	first := make(map[string]domain.SyncMembership, len(snap.Users))
	for _, m := range snap.Memberships {
		count[m.UserExternalID]++
		if _, ok := first[m.UserExternalID]; !ok {
			first[m.UserExternalID] = m
		}
	}
	for i := range snap.Memberships {
		uid := snap.Memberships[i].UserExternalID
		if count[uid] == 1 {
			snap.Memberships[i].IsPrimary = true
		}
	}
	for i := range snap.Users {
		uid := snap.Users[i].ExternalID
		if snap.Users[i].PrimaryOrgExternalID == "" && count[uid] == 1 {
			snap.Users[i].PrimaryOrgExternalID = first[uid].OrgExternalID
		}
	}
}

// finalizeSnapshot applies cross-entity reconciliation that is useful in both
// modes (parent-by-code, leader-by-code, membership user references). All steps
// are idempotent.
func finalizeSnapshot(snap *domain.SyncSnapshot) *domain.SyncSnapshot {
	resolveOrgParents(snap.Organizations)
	reconcileOrgLeaders(snap.Organizations, snap.Users)
	reconcileMembershipUsers(snap)
	computePrimaryMemberships(snap)
	dedupeSnapshot(snap)
	return snap
}

// dedupeSnapshot collapses duplicate records carrying the same external id
// (upstreams with org-scoped person queries may return the same entity more
// than once). The first occurrence wins.
func dedupeSnapshot(snap *domain.SyncSnapshot) {
	if len(snap.Users) > 0 {
		seen := make(map[string]struct{}, len(snap.Users))
		out := snap.Users[:0]
		for _, u := range snap.Users {
			if _, dup := seen[u.ExternalID]; dup {
				continue
			}
			seen[u.ExternalID] = struct{}{}
			out = append(out, u)
		}
		snap.Users = out
	}
	if len(snap.Organizations) > 0 {
		seen := make(map[string]struct{}, len(snap.Organizations))
		out := snap.Organizations[:0]
		for _, o := range snap.Organizations {
			if _, dup := seen[o.ExternalID]; dup {
				continue
			}
			seen[o.ExternalID] = struct{}{}
			out = append(out, o)
		}
		snap.Organizations = out
	}
}

// ---------------------------------------------------------------------------
// Single-endpoint response parsing (canonical or field-mapped envelope)
// ---------------------------------------------------------------------------

// parseSnapshotResponse supports both the canonical SyncSnapshot format and custom field-mapped JSON envelopes.
func parseSnapshotResponse(body []byte, fm domain.FieldMapping, hc domain.HTTPConfig) (*domain.SyncSnapshot, string, bool, error) {
	var rawMap map[string]any
	if err := json.Unmarshal(body, &rawMap); err != nil {
		return nil, "", false, fmt.Errorf("decode json response: %w", err)
	}
	if err := checkEnvelope(rawMap, hc); err != nil {
		return nil, "", false, err
	}

	// Unwrap { "data": { ... } } if canonical fields are inside data and no custom path specified
	if _, hasOrgs := rawMap["organizations"]; !hasOrgs && fm.OrgsPath == "" && fm.UsersPath == "" {
		if dataMap, ok := rawMap["data"].(map[string]any); ok {
			rawMap = dataMap
		}
	}

	// Fast path: canonical JSON structure
	if fm.OrgsPath == "" && fm.UsersPath == "" && fm.PositionsPath == "" && fm.MembershipsPath == "" {
		reencoded, _ := json.Marshal(rawMap)
		var snap domain.SyncSnapshot
		if err := json.Unmarshal(reencoded, &snap); err != nil {
			return nil, "", false, err
		}
		if _, hasFull := rawMap["full_sync"]; !hasFull {
			snap.FullSync = true
		}
		hasMore, _ := rawMap["has_more"].(bool)
		return &snap, snap.NextCursor, hasMore, nil
	}

	// Custom field mapping path
	snap := &domain.SyncSnapshot{FullSync: true}
	if v, ok := rawMap["full_sync"].(bool); ok {
		snap.FullSync = v
	}

	usersPath := fm.UsersPath
	if usersPath == "" && hc.RecordsPath != "" {
		usersPath = hc.RecordsPath
	}
	for _, item := range extractSlice(rawMap, firstNonEmpty(fm.OrgsPath, "organizations")) {
		snap.Organizations = append(snap.Organizations, mapOrg(item, fm.OrgFields, hc.StatusValues))
	}
	for _, item := range extractSlice(rawMap, firstNonEmpty(fm.PositionsPath, "positions")) {
		snap.Positions = append(snap.Positions, domain.SyncPosition{
			ExternalID:  mappedStr(item, fm.PositionFields, "external_id", "external_id"),
			Code:        mappedStr(item, fm.PositionFields, "code", "code"),
			Name:        mappedStr(item, fm.PositionFields, "name", "name"),
			Description: mappedStr(item, fm.PositionFields, "description", "description"),
			Status:      mapStatus(mappedStr(item, fm.PositionFields, "status", "status"), hc.StatusValues),
		})
	}
	for _, item := range extractSlice(rawMap, firstNonEmpty(usersPath, "users")) {
		snap.Users = append(snap.Users, mapUser(item, fm.UserFields, hc.StatusValues))
	}
	for _, item := range extractSlice(rawMap, firstNonEmpty(fm.MembershipsPath, "memberships")) {
		snap.Memberships = append(snap.Memberships, mapMembership(item, fm.MembershipFields))
	}

	nextCursor, _ := rawMap["next_cursor"].(string)
	hasMore, _ := rawMap["has_more"].(bool)
	return snap, nextCursor, hasMore, nil
}

func extractSlice(m map[string]any, dotPath string) []map[string]any {
	var cur any = m
	for _, part := range strings.Split(dotPath, ".") {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur, ok = mm[part]
		if !ok {
			return nil
		}
	}
	arr, ok := cur.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, el := range arr {
		if em, ok := el.(map[string]any); ok {
			out = append(out, em)
		}
	}
	return out
}

// dotPathString reads a scalar from nested maps via a dot path and renders it
// as text (numbers, booleans and strings are all accepted).
func dotPathString(data map[string]any, path string) string {
	if path == "" || data == nil {
		return ""
	}
	var cur any = data
	for _, p := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur, ok = m[p]
		if !ok {
			return ""
		}
	}
	if cur == nil {
		return ""
	}
	switch v := cur.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func mappedStr(item map[string]any, mapping map[string]string, target, fallback string) string {
	key := fallback
	if mapping != nil && mapping[target] != "" {
		key = mapping[target]
	}
	if v, ok := item[key]; ok && v != nil {
		switch tv := v.(type) {
		case string:
			return tv
		case float64:
			return strconv.FormatFloat(tv, 'f', -1, 64)
		case bool:
			return strconv.FormatBool(tv)
		default:
			return fmt.Sprintf("%v", v)
		}
	}
	return ""
}

func mappedBool(item map[string]any, mapping map[string]string, target, fallback string) bool {
	key := fallback
	if mapping != nil && mapping[target] != "" {
		key = mapping[target]
	}
	switch v := item[key].(type) {
	case bool:
		return v
	case float64:
		return v == 1
	case string:
		return v == "true" || v == "1"
	}
	return false
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
