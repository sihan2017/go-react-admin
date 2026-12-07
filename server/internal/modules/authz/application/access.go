package application

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

func (s *AuthzService) SetIdentityReader(reader domain.IdentityReader) { s.identities = reader }

func (s *AuthzService) SetChangeAudit(fn func(context.Context, principal.Principal, domain.AuditChange) error) {
	s.changeAudit = fn
}

func (s *AuthzService) SetAuthorizationRevisionSink(fn func(context.Context, string, int64, []string, bool) error) {
	s.authorizationRevisionSink = fn
}

type revisionContextKey struct{}
type authorizationChangeContextKey struct{}

type recordedAuthorizationChange struct {
	change *domain.AuditChange
}

func (s *AuthzService) RecordChange(ctx context.Context, p principal.Principal, c domain.AuditChange) error {
	c.Revision, _ = ctx.Value(revisionContextKey{}).(int64)
	if recorded, ok := ctx.Value(authorizationChangeContextKey{}).(*recordedAuthorizationChange); ok && recorded != nil {
		copy := c
		recorded.change = &copy
	}
	if s.changeAudit != nil {
		return s.changeAudit(ctx, p, c)
	}
	return nil
}

// WithAuthorizationLock keeps a write's authorization inputs stable against
// policy, binding, and organization membership changes using the same lock.
func (s *AuthzService) WithAuthorizationLock(ctx context.Context, tenant string, changesAuthorization bool, fn func(context.Context, int64) error) error {
	return s.uow.WithinTx(ctx, func(tx context.Context) error {
		rev, err := s.policies.LockRevision(tx, tenant, changesAuthorization)
		if err != nil {
			return err
		}
		if changesAuthorization {
			tx = context.WithValue(tx, revisionContextKey{}, rev+1)
			tx = context.WithValue(tx, authorizationChangeContextKey{}, &recordedAuthorizationChange{})
		}
		if err := fn(tx, rev); err != nil {
			return err
		}
		if changesAuthorization {
			recorded, _ := tx.Value(authorizationChangeContextKey{}).(*recordedAuthorizationChange)
			if err := s.publishAuthorizationRevision(tx, tenant, rev+1, recorded); err != nil {
				return err
			}
			return s.policies.BumpRevision(tx, tenant)
		}
		return nil
	})
}

type Session struct {
	service  *AuthzService
	ctx      context.Context
	p        principal.Principal
	now      time.Time
	org      string
	active   bool
	bindings []domain.BindingWithRole
	policies map[string]domain.RolePolicy
	actor    *Session
	orgSets  map[orgScope][]string
}

type orgScope struct {
	id       string
	children bool
}

func (s *AuthzService) Session(ctx context.Context, p principal.Principal) (*Session, error) {
	return s.loadSession(ctx, p, time.Now().UTC(), 0)
}

func (s *AuthzService) loadSession(ctx context.Context, p principal.Principal, now time.Time, depth int) (*Session, error) {
	session := &Session{service: s, ctx: ctx, p: p, now: now, org: p.PrimaryOrg, orgSets: map[orgScope][]string{}}
	if depth > 8 || p.ID == "" || !p.Constraints.MatchesIP(p.SourceIP) || (p.Constraints.ExpiresAt != nil && !now.Before(*p.Constraints.ExpiresAt)) {
		return session, nil
	}
	if p.Kind == principal.KindUser {
		state, err := s.identities.AuthorizationUser(ctx, p.EffectiveTenant(), p.ID)
		if err != nil {
			return nil, err
		}
		if !state.Active {
			return session, nil
		}
		session.org = state.PrimaryOrgID
	}
	if p.Actor != nil {
		actor := *p.Actor
		if actor.EffectiveTenant() != p.EffectiveTenant() {
			return session, nil
		}
		actor.SourceIP = p.SourceIP
		loaded, err := s.loadSession(ctx, actor, now, depth+1)
		if err != nil {
			return nil, err
		}
		session.actor = loaded
	}
	bindings, err := s.repo.ListBindingsBySubject(ctx, p.EffectiveTenant(), p.Kind, p.ID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(bindings))
	for _, b := range bindings {
		if b.Binding.ActiveAt(now, b.Role) {
			session.bindings = append(session.bindings, b)
			if !slices.Contains(ids, b.Role.ID) {
				ids = append(ids, b.Role.ID)
			}
		}
	}
	session.policies, err = s.policies.LoadPolicies(ctx, p.EffectiveTenant(), ids)
	session.active = err == nil
	return session, err
}

func legacyTokenAction(action string) string {
	switch action {
	case "org:user:create", "org:user:update", "org:user:change_status", "org:user:reset_password":
		return "org:user:write"
	default:
		return action
	}
}

func (s *Session) Plan(endpointKey string) (domain.AccessPlan, error) {
	ep, ok := s.service.registry.Endpoint(endpointKey)
	if !ok {
		return domain.AccessPlan{}, apperr.Validation("unknown endpoint")
	}
	return s.PlanEndpoint(ep)
}

func (s *Session) PlanEndpoint(ep domain.Endpoint) (domain.AccessPlan, error) {
	if !ep.ScopeManaged {
		return s.standardEndpointPlan(ep), nil
	}
	p := s.p
	if !s.active || (!p.AllowsScope(ep.Action) && !p.AllowsScope(legacyTokenAction(ep.Action))) {
		return domain.AccessPlan{}, nil
	}
	cap := tokenRows(p.Constraints.AllowedResources, ep.ResourceType)
	if !cap.Possible() {
		return domain.AccessPlan{}, nil
	}
	out := domain.AccessPlan{}
	for _, b := range s.bindings {
		super := b.Role.Code == domain.RoleSuperAdmin
		if !super && (!slices.Contains(b.Role.Permissions, ep.Action) || !slices.Contains(b.Role.Permissions, ep.Permission())) {
			continue
		}
		out.Admitted = true
		policy := s.policies[b.Role.ID]
		clause := domain.RowClause{}
		if !super {
			index := slices.IndexFunc(policy.DataRules, func(rule domain.DataRule) bool {
				return rule.ResourceType == ep.ResourceType && rule.Action == ep.Action
			})
			if index < 0 {
				continue
			}
			var err error
			clause, err = s.resolveScope(policy.DataRules[index])
			if err != nil {
				return domain.AccessPlan{}, err
			}
		}
		if b.Binding.ScopeOrgID != nil {
			ids, err := s.resolveOrgs(*b.Binding.ScopeOrgID, b.Binding.IncludeChildren)
			if err != nil {
				return domain.AccessPlan{}, err
			}
			clause = clause.Intersect(domain.RowClause{OrgIDs: ids})
		}
		clause = clause.Intersect(cap)
		if clause.Possible() {
			out.Branches = append(out.Branches, domain.AccessBranch{Clause: clause, BindingIDs: []string{b.Binding.ID}, Fields: s.fields(ep, policy, super)})
		}
	}
	if s.actor != nil {
		// Credential-only scoped tokens delegate within their token limits.
		// Agent identities must carry their own grants when they delegate.
		if p.Kind == principal.KindScopedToken && len(s.bindings) == 0 {
			out = domain.AccessPlan{Admitted: true, Branches: []domain.AccessBranch{{Clause: cap, Fields: s.fields(ep, domain.RolePolicy{}, true)}}}
		}
		other, err := s.actor.PlanEndpoint(ep)
		if err != nil {
			return domain.AccessPlan{}, err
		}
		out = out.Intersect(other)
	}
	return out, nil
}

// standardEndpointPlan previews tenant-level endpoint admission for a user.
// CheckRoute enforces request-specific resource and credential constraints.
func (s *Session) standardEndpointPlan(ep domain.Endpoint) domain.AccessPlan {
	p := s.p
	if !s.active || !p.AllowsScope(ep.Action) || !tokenRows(p.Constraints.AllowedResources, ep.ResourceType).Possible() {
		return domain.AccessPlan{}
	}
	if ep.SuperOnly && (!s.PermanentSuper() || !p.Constraints.MatchesResource("authz.management", "")) {
		return domain.AccessPlan{}
	}
	out := domain.AccessPlan{}
	for _, b := range s.bindings {
		super := b.Role.Code == domain.RoleSuperAdmin
		if !super && (!(slices.Contains(b.Role.Permissions, ep.Action) || slices.Contains(b.Role.Permissions, "*")) || !slices.Contains(b.Role.Permissions, ep.Permission())) {
			continue
		}
		out.Admitted = true
		out.Branches = append(out.Branches, domain.AccessBranch{BindingIDs: []string{b.Binding.ID}, Fields: s.fields(ep, s.policies[b.Role.ID], super)})
	}
	if s.actor != nil {
		if (p.Kind == principal.KindScopedToken || p.Kind == principal.KindAgent) && len(s.bindings) == 0 {
			out = domain.AccessPlan{Admitted: true, Branches: []domain.AccessBranch{{}}}
		}
		out = out.Intersect(s.actor.standardEndpointPlan(ep))
	}
	return out
}

func tokenRows(resources []string, typ string) domain.RowClause {
	if len(resources) == 0 || slices.Contains(resources, "*") || slices.Contains(resources, typ+":*") {
		return domain.RowClause{}
	}
	ids := make([]string, 0, len(resources))
	for _, value := range resources {
		if id, ok := strings.CutPrefix(value, typ+":"); ok && id != "" {
			ids = append(ids, id)
		}
	}
	return domain.RowClause{UserIDs: ids}
}

func (s *Session) resolveScope(rule domain.DataRule) (domain.RowClause, error) {
	switch rule.Scope {
	case domain.ScopeAll:
		return domain.RowClause{}, nil
	case domain.ScopeSelf:
		if s.service.registry.ResourceType(rule.ResourceType).Dynamic {
			return domain.RowClause{OwnerIDs: []string{s.p.ID}}, nil
		}
		ids := []string{}
		if s.p.Kind == principal.KindUser && s.p.ID != "" {
			ids = append(ids, s.p.ID)
		}
		return domain.RowClause{UserIDs: ids}, nil
	case domain.ScopeOrgOnly, domain.ScopeOrgAndChildren:
		orgs, err := s.resolveOrgs(s.org, rule.Scope == domain.ScopeOrgAndChildren)
		return domain.RowClause{OrgIDs: orgs}, err
	case domain.ScopeCustomOrgs:
		orgs := make([]string, 0, len(rule.OrgIDs))
		for _, id := range rule.OrgIDs {
			ids, err := s.resolveOrgs(id, false)
			if err != nil {
				return domain.RowClause{}, err
			}
			orgs = append(orgs, ids...)
		}
		return domain.RowClause{OrgIDs: orgs}, nil
	default:
		return domain.RowClause{UserIDs: []string{}}, nil
	}
}

func (s *Session) resolveOrgs(id string, children bool) ([]string, error) {
	key := orgScope{id, children}
	if cached, ok := s.orgSets[key]; ok {
		return cached, nil
	}
	ids := []string{}
	if id != "" {
		state, err := s.service.identities.AuthorizationOrg(s.ctx, s.p.EffectiveTenant(), id)
		if err != nil {
			return nil, err
		}
		if state.Active && children {
			found, err := s.service.identities.AuthorizationSubtreeIDs(s.ctx, s.p.EffectiveTenant(), id)
			if err != nil {
				return nil, err
			}
			ids = append(ids, found...)
		} else if state.Active {
			ids = append(ids, id)
		}
	}
	s.orgSets[key] = ids
	return ids, nil
}

func (s *Session) fields(ep domain.Endpoint, policy domain.RolePolicy, super bool) map[string]domain.FieldAccess {
	out := map[string]domain.FieldAccess{}
	for _, def := range s.service.registry.Fields() {
		if def.ResourceType != ep.ResourceType {
			continue
		}
		if super {
			mode := domain.FieldPlain
			if def.WriteOnly {
				mode = domain.FieldHidden
			}
			out[def.Key] = domain.FieldAccess{ReadMode: mode, Writable: !def.WriteOnly || slices.Contains(def.WriteActions, ep.Action)}
			continue
		}
		for _, rule := range policy.FieldRules {
			if rule.Key == def.Key {
				out[def.Key] = domain.FieldAccess{ReadMode: rule.ReadMode, Writable: slices.Contains(rule.WriteActions, ep.Action)}
				break
			}
		}
	}
	return out
}

func (s *Session) HasPermission(code string) bool {
	if !s.active || !s.p.AllowsScope(code) || (s.actor != nil && !s.actor.HasPermission(code)) {
		return false
	}
	return slices.ContainsFunc(s.bindings, func(b domain.BindingWithRole) bool {
		return b.Role.Code == domain.RoleSuperAdmin || slices.Contains(b.Role.Permissions, code) || slices.Contains(b.Role.Permissions, "*")
	}) || (s.p.Kind == principal.KindScopedToken && s.actor != nil && len(s.bindings) == 0)
}

func (s *Session) RoleCodes() []string {
	codes := make([]string, 0, len(s.bindings))
	for _, binding := range s.bindings {
		if !slices.Contains(codes, binding.Role.Code) {
			codes = append(codes, binding.Role.Code)
		}
	}
	return codes
}

func (s *Session) PermanentSuper() bool {
	if !s.active || s.p.Kind != principal.KindUser || s.p.Actor != nil {
		return false
	}
	return slices.ContainsFunc(s.bindings, func(b domain.BindingWithRole) bool {
		return b.Role.Code == domain.RoleSuperAdmin && b.Binding.ScopeOrgID == nil && b.Binding.ExpiresAt == nil
	})
}

func (s *AuthzService) RequireSuper(ctx context.Context, p principal.Principal, action string) error {
	session, err := s.Session(ctx, p)
	if err != nil {
		return err
	}
	if !session.PermanentSuper() || !p.AllowsScope(action) || !p.Constraints.MatchesResource("authz.management", "") {
		return apperr.Forbidden("super administrator authorization required")
	}
	return nil
}

func (s *AuthzService) IsSuperTarget(ctx context.Context, tenant, id string) (bool, error) {
	bindings, err := s.repo.ListBindingsBySubject(ctx, tenant, principal.KindUser, id)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(bindings, func(b domain.BindingWithRole) bool {
		return b.Role.Code == domain.RoleSuperAdmin && b.Binding.ActiveAt(time.Now().UTC(), b.Role)
	}), nil
}
