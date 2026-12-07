package application

import (
	"context"
	"slices"

	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/dsh/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

type Application struct {
	ID   string `json:"id"`
	Href string `json:"href"`
}

type UserInfo struct {
	ID          string `json:"id"`
	TenantID    string `json:"tenant_id"`
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
}

type Bootstrap struct {
	User           UserInfo            `json:"user"`
	Applications   []Application       `json:"applications"`
	Menus          []authzapp.MenuNode `json:"menus"`
	Agents         []domain.Resource   `json:"agents"`
	Skills         []domain.Resource   `json:"skills"`
	PolicyRevision int64               `json:"policy_revision"`
}

type CatalogService struct {
	repo      domain.CatalogRepository
	authz     *authzapp.AuthzService
	admission *Service
}

func NewCatalogService(repo domain.CatalogRepository, authz *authzapp.AuthzService, admission *Service) *CatalogService {
	return &CatalogService{repo: repo, authz: authz, admission: admission}
}

func (s *CatalogService) requireManagement(ctx context.Context, p principal.Principal, write bool) error {
	session, err := s.authz.Session(ctx, p)
	if err != nil {
		return err
	}
	if !session.HasPermission("dsh:catalog:write") && (write || !session.HasPermission("dsh:catalog:read")) {
		return apperr.Forbidden("DSH catalog management permission required")
	}
	return nil
}

func (s *CatalogService) SaveResource(ctx context.Context, actor principal.Principal, resource domain.Resource) error {
	if err := domain.ValidateResource(resource); err != nil {
		return err
	}
	resource.TenantID = actor.EffectiveTenant()
	return s.authz.WithAuthorizationLock(ctx, resource.TenantID, true, func(tx context.Context, _ int64) error {
		if err := s.requireManagement(tx, actor, true); err != nil {
			return err
		}
		return s.repo.SaveResource(tx, resource)
	})
}

func (s *CatalogService) ListResources(ctx context.Context, actor principal.Principal) ([]domain.Resource, error) {
	if err := s.requireManagement(ctx, actor, false); err != nil {
		return nil, err
	}
	return s.repo.ListResources(ctx, actor.EffectiveTenant())
}

func (s *CatalogService) DeleteResource(ctx context.Context, actor principal.Principal, kind domain.ResourceKind, resourceID string) error {
	if err := domain.ValidateResourceRef(kind, resourceID); err != nil {
		return err
	}
	return s.authz.WithAuthorizationLock(ctx, actor.EffectiveTenant(), true, func(tx context.Context, _ int64) error {
		if err := s.requireManagement(tx, actor, true); err != nil {
			return err
		}
		return s.repo.DeleteResource(tx, actor.EffectiveTenant(), kind, resourceID)
	})
}

func (s *CatalogService) ReplaceGrants(ctx context.Context, actor principal.Principal, kind domain.ResourceKind, resourceID string, grants []domain.Grant) error {
	if err := domain.ValidateResourceRef(kind, resourceID); err != nil {
		return err
	}
	seen := map[domain.Grant]bool{}
	for _, grant := range grants {
		if err := domain.ValidateGrant(grant); err != nil {
			return err
		}
		if seen[grant] {
			return apperr.Validation("duplicate DSH resource grant")
		}
		seen[grant] = true
	}
	return s.authz.WithAuthorizationLock(ctx, actor.EffectiveTenant(), true, func(tx context.Context, _ int64) error {
		if err := s.requireManagement(tx, actor, true); err != nil {
			return err
		}
		return s.repo.ReplaceGrants(tx, actor.EffectiveTenant(), kind, resourceID, grants)
	})
}

func (s *CatalogService) ListGrants(ctx context.Context, actor principal.Principal, kind domain.ResourceKind, resourceID string) ([]domain.Grant, error) {
	if err := domain.ValidateResourceRef(kind, resourceID); err != nil {
		return nil, err
	}
	if err := s.requireManagement(ctx, actor, false); err != nil {
		return nil, err
	}
	return s.repo.ListGrants(ctx, actor.EffectiveTenant(), kind, resourceID)
}

// Authorize rechecks the persistent login session, application permission, and
// an enabled resource's direct-user or active-role grant under one policy lock.
func (s *CatalogService) Authorize(ctx context.Context, caller principal.Principal, action string, kind domain.ResourceKind, resourceID string) (domain.Decision, error) {
	decision := domain.Decision{}
	if action != "use" {
		return decision, apperr.Validation("unsupported DSH resource action")
	}
	if err := domain.ValidateResourceRef(kind, resourceID); err != nil {
		return decision, err
	}
	err := s.authz.WithAuthorizationLock(ctx, caller.EffectiveTenant(), false, func(tx context.Context, revision int64) error {
		decision.PolicyRevision = revision
		if err := s.admission.AuthenticateInteractive(tx, caller); err != nil {
			return err
		}
		if err := s.admission.RequireApplication(tx, caller, "dsh"); err != nil {
			return err
		}
		session, err := s.authz.Session(tx, caller)
		if err != nil {
			return err
		}
		allowed, err := s.repo.Authorized(tx, caller.EffectiveTenant(), kind, resourceID, action, caller.ID, session.RoleCodes())
		if err != nil {
			return err
		}
		decision.Allowed = allowed
		if !allowed {
			decision.Reason = "resource grant required"
		}
		return nil
	})
	return decision, err
}

func applicationsFor(permissions []string) []Application {
	applications := []Application{}
	if slices.Contains(permissions, "app:admin:access") {
		applications = append(applications, Application{ID: "admin", Href: "/admin/"})
	}
	return append(applications, Application{ID: "dsh", Href: "/"})
}

func (s *CatalogService) Bootstrap(ctx context.Context, caller principal.Principal) (*Bootstrap, error) {
	if err := s.admission.AuthenticateInteractive(ctx, caller); err != nil {
		return nil, err
	}
	if err := s.admission.RequireApplication(ctx, caller, "dsh"); err != nil {
		return nil, err
	}
	capabilities, err := s.authz.GetSubjectCapabilities(ctx, caller)
	if err != nil {
		return nil, err
	}
	resources, err := s.repo.ListAuthorized(ctx, caller.EffectiveTenant(), caller.ID, capabilities.Roles)
	if err != nil {
		return nil, err
	}
	out := &Bootstrap{
		User:         UserInfo{ID: caller.ID, TenantID: caller.EffectiveTenant(), Username: caller.Username, DisplayName: caller.DisplayName},
		Applications: []Application{}, Menus: capabilities.Menus, Agents: []domain.Resource{}, Skills: []domain.Resource{},
		PolicyRevision: capabilities.Revision,
	}
	out.Applications = applicationsFor(capabilities.Permissions)
	for _, resource := range resources {
		switch resource.Kind {
		case domain.ResourceAgent:
			out.Agents = append(out.Agents, resource)
		case domain.ResourceSkill:
			out.Skills = append(out.Skills, resource)
		}
	}
	return out, nil
}
