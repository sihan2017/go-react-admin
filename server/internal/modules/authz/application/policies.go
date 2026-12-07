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

const (
	BindingListEndpoint = "authz.binding.list"
	BindingRead         = "authz:binding:read"
	BindingGrant        = "authz:binding:grant"
	BindingRevoke       = "authz:binding:revoke"
	MenuWrite           = "authz:menu:write"
	RoleWrite           = "authz:role:write"
)

func (s *AuthzService) GetRolePolicy(ctx context.Context, tenant, id string) (domain.RolePolicy, error) {
	role, err := s.repo.FindRoleByID(ctx, tenant, id)
	if err != nil {
		return domain.RolePolicy{}, err
	}
	if role == nil {
		return domain.RolePolicy{}, apperr.NotFound("role not found")
	}
	policies, err := s.policies.LoadPolicies(ctx, tenant, []string{id})
	policy := policies[id]
	knownPermissions := map[string]bool{}
	for _, item := range s.registry.AllPermissions() {
		knownPermissions[item.Code] = true
	}
	knownFields := map[string]bool{}
	for _, field := range s.registry.Fields() {
		knownFields[field.Key] = true
	}
	policy.Permissions = []string{}
	for _, code := range role.Permissions {
		if knownPermissions[code] {
			policy.Permissions = append(policy.Permissions, code)
		}
	}
	policy.DataRules = slices.DeleteFunc(policy.DataRules, func(rule domain.DataRule) bool { return !knownPermissions[rule.Action] })
	policy.FieldRules = slices.DeleteFunc(policy.FieldRules, func(rule domain.FieldRule) bool { return !knownFields[rule.Key] })
	for i := range policy.FieldRules {
		policy.FieldRules[i].WriteActions = slices.DeleteFunc(policy.FieldRules[i].WriteActions, func(action string) bool { return !knownPermissions[action] })
	}
	return policy, err
}

func (s *AuthzService) validatePolicy(ctx context.Context, tenant string, p domain.RolePolicy) error {
	defs := map[string]domain.PermissionDef{}
	for _, def := range s.registry.AllPermissions() {
		defs[def.Code] = def
	}
	codes := map[string]bool{}
	for _, code := range p.Permissions {
		if _, known := defs[code]; codes[code] || !known {
			return apperr.Validation("unregistered or duplicate permission")
		}
		codes[code] = true
	}
	for _, endpoint := range s.registry.Endpoints() {
		if codes[endpoint.Permission()] && !endpoint.SuperOnly && !codes[endpoint.Action] {
			return apperr.Validation("an endpoint requires its business action")
		}
	}
	seen := map[string]bool{}
	for _, b := range p.DataRules {
		action := defs[b.Action]
		if b.ResourceType == "" || action.Type != domain.PermAction || action.ResourceType != b.ResourceType || len(action.ScopeOptions) == 0 || !codes[b.Action] || seen[b.Action] {
			return apperr.Validation("invalid resource action in data rules")
		}
		seen[b.Action] = true
		switch b.Scope {
		case domain.ScopeSelf, domain.ScopeOrgOnly, domain.ScopeOrgAndChildren, domain.ScopeAll:
			if len(b.OrgIDs) > 0 {
				return apperr.Validation("custom organizations require a custom scope")
			}
		case domain.ScopeCustomOrgs:
			if len(b.OrgIDs) == 0 {
				return apperr.Validation("select at least one organization")
			}
			for _, id := range b.OrgIDs {
				if err := s.ValidateOrg(ctx, tenant, id); err != nil {
					return err
				}
			}
		default:
			return apperr.Validation("unknown data scope")
		}
	}
	fields := map[string]domain.FieldDef{}
	for _, def := range s.registry.Fields() {
		fields[def.Key] = def
	}
	seen = map[string]bool{}
	for _, f := range p.FieldRules {
		field, known := fields[f.Key]
		if seen[f.Key] || !known {
			return apperr.Validation("unregistered or duplicate field")
		}
		seen[f.Key] = true
		if f.ReadMode != domain.FieldHidden && f.ReadMode != domain.FieldMasked && f.ReadMode != domain.FieldPlain {
			return apperr.Validation("unknown field read mode")
		}
		if field.WriteOnly && f.ReadMode != domain.FieldHidden {
			return apperr.Validation("write-only field must be hidden")
		}
		for _, action := range f.WriteActions {
			if !codes[action] || defs[action].Type != domain.PermAction || defs[action].ResourceType != field.ResourceType || !slices.Contains(field.WriteActions, action) {
				return apperr.Validation("invalid write action for field")
			}
		}
	}
	return nil
}

func (s *AuthzService) SaveRolePolicy(ctx context.Context, actor principal.Principal, id string, expected int64, policy domain.RolePolicy) (domain.RolePolicy, error) {
	tenant := actor.EffectiveTenant()
	err := s.WithAuthorizationLock(ctx, tenant, true, func(tx context.Context, revision int64) error {
		if err := s.RequireSuper(tx, actor, RoleWrite); err != nil {
			return err
		}
		role, err := s.repo.FindRoleByID(tx, tenant, id)
		if err != nil {
			return err
		}
		if role == nil {
			return apperr.NotFound("role not found")
		}
		if role.IsImmutable {
			return apperr.Forbidden("role is immutable")
		}
		if role.Code == domain.RoleUser {
			for _, code := range policy.Permissions {
				if !slices.Contains(baseUserPermissions, code) {
					return apperr.Validation("the automatic user role accepts base account permissions only")
				}
			}
		}
		before, err := s.GetRolePolicy(tx, tenant, id)
		if err != nil {
			return err
		}
		if before.Version != expected {
			return apperr.Conflict("the role policy has changed")
		}
		if err := s.validatePolicy(tx, tenant, policy); err != nil {
			return err
		}
		policy.Version = before.Version + 1
		if err := s.repo.ReplaceRolePermissions(tx, id, policy.Permissions); err != nil {
			return err
		}
		if err := s.policies.SavePolicyRules(tx, tenant, id, policy); err != nil {
			return err
		}
		return s.RecordChange(tx, actor, domain.AuditChange{Action: "authz.role_policy.updated", ResourceType: "authz.role", ResourceID: id, Before: before, After: policy})
	})
	return policy, err
}

var baseUserPermissions = []string{"menu:dashboard", "auth:me:read", "auth:profile:write"}

func (s *AuthzService) SearchUserBindings(ctx context.Context, actor principal.Principal, search domain.BindingSearch, plan domain.AccessPlan) ([]domain.BindingWithRole, int64, error) {
	if actor.Kind != principal.KindUser || actor.Actor != nil || !plan.Admitted {
		return nil, 0, apperr.Forbidden("user binding access required")
	}
	if search.Status != "" && search.Status != "active" && search.Status != "disabled" && search.Status != "expired" {
		return nil, 0, apperr.Validation("unknown binding status")
	}
	search.At = time.Now().UTC()
	return s.policies.SearchUserBindings(ctx, actor.EffectiveTenant(), search, plan)
}

func (s *AuthzService) GrantUserRole(ctx context.Context, actor principal.Principal, input BindRoleInput) (*domain.RoleBinding, error) {
	tenant := actor.EffectiveTenant()
	var binding *domain.RoleBinding
	err := s.WithAuthorizationLock(ctx, tenant, true, func(tx context.Context, _ int64) error {
		if err := s.RequireSuper(tx, actor, BindingGrant); err != nil {
			return err
		}
		if input.SubjectKind != "" && input.SubjectKind != principal.KindUser {
			return apperr.Validation("role grants in this interface require a user")
		}
		status, err := s.identities.AuthorizationUser(tx, tenant, input.SubjectID)
		if err != nil {
			return err
		}
		if !status.Exists {
			return apperr.NotFound("user not found")
		}
		if input.ScopeOrgID != nil {
			if err := s.ValidateOrg(tx, tenant, *input.ScopeOrgID); err != nil {
				return err
			}
		}
		if input.ExpiresAt != nil && !time.Now().Before(*input.ExpiresAt) {
			return apperr.Validation("expiration must be in the future")
		}
		role, err := s.repo.FindRoleByID(tx, tenant, input.RoleID)
		if err != nil {
			return err
		}
		if role == nil {
			return apperr.NotFound("role not found")
		}
		if role.Status != "active" {
			return apperr.Validation("role is inactive")
		}
		if role.Code == domain.RoleSuperAdmin && (!status.Active || input.ScopeOrgID != nil || input.ExpiresAt != nil) {
			return apperr.Validation("a super administrator grant requires an active user and permanent scope")
		}
		input.TenantID, input.SubjectKind, input.Source, input.GrantedBy = tenant, principal.KindUser, "manual", actor.ID
		binding, err = s.BindRole(tx, input)
		if err != nil {
			return err
		}
		return s.RecordChange(tx, actor, domain.AuditChange{Action: "authz.binding.granted", ResourceType: "authz.binding", ResourceID: binding.ID, After: binding})
	})
	return binding, err
}

func (s *AuthzService) RevokeUserRole(ctx context.Context, actor principal.Principal, id string) error {
	tenant := actor.EffectiveTenant()
	return s.WithAuthorizationLock(ctx, tenant, true, func(tx context.Context, _ int64) error {
		if err := s.RequireSuper(tx, actor, BindingRevoke); err != nil {
			return err
		}
		binding, err := s.policies.FindBinding(tx, tenant, id)
		if err != nil {
			return err
		}
		if binding == nil || binding.SubjectKind != principal.KindUser {
			return apperr.NotFound("user role binding not found")
		}
		role, err := s.repo.FindRoleByID(tx, tenant, binding.RoleID)
		if err != nil {
			return err
		}
		if role != nil && role.Code == domain.RoleSuperAdmin {
			if err := s.EnsureSuperRemains(tx, tenant, id, nil); err != nil {
				return err
			}
		}
		if err := s.repo.DeleteBinding(tx, tenant, id); err != nil {
			return err
		}
		return s.RecordChange(tx, actor, domain.AuditChange{Action: "authz.binding.revoked", ResourceType: "authz.binding", ResourceID: id, Before: binding})
	})
}

func (s *AuthzService) EnsureSuperRemains(ctx context.Context, tenant, excludedBinding string, disabledUsers []string) error {
	role, err := s.repo.FindRoleByCode(ctx, tenant, domain.RoleSuperAdmin)
	if err != nil {
		return err
	}
	if role == nil {
		return apperr.Conflict("a permanent super administrator is required")
	}
	bindings, err := s.repo.ListBindingsByRole(ctx, tenant, role.ID)
	if err != nil {
		return err
	}
	for _, b := range bindings {
		if b.ID == excludedBinding || b.SubjectKind != principal.KindUser || b.ExpiresAt != nil || b.ScopeOrgID != nil || slices.Contains(disabledUsers, b.SubjectID) {
			continue
		}
		state, err := s.identities.AuthorizationUser(ctx, tenant, b.SubjectID)
		if err != nil {
			return err
		}
		if state.Active {
			return nil
		}
	}
	return apperr.Conflict("cannot remove the last permanent super administrator")
}

func (s *AuthzService) ValidateOrg(ctx context.Context, tenant, orgID string) error {
	if strings.TrimSpace(orgID) == "" {
		return apperr.Validation("a valid primary organization is required")
	}
	state, err := s.identities.AuthorizationOrg(ctx, tenant, orgID)
	if err != nil {
		return err
	}
	if !state.Active {
		return apperr.Validation("organization is missing or inactive")
	}
	return nil
}

func (s *AuthzService) BootstrapRoleRules(ctx context.Context, role *domain.Role) error {
	if s.policies == nil || role.Code != domain.RoleAdmin {
		return nil
	}
	policy := domain.RolePolicy{Version: 1}
	for _, e := range s.registry.Endpoints() {
		if e.ScopeManaged && !slices.ContainsFunc(policy.DataRules, func(r domain.DataRule) bool { return r.Action == e.Action }) {
			policy.DataRules = append(policy.DataRules, domain.DataRule{ResourceType: e.ResourceType, Action: e.Action, Scope: domain.ScopeAll})
		}
	}
	for _, field := range s.registry.Fields() {
		mode := domain.FieldPlain
		if field.WriteOnly {
			mode = domain.FieldHidden
		}
		policy.FieldRules = append(policy.FieldRules, domain.FieldRule{Key: field.Key, ReadMode: mode, WriteActions: field.WriteActions})
	}
	return s.policies.SavePolicyRules(ctx, role.TenantID, role.ID, policy)
}

type PreviewInput struct {
	SubjectID   string             `json:"subject_id"`
	EndpointKey string             `json:"endpoint_key"`
	ResourceID  string             `json:"resource_id"`
	TargetOrgID string             `json:"target_org_id"`
	DraftRoleID string             `json:"draft_role_id"`
	DraftPolicy *domain.RolePolicy `json:"draft_policy"`
}

type PreviewScope struct {
	BindingIDs []string `json:"binding_ids"`
	All        bool     `json:"all"`
	OrgIDs     []string `json:"org_ids,omitempty"`
	OrgCount   int      `json:"org_count,omitempty"`
	UserIDs    []string `json:"user_ids,omitempty"`
	OwnerIDs   []string `json:"owner_ids,omitempty"`
}

type PreviewResult struct {
	Scopes        []PreviewScope                `json:"scopes"`
	Admitted      bool                          `json:"admitted"`
	RecordAllowed *bool                         `json:"record_allowed,omitempty"`
	ScopeCount    int                           `json:"scope_count"`
	Fields        map[string]domain.FieldAccess `json:"fields"`
	BindingIDs    []string                      `json:"binding_ids"`
}

func (s *AuthzService) Preview(ctx context.Context, actor principal.Principal, in PreviewInput) (PreviewResult, error) {
	tenant := actor.EffectiveTenant()
	out := PreviewResult{Fields: map[string]domain.FieldAccess{}, BindingIDs: []string{}, Scopes: []PreviewScope{}}
	err := s.WithAuthorizationLock(ctx, tenant, false, func(tx context.Context, _ int64) error {
		if in.SubjectID == "" {
			return apperr.Validation("select a user")
		}
		session, err := s.Session(tx, principal.Principal{TenantID: tenant, Kind: principal.KindUser, ID: in.SubjectID, SourceIP: actor.SourceIP})
		if err != nil {
			return err
		}
		if in.DraftPolicy != nil {
			if in.DraftRoleID == "" {
				return apperr.Validation("select a draft role")
			}
			if err := s.validatePolicy(tx, tenant, *in.DraftPolicy); err != nil {
				return err
			}
			session.policies[in.DraftRoleID] = *in.DraftPolicy
			for i := range session.bindings {
				if session.bindings[i].Role.ID == in.DraftRoleID {
					session.bindings[i].Role.Permissions = in.DraftPolicy.Permissions
				}
			}
		}
		endpoint, known := s.registry.Endpoint(in.EndpointKey)
		if !known {
			return apperr.Validation("unknown endpoint")
		}
		plan, err := session.Plan(in.EndpointKey)
		if err != nil {
			return err
		}
		out.Admitted, out.ScopeCount = plan.Admitted, len(plan.Branches)
		row := domain.Record{ID: in.ResourceID}
		hasTarget := in.ResourceID != "" || in.TargetOrgID != ""
		if in.ResourceID != "" {
			if endpoint.PreviewTarget != domain.PreviewUser || in.TargetOrgID != "" {
				return apperr.Validation("this endpoint does not support the selected user preview target")
			}
			state, err := s.identities.AuthorizationUser(tx, tenant, in.ResourceID)
			if err != nil {
				return err
			}
			if !state.Exists {
				return apperr.NotFound("target user not found")
			}
			row.OrgID = state.PrimaryOrgID
		} else if in.TargetOrgID != "" {
			if endpoint.PreviewTarget != domain.PreviewOrganization {
				return apperr.Validation("this endpoint does not support an organization preview target")
			}
			if err := s.ValidateOrg(tx, tenant, in.TargetOrgID); err != nil {
				return err
			}
			row.OrgID = in.TargetOrgID
		}
		if hasTarget {
			allowed := plan.Allows(row)
			out.RecordAllowed = &allowed
		}
		if hasTarget || !endpoint.ScopeManaged {
			for _, field := range s.registry.Fields() {
				if field.ResourceType == endpoint.ResourceType {
					out.Fields[field.Key] = plan.Field(row, field.Key)
				}
			}
		}
		for _, branch := range plan.Branches {
			orgs := branch.Clause.OrgIDs
			out.Scopes = append(out.Scopes, PreviewScope{
				BindingIDs: branch.BindingIDs, All: orgs == nil && branch.Clause.UserIDs == nil && branch.Clause.OwnerIDs == nil,
				OrgIDs: orgs[:min(30, len(orgs))], OrgCount: len(orgs), UserIDs: branch.Clause.UserIDs, OwnerIDs: branch.Clause.OwnerIDs,
			})
			if !hasTarget || branch.Clause.Matches(row) {
				out.BindingIDs = append(out.BindingIDs, branch.BindingIDs...)
			}
		}
		slices.Sort(out.BindingIDs)
		out.BindingIDs = slices.Compact(out.BindingIDs)
		return nil
	})
	return out, err
}

func (s *AuthzService) ManageRole(ctx context.Context, p principal.Principal, action, id string, mutate func(context.Context) error) error {
	return s.WithAuthorizationLock(ctx, p.EffectiveTenant(), true, func(tx context.Context, _ int64) error {
		if err := s.RequireSuper(tx, p, RoleWrite); err != nil {
			return err
		}
		var before *domain.Role
		var err error
		if id != "" {
			before, err = s.repo.FindRoleByID(tx, p.EffectiveTenant(), id)
			if err != nil {
				return err
			}
		}
		if err := mutate(tx); err != nil {
			return err
		}
		var after *domain.Role
		if id != "" && action != "authz.role.deleted" {
			after, err = s.repo.FindRoleByID(tx, p.EffectiveTenant(), id)
			if err != nil {
				return err
			}
		}
		return s.RecordChange(tx, p, domain.AuditChange{Action: action, ResourceType: "authz.role", ResourceID: id, Before: before, After: after})
	})
}

// ValidateBaseRole protects every automatic assignment of the shared user role.
func (s *AuthzService) ValidateBaseRole(ctx context.Context, tenant string) error {
	role, err := s.repo.FindRoleByCode(ctx, tenant, domain.RoleUser)
	if err != nil {
		return err
	}
	if role == nil || role.Status != "active" {
		return apperr.Conflict("the base account role is not active")
	}
	for _, code := range role.Permissions {
		if !slices.Contains(baseUserPermissions, code) {
			return apperr.Conflict("the automatic user role contains non-base permissions")
		}
	}
	return nil
}

func (s *AuthzService) BindExistingCredential(ctx context.Context, p principal.Principal, kind principal.Kind, subjectID, roleCode string) error {
	if err := s.RequireSuper(ctx, p, BindingGrant); err != nil {
		return err
	}
	if kind != principal.KindAPIKey && kind != principal.KindService {
		return apperr.Validation("invalid credential principal kind")
	}
	if roleCode == domain.RoleSuperAdmin {
		return apperr.Validation("super administrator bindings require a user")
	}
	role, err := s.repo.FindRoleByCode(ctx, p.EffectiveTenant(), roleCode)
	if err != nil {
		return err
	}
	if role == nil || role.Status != "active" {
		return apperr.Validation("credential role is missing or inactive")
	}
	b, err := s.BindRole(ctx, BindRoleInput{TenantID: p.EffectiveTenant(), SubjectKind: kind, SubjectID: subjectID, RoleID: role.ID, GrantedBy: p.ID, Source: "credential"})
	if err != nil {
		return err
	}
	return s.RecordChange(ctx, p, domain.AuditChange{Action: "authz.binding.granted", ResourceType: "authz.binding", ResourceID: b.ID, After: b})
}
