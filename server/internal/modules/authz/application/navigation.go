package application

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

type MenuNode struct {
	Code      string            `json:"code"`
	Name      string            `json:"name"`
	TitleKey  string            `json:"title_key,omitempty"`
	Path      string            `json:"path"`
	Icon      string            `json:"icon"`
	RouteKey  string            `json:"route_key"`
	Children  []MenuNode        `json:"children,omitempty"`
	SortOrder int               `json:"sort_order"`
	Titles    map[string]string `json:"title_overrides,omitempty"`
}

type MenuConfigNode struct {
	domain.MenuOverride
	Name                   string   `json:"name"`
	TitleKey               string   `json:"title_key,omitempty"`
	RouteKey               string   `json:"route_key"`
	Path                   string   `json:"path"`
	Icon                   string   `json:"icon"`
	RequiredPermission     string   `json:"required_permission,omitempty"`
	RequiredAnyPermissions []string `json:"required_any_permissions,omitempty"`
	OpenToAuthenticated    bool     `json:"open_to_authenticated,omitempty"`
}

type MenuConfig struct {
	Revision int64            `json:"authorization_revision"`
	Nodes    []MenuConfigNode `json:"nodes"`
}

type SubjectCapabilities struct {
	EndpointFields map[string]map[string]domain.FieldAccess `json:"endpoint_fields,omitempty"`
	Roles          []string                                 `json:"roles"`
	Permissions    []string                                 `json:"permissions"`
	Menus          []MenuNode                               `json:"menus"`
	IsSuper        bool                                     `json:"is_super_admin"`
	Revision       int64                                    `json:"authorization_revision"`
	ValidUntil     *time.Time                               `json:"valid_until"`
	PageAccess     []string                                 `json:"page_access"`
	CreateContext  *CreateContext                           `json:"create_context,omitempty"`
}

type CreateContext struct {
	Allowed bool                          `json:"allowed"`
	Fields  map[string]domain.FieldAccess `json:"fields"`
}

func (s *AuthzService) menuDefaults() map[string]MenuConfigNode {
	defaults := map[string]MenuConfigNode{
		"menu:workspace": {MenuOverride: domain.MenuOverride{Code: "menu:workspace", Enabled: true, SortOrder: 1}, Name: "概览", TitleKey: "nav.overview"},
		"menu:meta":      {MenuOverride: domain.MenuOverride{Code: "menu:meta", Enabled: true, SortOrder: 40}, Name: "动态模型", TitleKey: "nav.metaGroup"},
		"menu:settings":  {MenuOverride: domain.MenuOverride{Code: "menu:settings", Parent: "menu:system", Enabled: true, SortOrder: 99}, Name: "个人设置", TitleKey: "nav.settings", RouteKey: "settings", Path: "/settings", Icon: "Settings", OpenToAuthenticated: true},
	}
	for _, d := range s.registry.AllPermissions() {
		if d.Type != domain.PermMenu {
			continue
		}
		node := MenuConfigNode{
			MenuOverride: domain.MenuOverride{Code: d.Code, Parent: d.ParentCode, Enabled: true, SortOrder: d.SortOrder},
			Name:         d.Name, TitleKey: d.TitleKey, Path: d.MenuPath, Icon: d.MenuIcon, RequiredPermission: d.PageRequires, RequiredAnyPermissions: d.PageRequiresAny,
		}
		if d.MenuPath != "" {
			node.RouteKey = strings.TrimPrefix(d.Code, "menu:")
		}
		defaults[d.Code] = node
	}
	return defaults
}

func (s *AuthzService) MenuConfiguration(ctx context.Context, tenant string) (MenuConfig, error) {
	out := MenuConfig{Nodes: []MenuConfigNode{}}
	defaults := s.menuDefaults()
	rows, err := s.policies.LoadMenus(ctx, tenant)
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		if node, known := defaults[row.Code]; known {
			if _, parentExists := defaults[row.Parent]; !parentExists {
				row.Parent = ""
			}
			titles := make(map[string]string, len(row.Titles))
			for locale, title := range row.Titles {
				if title = strings.TrimSpace(title); title != "" {
					titles[locale] = title
				}
			}
			row.Titles = titles
			node.MenuOverride = row
			defaults[row.Code] = node
		}
	}
	for _, v := range defaults {
		out.Nodes = append(out.Nodes, v)
	}
	slices.SortFunc(out.Nodes, func(a, b MenuConfigNode) int {
		return cmp.Or(cmp.Compare(a.SortOrder, b.SortOrder), cmp.Compare(a.Code, b.Code))
	})
	out.Revision, err = s.policies.Revision(ctx, tenant)
	return out, err
}

func (s *AuthzService) SaveMenuConfiguration(ctx context.Context, p principal.Principal, expected int64, values []domain.MenuOverride) (MenuConfig, error) {
	tenant := p.EffectiveTenant()
	var out MenuConfig
	err := s.WithAuthorizationLock(ctx, tenant, true, func(tx context.Context, rev int64) error {
		if err := s.RequireSuper(tx, p, MenuWrite); err != nil {
			return err
		}
		if expected != rev {
			return apperr.Conflict("the menu configuration has changed")
		}
		defaults := s.menuDefaults()
		parents := map[string]string{}
		if len(values) != len(defaults) {
			return apperr.Validation("submit all registered menu nodes")
		}
		for _, node := range values {
			_, exists := defaults[node.Code]
			_, duplicate := parents[node.Code]
			if !exists || duplicate {
				return apperr.Validation("unknown or duplicate menu node")
			}
			if node.Parent != "" {
				parent, known := defaults[node.Parent]
				if !known || parent.RouteKey != "" {
					return apperr.Validation("the parent must be a menu group")
				}
			}
			for key, title := range node.Titles {
				if (key != "zh-CN" && key != "en-US") || len([]rune(title)) > 100 {
					return apperr.Validation("invalid menu title")
				}
			}
			parents[node.Code] = node.Parent
		}
		for start := range parents {
			seen := map[string]bool{}
			for parent := start; parent != ""; parent = parents[parent] {
				if seen[parent] {
					return apperr.Validation("menu groups cannot contain a cycle")
				}
				seen[parent] = true
			}
		}
		before, err := s.MenuConfiguration(tx, tenant)
		if err != nil {
			return err
		}
		if err := s.policies.SaveMenus(tx, tenant, values); err != nil {
			return err
		}
		out, err = s.MenuConfiguration(tx, tenant)
		if err != nil {
			return err
		}
		out.Revision = rev + 1
		return s.RecordChange(tx, p, domain.AuditChange{Action: "authz.menus.updated", ResourceType: "authz.menu", Before: before, After: out})
	})
	return out, err
}

func (s *AuthzService) GetSubjectCapabilities(ctx context.Context, p principal.Principal) (*SubjectCapabilities, error) {
	return s.Capabilities(ctx, p, "")
}

func (s *AuthzService) Capabilities(ctx context.Context, p principal.Principal, createOrg string) (*SubjectCapabilities, error) {
	var out *SubjectCapabilities
	err := s.WithAuthorizationLock(ctx, p.EffectiveTenant(), false, func(tx context.Context, rev int64) error {
		var err error
		out, err = s.capabilities(tx, p, createOrg, rev)
		return err
	})
	return out, err
}

func (s *AuthzService) capabilities(ctx context.Context, p principal.Principal, createOrg string, rev int64) (*SubjectCapabilities, error) {
	session, err := s.Session(ctx, p)
	if err != nil {
		return nil, err
	}
	if !session.active {
		return nil, apperr.Unauthorized("account is not active")
	}
	out := &SubjectCapabilities{Menus: []MenuNode{}, PageAccess: []string{}, Permissions: []string{}, Roles: []string{}, IsSuper: session.PermanentSuper(), Revision: rev}
	for _, b := range session.bindings {
		if !slices.Contains(out.Roles, b.Role.Code) {
			out.Roles = append(out.Roles, b.Role.Code)
		}
	}
	for current := session; current != nil; current = current.actor {
		setValidUntil := func(t *time.Time) {
			if t != nil && (out.ValidUntil == nil || t.Before(*out.ValidUntil)) {
				out.ValidUntil = t
			}
		}
		setValidUntil(current.p.Constraints.ExpiresAt)
		for _, b := range current.bindings {
			setValidUntil(b.Binding.ExpiresAt)
		}
	}
	for _, d := range s.registry.AllPermissions() {
		if d.Type == domain.PermAPI {
			ep, exists := s.registry.Endpoint(strings.TrimPrefix(d.Code, "api:"))
			if !exists {
				continue // A dynamic model was removed while loading capabilities.
			}
			plan, err := session.PlanEndpoint(ep)
			if err != nil {
				return nil, err
			}
			if plan.Admitted {
				out.Permissions = append(out.Permissions, d.Code)
				if !ep.ScopeManaged {
					for _, field := range s.registry.Fields() {
						if field.ResourceType == ep.ResourceType {
							if out.EndpointFields == nil {
								out.EndpointFields = map[string]map[string]domain.FieldAccess{}
							}
							if out.EndpointFields[d.Code] == nil {
								out.EndpointFields[d.Code] = map[string]domain.FieldAccess{}
							}
							out.EndpointFields[d.Code][field.Key] = plan.Field(domain.Record{}, field.Key)
						}
					}
				}
			}
		} else if session.HasPermission(d.Code) {
			out.Permissions = append(out.Permissions, d.Code)
		}
	}
	cfg, err := s.MenuConfiguration(ctx, p.EffectiveTenant())
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, node := range cfg.Nodes {
		if node.RouteKey == "" {
			continue
		}
		ok := node.OpenToAuthenticated || session.HasPermission(node.Code)
		if capability := node.RequiredPermission; capability != "" {
			ok = ok && slices.Contains(out.Permissions, capability)
		}
		if len(node.RequiredAnyPermissions) > 0 {
			ok = ok && slices.ContainsFunc(node.RequiredAnyPermissions, func(code string) bool {
				return slices.Contains(out.Permissions, code)
			})
		}
		if ok {
			allowed[node.RouteKey] = true
			out.PageAccess = append(out.PageAccess, node.RouteKey)
		}
	}
	children := map[string][]MenuConfigNode{}
	for _, node := range cfg.Nodes {
		children[node.Parent] = append(children[node.Parent], node)
	}
	var walk func(string) []MenuNode
	walk = func(parent string) []MenuNode {
		result := []MenuNode{}
		for _, item := range children[parent] {
			if !item.Enabled || (item.RouteKey != "" && !allowed[item.RouteKey]) {
				continue
			}
			nested := walk(item.Code)
			if item.RouteKey == "" && len(nested) == 0 {
				continue
			}
			result = append(result, MenuNode{Code: item.Code, Name: item.Name, TitleKey: item.TitleKey, RouteKey: item.RouteKey, Path: item.Path, Icon: item.Icon, Titles: item.Titles, SortOrder: item.SortOrder, Children: nested})
		}
		return result
	}
	out.Menus = walk("")
	if createOrg != "" {
		p, err := session.Plan("org.user.create")
		if err != nil {
			return nil, err
		}
		row := domain.Record{OrgID: createOrg}
		out.CreateContext = &CreateContext{Allowed: p.Allows(row), Fields: map[string]domain.FieldAccess{}}
		if out.CreateContext.Allowed {
			if err := s.ValidateOrg(ctx, session.p.EffectiveTenant(), createOrg); err != nil {
				out.CreateContext.Allowed = false
			} else {
				for _, def := range s.registry.Fields() {
					if def.ResourceType == "org.user" {
						out.CreateContext.Fields[def.Key] = domain.FieldAccess{ReadMode: domain.FieldHidden, Writable: p.Field(row, def.Key).Writable}
					}
				}
			}
		}
	}
	slices.Sort(out.Roles)
	return out, nil
}
