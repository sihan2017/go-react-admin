package domain

import (
	"context"
	"sync"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

type PermType string

const (
	PermMenu   PermType = "menu"
	PermAction PermType = "action"
	PermAPI    PermType = "api"
)

type DataScope string

const (
	ScopeAll            DataScope = "ALL"
	ScopeOrgAndChildren DataScope = "ORG_AND_CHILDREN"
	ScopeOrgOnly        DataScope = "ORG_ONLY"
	ScopeCustomOrgs     DataScope = "CUSTOM_ORGS"
	ScopeSelf           DataScope = "SELF"
)

// DataScopeRank determines broadest scope when merging multiple roles.
func DataScopeRank(s DataScope) int {
	switch s {
	case ScopeAll:
		return 5
	case ScopeOrgAndChildren:
		return 4
	case ScopeCustomOrgs:
		return 3
	case ScopeOrgOnly:
		return 2
	case ScopeSelf:
		return 1
	default:
		return 0
	}
}

const (
	RoleSuperAdmin = "super_admin"
	RoleAdmin      = "admin"
	RoleUser       = "user"
)

// PermissionDef is a code-declared permission synced into DB on startup.
type PermissionDef struct {
	Code            string      `json:"code"`
	Name            string      `json:"name"`
	NameEn          string      `json:"name_en,omitempty"`
	Type            PermType    `json:"type"`
	ResourceType    string      `json:"resource_type"`
	ParentCode      string      `json:"parent_code"`
	MenuPath        string      `json:"menu_path"`
	MenuIcon        string      `json:"menu_icon"`
	SortOrder       int         `json:"sort_order"`
	Description     string      `json:"description"`
	TitleKey        string      `json:"title_key,omitempty"`
	PageRequires    string      `json:"required_permission,omitempty"`
	PageRequiresAny []string    `json:"required_any_permissions,omitempty"`
	ActionCode      string      `json:"action_code,omitempty"`   // Associated business action for a button or block.
	ScopeOptions    []DataScope `json:"scope_options,omitempty"` // For an action enforced by AccessPlan.
}

// ResourceTypeDef supports static modules and dynamic Phase 2 meta models.
type ResourceTypeDef struct {
	Name          string `json:"name"`
	DisplayName   string `json:"display_name"`
	DisplayNameEn string `json:"display_name_en,omitempty"`
	Description   string `json:"description"`
	Dynamic       bool   `json:"dynamic"`
}

// Registry maintains code-declared permissions and resource types.
type Registry struct {
	mu             sync.RWMutex
	perms          map[string]PermissionDef
	permOrder      []string
	resourceTypes  map[string]ResourceTypeDef
	endpoints      map[string]Endpoint
	endpointRoutes map[string]string
	fields         map[string]FieldDef
}

func NewRegistry() *Registry {
	return &Registry{
		perms:          make(map[string]PermissionDef),
		resourceTypes:  make(map[string]ResourceTypeDef),
		endpoints:      make(map[string]Endpoint),
		endpointRoutes: make(map[string]string),
		fields:         make(map[string]FieldDef),
	}
}

func (r *Registry) RegisterPermission(defs ...PermissionDef) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range defs {
		if _, exists := r.perms[d.Code]; !exists {
			r.permOrder = append(r.permOrder, d.Code)
		}
		r.perms[d.Code] = d
	}
}

func (r *Registry) RegisterResourceType(defs ...ResourceTypeDef) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range defs {
		r.resourceTypes[d.Name] = d
	}
}

func (r *Registry) AllPermissions() []PermissionDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]PermissionDef, 0, len(r.permOrder))
	for _, code := range r.permOrder {
		out = append(out, r.perms[code])
	}
	return out
}

func (r *Registry) AllResourceTypes() []ResourceTypeDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ResourceTypeDef, 0, len(r.resourceTypes))
	for _, rt := range r.resourceTypes {
		out = append(out, rt)
	}
	return out
}

func (r *Registry) ResourceType(key string) ResourceTypeDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.resourceTypes[key]
}

type Role struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	IsBuiltin    bool      `json:"is_builtin"`
	IsImmutable  bool      `json:"is_immutable"`
	DataScope    DataScope `json:"data_scope"`
	CustomOrgIDs []string  `json:"custom_org_ids"`
	Status       string    `json:"status"`
	Permissions  []string  `json:"permissions"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type RoleBinding struct {
	ID              string         `json:"id"`
	TenantID        string         `json:"tenant_id"`
	SubjectKind     principal.Kind `json:"subject_kind"`
	SubjectID       string         `json:"subject_id"`
	RoleID          string         `json:"role_id"`
	ScopeOrgID      *string        `json:"scope_org_id,omitempty"`
	IncludeChildren bool           `json:"include_children"`
	ExpiresAt       *time.Time     `json:"expires_at,omitempty"`
	Source          string         `json:"source"`
	GrantedBy       string         `json:"granted_by,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
}

type BindingWithRole struct {
	Binding RoleBinding `json:"binding"`
	Role    Role        `json:"role"`
}

type ResourceRef struct {
	Type  string            `json:"type"`
	ID    string            `json:"id"`
	Attrs map[string]string `json:"attrs,omitempty"`
}

type StageTrace struct {
	Stage   string `json:"stage"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
}

// Decision provides an explainable authorization result for audit and the Simulator UI.
type Decision struct {
	Allowed            bool         `json:"allowed"`
	Reason             string       `json:"reason"`
	MatchedRole        string       `json:"matched_role,omitempty"`
	MatchedRule        string       `json:"matched_rule,omitempty"`
	EffectiveDataScope DataScope    `json:"effective_data_scope,omitempty"`
	Trace              []StageTrace `json:"trace"`
}

// DataFilter translates effective DataScope into a query filter for repository layers.
type DataFilter struct {
	AllowAll  bool
	SelfOnly  bool
	OwnerID   string
	OrgIDs    []string
	DataScope DataScope
}

// Authorizer is the single readable authorization port (replacing Casbin).
type Authorizer interface {
	Check(ctx context.Context, p principal.Principal, action string, res ResourceRef) (Decision, error)
	Filter(ctx context.Context, p principal.Principal, action, resourceType string) (DataFilter, error)
}

// OrgHierarchyReader decouples authz from org module internals.
type OrgHierarchyReader interface {
	ListSubtreeIDs(ctx context.Context, tenantID, orgID string) ([]string, error)
	IsOrgLeader(ctx context.Context, tenantID, userID, orgID string) (bool, error)
}

// SubjectSummary represents lightweight identity/org labels for RoleBinding display.
type SubjectSummary struct {
	Code     string `json:"code,omitempty"`
	Name     string `json:"name,omitempty"`
	Username string `json:"username,omitempty"`
}

// BindingLookup resolves subject and org display labels for role bindings without coupling authz to org tables.
type BindingLookup interface {
	LookupUsers(ctx context.Context, tenantID string, userIDs []string) (map[string]SubjectSummary, error)
	LookupOrgs(ctx context.Context, tenantID string, orgIDs []string) (map[string]SubjectSummary, error)
}

// RoleRepository persists roles and permission assignments.
type RoleRepository interface {
	SyncPermissions(ctx context.Context, defs []PermissionDef) error
	ListPermissions(ctx context.Context) ([]PermissionDef, error)
	CreateRole(ctx context.Context, r *Role) error
	UpdateRole(ctx context.Context, r *Role) error
	DeleteRole(ctx context.Context, tenantID, id string) error
	FindRoleByID(ctx context.Context, tenantID, id string) (*Role, error)
	FindRoleByCode(ctx context.Context, tenantID, code string) (*Role, error)
	ListRoles(ctx context.Context, tenantID string) ([]Role, error)
	ReplaceRolePermissions(ctx context.Context, roleID string, codes []string) error
	CreateBinding(ctx context.Context, b *RoleBinding) error
	BulkCreateBindings(ctx context.Context, bindings []*RoleBinding) error
	DeleteBinding(ctx context.Context, tenantID, id string) error
	ListBindingsBySubject(ctx context.Context, tenantID string, kind principal.Kind, subjectID string) ([]BindingWithRole, error)
	ListBindingsByRole(ctx context.Context, tenantID, roleID string) ([]RoleBinding, error)
	ListBindingsByRolePaged(ctx context.Context, tenantID, roleID string, offset, limit int) ([]RoleBinding, int64, error)
	ListRoleCodesBySubjects(ctx context.Context, tenantID string, kind principal.Kind, subjectIDs []string) (map[string][]string, error)
}
