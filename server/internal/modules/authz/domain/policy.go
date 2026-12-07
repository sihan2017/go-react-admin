package domain

import (
	"context"
	"slices"
	"time"
)

const (
	PermButton PermType = "button"
	PermBlock  PermType = "block"
)

type PreviewTarget string

const (
	PreviewUser         PreviewTarget = "user"
	PreviewOrganization PreviewTarget = "organization"
)

type Endpoint struct {
	Key           string        `json:"key"`
	Method        string        `json:"method"`
	Path          string        `json:"path"`
	RouteTemplate string        `json:"-"` // Shared Gin route for a model-specific endpoint.
	Action        string        `json:"action_code"`
	ResourceType  string        `json:"resource_type"`
	PreviewTarget PreviewTarget `json:"preview_target,omitempty"`
	ScopeManaged  bool          `json:"scope_managed,omitempty"`
	SuperOnly     bool          `json:"super_only,omitempty"`
}

func (e Endpoint) Permission() string { return "api:" + e.Key }

func (e Endpoint) RoutePath() string {
	if e.RouteTemplate != "" {
		return e.RouteTemplate
	}
	return e.Path
}

type FieldDef struct {
	WriteOnly    bool     `json:"write_only,omitempty"`
	Key          string   `json:"key"`
	ResourceType string   `json:"resource_type"`
	Name         string   `json:"name"`
	TitleKey     string   `json:"title_key,omitempty"`
	ParentCode   string   `json:"parent_code"`
	WriteActions []string `json:"write_actions"`
}

func (r *Registry) RegisterEndpoint(e Endpoint, name, parent string) {
	r.registerEndpoint(e, PermissionDef{Name: name, ParentCode: parent}, false)
}

// RegisterDynamicEndpoint refreshes a published model's catalog entry without changing its key.
func (r *Registry) RegisterDynamicEndpoint(e Endpoint, name, nameEn, parent string) {
	r.registerEndpoint(e, PermissionDef{Name: name, NameEn: nameEn, ParentCode: parent}, true)
}

func (r *Registry) registerEndpoint(e Endpoint, permission PermissionDef, dynamic bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if dynamic && !r.resourceTypes[e.ResourceType].Dynamic {
		panic("authorization endpoint requires a dynamic resource: " + e.Key)
	}
	if existing, exists := r.endpoints[e.Key]; exists && (!dynamic || existing != e) {
		panic("duplicate authorization endpoint: " + e.Key)
	}
	action, found := r.perms[e.Action]
	if !found || action.Type != PermAction || (e.ScopeManaged && (action.ResourceType != e.ResourceType || len(action.ScopeOptions) == 0)) {
		panic("authorization endpoint requires a compatible business action: " + e.Key)
	}
	route := e.Method + " " + e.Path
	if previous, exists := r.endpointRoutes[route]; exists && (!dynamic || previous != e.Key) {
		panic("duplicate authorization route: " + route)
	}
	r.endpointRoutes[route] = e.Key
	r.endpoints[e.Key] = e
	permission.Code, permission.Type, permission.ResourceType = e.Permission(), PermAPI, e.ResourceType
	if _, exists := r.perms[permission.Code]; !exists {
		r.permOrder = append(r.permOrder, permission.Code)
	}
	r.perms[permission.Code] = permission
}

func (r *Registry) UnregisterDynamicResource(resource string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.resourceTypes[resource].Dynamic {
		return
	}
	delete(r.resourceTypes, resource)
	for key, endpoint := range r.endpoints {
		if endpoint.ResourceType == resource {
			delete(r.endpoints, key)
			delete(r.endpointRoutes, endpoint.Method+" "+endpoint.Path)
		}
	}
	r.permOrder = slices.DeleteFunc(r.permOrder, func(code string) bool {
		if r.perms[code].ResourceType != resource {
			return false
		}
		delete(r.perms, code)
		return true
	})
}

func (r *Registry) Endpoint(key string) (Endpoint, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, found := r.endpoints[key]
	return e, found
}

// EndpointForRoute uses Gin's route template and never a caller-supplied URL.
func (r *Registry) EndpointForRoute(method, path string) (Endpoint, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, found := r.endpoints[r.endpointRoutes[method+" "+path]]
	return e, found
}

// PageResources declares executable endpoints and optional UI controls for a menu.
// Controls use their own permission codes and are enforced by the frontend.
func (r *Registry) RegisterPageResources(menu string, endpoints []PageEndpoint, controls ...PageControl) {
	for _, resource := range endpoints {
		r.RegisterEndpoint(Endpoint{Key: resource.Key, Method: resource.Method, Path: "/api/v1" + resource.Path,
			Action: resource.Action, ResourceType: resource.ResourceType, SuperOnly: resource.SuperOnly}, resource.Name, menu)
	}
	for _, control := range controls {
		r.RegisterPermission(PermissionDef{Code: "ui:" + control.Key, Name: control.Name, Type: control.Type,
			TitleKey: control.TitleKey, ParentCode: menu, ActionCode: control.Action})
	}
}

type PageEndpoint struct {
	Key, Method, Path, Action, ResourceType, Name string
	SuperOnly                                     bool
}

type PageControl struct {
	Key, Name, TitleKey, Action string
	Type                        PermType
}

func (r *Registry) Endpoints() []Endpoint {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Endpoint, 0, len(r.endpoints))
	for _, e := range r.endpoints {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b Endpoint) int { return compareStrings(a.Key, b.Key) })
	return out
}

func compareStrings(a, b string) int {
	if a == b {
		return 0
	}
	if a < b {
		return -1
	}
	return 1
}

func (r *Registry) RegisterFields(fields ...FieldDef) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range fields {
		r.fields[f.Key] = f
	}
}

func (r *Registry) Fields() []FieldDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]FieldDef, 0, len(r.fields))
	for _, f := range r.fields {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b FieldDef) int { return compareStrings(a.Key, b.Key) })
	return out
}

type DataRule struct {
	ResourceType string    `json:"resource_type"`
	Action       string    `json:"action_code"`
	Scope        DataScope `json:"scope_kind"`
	OrgIDs       []string  `json:"custom_org_ids,omitempty"`
}

type ReadMode string

const (
	FieldHidden ReadMode = "hidden"
	FieldMasked ReadMode = "masked"
	FieldPlain  ReadMode = "plain"
)

func (m ReadMode) rank() int {
	switch m {
	case FieldPlain:
		return 2
	case FieldMasked:
		return 1
	default:
		return 0
	}
}

type FieldRule struct {
	Key          string   `json:"field_key"`
	ReadMode     ReadMode `json:"read_mode"`
	WriteActions []string `json:"write_actions"`
}

type RolePolicy struct {
	Version     int64       `json:"policy_version"`
	Permissions []string    `json:"permission_codes"`
	DataRules   []DataRule  `json:"data_rules"`
	FieldRules  []FieldRule `json:"field_rules"`
}

type OrgState struct {
	Exists bool
	Active bool
}

type UserState struct {
	Exists       bool
	Active       bool
	PrimaryOrgID string
}

// IdentityReader supplies live authorization attributes from the organization application.
type IdentityReader interface {
	AuthorizationUser(context.Context, string, string) (UserState, error)
	AuthorizationOrg(context.Context, string, string) (OrgState, error)
	AuthorizationSubtreeIDs(context.Context, string, string) ([]string, error)
}

type AuditChange struct {
	Revision     int64
	Action       string
	ResourceType string
	ResourceID   string
	Before       any
	After        any
}

type MenuOverride struct {
	Code      string            `json:"code"`
	Parent    string            `json:"parent_code"`
	Titles    map[string]string `json:"title_overrides"`
	SortOrder int               `json:"sort_order"`
	Enabled   bool              `json:"enabled"`
}

type BindingSearch struct {
	SubjectID, RoleID, OrgID, Source, Status string
	Offset, Limit                            int
	At                                       time.Time
}

type PolicyRepository interface {
	SearchUserBindings(ctx context.Context, tenant string, search BindingSearch, plan AccessPlan) ([]BindingWithRole, int64, error)
	LoadPolicies(ctx context.Context, tenant string, ids []string) (map[string]RolePolicy, error)
	SavePolicyRules(ctx context.Context, tenant, roleID string, p RolePolicy) error
	FindBinding(ctx context.Context, tenant, id string) (*RoleBinding, error)
	LoadMenus(ctx context.Context, tenant string) ([]MenuOverride, error)
	SaveMenus(ctx context.Context, tenant string, nodes []MenuOverride) error
	Revision(ctx context.Context, tenant string) (int64, error)
	LockRevision(ctx context.Context, tenant string, write bool) (int64, error)
	BumpRevision(ctx context.Context, tenant string) error
}

type Record struct {
	ID      string
	OrgID   string
	OwnerID string
}

// A nil dimension admits any value. A populated dimension requires an exact match.
// The plan is an OR of clauses, each of which is an AND of its dimensions.
type RowClause struct {
	UserIDs  []string
	OrgIDs   []string
	OwnerIDs []string
}

func (c RowClause) Matches(row Record) bool {
	return (c.UserIDs == nil || slices.Contains(c.UserIDs, row.ID)) &&
		(c.OrgIDs == nil || slices.Contains(c.OrgIDs, row.OrgID)) &&
		(c.OwnerIDs == nil || slices.Contains(c.OwnerIDs, row.OwnerID))
}

func (c RowClause) Intersect(other RowClause) RowClause {
	return RowClause{UserIDs: intersectIDs(c.UserIDs, other.UserIDs), OrgIDs: intersectIDs(c.OrgIDs, other.OrgIDs), OwnerIDs: intersectIDs(c.OwnerIDs, other.OwnerIDs)}
}

func intersectIDs(a, b []string) []string {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	out := make([]string, 0, len(a))
	for _, id := range a {
		if slices.Contains(b, id) {
			out = append(out, id)
		}
	}
	return out
}

func (c RowClause) Possible() bool {
	return (c.UserIDs == nil || len(c.UserIDs) > 0) && (c.OrgIDs == nil || len(c.OrgIDs) > 0) &&
		(c.OwnerIDs == nil || len(c.OwnerIDs) > 0)
}

type FieldAccess struct {
	ReadMode ReadMode `json:"read_mode"`
	Writable bool     `json:"writable"`
}

type AccessBranch struct {
	Clause     RowClause
	BindingIDs []string
	Fields     map[string]FieldAccess
}

type AccessPlan struct {
	Admitted bool
	Branches []AccessBranch
}

func (p AccessPlan) Allows(row Record) bool {
	return p.AllowsTogether(row, row)
}

// A transfer must satisfy both rows in a single branch.
func (p AccessPlan) AllowsTogether(source, target Record) bool {
	return slices.ContainsFunc(p.Branches, func(b AccessBranch) bool {
		return b.Clause.Matches(source) && b.Clause.Matches(target)
	})
}

func (p AccessPlan) Field(row Record, key string) FieldAccess {
	out := FieldAccess{ReadMode: FieldHidden}
	for _, branch := range p.Branches {
		if branch.Clause.Matches(row) {
			access := branch.Fields[key]
			if access.ReadMode.rank() > out.ReadMode.rank() {
				out.ReadMode = access.ReadMode
			}
			out.Writable = out.Writable || access.Writable
		}
	}
	return out
}

func (p AccessPlan) Intersect(other AccessPlan) AccessPlan {
	out := AccessPlan{Admitted: p.Admitted && other.Admitted}
	if !out.Admitted {
		return out
	}
	for _, a := range p.Branches {
		for _, b := range other.Branches {
			clause := a.Clause.Intersect(b.Clause)
			if !clause.Possible() {
				continue
			}
			fields := make(map[string]FieldAccess, len(a.Fields))
			for key, av := range a.Fields {
				bv := b.Fields[key]
				if bv.ReadMode.rank() < av.ReadMode.rank() {
					av.ReadMode = bv.ReadMode
				}
				av.Writable = av.Writable && bv.Writable
				fields[key] = av
			}
			ids := append(slices.Clone(a.BindingIDs), b.BindingIDs...)
			out.Branches = append(out.Branches, AccessBranch{Clause: clause, BindingIDs: ids, Fields: fields})
		}
	}
	return out
}

func (b RoleBinding) ActiveAt(now time.Time, role Role) bool {
	return (role.Status == "" || role.Status == "active") && (b.ExpiresAt == nil || now.Before(*b.ExpiresAt))
}
