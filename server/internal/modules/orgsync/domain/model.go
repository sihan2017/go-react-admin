package domain

import (
	"context"
	"time"
)

// Canonical Sync Snapshot (Standard Group Directory Interchange Format)
type SyncOrg struct {
	ExternalID       string         `json:"external_id"`
	ParentExternalID string         `json:"parent_external_id,omitempty"`
	Code             string         `json:"code"`
	Name             string         `json:"name"`
	SortOrder        int            `json:"sort_order"`
	Status           string         `json:"status,omitempty"` // active | disabled
	LeaderExternalID string         `json:"leader_external_id,omitempty"`
	Ext              map[string]any `json:"ext,omitempty"`
}

type SyncPosition struct {
	ExternalID  string `json:"external_id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Status      string `json:"status,omitempty"`
}

type SyncUser struct {
	ExternalID           string         `json:"external_id"`
	Code                 string         `json:"code,omitempty"` // Business employee number (e.g. SyncDemo userCode)
	Username             string         `json:"username"`
	DisplayName          string         `json:"display_name"`
	Email                string         `json:"email,omitempty"`
	Phone                string         `json:"phone,omitempty"`
	AvatarURL            string         `json:"avatar_url,omitempty"`
	PrimaryOrgExternalID string         `json:"primary_org_external_id,omitempty"`
	Status               string         `json:"status,omitempty"` // active | disabled
	Ext                  map[string]any `json:"ext,omitempty"`
}

type SyncMembership struct {
	UserExternalID     string `json:"user_external_id"`
	OrgExternalID      string `json:"org_external_id"`
	PositionExternalID string `json:"position_external_id,omitempty"`
	IsPrimary          bool   `json:"is_primary"`
	IsLeader           bool   `json:"is_leader"`
}

type SyncSnapshot struct {
	Version       string           `json:"version,omitempty"`
	FullSync      bool             `json:"full_sync"`
	NextCursor    string           `json:"next_cursor,omitempty"`
	Organizations []SyncOrg        `json:"organizations"`
	Positions     []SyncPosition   `json:"positions"`
	Users         []SyncUser       `json:"users"`
	Memberships   []SyncMembership `json:"memberships"`
}

// HTTPConfig describes how to pull a directory snapshot from an upstream HTTP API.
// Endpoint is the users (persons) endpoint. OrgsEndpoint / MembersEndpoint optionally
// enable the multi-endpoint mode used by OA systems that expose separate department
// and membership APIs (e.g. SyncDemo, WeCom, DingTalk style directories).
type HTTPConfig struct {
	PreviewLimit   int    `json:"preview_limit,omitempty"`
	Endpoint       string `json:"endpoint"`
	Method         string `json:"method,omitempty"` // GET | POST
	AuthType       string `json:"auth_type"`        // none | bearer | api_key | basic | oauth2_client_credentials | hmac
	Token          string `json:"token,omitempty"`
	HeaderName     string `json:"header_name,omitempty"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	OAuth2TokenURL string `json:"oauth2_token_url,omitempty"`
	OAuth2ClientID string `json:"oauth2_client_id,omitempty"`
	OAuth2Secret   string `json:"oauth2_client_secret,omitempty"`
	OAuth2Scope    string `json:"oauth2_scope,omitempty"`
	// Non-standard client-credentials endpoints (e.g. SyncDemo ACC): custom grant
	// type, extra form fields, extra headers and response envelope paths.
	OAuth2GrantType   string            `json:"oauth2_grant_type,omitempty"`  // default client_credentials
	OAuth2ExtraForm   map[string]string `json:"oauth2_extra_form,omitempty"`  // e.g. {"protocol_type":"OAuth2.0"}
	OAuth2Headers     map[string]string `json:"oauth2_headers,omitempty"`     // e.g. {"TenantId":"..."}
	OAuth2TokenPath   string            `json:"oauth2_token_path,omitempty"`  // default access_token
	OAuth2ExpiryPath  string            `json:"oauth2_expiry_path,omitempty"` // default expires_in
	OAuth2ExpiryUnit  string            `json:"oauth2_expiry_unit,omitempty"` // s (default) | ms
	HMACSecret        string            `json:"hmac_secret,omitempty"`
	PaginationType    string            `json:"pagination_type,omitempty"` // none | page | offset | cursor
	PageParam         string            `json:"page_param,omitempty"`
	SizeParam         string            `json:"size_param,omitempty"`
	PageSize          int               `json:"page_size,omitempty"`
	PaginationInBody  bool              `json:"pagination_in_body,omitempty"` // page/size params go into the JSON body
	CursorParam       string            `json:"cursor_param,omitempty"`
	CursorPath        string            `json:"cursor_path,omitempty"`
	UpdatedSinceParam string            `json:"updated_since_param,omitempty"`
	// RequestBody holds fixed JSON body fields merged into every users-endpoint
	// request (e.g. SyncDemo requires {"userCodeOrName":"","showChild":true}).
	RequestBody map[string]any    `json:"request_body,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	// Response envelope: business success code and record locations.
	SuccessPath  string `json:"success_path,omitempty"`  // e.g. "code"; empty means HTTP status only
	SuccessValue string `json:"success_value,omitempty"` // e.g. "0"
	RecordsPath  string `json:"records_path,omitempty"`  // users records, e.g. "data.records"
	TotalPath    string `json:"total_path,omitempty"`    // e.g. "data.total"; used for completeness checks
	// StatusValues maps upstream status codes to active|disabled, e.g. {"1":"active","2":"disabled"}.
	StatusValues map[string]string `json:"status_values,omitempty"`
	// Optional separate endpoints for departments and per-department memberships.
	OrgsEndpoint       string           `json:"orgs_endpoint,omitempty"`
	OrgsMethod         string           `json:"orgs_method,omitempty"`
	OrgsRequestBody    map[string]any   `json:"orgs_request_body,omitempty"`
	OrgsRecordsPath    string           `json:"orgs_records_path,omitempty"` // e.g. "data"
	OrgsOptions        *EndpointOptions `json:"orgs_options,omitempty"`
	MembersEndpoint    string           `json:"members_endpoint,omitempty"`
	MembersMethod      string           `json:"members_method,omitempty"`
	MembersRequestBody map[string]any   `json:"members_request_body,omitempty"`
	MembersRecordsPath string           `json:"members_records_path,omitempty"` // e.g. "data"
	MembersOptions     *EndpointOptions `json:"members_options,omitempty"`
	MembersOrgField    string           `json:"members_org_field,omitempty"`    // field receiving the org code, e.g. "orgCodes"
	MembersOrgInBody   bool             `json:"members_org_in_body,omitempty"`  // false -> query param
	MembersOrgAsArray  bool             `json:"members_org_as_array,omitempty"` // wrap the org code as a single-element array
	TimeoutSeconds     int              `json:"timeout_seconds,omitempty"`
}

// EndpointOptions overrides the response and paging settings for a secondary
// endpoint. An absent override inherits the legacy success code and statuses,
// with pagination disabled.
type EndpointOptions struct {
	SuccessPath      string            `json:"success_path,omitempty"`
	SuccessValue     string            `json:"success_value,omitempty"`
	StatusValues     map[string]string `json:"status_values,omitempty"`
	PaginationType   string            `json:"pagination_type,omitempty"` // none | page | offset | cursor
	PaginationInBody bool              `json:"pagination_in_body,omitempty"`
	PageParam        string            `json:"page_param,omitempty"` // page number or offset parameter
	SizeParam        string            `json:"size_param,omitempty"`
	PageSize         int               `json:"page_size,omitempty"`
	TotalPath        string            `json:"total_path,omitempty"`
	CursorParam      string            `json:"cursor_param,omitempty"`
	CursorPath       string            `json:"cursor_path,omitempty"`
}

// FieldMapping maps upstream JSON paths to standard snapshot paths when upstream doesn't already use standard schema.
// Mapping values may also use the "ext." prefix (e.g. "ext.sex": "sex") to carry
// arbitrary source fields into the entity's Ext JSONB field.
type FieldMapping struct {
	OrgsPath         string            `json:"orgs_path,omitempty"`        // e.g. "data.departments"
	PositionsPath    string            `json:"positions_path,omitempty"`   // e.g. "data.positions"
	UsersPath        string            `json:"users_path,omitempty"`       // e.g. "data.employees"
	MembershipsPath  string            `json:"memberships_path,omitempty"` // e.g. "data.memberships"
	OrgFields        map[string]string `json:"org_fields,omitempty"`
	PositionFields   map[string]string `json:"position_fields,omitempty"`
	UserFields       map[string]string `json:"user_fields,omitempty"`
	MembershipFields map[string]string `json:"membership_fields,omitempty"`
}

type SyncConfig struct {
	ID              string       `json:"id"`
	TenantID        string       `json:"tenant_id"`
	Name            string       `json:"name"`
	SourceType      string       `json:"source_type"` // http | file
	Enabled         bool         `json:"enabled"`
	CronExpr        string       `json:"cron_expr"`
	DefaultRole     string       `json:"default_role"`     // user (default) | admin
	SafetyThreshold float64      `json:"safety_threshold"` // e.g. 0.20 (20%)
	HTTPConfig      HTTPConfig   `json:"http_config"`
	FieldMapping    FieldMapping `json:"field_mapping"`
	LastCursor      string       `json:"last_cursor"`
	LastSyncedAt    *time.Time   `json:"last_synced_at,omitempty"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

type DiffEntityCounts struct {
	Create  int `json:"create"`
	Update  int `json:"update"`
	Disable int `json:"disable"`
	Total   int `json:"total"`
}

type DiffItem struct {
	Entity     string `json:"entity"` // org | position | user
	Action     string `json:"action"` // create | update | disable
	ExternalID string `json:"external_id"`
	Name       string `json:"name"`
	Detail     string `json:"detail,omitempty"`
}

type DiffReport struct {
	Orgs          DiffEntityCounts `json:"orgs"`
	Positions     DiffEntityCounts `json:"positions"`
	Users         DiffEntityCounts `json:"users"`
	DisabledRatio float64          `json:"disabled_ratio"`
	ThresholdHit  bool             `json:"threshold_hit"`
	Items         []DiffItem       `json:"items"`
}

type SyncRun struct {
	ID          string         `json:"id"`
	TenantID    string         `json:"tenant_id"`
	ConfigID    string         `json:"config_id"`
	TriggerType string         `json:"trigger_type"` // manual | cron | upload
	DryRun      bool           `json:"dry_run"`
	Status      string         `json:"status"` // running | completed | pending_approval | failed | rejected
	Summary     map[string]any `json:"summary"`
	DiffReport  DiffReport     `json:"diff_report"`
	Snapshot    *SyncSnapshot  `json:"snapshot,omitempty"`
	ErrorMsg    string         `json:"error_msg,omitempty"`
	StartedAt   time.Time      `json:"started_at"`
	FinishedAt  *time.Time     `json:"finished_at,omitempty"`
}

// Source abstracts where enterprise directory snapshots come from (HTTPSource primary, File/Payload fallback).
type Source interface {
	Fetch(ctx context.Context, cfg SyncConfig) (*SyncSnapshot, error)
}

type PreviewItem struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type Preview struct {
	Limit              int           `json:"limit"`
	Organizations      []PreviewItem `json:"organizations"`
	Users              []PreviewItem `json:"users"`
	MembershipsSkipped bool          `json:"memberships_skipped"`
}

type Repository interface {
	ListConfigs(ctx context.Context, tenantID string) ([]SyncConfig, error)
	FindConfigByID(ctx context.Context, tenantID, id string) (*SyncConfig, error)
	SaveConfig(ctx context.Context, cfg *SyncConfig) error
	DeleteConfig(ctx context.Context, tenantID, id string) error

	CreateRun(ctx context.Context, run *SyncRun) error
	UpdateRun(ctx context.Context, run *SyncRun) error
	FindRunByID(ctx context.Context, tenantID, id string) (*SyncRun, error)
	ListRuns(ctx context.Context, tenantID, configID string, limit int) ([]SyncRun, error)
}
