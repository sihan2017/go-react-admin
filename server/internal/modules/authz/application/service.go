package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/events"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
)

type AuthzService struct {
	repo                      domain.RoleRepository
	registry                  *domain.Registry
	authorizer                *domain.PipelineAuthorizer
	uow                       uow.UnitOfWork
	bus                       events.Bus
	policies                  domain.PolicyRepository
	identities                domain.IdentityReader
	changeAudit               func(context.Context, principal.Principal, domain.AuditChange) error
	authorizationRevisionSink func(context.Context, string, int64, []string, bool) error
}

func NewAuthzService(
	repo domain.RoleRepository,
	registry *domain.Registry,
	authorizer *domain.PipelineAuthorizer,
	u uow.UnitOfWork,
	bus events.Bus,
) *AuthzService {
	s := &AuthzService{
		repo:       repo,
		registry:   registry,
		authorizer: authorizer,
		uow:        u,
		bus:        bus,
	}
	s.policies, _ = repo.(domain.PolicyRepository)
	return s
}

func (s *AuthzService) Registry() *domain.Registry {
	return s.registry
}

func (s *AuthzService) Authorizer() domain.Authorizer {
	return s.authorizer
}

// Bootstrap syncs code-declared permissions to DB and ensures built-in roles (super_admin, admin, user) exist.
func (s *AuthzService) Bootstrap(ctx context.Context, tenantID string) error {
	if tenantID == "" {
		tenantID = "default"
	}
	defs := s.registry.AllPermissions()
	if err := s.repo.SyncPermissions(ctx, defs); err != nil {
		return err
	}
	allCodes := make([]string, 0, len(defs))
	for _, d := range defs {
		allCodes = append(allCodes, d.Code)
	}

	now := time.Now().UTC()
	// 1. super_admin: immutable, all permissions
	if err := s.ensureBuiltinRole(ctx, tenantID, domain.RoleSuperAdmin, "超级管理员",
		"系统最高权限角色，拥有全部权限且不可修改", true, domain.ScopeAll, allCodes, false, now); err != nil {
		return err
	}
	// 2. admin: mutable, initially granted all permissions (can be narrowed in UI)
	if err := s.ensureBuiltinRole(ctx, tenantID, domain.RoleAdmin, "管理员",
		"内置管理员角色，初期与超级管理员同权，后续可在后台收窄", false, domain.ScopeAll, allCodes, true, now); err != nil {
		return err
	}
	// 3. user: ordinary user (self-service / portal base)
	userDefaults := baseUserPermissions
	if err := s.ensureBuiltinRole(ctx, tenantID, domain.RoleUser, "普通用户",
		"内置普通用户角色，仅个人基础能力与本人数据范围", false, domain.ScopeSelf, userDefaults, true, now); err != nil {
		return err
	}
	return nil
}

// SyncDynamicPermissions persists newly registered dynamic model permissions and updates the immutable super-admin catalog.
func (s *AuthzService) SyncDynamicPermissions(ctx context.Context, tenantID string) error {
	if tenantID == "" {
		tenantID = "default"
	}
	defs := s.registry.AllPermissions()
	if err := s.repo.SyncPermissions(ctx, defs); err != nil {
		return err
	}
	allCodes := make([]string, 0, len(defs))
	for _, d := range defs {
		allCodes = append(allCodes, d.Code)
	}
	if sa, err := s.repo.FindRoleByCode(ctx, tenantID, domain.RoleSuperAdmin); err == nil && sa != nil {
		if err := s.repo.ReplaceRolePermissions(ctx, sa.ID, allCodes); err != nil {
			return err
		}
	}

	return nil
}

func (s *AuthzService) ensureBuiltinRole(
	ctx context.Context,
	tenantID, code, name, desc string,
	immutable bool,
	scope domain.DataScope,
	defaultPerms []string,
	preserveExistingPerms bool,
	now time.Time,
) error {
	existing, err := s.repo.FindRoleByCode(ctx, tenantID, code)
	if err != nil {
		return err
	}
	if existing == nil {
		role := &domain.Role{
			ID:          uuid.NewString(),
			TenantID:    tenantID,
			Code:        code,
			Name:        name,
			Description: desc,
			IsBuiltin:   true,
			IsImmutable: immutable,
			DataScope:   scope,
			Status:      "active",
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		return s.uow.WithinTx(ctx, func(tx context.Context) error {
			if err := s.repo.CreateRole(tx, role); err != nil {
				return err
			}
			if err := s.repo.ReplaceRolePermissions(tx, role.ID, defaultPerms); err != nil {
				return err
			}
			return s.BootstrapRoleRules(tx, role)
		})
	}
	if !preserveExistingPerms {
		return s.repo.ReplaceRolePermissions(ctx, existing.ID, defaultPerms)
	}
	return nil
}

func (s *AuthzService) Check(ctx context.Context, p principal.Principal, action string, res domain.ResourceRef) (domain.Decision, error) {
	return s.authorizer.Check(ctx, p, action, res)
}

func (s *AuthzService) CheckRoute(ctx context.Context, p principal.Principal, endpoint domain.Endpoint, id string) (domain.Decision, error) {
	for actor, depth := &p, 0; actor != nil; actor, depth = actor.Actor, depth+1 {
		if depth > 8 || actor.EffectiveTenant() != p.EffectiveTenant() {
			return domain.Decision{Reason: "invalid delegation chain"}, nil
		}
		if actor.Kind == principal.KindUser {
			state, err := s.identities.AuthorizationUser(ctx, actor.EffectiveTenant(), actor.ID)
			if err != nil || !state.Active {
				return domain.Decision{Reason: "account is not active"}, err
			}
		}
	}
	return s.authorizer.CheckWithGate(ctx, p, endpoint.Action, domain.ResourceRef{Type: endpoint.ResourceType, ID: id}, endpoint.Permission())
}

func (s *AuthzService) Filter(ctx context.Context, p principal.Principal, action, resourceType string) (domain.DataFilter, error) {
	return s.authorizer.Filter(ctx, p, action, resourceType)
}

func (s *AuthzService) ListPermissions(ctx context.Context) ([]domain.PermissionDef, error) {
	return s.registry.AllPermissions(), nil
}

func (s *AuthzService) ListResourceTypes() []domain.ResourceTypeDef {
	return s.registry.AllResourceTypes()
}

func (s *AuthzService) ListRoles(ctx context.Context, tenantID string) ([]domain.Role, error) {
	return s.repo.ListRoles(ctx, tenantID)
}

type CreateRoleInput struct {
	TenantID     string
	Code         string
	Name         string
	Description  string
	DataScope    domain.DataScope
	CustomOrgIDs []string
	Permissions  []string
}

func (s *AuthzService) CreateRole(ctx context.Context, in CreateRoleInput) (*domain.Role, error) {
	if strings.TrimSpace(in.Code) == "" || strings.TrimSpace(in.Name) == "" {
		return nil, apperr.Validation("role code and name are required")
	}
	if existing, err := s.repo.FindRoleByCode(ctx, in.TenantID, in.Code); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, apperr.Conflict("role code already exists")
	}
	if in.DataScope == "" {
		in.DataScope = domain.ScopeSelf
	}
	now := time.Now().UTC()
	role := &domain.Role{
		ID:           uuid.NewString(),
		TenantID:     in.TenantID,
		Code:         in.Code,
		Name:         in.Name,
		Description:  in.Description,
		DataScope:    in.DataScope,
		CustomOrgIDs: in.CustomOrgIDs,
		Status:       "active",
		Permissions:  in.Permissions,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	err := s.uow.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.CreateRole(txCtx, role); err != nil {
			return err
		}
		return s.repo.ReplaceRolePermissions(txCtx, role.ID, in.Permissions)
	})
	return role, err
}

type UpdateRoleInput struct {
	TenantID     string
	ID           string
	Name         *string
	Description  *string
	DataScope    *domain.DataScope
	CustomOrgIDs []string
	Status       *string
	Permissions  []string
	SetPerms     bool
}

func (s *AuthzService) UpdateRole(ctx context.Context, in UpdateRoleInput) (*domain.Role, error) {
	var role *domain.Role
	err := s.uow.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		role, err = s.repo.FindRoleByID(txCtx, in.TenantID, in.ID)
		if err != nil {
			return err
		}
		if role == nil {
			return apperr.NotFound("role not found")
		}
		if role.IsImmutable {
			return apperr.Forbidden("super_admin role is immutable")
		}
		if in.Name != nil {
			role.Name = *in.Name
		}
		if in.Description != nil {
			role.Description = *in.Description
		}
		if in.DataScope != nil {
			role.DataScope = *in.DataScope
		}
		if in.CustomOrgIDs != nil {
			role.CustomOrgIDs = in.CustomOrgIDs
		}
		if in.Status != nil {
			role.Status = *in.Status
		}
		role.UpdatedAt = time.Now().UTC()
		if err := s.repo.UpdateRole(txCtx, role); err != nil {
			return err
		}
		if in.SetPerms {
			if err := s.repo.ReplaceRolePermissions(txCtx, role.ID, in.Permissions); err != nil {
				return err
			}
			role.Permissions = in.Permissions
		}
		return nil
	})
	if err == nil && s.bus != nil {
		if evt, e := events.New("authz.role.updated", in.TenantID, map[string]string{"role_id": in.ID}); e == nil {
			_ = s.bus.Publish(ctx, evt)
		}
	}
	return role, err
}

func (s *AuthzService) DeleteRole(ctx context.Context, tenantID, id string) error {
	role, err := s.repo.FindRoleByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if role == nil {
		return apperr.NotFound("role not found")
	}
	if role.IsBuiltin {
		return apperr.Forbidden("built-in roles cannot be deleted")
	}
	return s.repo.DeleteRole(ctx, tenantID, id)
}

type BindRoleInput struct {
	TenantID        string
	SubjectKind     principal.Kind
	SubjectID       string
	RoleID          string
	RoleCode        string
	ScopeOrgID      *string
	IncludeChildren bool
	ExpiresAt       *time.Time
	Source          string
	GrantedBy       string
}

func (s *AuthzService) BindRole(ctx context.Context, in BindRoleInput) (*domain.RoleBinding, error) {
	if in.SubjectKind == "" {
		in.SubjectKind = principal.KindUser
	}
	var role *domain.Role
	var err error
	if in.RoleID != "" {
		role, err = s.repo.FindRoleByID(ctx, in.TenantID, in.RoleID)
	} else {
		role, err = s.repo.FindRoleByCode(ctx, in.TenantID, in.RoleCode)
	}
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, apperr.NotFound("role not found")
	}
	b := &domain.RoleBinding{
		ID:              uuid.NewString(),
		TenantID:        in.TenantID,
		SubjectKind:     in.SubjectKind,
		SubjectID:       in.SubjectID,
		RoleID:          role.ID,
		ScopeOrgID:      in.ScopeOrgID,
		IncludeChildren: in.IncludeChildren,
		ExpiresAt:       in.ExpiresAt,
		Source:          in.Source,
		GrantedBy:       in.GrantedBy,
		CreatedAt:       time.Now().UTC(),
	}
	if b.Source == "" {
		b.Source = "system"
	}
	if err := s.repo.CreateBinding(ctx, b); err != nil {
		return nil, err
	}
	return b, nil
}

func (s *AuthzService) AssignUserRoleCodes(ctx context.Context, tenantID, userID string, roleCodes []string) error {
	return s.uow.WithinTx(ctx, func(txCtx context.Context) error {
		existing, err := s.repo.ListBindingsBySubject(txCtx, tenantID, principal.KindUser, userID)
		if err != nil {
			return err
		}
		for _, eb := range existing {
			if err := s.repo.DeleteBinding(txCtx, tenantID, eb.Binding.ID); err != nil {
				return err
			}
		}
		for _, code := range roleCodes {
			if _, err := s.BindRole(txCtx, BindRoleInput{
				TenantID:        tenantID,
				SubjectKind:     principal.KindUser,
				SubjectID:       userID,
				RoleCode:        code,
				IncludeChildren: true,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *AuthzService) EnsureSubjectHasRoleCode(ctx context.Context, tenantID string, kind principal.Kind, subjectID, roleCode string) error {
	existing, err := s.repo.ListBindingsBySubject(ctx, tenantID, kind, subjectID)
	if err != nil {
		return err
	}
	for _, b := range existing {
		if b.Role.Code == roleCode {
			return nil
		}
	}
	_, err = s.BindRole(ctx, BindRoleInput{
		TenantID:        tenantID,
		SubjectKind:     kind,
		SubjectID:       subjectID,
		RoleCode:        roleCode,
		IncludeChildren: true,
	})
	return err
}

// EnsureSubjectsHaveRoleCode is the batch variant of EnsureSubjectHasRoleCode:
// one role lookup, one existing-bindings query and batched inserts, instead of
// O(N) round-trips. Used by directory sync for newly provisioned accounts.
func (s *AuthzService) EnsureSubjectsHaveRoleCode(ctx context.Context, tenantID string, kind principal.Kind, subjectIDs []string, roleCode, source string) error {
	if len(subjectIDs) == 0 {
		return nil
	}
	role, err := s.repo.FindRoleByCode(ctx, tenantID, roleCode)
	if err != nil {
		return err
	}
	if role == nil {
		return apperr.NotFound("role not found")
	}
	bySubject, err := s.repo.ListRoleCodesBySubjects(ctx, tenantID, kind, subjectIDs)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	var missing []*domain.RoleBinding
	for _, sid := range subjectIDs {
		codes := bySubject[sid]
		has := false
		for _, c := range codes {
			if c == roleCode {
				has = true
				break
			}
		}
		if has {
			continue
		}
		missing = append(missing, &domain.RoleBinding{
			ID:          uuid.NewString(),
			TenantID:    tenantID,
			SubjectKind: kind,
			SubjectID:   sid,
			RoleID:      role.ID,
			Source:      source,
			CreatedAt:   now,
		})
	}
	return s.repo.BulkCreateBindings(ctx, missing)
}

func (s *AuthzService) DeleteBinding(ctx context.Context, tenantID, id string) error {
	return s.repo.DeleteBinding(ctx, tenantID, id)
}

func (s *AuthzService) ListBindingsBySubject(ctx context.Context, tenantID string, kind principal.Kind, subjectID string) ([]domain.BindingWithRole, error) {
	return s.repo.ListBindingsBySubject(ctx, tenantID, kind, subjectID)
}

func (s *AuthzService) ListBindingsByRolePaged(ctx context.Context, tenantID, roleID string, offset, limit int) ([]domain.RoleBinding, int64, error) {
	return s.repo.ListBindingsByRolePaged(ctx, tenantID, roleID, offset, limit)
}

func (s *AuthzService) ListRoleCodesBySubjects(ctx context.Context, tenantID string, kind principal.Kind, subjectIDs []string) (map[string][]string, error) {
	return s.repo.ListRoleCodesBySubjects(ctx, tenantID, kind, subjectIDs)
}
