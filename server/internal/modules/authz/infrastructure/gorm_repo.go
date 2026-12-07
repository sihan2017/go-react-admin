package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type permPO struct {
	Code         string    `gorm:"column:code;primaryKey"`
	Name         string    `gorm:"column:name"`
	Type         string    `gorm:"column:type"`
	ResourceType string    `gorm:"column:resource_type"`
	ParentCode   string    `gorm:"column:parent_code"`
	MenuPath     string    `gorm:"column:menu_path"`
	MenuIcon     string    `gorm:"column:menu_icon"`
	SortOrder    int       `gorm:"column:sort_order"`
	Description  string    `gorm:"column:description"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
}

func (permPO) TableName() string { return "authz_permissions" }

type rolePO struct {
	ID           string    `gorm:"column:id;primaryKey"`
	TenantID     string    `gorm:"column:tenant_id"`
	Code         string    `gorm:"column:code"`
	Name         string    `gorm:"column:name"`
	Description  string    `gorm:"column:description"`
	IsBuiltin    bool      `gorm:"column:is_builtin"`
	IsImmutable  bool      `gorm:"column:is_immutable"`
	DataScope    string    `gorm:"column:data_scope"`
	CustomOrgIDs []byte    `gorm:"column:custom_org_ids;type:jsonb"`
	Status       string    `gorm:"column:status"`
	CreatedAt    time.Time `gorm:"column:created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
}

func (rolePO) TableName() string { return "authz_roles" }

type rolePermPO struct {
	RoleID         string `gorm:"column:role_id;primaryKey"`
	PermissionCode string `gorm:"column:permission_code;primaryKey"`
}

func (rolePermPO) TableName() string { return "authz_role_permissions" }

type roleBindingPO struct {
	ID              string     `gorm:"column:id;primaryKey"`
	TenantID        string     `gorm:"column:tenant_id"`
	SubjectKind     string     `gorm:"column:subject_kind"`
	SubjectID       string     `gorm:"column:subject_id"`
	RoleID          string     `gorm:"column:role_id"`
	ScopeOrgID      *string    `gorm:"column:scope_org_id"`
	IncludeChildren bool       `gorm:"column:include_children"`
	ExpiresAt       *time.Time `gorm:"column:expires_at"`
	Source          string
	GrantedBy       string
	CreatedAt       time.Time `gorm:"column:created_at"`
}

func (roleBindingPO) TableName() string { return "authz_role_bindings" }

type GormRoleRepo struct {
	db *gorm.DB
}

func NewGormRoleRepo(db *gorm.DB) *GormRoleRepo {
	return &GormRoleRepo{db: db}
}

func (r *GormRoleRepo) SyncPermissions(ctx context.Context, defs []domain.PermissionDef) error {
	if len(defs) == 0 {
		return nil
	}
	now := time.Now().UTC()
	rows := make([]permPO, 0, len(defs))
	for _, d := range defs {
		rows = append(rows, permPO{
			Code: d.Code, Name: d.Name, Type: string(d.Type), ResourceType: d.ResourceType,
			ParentCode: d.ParentCode, MenuPath: d.MenuPath, MenuIcon: d.MenuIcon,
			SortOrder: d.SortOrder, Description: d.Description, UpdatedAt: now,
		})
	}
	return uow.DBFromContext(ctx, r.db).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "type", "resource_type", "parent_code", "menu_path", "menu_icon", "sort_order", "description", "updated_at"}),
	}).Create(&rows).Error
}

func (r *GormRoleRepo) ListPermissions(ctx context.Context) ([]domain.PermissionDef, error) {
	var rows []permPO
	if err := uow.DBFromContext(ctx, r.db).Order("sort_order ASC, code ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.PermissionDef, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.PermissionDef{
			Code: row.Code, Name: row.Name, Type: domain.PermType(row.Type), ResourceType: row.ResourceType,
			ParentCode: row.ParentCode, MenuPath: row.MenuPath, MenuIcon: row.MenuIcon,
			SortOrder: row.SortOrder, Description: row.Description,
		})
	}
	return out, nil
}

func (r *GormRoleRepo) toDomainRole(ctx context.Context, po rolePO) (*domain.Role, error) {
	var orgIDs []string
	if len(po.CustomOrgIDs) > 0 {
		_ = json.Unmarshal(po.CustomOrgIDs, &orgIDs)
	}
	var perms []string
	if err := uow.DBFromContext(ctx, r.db).Model(&rolePermPO{}).Where("role_id = ?", po.ID).Pluck("permission_code", &perms).Error; err != nil {
		return nil, err
	}
	return &domain.Role{
		ID:           po.ID,
		TenantID:     po.TenantID,
		Code:         po.Code,
		Name:         po.Name,
		Description:  po.Description,
		IsBuiltin:    po.IsBuiltin,
		IsImmutable:  po.IsImmutable,
		DataScope:    domain.DataScope(po.DataScope),
		CustomOrgIDs: orgIDs,
		Status:       po.Status,
		Permissions:  perms,
		CreatedAt:    po.CreatedAt,
		UpdatedAt:    po.UpdatedAt,
	}, nil
}

func toRolePO(role *domain.Role) rolePO {
	orgBytes, _ := json.Marshal(role.CustomOrgIDs)
	if len(orgBytes) == 0 || string(orgBytes) == "null" {
		orgBytes = []byte("[]")
	}
	return rolePO{
		ID: role.ID, TenantID: role.TenantID, Code: role.Code, Name: role.Name, Description: role.Description,
		IsBuiltin: role.IsBuiltin, IsImmutable: role.IsImmutable, DataScope: string(role.DataScope),
		CustomOrgIDs: orgBytes, Status: role.Status, CreatedAt: role.CreatedAt, UpdatedAt: role.UpdatedAt,
	}
}

func (r *GormRoleRepo) CreateRole(ctx context.Context, role *domain.Role) error {
	po := toRolePO(role)
	return uow.DBFromContext(ctx, r.db).Create(&po).Error
}

func (r *GormRoleRepo) UpdateRole(ctx context.Context, role *domain.Role) error {
	po := toRolePO(role)
	return uow.DBFromContext(ctx, r.db).Save(&po).Error
}

func (r *GormRoleRepo) DeleteRole(ctx context.Context, tenantID, id string) error {
	return uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&rolePO{}).Error
}

func (r *GormRoleRepo) FindRoleByID(ctx context.Context, tenantID, id string) (*domain.Role, error) {
	var po rolePO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.toDomainRole(ctx, po)
}

func (r *GormRoleRepo) FindRoleByCode(ctx context.Context, tenantID, code string) (*domain.Role, error) {
	var po rolePO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND code = ?", tenantID, code).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.toDomainRole(ctx, po)
}

func (r *GormRoleRepo) ListRoles(ctx context.Context, tenantID string) ([]domain.Role, error) {
	var pos []rolePO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenantID).Order("is_builtin DESC, created_at ASC").Find(&pos).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Role, 0, len(pos))
	for _, po := range pos {
		d, err := r.toDomainRole(ctx, po)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, nil
}

func (r *GormRoleRepo) ReplaceRolePermissions(ctx context.Context, roleID string, codes []string) error {
	db := uow.DBFromContext(ctx, r.db)
	if err := db.Where("role_id = ?", roleID).Delete(&rolePermPO{}).Error; err != nil {
		return err
	}
	if len(codes) == 0 {
		return nil
	}
	rows := make([]rolePermPO, 0, len(codes))
	seen := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		if _, ok := seen[code]; ok || code == "" {
			continue
		}
		seen[code] = struct{}{}
		rows = append(rows, rolePermPO{RoleID: roleID, PermissionCode: code})
	}
	return db.Create(&rows).Error
}

func (r *GormRoleRepo) CreateBinding(ctx context.Context, b *domain.RoleBinding) error {
	return uow.DBFromContext(ctx, r.db).Create(&roleBindingPO{
		ID: b.ID, TenantID: b.TenantID, SubjectKind: string(b.SubjectKind), SubjectID: b.SubjectID,
		RoleID: b.RoleID, ScopeOrgID: b.ScopeOrgID, IncludeChildren: b.IncludeChildren,
		ExpiresAt: b.ExpiresAt, CreatedAt: b.CreatedAt, Source: b.Source, GrantedBy: b.GrantedBy,
	}).Error
}

// BulkCreateBindings batch-inserts role bindings (directory sync default roles).
func (r *GormRoleRepo) BulkCreateBindings(ctx context.Context, bindings []*domain.RoleBinding) error {
	if len(bindings) == 0 {
		return nil
	}
	pos := make([]roleBindingPO, 0, len(bindings))
	for _, b := range bindings {
		pos = append(pos, roleBindingPO{
			ID: b.ID, TenantID: b.TenantID, SubjectKind: string(b.SubjectKind), SubjectID: b.SubjectID,
			RoleID: b.RoleID, ScopeOrgID: b.ScopeOrgID, IncludeChildren: b.IncludeChildren,
			ExpiresAt: b.ExpiresAt, CreatedAt: b.CreatedAt, Source: b.Source, GrantedBy: b.GrantedBy,
		})
	}
	return uow.DBFromContext(ctx, r.db).CreateInBatches(pos, 2000).Error
}

func (r *GormRoleRepo) DeleteBinding(ctx context.Context, tenantID, id string) error {
	return uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&roleBindingPO{}).Error
}

func (r *GormRoleRepo) ListBindingsBySubject(ctx context.Context, tenantID string, kind principal.Kind, subjectID string) ([]domain.BindingWithRole, error) {
	var bpos []roleBindingPO
	if err := uow.DBFromContext(ctx, r.db).
		Where("tenant_id = ? AND subject_kind = ? AND subject_id = ?", tenantID, string(kind), subjectID).
		Find(&bpos).Error; err != nil {
		return nil, err
	}
	out := make([]domain.BindingWithRole, 0, len(bpos))
	for _, bpo := range bpos {
		role, err := r.FindRoleByID(ctx, tenantID, bpo.RoleID)
		if err != nil {
			return nil, err
		}
		if role == nil {
			continue
		}
		out = append(out, domain.BindingWithRole{
			Binding: domain.RoleBinding{
				ID: bpo.ID, TenantID: bpo.TenantID, SubjectKind: principal.Kind(bpo.SubjectKind),
				SubjectID: bpo.SubjectID, RoleID: bpo.RoleID, ScopeOrgID: bpo.ScopeOrgID,
				IncludeChildren: bpo.IncludeChildren, ExpiresAt: bpo.ExpiresAt, CreatedAt: bpo.CreatedAt, Source: bpo.Source, GrantedBy: bpo.GrantedBy,
			},
			Role: *role,
		})
	}
	return out, nil
}

func (r *GormRoleRepo) ListBindingsByRole(ctx context.Context, tenantID, roleID string) ([]domain.RoleBinding, error) {
	var bpos []roleBindingPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND role_id = ?", tenantID, roleID).Find(&bpos).Error; err != nil {
		return nil, err
	}
	out := make([]domain.RoleBinding, 0, len(bpos))
	for _, bpo := range bpos {
		out = append(out, domain.RoleBinding{
			ID: bpo.ID, TenantID: bpo.TenantID, SubjectKind: principal.Kind(bpo.SubjectKind),
			SubjectID: bpo.SubjectID, RoleID: bpo.RoleID, ScopeOrgID: bpo.ScopeOrgID,
			IncludeChildren: bpo.IncludeChildren, ExpiresAt: bpo.ExpiresAt, CreatedAt: bpo.CreatedAt, Source: bpo.Source, GrantedBy: bpo.GrantedBy,
		})
	}
	return out, nil
}

func (r *GormRoleRepo) ListBindingsByRolePaged(ctx context.Context, tenantID, roleID string, offset, limit int) ([]domain.RoleBinding, int64, error) {
	q := uow.DBFromContext(ctx, r.db).Model(&roleBindingPO{}).Where("tenant_id = ? AND role_id = ?", tenantID, roleID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 20
	}
	var bpos []roleBindingPO
	if err := q.Order("created_at DESC").Offset(offset).Limit(limit).Find(&bpos).Error; err != nil {
		return nil, 0, err
	}
	out := make([]domain.RoleBinding, 0, len(bpos))
	for _, bpo := range bpos {
		out = append(out, domain.RoleBinding{
			ID: bpo.ID, TenantID: bpo.TenantID, SubjectKind: principal.Kind(bpo.SubjectKind),
			SubjectID: bpo.SubjectID, RoleID: bpo.RoleID, ScopeOrgID: bpo.ScopeOrgID,
			IncludeChildren: bpo.IncludeChildren, ExpiresAt: bpo.ExpiresAt, CreatedAt: bpo.CreatedAt, Source: bpo.Source, GrantedBy: bpo.GrantedBy,
		})
	}
	return out, total, nil
}

func (r *GormRoleRepo) ListRoleCodesBySubjects(ctx context.Context, tenantID string, kind principal.Kind, subjectIDs []string) (map[string][]string, error) {
	out := make(map[string][]string)
	if len(subjectIDs) == 0 {
		return out, nil
	}
	type row struct {
		SubjectID string `gorm:"column:subject_id"`
		RoleCode  string `gorm:"column:role_code"`
	}
	var rows []row
	err := uow.DBFromContext(ctx, r.db).
		Table("authz_role_bindings rb").
		Select("rb.subject_id, rl.code AS role_code").
		Joins("JOIN authz_roles rl ON rl.id = rb.role_id").
		Where("rb.tenant_id = ? AND rb.subject_kind = ? AND rb.subject_id IN ?", tenantID, string(kind), subjectIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.SubjectID] = append(out[r.SubjectID], r.RoleCode)
	}
	return out, nil
}

func toBindingDomain(p roleBindingPO) domain.RoleBinding {
	return domain.RoleBinding{ID: p.ID, TenantID: p.TenantID, SubjectKind: principal.Kind(p.SubjectKind), SubjectID: p.SubjectID, RoleID: p.RoleID, ScopeOrgID: p.ScopeOrgID, IncludeChildren: p.IncludeChildren, ExpiresAt: p.ExpiresAt, CreatedAt: p.CreatedAt, Source: p.Source, GrantedBy: p.GrantedBy}
}
