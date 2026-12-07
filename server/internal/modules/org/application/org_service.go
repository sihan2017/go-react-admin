package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	authz "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/modules/org/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
)

type OrgTreeNode struct {
	domain.Organization
	LeaderName      string         `json:"leader_name,omitempty"`
	LeaderCode      string         `json:"leader_code,omitempty"`
	DirectUserCount *int           `json:"direct_user_count,omitempty"`
	TotalUserCount  *int           `json:"total_user_count,omitempty"`
	Children        []*OrgTreeNode `json:"children,omitempty"`
}

type OrgService struct {
	orgs  domain.OrgRepository
	pos   domain.PositionRepository
	users domain.UserRepository
	uow   uow.UnitOfWork
}

func NewOrgService(orgs domain.OrgRepository, pos domain.PositionRepository, users domain.UserRepository, u uow.UnitOfWork) *OrgService {
	return &OrgService{orgs: orgs, pos: pos, users: users, uow: u}
}

type CreateOrgInput struct {
	TenantID    string
	ParentID    *string
	Code        string
	Name        string
	OrgType     string
	Description string
	SortOrder   int
	LeaderID    *string
	Source      domain.Source
	ExternalID  string
	Ext         map[string]any
}

func (s *OrgService) CreateOrg(ctx context.Context, in CreateOrgInput) (*domain.Organization, error) {
	if in.TenantID == "" {
		in.TenantID = "default"
	}
	if strings.TrimSpace(in.Code) == "" || strings.TrimSpace(in.Name) == "" {
		return nil, apperr.Validation("org code and name are required")
	}
	if existing, err := s.orgs.FindByCode(ctx, in.TenantID, in.Code); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, apperr.Conflict("organization code already exists")
	}

	var parent *domain.Organization
	if in.ParentID != nil && *in.ParentID != "" {
		var err error
		parent, err = s.orgs.FindByID(ctx, in.TenantID, *in.ParentID)
		if err != nil {
			return nil, err
		}
		if parent == nil {
			return nil, apperr.NotFound("parent organization not found")
		}
	}

	id := uuid.NewString()
	path, depth := domain.BuildPath(id, parent)
	src := in.Source
	if src == "" {
		src = domain.SourceLocal
	}
	orgType := in.OrgType
	if orgType == "" {
		orgType = defaultOrgTypeForDepth(depth)
	}
	now := time.Now().UTC()
	org := &domain.Organization{
		ID:          id,
		TenantID:    in.TenantID,
		ParentID:    in.ParentID,
		Code:        in.Code,
		Name:        in.Name,
		OrgType:     orgType,
		Description: in.Description,
		Path:        path,
		Depth:       depth,
		SortOrder:   in.SortOrder,
		Status:      domain.StatusActive,
		LeaderID:    in.LeaderID,
		Source:      src,
		ExternalID:  in.ExternalID,
		Ext:         in.Ext,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.orgs.Create(ctx, org); err != nil {
		return nil, err
	}
	return org, nil
}

func defaultOrgTypeForDepth(depth int) string {
	switch depth {
	case 0:
		return "group"
	case 1:
		return "division"
	case 2:
		return "company"
	case 3:
		return "center"
	case 4:
		return "department"
	case 5:
		return "section"
	default:
		return "team"
	}
}

type UpdateOrgInput struct {
	TenantID    string
	ID          string
	Name        *string
	OrgType     *string
	Description *string
	SortOrder   *int
	Status      *domain.Status
	LeaderID    *string
	ClearLeader bool
	ParentID    *string
	MoveRoot    bool
	Ext         map[string]any
}

func (s *OrgService) UpdateOrg(ctx context.Context, in UpdateOrgInput) (*domain.Organization, error) {
	var updated *domain.Organization
	err := s.uow.WithinTx(ctx, func(txCtx context.Context) error {
		org, err := s.orgs.FindByID(txCtx, in.TenantID, in.ID)
		if err != nil {
			return err
		}
		if org == nil {
			return apperr.NotFound("organization not found")
		}
		if in.Name != nil {
			org.Name = *in.Name
		}
		if in.OrgType != nil {
			org.OrgType = *in.OrgType
		}
		if in.Description != nil {
			org.Description = *in.Description
		}
		if in.SortOrder != nil {
			org.SortOrder = *in.SortOrder
		}
		if in.Status != nil {
			org.Status = *in.Status
		}
		if in.ClearLeader {
			org.LeaderID = nil
		} else if in.LeaderID != nil {
			if *in.LeaderID == "" {
				org.LeaderID = nil
			} else {
				org.LeaderID = in.LeaderID
			}
		}
		if in.Ext != nil {
			org.Ext = in.Ext
		}

		// Handle parent move cleanly by updating subtree materialized paths
		if in.MoveRoot || (in.ParentID != nil && (org.ParentID == nil || *in.ParentID != *org.ParentID)) {
			var newParent *domain.Organization
			if !in.MoveRoot && in.ParentID != nil && *in.ParentID != "" {
				if *in.ParentID == org.ID {
					return apperr.Validation("organization cannot be its own parent")
				}
				newParent, err = s.orgs.FindByID(txCtx, in.TenantID, *in.ParentID)
				if err != nil {
					return err
				}
				if newParent == nil {
					return apperr.NotFound("target parent organization not found")
				}
				if strings.HasPrefix(newParent.Path, org.Path) {
					return apperr.Validation("cannot move organization under its own descendant")
				}
				org.ParentID = in.ParentID
			} else {
				org.ParentID = nil
			}
			oldPath, oldDepth := org.Path, org.Depth
			newPath, newDepth := domain.BuildPath(org.ID, newParent)
			if oldPath != newPath {
				if err := s.orgs.UpdatePathPrefix(txCtx, in.TenantID, oldPath, newPath, newDepth-oldDepth); err != nil {
					return err
				}
				org.Path = newPath
				org.Depth = newDepth
			}
		}

		org.UpdatedAt = time.Now().UTC()
		if err := s.orgs.Update(txCtx, org); err != nil {
			return err
		}
		updated = org
		return nil
	})
	return updated, err
}

func (s *OrgService) DeleteOrg(ctx context.Context, tenantID, id string) error {
	sub, err := s.orgs.ListSubtreeIDs(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if len(sub) > 1 {
		return apperr.Conflict("cannot delete organization with children")
	}
	return s.orgs.Delete(ctx, tenantID, id)
}

func (s *OrgService) ListOrgs(ctx context.Context, tenantID string) ([]domain.Organization, error) {
	return s.orgs.ListAll(ctx, tenantID)
}

func (s *OrgService) GetOrgTree(ctx context.Context, tenantID string, statsPlan authz.AccessPlan) ([]*OrgTreeNode, error) {
	all, err := s.orgs.ListAll(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	directCounts := map[string]int{}
	leaderIDs := make([]string, 0)
	leaderSeen := make(map[string]struct{})
	for _, o := range all {
		if o.LeaderID != nil && *o.LeaderID != "" {
			if _, ok := leaderSeen[*o.LeaderID]; !ok {
				leaderSeen[*o.LeaderID] = struct{}{}
				leaderIDs = append(leaderIDs, *o.LeaderID)
			}
		}
	}
	leaders := map[string]domain.UserBasic{}
	if s.users != nil {
		if statsPlan.Admitted {
			counts, err := s.users.CountUsersByPrimaryOrg(ctx, domain.UserFilter{TenantID: tenantID, Access: recordFilter(statsPlan)})
			if err != nil {
				return nil, err
			}
			directCounts = counts
		}
		if l, err := s.users.FindUsersBasicByIDs(ctx, tenantID, leaderIDs); err == nil {
			leaders = l
		}
	}

	nodes := make(map[string]*OrgTreeNode, len(all))
	for i := range all {
		o := all[i]
		n := &OrgTreeNode{Organization: o}
		if statsPlan.Admitted {
			count := directCounts[o.ID]
			n.DirectUserCount = &count
		}
		if o.LeaderID != nil && *o.LeaderID != "" {
			if lb, ok := leaders[*o.LeaderID]; ok {
				n.LeaderName = lb.DisplayName
				n.LeaderCode = lb.Code
			}
		}
		nodes[o.ID] = n
	}

	var roots []*OrgTreeNode
	for i := range all {
		n := nodes[all[i].ID]
		if n.ParentID != nil && *n.ParentID != "" {
			if p, ok := nodes[*n.ParentID]; ok {
				p.Children = append(p.Children, n)
				continue
			}
		}
		roots = append(roots, n)
	}

	// Bottom-up roll-up of total_user_count across 7 levels
	var rollUp func(node *OrgTreeNode) int
	rollUp = func(node *OrgTreeNode) int {
		sum := *node.DirectUserCount
		for _, ch := range node.Children {
			sum += rollUp(ch)
		}
		node.TotalUserCount = &sum
		return sum
	}
	if statsPlan.Admitted {
		for _, r := range roots {
			rollUp(r)
		}
	}
	if roots == nil {
		roots = []*OrgTreeNode{}
	}
	return roots, nil
}

func (s *OrgService) ListSubtreeIDs(ctx context.Context, tenantID, orgID string) ([]string, error) {
	return s.orgs.ListSubtreeIDs(ctx, tenantID, orgID)
}

func (s *OrgService) FindOrgByExternalID(ctx context.Context, tenantID, extID string) (*domain.Organization, error) {
	return s.orgs.FindByExternalID(ctx, tenantID, extID)
}

func (s *OrgService) UpsertSyncedOrg(ctx context.Context, org *domain.Organization) error {
	existing, err := s.orgs.FindByExternalID(ctx, org.TenantID, org.ExternalID)
	if err != nil {
		return err
	}
	if existing == nil && org.Code != "" {
		existing, err = s.orgs.FindByCode(ctx, org.TenantID, org.Code)
		if err != nil {
			return err
		}
	}
	if existing == nil {
		return s.orgs.Create(ctx, org)
	}
	org.ID = existing.ID
	org.CreatedAt = existing.CreatedAt
	return s.orgs.Update(ctx, org)
}

// Position operations
func (s *OrgService) ListPositions(ctx context.Context, tenantID string) ([]domain.Position, error) {
	return s.pos.ListAll(ctx, tenantID)
}

func (s *OrgService) CreatePosition(ctx context.Context, tenantID, code, name, desc string) (*domain.Position, error) {
	if existing, err := s.pos.FindByCode(ctx, tenantID, code); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, apperr.Conflict("position code already exists")
	}
	now := time.Now().UTC()
	p := &domain.Position{
		ID: uuid.NewString(), TenantID: tenantID, Code: code, Name: name, Description: desc,
		Status: domain.StatusActive, Source: domain.SourceLocal, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.pos.Create(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *OrgService) UpdatePosition(ctx context.Context, tenantID, id, name, desc, status string) (*domain.Position, error) {
	p, err := s.pos.FindByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, apperr.NotFound("position not found")
	}
	if name != "" {
		p.Name = name
	}
	p.Description = desc
	if status != "" {
		p.Status = domain.Status(status)
	}
	p.UpdatedAt = time.Now().UTC()
	if err := s.pos.Update(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *OrgService) DeletePosition(ctx context.Context, tenantID, id string) error {
	return s.pos.Delete(ctx, tenantID, id)
}

func (s *OrgService) FindPositionByExternalID(ctx context.Context, tenantID, extID string) (*domain.Position, error) {
	return s.pos.FindByExternalID(ctx, tenantID, extID)
}

func (s *OrgService) UpsertSyncedPosition(ctx context.Context, p *domain.Position) error {
	existing, err := s.pos.FindByExternalID(ctx, p.TenantID, p.ExternalID)
	if err != nil {
		return err
	}
	if existing == nil && p.Code != "" {
		existing, err = s.pos.FindByCode(ctx, p.TenantID, p.Code)
		if err != nil {
			return err
		}
	}
	if existing == nil {
		return s.pos.Create(ctx, p)
	}
	p.ID = existing.ID
	p.CreatedAt = existing.CreatedAt
	return s.pos.Update(ctx, p)
}
