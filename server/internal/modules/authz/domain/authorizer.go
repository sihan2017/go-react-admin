package domain

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

// RelationRule handles business-object relationship authorization (separate from RBAC roles).
type RelationRule interface {
	Name() string
	ResourceType() string // e.g. "org.user", "biz.project", or "*"
	Evaluate(ctx context.Context, p principal.Principal, action string, res ResourceRef) (matched bool, reason string, err error)
}

// OwnerRelationRule grants access when resource attrs "owner_id" or "creator_id" equals principal ID (or res.ID for self-profile).
type OwnerRelationRule struct{}

func (OwnerRelationRule) Name() string         { return "relation:owner" }
func (OwnerRelationRule) ResourceType() string { return "*" }
func (OwnerRelationRule) Evaluate(_ context.Context, p principal.Principal, _ string, res ResourceRef) (bool, string, error) {
	if p.ID == "" {
		return false, "", nil
	}
	if res.Attrs["owner_id"] == p.ID || res.Attrs["creator_id"] == p.ID {
		return true, fmt.Sprintf("principal %s is owner/creator of %s:%s", p.ID, res.Type, res.ID), nil
	}
	if res.Type == "org.user" && res.ID != "" && res.ID == p.ID {
		return true, fmt.Sprintf("principal %s is accessing own user record", p.ID), nil
	}
	return false, "", nil
}

// OrgLeaderRelationRule grants access when principal is leader of resource attrs["org_id"].
type OrgLeaderRelationRule struct {
	orgs OrgHierarchyReader
}

func NewOrgLeaderRelationRule(orgs OrgHierarchyReader) OrgLeaderRelationRule {
	return OrgLeaderRelationRule{orgs: orgs}
}

func (OrgLeaderRelationRule) Name() string         { return "relation:org_leader" }
func (OrgLeaderRelationRule) ResourceType() string { return "*" }
func (r OrgLeaderRelationRule) Evaluate(ctx context.Context, p principal.Principal, _ string, res ResourceRef) (bool, string, error) {
	if r.orgs == nil || p.ID == "" {
		return false, "", nil
	}
	orgID := res.Attrs["org_id"]
	if orgID == "" {
		return false, "", nil
	}
	ok, err := r.orgs.IsOrgLeader(ctx, p.EffectiveTenant(), p.ID, orgID)
	if err != nil || !ok {
		return false, "", err
	}
	return true, fmt.Sprintf("principal %s is leader of org %s", p.ID, orgID), nil
}

// PipelineAuthorizer implements readable multi-stage authorization:
// Constraints -> ScopeCap -> SubjectGrants (RBAC + OrgScope + RelationRules) -> DelegationIntersection.
type PipelineAuthorizer struct {
	roles RoleRepository
	orgs  OrgHierarchyReader
	rules []RelationRule
	nowFn func() time.Time
}

func NewPipelineAuthorizer(roles RoleRepository, orgs OrgHierarchyReader, rules ...RelationRule) *PipelineAuthorizer {
	return &PipelineAuthorizer{
		roles: roles,
		orgs:  orgs,
		rules: rules,
		nowFn: time.Now,
	}
}

func (a *PipelineAuthorizer) RegisterRule(rule RelationRule) {
	a.rules = append(a.rules, rule)
}

func (a *PipelineAuthorizer) Check(ctx context.Context, p principal.Principal, action string, res ResourceRef) (Decision, error) {
	return a.CheckWithGate(ctx, p, action, res, "")
}

// CheckWithGate adds an endpoint grant to the same role that admits the action.
// Token scope names remain business actions, and each delegator must pass the gate.
func (a *PipelineAuthorizer) CheckWithGate(ctx context.Context, p principal.Principal, action string, res ResourceRef, gate string) (Decision, error) {
	dec := Decision{Trace: make([]StageTrace, 0, 5)}

	// Stage 1: Constraints (expiration, IP, explicit resource allow-list)
	now := a.nowFn().UTC()
	if p.Constraints.ExpiresAt != nil && now.After(*p.Constraints.ExpiresAt) {
		dec.Trace = append(dec.Trace, StageTrace{Stage: "constraints", Passed: false, Message: "principal token expired"})
		dec.Reason = "principal constraints expired"
		return dec, nil
	}
	if !p.Constraints.MatchesIP(p.SourceIP) {
		msg := fmt.Sprintf("source IP %q not in allowed_ips", p.SourceIP)
		dec.Trace = append(dec.Trace, StageTrace{Stage: "constraints", Passed: false, Message: msg})
		dec.Reason = msg
		return dec, nil
	}
	if res.Type != "" && !p.Constraints.MatchesResource(res.Type, res.ID) {
		msg := fmt.Sprintf("resource %s:%s not in allowed_resources", res.Type, res.ID)
		dec.Trace = append(dec.Trace, StageTrace{Stage: "constraints", Passed: false, Message: msg})
		dec.Reason = msg
		return dec, nil
	}
	dec.Trace = append(dec.Trace, StageTrace{Stage: "constraints", Passed: true, Message: "constraints satisfied"})

	// Stage 2: Token/Principal Scope Ceiling
	if !p.AllowsScope(action) {
		msg := fmt.Sprintf("action %q exceeds token scopes %v", action, p.Scopes)
		dec.Trace = append(dec.Trace, StageTrace{Stage: "scope_cap", Passed: false, Message: msg})
		dec.Reason = msg
		return dec, nil
	}
	dec.Trace = append(dec.Trace, StageTrace{Stage: "scope_cap", Passed: true, Message: "within token scope ceiling"})

	// Stage 3: Subject Grants (RBAC + Org Scope) or Relation Rules
	grantDec, err := a.checkSubjectGrants(ctx, p, action, res, now, gate)
	if err != nil {
		return dec, err
	}
	dec.Trace = append(dec.Trace, grantDec.Trace...)
	if !grantDec.Allowed {
		dec.Reason = grantDec.Reason
		return dec, nil
	}
	dec.MatchedRole = grantDec.MatchedRole
	dec.MatchedRule = grantDec.MatchedRule
	dec.EffectiveDataScope = grantDec.EffectiveDataScope

	// Stage 4: Delegation Chain Intersection (e.g. AI Agent acting on behalf of a User)
	if p.Actor != nil {
		actor := *p.Actor
		if actor.EffectiveTenant() != p.EffectiveTenant() {
			dec.Reason = "delegator tenant mismatch"
			return dec, nil
		}
		actor.SourceIP = p.SourceIP
		actorDec, err := a.CheckWithGate(ctx, actor, action, res, gate)
		if err != nil {
			return dec, err
		}
		if !actorDec.Allowed {
			dec.Trace = append(dec.Trace, StageTrace{
				Stage:   "delegation_intersection",
				Passed:  false,
				Message: fmt.Sprintf("delegator (%s:%s) denied: %s", p.Actor.Kind, p.Actor.ID, actorDec.Reason),
			})
			dec.Allowed = false
			dec.Reason = "delegation intersection failed: " + actorDec.Reason
			return dec, nil
		}
		// Intersect data scope to the narrower of subject and delegator
		if DataScopeRank(actorDec.EffectiveDataScope) < DataScopeRank(dec.EffectiveDataScope) {
			dec.EffectiveDataScope = actorDec.EffectiveDataScope
		}
		dec.Trace = append(dec.Trace, StageTrace{
			Stage:   "delegation_intersection",
			Passed:  true,
			Message: fmt.Sprintf("delegator (%s:%s) also authorized; effective scope=%s", p.Actor.Kind, p.Actor.ID, dec.EffectiveDataScope),
		})
	}

	dec.Allowed = true
	dec.Reason = grantDec.Reason
	return dec, nil
}

func (a *PipelineAuthorizer) checkSubjectGrants(ctx context.Context, p principal.Principal, action string, res ResourceRef, now time.Time, gate string) (Decision, error) {
	var dec Decision

	// Look up bindings for the principal itself (for scoped_token without bindings, rely on actor + scopes; for user/service/agent/api_key check bindings)
	subjectKind := p.Kind
	subjectID := p.ID
	var bindings []BindingWithRole
	if subjectID != "" {
		var err error
		bindings, err = a.roles.ListBindingsBySubject(ctx, p.EffectiveTenant(), subjectKind, subjectID)
		if err != nil {
			return dec, err
		}
	}

	// Scoped tokens and delegated agents without explicit bindings inherit subject permissions from their Actor (if present),
	// capped by Scopes & Constraints and intersected in Stage 4.
	if (p.Kind == principal.KindScopedToken || p.Kind == principal.KindAgent) && len(bindings) == 0 && p.Actor != nil {
		dec.Allowed = true
		dec.MatchedRule = string(p.Kind) + ":delegated"
		dec.EffectiveDataScope = ScopeAll
		dec.Reason = string(p.Kind) + " delegated check passed (intersection with actor follows)"
		dec.Trace = append(dec.Trace, StageTrace{Stage: "subject_grant", Passed: true, Message: dec.Reason})
		return dec, nil
	}

	// Filter active bindings
	active := make([]BindingWithRole, 0, len(bindings))
	for _, b := range bindings {
		if b.Binding.ExpiresAt != nil && now.After(*b.Binding.ExpiresAt) {
			continue
		}
		if b.Role.Status != "" && b.Role.Status != "active" {
			continue
		}
		active = append(active, b)
	}

	// Short-circuit super_admin role
	for _, b := range active {
		if b.Role.Code == RoleSuperAdmin {
			dec.Allowed = true
			dec.MatchedRole = RoleSuperAdmin
			dec.EffectiveDataScope = ScopeAll
			dec.Reason = "super_admin role grants unrestricted access"
			dec.Trace = append(dec.Trace, StageTrace{Stage: "subject_grant", Passed: true, Message: dec.Reason})
			return dec, nil
		}
	}

	// Check RBAC role permissions & binding org scope
	targetOrg := res.Attrs["org_id"]
	bestScope := DataScope("")
	matchedRole := ""
	for _, b := range active {
		if !slices.Contains(b.Role.Permissions, action) && !slices.Contains(b.Role.Permissions, "*") {
			continue
		}
		if gate != "" && !slices.Contains(b.Role.Permissions, gate) {
			continue
		}
		scopeMatch, err := a.matchesBindingOrgScope(ctx, p.EffectiveTenant(), b.Binding, targetOrg)
		if err != nil {
			return dec, err
		}
		if !scopeMatch {
			continue
		}
		if DataScopeRank(b.Role.DataScope) >= DataScopeRank(bestScope) {
			bestScope = b.Role.DataScope
			matchedRole = b.Role.Code
		}
	}

	if matchedRole != "" {
		// If data scope is SELF and target resource specifies an ID/owner that isn't principal, deny unless relation rule grants it
		if bestScope == ScopeSelf && res.ID != "" && res.Attrs["owner_id"] != "" && res.Attrs["owner_id"] != p.ID {
			// fall through to relation rules
		} else {
			dec.Allowed = true
			dec.MatchedRole = matchedRole
			dec.EffectiveDataScope = bestScope
			dec.Reason = fmt.Sprintf("granted by role %q (scope=%s)", matchedRole, bestScope)
			dec.Trace = append(dec.Trace, StageTrace{Stage: "subject_grant", Passed: true, Message: dec.Reason})
			return dec, nil
		}
	}

	// Second track: Resource Relationship Rules (independent of role proliferation)
	for _, rule := range a.rules {
		if gate != "" && matchedRole == "" {
			break
		}
		if rule.ResourceType() != "*" && rule.ResourceType() != res.Type {
			continue
		}
		matched, reason, err := rule.Evaluate(ctx, p, action, res)
		if err != nil {
			return dec, err
		}
		if matched {
			dec.Allowed = true
			dec.MatchedRule = rule.Name()
			dec.EffectiveDataScope = ScopeSelf
			dec.Reason = reason
			dec.Trace = append(dec.Trace, StageTrace{Stage: "relation_rule", Passed: true, Message: reason})
			return dec, nil
		}
	}

	dec.Allowed = false
	dec.Reason = fmt.Sprintf("principal %s:%s lacks permission %q", p.Kind, p.ID, action)
	dec.Trace = append(dec.Trace, StageTrace{Stage: "subject_grant", Passed: false, Message: dec.Reason})
	return dec, nil
}

func (a *PipelineAuthorizer) matchesBindingOrgScope(ctx context.Context, tenantID string, b RoleBinding, targetOrg string) (bool, error) {
	if b.ScopeOrgID == nil || *b.ScopeOrgID == "" || targetOrg == "" {
		return true, nil
	}
	if *b.ScopeOrgID == targetOrg {
		return true, nil
	}
	if !b.IncludeChildren || a.orgs == nil {
		return false, nil
	}
	subIDs, err := a.orgs.ListSubtreeIDs(ctx, tenantID, *b.ScopeOrgID)
	if err != nil {
		return false, err
	}
	return slices.Contains(subIDs, targetOrg), nil
}

// Filter computes the effective DataFilter for list queries.
func (a *PipelineAuthorizer) Filter(ctx context.Context, p principal.Principal, action, resourceType string) (DataFilter, error) {
	if !p.AllowsScope(action) {
		return DataFilter{SelfOnly: true, OwnerID: "__denied__", DataScope: ScopeSelf}, nil
	}
	now := a.nowFn().UTC()
	filter, err := a.subjectFilter(ctx, p, action, now)
	if err != nil {
		return DataFilter{}, err
	}
	if p.Actor != nil {
		actorFilter, err := a.Filter(ctx, *p.Actor, action, resourceType)
		if err != nil {
			return DataFilter{}, err
		}
		return intersectDataFilters(filter, actorFilter), nil
	}
	return filter, nil
}

func (a *PipelineAuthorizer) subjectFilter(ctx context.Context, p principal.Principal, action string, now time.Time) (DataFilter, error) {
	bindings, err := a.roles.ListBindingsBySubject(ctx, p.EffectiveTenant(), p.Kind, p.ID)
	if err != nil {
		return DataFilter{}, err
	}
	if (p.Kind == principal.KindScopedToken || p.Kind == principal.KindAgent) && len(bindings) == 0 && p.Actor != nil {
		return DataFilter{AllowAll: true, DataScope: ScopeAll}, nil
	}

	orgSet := make(map[string]struct{})
	bestScope := DataScope("")
	hasPermission := false

	for _, b := range bindings {
		if b.Binding.ExpiresAt != nil && now.After(*b.Binding.ExpiresAt) {
			continue
		}
		if b.Role.Status != "" && b.Role.Status != "active" {
			continue
		}
		if b.Role.Code == RoleSuperAdmin {
			return DataFilter{AllowAll: true, DataScope: ScopeAll}, nil
		}
		if !slices.Contains(b.Role.Permissions, action) && !slices.Contains(b.Role.Permissions, "*") {
			continue
		}
		hasPermission = true
		if DataScopeRank(b.Role.DataScope) > DataScopeRank(bestScope) {
			bestScope = b.Role.DataScope
		}

		switch b.Role.DataScope {
		case ScopeAll:
			return DataFilter{AllowAll: true, DataScope: ScopeAll}, nil
		case ScopeOrgAndChildren:
			baseOrgs := p.OrgIDs
			if b.Binding.ScopeOrgID != nil && *b.Binding.ScopeOrgID != "" {
				baseOrgs = []string{*b.Binding.ScopeOrgID}
			}
			for _, oid := range baseOrgs {
				orgSet[oid] = struct{}{}
				if a.orgs != nil {
					subs, err := a.orgs.ListSubtreeIDs(ctx, p.EffectiveTenant(), oid)
					if err == nil {
						for _, sid := range subs {
							orgSet[sid] = struct{}{}
						}
					}
				}
			}
		case ScopeOrgOnly:
			if b.Binding.ScopeOrgID != nil && *b.Binding.ScopeOrgID != "" {
				orgSet[*b.Binding.ScopeOrgID] = struct{}{}
			} else {
				for _, oid := range p.OrgIDs {
					orgSet[oid] = struct{}{}
				}
			}
		case ScopeCustomOrgs:
			for _, oid := range b.Role.CustomOrgIDs {
				orgSet[oid] = struct{}{}
			}
		}
	}

	if !hasPermission || bestScope == ScopeSelf {
		return DataFilter{SelfOnly: true, OwnerID: p.ID, DataScope: ScopeSelf}, nil
	}

	orgIDs := make([]string, 0, len(orgSet))
	for k := range orgSet {
		orgIDs = append(orgIDs, k)
	}
	return DataFilter{
		OrgIDs:    orgIDs,
		DataScope: bestScope,
	}, nil
}

func intersectDataFilters(a, b DataFilter) DataFilter {
	if a.AllowAll {
		return b
	}
	if b.AllowAll {
		return a
	}
	if a.SelfOnly {
		return a
	}
	if b.SelfOnly {
		return b
	}
	var common []string
	for _, id := range a.OrgIDs {
		if slices.Contains(b.OrgIDs, id) {
			common = append(common, id)
		}
	}
	return DataFilter{OrgIDs: common, DataScope: b.DataScope}
}
