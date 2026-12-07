package application

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	authz "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

const (
	PersonnelList     = "org.user.list"
	PersonnelDetail   = "org.user.detail"
	PersonnelCreate   = "org.user.create"
	PersonnelUpdate   = "org.user.update"
	PersonnelTransfer = "org.user.transfer"
	PersonnelStatus   = "org.user.batch_status"
	PersonnelPassword = "org.user.reset_password"
	PersonnelStats    = "org.user.stats"
)

type PersonnelService struct {
	users          *UserService
	authz          *authzapp.AuthzService
	revokeSessions func(context.Context, string, string) error
}

func NewPersonnelService(users *UserService, az *authzapp.AuthzService) *PersonnelService {
	return &PersonnelService{users: users, authz: az}
}

func (s *PersonnelService) SetSessionRevoker(fn func(context.Context, string, string) error) {
	s.revokeSessions = fn
}

func UserRecord(u *domain.User) authz.Record {
	r := authz.Record{ID: u.ID}
	if u.PrimaryOrgID != nil {
		r.OrgID = *u.PrimaryOrgID
	}
	return r
}

func recordFilter(plan authz.AccessPlan) []domain.UserAccessClause {
	out := make([]domain.UserAccessClause, 0, len(plan.Branches))
	for _, branch := range plan.Branches {
		out = append(out, domain.UserAccessClause{UserIDs: branch.Clause.UserIDs, OrgIDs: branch.Clause.OrgIDs})
	}
	return out
}

func (s *PersonnelService) List(ctx context.Context, filter domain.UserFilter, plan authz.AccessPlan) ([]domain.User, int64, error) {
	filter.Access = recordFilter(plan)
	return s.users.ListUsers(ctx, filter)
}

func (s *PersonnelService) Stats(ctx context.Context, tenant string, plan authz.AccessPlan) (domain.PersonnelStats, error) {
	return s.users.users.PersonnelStats(ctx, domain.UserFilter{TenantID: tenant, Access: recordFilter(plan)})
}

func (s *PersonnelService) Detail(ctx context.Context, tenant, id string, plan authz.AccessPlan) (*domain.User, error) {
	u, err := s.users.GetByID(ctx, tenant, id)
	if err != nil {
		return nil, err
	}
	if u == nil || !plan.Allows(UserRecord(u)) {
		return nil, apperr.NotFound("user not found")
	}
	return u, nil
}

func (s *PersonnelService) write(ctx context.Context, p principal.Principal, endpoint string, revise bool, fn func(context.Context, authz.AccessPlan) error) error {
	return s.authz.WithAuthorizationLock(ctx, p.EffectiveTenant(), revise, func(tx context.Context, _ int64) error {
		session, err := s.authz.Session(tx, p)
		if err != nil {
			return err
		}
		plan, err := session.Plan(endpoint)
		if err != nil {
			return err
		}
		if !plan.Admitted {
			return apperr.Forbidden("endpoint permission required")
		}
		return fn(tx, plan)
	})
}

func (s *PersonnelService) lockedUser(tx context.Context, tenant, id string, plan authz.AccessPlan) (*domain.User, error) {
	u, err := s.users.users.FindForUpdate(tx, tenant, id)
	if err != nil {
		return nil, err
	}
	if u == nil || !plan.Allows(UserRecord(u)) {
		return nil, apperr.NotFound("user not found")
	}
	return u, nil
}

func validateFields(plan authz.AccessPlan, row authz.Record, keys ...string) error {
	for _, key := range keys {
		if !plan.Field(row, key).Writable {
			return apperr.Forbidden("field is not writable: " + key)
		}
	}
	return nil
}

func (s *PersonnelService) Create(ctx context.Context, p principal.Principal, in CreateUserInput, fields []string) (*domain.User, error) {
	var created *domain.User
	in.TenantID = p.EffectiveTenant()
	in.Source = domain.SourceLocal
	err := s.write(ctx, p, PersonnelCreate, true, func(tx context.Context, plan authz.AccessPlan) error {
		if in.PrimaryOrgID == nil {
			return apperr.Validation("a primary organization is required")
		}
		target := authz.Record{OrgID: *in.PrimaryOrgID}
		if !plan.Allows(target) {
			return apperr.Forbidden("target organization is outside the create scope")
		}
		if err := s.authz.ValidateOrg(tx, in.TenantID, target.OrgID); err != nil {
			return err
		}
		if err := validateFields(plan, target, fields...); err != nil {
			return err
		}
		if err := s.authz.ValidateBaseRole(tx, in.TenantID); err != nil {
			return err
		}
		var err error
		created, err = s.users.CreateUser(tx, in)
		if err != nil {
			return err
		}
		_, err = s.authz.BindRole(tx, authzapp.BindRoleInput{TenantID: in.TenantID, SubjectID: created.ID, RoleCode: authz.RoleUser, Source: "account_creation"})
		return err
	})
	return created, err
}

func (s *PersonnelService) Update(ctx context.Context, p principal.Principal, id string, in UpdateUserInput, fields []string) error {
	in.TenantID, in.ID = p.EffectiveTenant(), id
	return s.write(ctx, p, PersonnelUpdate, false, func(tx context.Context, plan authz.AccessPlan) error {
		u, err := s.lockedUser(tx, in.TenantID, id, plan)
		if err != nil {
			return err
		}
		if err := validateFields(plan, UserRecord(u), fields...); err != nil {
			return err
		}
		_, err = s.users.UpdateUser(tx, in)
		return err
	})
}

func (s *PersonnelService) protectSuper(ctx context.Context, p principal.Principal, id, action string) error {
	super, err := s.authz.IsSuperTarget(ctx, p.EffectiveTenant(), id)
	if err != nil || !super {
		return err
	}
	return s.authz.RequireSuper(ctx, p, action)
}

func (s *PersonnelService) Transfer(ctx context.Context, p principal.Principal, id, orgID string) error {
	tenant := p.EffectiveTenant()
	return s.write(ctx, p, PersonnelTransfer, true, func(tx context.Context, plan authz.AccessPlan) error {
		u, err := s.lockedUser(tx, tenant, id, plan)
		if err != nil {
			return err
		}
		from := UserRecord(u)
		if !plan.AllowsTogether(from, authz.Record{ID: id, OrgID: orgID}) {
			return apperr.Forbidden("both organizations must belong to the same transfer scope")
		}
		if err := s.authz.ValidateOrg(tx, tenant, orgID); err != nil {
			return err
		}
		if err := s.protectSuper(tx, p, id, "org:user:transfer"); err != nil {
			return err
		}
		members, err := s.users.ListMemberships(tx, tenant, id)
		if err != nil {
			return err
		}
		found := false
		for i := range members {
			members[i].IsPrimary = members[i].OrgID == orgID
			found = found || members[i].IsPrimary
		}
		if !found {
			members = append(members, domain.Membership{ID: uuid.NewString(), TenantID: tenant, UserID: id, OrgID: orgID, IsPrimary: true, Source: domain.SourceLocal, CreatedAt: time.Now().UTC()})
		}
		if _, err := s.users.UpdateUser(tx, UpdateUserInput{TenantID: tenant, ID: id, PrimaryOrgID: &orgID}); err != nil {
			return err
		}
		if err := s.users.ReplaceMemberships(tx, tenant, id, members); err != nil {
			return err
		}
		return s.authz.RecordChange(tx, p, authz.AuditChange{Action: "org.user.transferred", ResourceType: "org.user", ResourceID: id, Before: from.OrgID, After: orgID})
	})
}

func (s *PersonnelService) BatchStatus(ctx context.Context, p principal.Principal, ids []string, status domain.Status) (*BatchStatusResult, error) {
	if len(ids) == 0 || len(ids) > 200 || (status != domain.StatusActive && status != domain.StatusDisabled) {
		return nil, apperr.Validation("select 1 to 200 users and a valid status")
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	tenant := p.EffectiveTenant()
	var result *BatchStatusResult
	err := s.write(ctx, p, PersonnelStatus, true, func(tx context.Context, plan authz.AccessPlan) error {
		protectedTarget := false
		for _, id := range ids {
			if _, err := s.lockedUser(tx, tenant, id, plan); err != nil {
				return err
			}
			protected, err := s.authz.IsSuperTarget(tx, tenant, id)
			if err != nil {
				return err
			}
			protectedTarget = protectedTarget || protected
		}
		if protectedTarget {
			if err := s.authz.RequireSuper(tx, p, "org:user:change_status"); err != nil {
				return err
			}
		}
		if status == domain.StatusDisabled {
			if p.Kind == principal.KindUser && slices.Contains(ids, p.ID) {
				return apperr.Conflict("cannot disable the current account")
			}
			if protectedTarget {
				if err := s.authz.EnsureSuperRemains(tx, tenant, "", ids); err != nil {
					return err
				}
			}
		}
		var err error
		result, err = s.users.BatchUpdateStatus(tx, tenant, ids, status, "")
		if err != nil {
			return err
		}
		if status == domain.StatusDisabled && s.revokeSessions != nil {
			for _, id := range ids {
				if err := s.revokeSessions(tx, tenant, id); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return result, err
}

func (s *PersonnelService) ResetPassword(ctx context.Context, p principal.Principal, id, password string) error {
	tenant := p.EffectiveTenant()
	return s.write(ctx, p, PersonnelPassword, false, func(tx context.Context, plan authz.AccessPlan) error {
		if _, err := s.lockedUser(tx, tenant, id, plan); err != nil {
			return err
		}
		if err := s.protectSuper(tx, p, id, "org:user:reset_password"); err != nil {
			return err
		}
		if err := s.users.ResetPassword(tx, tenant, id, password); err != nil {
			return err
		}
		if s.revokeSessions != nil {
			return s.revokeSessions(tx, tenant, id)
		}
		return nil
	})
}

func (s *OrgService) AuthorizationSubtreeIDs(ctx context.Context, tenant, id string) ([]string, error) {
	return s.orgs.ListActiveSubtreeIDs(ctx, tenant, id)
}

func (s *OrgService) FindOrganization(ctx context.Context, tenant, id string) (*domain.Organization, error) {
	return s.orgs.FindByID(ctx, tenant, id)
}
