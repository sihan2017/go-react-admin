package infrastructure

import (
	"context"
	"encoding/json"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/modules/dsh/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm/clause"
)

type dshResourcePO struct {
	TenantID    string    `gorm:"column:tenant_id;primaryKey"`
	Kind        string    `gorm:"column:kind;primaryKey"`
	ResourceID  string    `gorm:"column:resource_id;primaryKey"`
	DisplayName string    `gorm:"column:display_name"`
	Description string    `gorm:"column:description"`
	Enabled     bool      `gorm:"column:enabled"`
	Metadata    []byte    `gorm:"column:metadata;type:jsonb"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (dshResourcePO) TableName() string { return "dsh_resources" }

type dshGrantPO struct {
	TenantID    string    `gorm:"column:tenant_id;primaryKey"`
	Kind        string    `gorm:"column:kind;primaryKey"`
	ResourceID  string    `gorm:"column:resource_id;primaryKey"`
	SubjectKind string    `gorm:"column:subject_kind;primaryKey"`
	SubjectID   string    `gorm:"column:subject_id;primaryKey"`
	Action      string    `gorm:"column:action;primaryKey"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (dshGrantPO) TableName() string { return "dsh_resource_grants" }

func resourceFromPO(row dshResourcePO) (domain.Resource, error) {
	metadata := map[string]string{}
	if len(row.Metadata) > 0 {
		if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
			return domain.Resource{}, err
		}
	}
	return domain.Resource{
		TenantID: row.TenantID, Kind: domain.ResourceKind(row.Kind), ID: row.ResourceID,
		DisplayName: row.DisplayName, Description: row.Description, Enabled: row.Enabled,
		Metadata: metadata, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, nil
}

func (r *GormRevocationRepo) SaveResource(ctx context.Context, resource domain.Resource) error {
	metadata, err := json.Marshal(resource.Metadata)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if resource.CreatedAt.IsZero() {
		resource.CreatedAt = now
	}
	resource.UpdatedAt = now
	row := dshResourcePO{
		TenantID: resource.TenantID, Kind: string(resource.Kind), ResourceID: resource.ID,
		DisplayName: resource.DisplayName, Description: resource.Description, Enabled: resource.Enabled,
		Metadata: metadata, CreatedAt: resource.CreatedAt, UpdatedAt: resource.UpdatedAt,
	}
	return uow.DBFromContext(ctx, r.db).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "tenant_id"}, {Name: "kind"}, {Name: "resource_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"display_name": row.DisplayName, "description": row.Description, "enabled": row.Enabled,
			"metadata": row.Metadata, "updated_at": row.UpdatedAt,
		}),
	}).Create(&row).Error
}

func (r *GormRevocationRepo) ListResources(ctx context.Context, tenantID string) ([]domain.Resource, error) {
	var rows []dshResourcePO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenantID).Order("kind, resource_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Resource, 0, len(rows))
	for _, row := range rows {
		resource, err := resourceFromPO(row)
		if err != nil {
			return nil, err
		}
		out = append(out, resource)
	}
	return out, nil
}

func (r *GormRevocationRepo) DeleteResource(ctx context.Context, tenantID string, kind domain.ResourceKind, resourceID string) error {
	result := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND kind = ? AND resource_id = ?", tenantID, kind, resourceID).Delete(&dshResourcePO{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperr.NotFound("DSH resource not found")
	}
	return nil
}

func (r *GormRevocationRepo) ReplaceGrants(ctx context.Context, tenantID string, kind domain.ResourceKind, resourceID string, grants []domain.Grant) error {
	db := uow.DBFromContext(ctx, r.db)
	var count int64
	if err := db.Model(&dshResourcePO{}).Where("tenant_id = ? AND kind = ? AND resource_id = ?", tenantID, kind, resourceID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return apperr.NotFound("DSH resource not found")
	}
	if err := db.Where("tenant_id = ? AND kind = ? AND resource_id = ?", tenantID, kind, resourceID).Delete(&dshGrantPO{}).Error; err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, grant := range grants {
		row := dshGrantPO{
			TenantID: tenantID, Kind: string(kind), ResourceID: resourceID,
			SubjectKind: string(grant.SubjectKind), SubjectID: grant.SubjectID, Action: grant.Action, CreatedAt: now,
		}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *GormRevocationRepo) ListGrants(ctx context.Context, tenantID string, kind domain.ResourceKind, resourceID string) ([]domain.Grant, error) {
	var rows []dshGrantPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND kind = ? AND resource_id = ?", tenantID, kind, resourceID).
		Order("subject_kind, subject_id, action").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Grant, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Grant{SubjectKind: domain.SubjectKind(row.SubjectKind), SubjectID: row.SubjectID, Action: row.Action})
	}
	return out, nil
}

func (r *GormRevocationRepo) Authorized(ctx context.Context, tenantID string, kind domain.ResourceKind, resourceID, action, userID string, roleCodes []string) (bool, error) {
	db := uow.DBFromContext(ctx, r.db)
	roleQuery := db.Table("dsh_resource_grants").Select("1").
		Where("dsh_resource_grants.tenant_id = dsh_resources.tenant_id AND dsh_resource_grants.kind = dsh_resources.kind AND dsh_resource_grants.resource_id = dsh_resources.resource_id").
		Where("action = ?", action).
		Where("(subject_kind = 'user' AND subject_id = ?) OR (subject_kind = 'role' AND subject_id IN ?)", userID, roleCodes)
	var count int64
	err := db.Model(&dshResourcePO{}).Where("tenant_id = ? AND kind = ? AND resource_id = ? AND enabled = TRUE", tenantID, kind, resourceID).
		Where("EXISTS (?)", roleQuery).Count(&count).Error
	return count > 0, err
}

func (r *GormRevocationRepo) ListAuthorized(ctx context.Context, tenantID, userID string, roleCodes []string) ([]domain.Resource, error) {
	db := uow.DBFromContext(ctx, r.db)
	rows := make([]dshResourcePO, 0)
	err := db.Table("dsh_resources").Select("DISTINCT dsh_resources.*").
		Joins("JOIN dsh_resource_grants ON dsh_resource_grants.tenant_id = dsh_resources.tenant_id AND dsh_resource_grants.kind = dsh_resources.kind AND dsh_resource_grants.resource_id = dsh_resources.resource_id").
		Where("dsh_resources.tenant_id = ? AND dsh_resources.enabled = TRUE AND dsh_resource_grants.action = 'use'", tenantID).
		Where("(dsh_resource_grants.subject_kind = 'user' AND dsh_resource_grants.subject_id = ?) OR (dsh_resource_grants.subject_kind = 'role' AND dsh_resource_grants.subject_id IN ?)", userID, roleCodes).
		Order("dsh_resources.kind, dsh_resources.resource_id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.Resource, 0, len(rows))
	for _, row := range rows {
		resource, err := resourceFromPO(row)
		if err != nil {
			return nil, err
		}
		out = append(out, resource)
	}
	return out, nil
}

var _ domain.CatalogRepository = (*GormRevocationRepo)(nil)
