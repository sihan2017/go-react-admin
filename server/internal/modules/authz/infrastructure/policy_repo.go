package infrastructure

import (
	"context"
	"time"

	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type dataRulePO struct {
	TenantID     string
	RoleID       string
	ResourceType string
	ActionCode   string
	ScopeKind    domain.DataScope
	CustomOrgIDs []string `gorm:"serializer:json;type:jsonb"`
}

func (dataRulePO) TableName() string { return "authz_role_data_rules" }

type fieldRulePO struct {
	TenantID     string
	RoleID       string
	FieldKey     string
	ReadMode     domain.ReadMode
	WriteActions []string `gorm:"serializer:json;type:jsonb"`
}

func (fieldRulePO) TableName() string { return "authz_role_field_rules" }

type menuPO struct {
	TenantID       string
	Code           string
	ParentCode     string
	TitleOverrides map[string]string `gorm:"serializer:json;type:jsonb"`
	SortOrder      int
	Enabled        bool
}

func (menuPO) TableName() string { return "authz_menu_nodes" }

type revisionPO struct {
	TenantID              string `gorm:"primaryKey"`
	AuthorizationRevision int64
}

func (revisionPO) TableName() string { return "authz_tenant_revisions" }

func (r *GormRoleRepo) LoadPolicies(ctx context.Context, tenant string, ids []string) (map[string]domain.RolePolicy, error) {
	out := make(map[string]domain.RolePolicy, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	db := uow.DBFromContext(ctx, r.db)
	var versions []struct {
		ID            string
		PolicyVersion int64
	}
	if err := db.Table("authz_roles").Select("id, policy_version").Where("tenant_id = ? AND id IN ?", tenant, ids).Find(&versions).Error; err != nil {
		return nil, err
	}
	for _, row := range versions {
		out[row.ID] = domain.RolePolicy{Version: row.PolicyVersion, DataRules: []domain.DataRule{}, FieldRules: []domain.FieldRule{}}
	}
	var dataRows []dataRulePO
	if err := db.Where("tenant_id = ? AND role_id IN ?", tenant, ids).Order("resource_type, action_code").Find(&dataRows).Error; err != nil {
		return nil, err
	}
	for _, row := range dataRows {
		policy := out[row.RoleID]
		policy.DataRules = append(policy.DataRules, domain.DataRule{ResourceType: row.ResourceType, Action: row.ActionCode, Scope: row.ScopeKind, OrgIDs: row.CustomOrgIDs})
		out[row.RoleID] = policy
	}
	var fieldRows []fieldRulePO
	if err := db.Where("tenant_id = ? AND role_id IN ?", tenant, ids).Order("field_key").Find(&fieldRows).Error; err != nil {
		return nil, err
	}
	for _, row := range fieldRows {
		policy := out[row.RoleID]
		policy.FieldRules = append(policy.FieldRules, domain.FieldRule{Key: row.FieldKey, ReadMode: row.ReadMode, WriteActions: row.WriteActions})
		out[row.RoleID] = policy
	}
	return out, nil
}

func (r *GormRoleRepo) SavePolicyRules(ctx context.Context, tenant, roleID string, p domain.RolePolicy) error {
	db := uow.DBFromContext(ctx, r.db)
	for _, row := range []any{&dataRulePO{}, &fieldRulePO{}} {
		if err := db.Where("tenant_id = ? AND role_id = ?", tenant, roleID).Delete(row).Error; err != nil {
			return err
		}
	}
	dataRows := make([]dataRulePO, 0, len(p.DataRules))
	for _, rule := range p.DataRules {
		dataRows = append(dataRows, dataRulePO{tenant, roleID, rule.ResourceType, rule.Action, rule.Scope, append([]string{}, rule.OrgIDs...)})
	}
	if len(dataRows) > 0 {
		if err := db.Create(&dataRows).Error; err != nil {
			return err
		}
	}
	fieldRows := make([]fieldRulePO, 0, len(p.FieldRules))
	for _, rule := range p.FieldRules {
		fieldRows = append(fieldRows, fieldRulePO{tenant, roleID, rule.Key, rule.ReadMode, append([]string{}, rule.WriteActions...)})
	}
	if len(fieldRows) > 0 {
		if err := db.Create(&fieldRows).Error; err != nil {
			return err
		}
	}
	return db.Table("authz_roles").Where("tenant_id = ? AND id = ?", tenant, roleID).Updates(map[string]any{
		"policy_version": p.Version, "updated_at": time.Now().UTC(),
	}).Error
}

func (r *GormRoleRepo) FindBinding(ctx context.Context, tenant, id string) (*domain.RoleBinding, error) {
	var row roleBindingPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ? AND id = ?", tenant, id).Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b := toBindingDomain(row)
	return &b, nil
}

func (r *GormRoleRepo) LoadMenus(ctx context.Context, tenant string) ([]domain.MenuOverride, error) {
	var rows []menuPO
	if err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenant).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.MenuOverride, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.MenuOverride{Code: row.Code, Parent: row.ParentCode, Titles: row.TitleOverrides, SortOrder: row.SortOrder, Enabled: row.Enabled})
	}
	return out, nil
}

func (r *GormRoleRepo) SaveMenus(ctx context.Context, tenant string, nodes []domain.MenuOverride) error {
	db := uow.DBFromContext(ctx, r.db)
	if err := db.Where("tenant_id = ?", tenant).Delete(&menuPO{}).Error; err != nil {
		return err
	}
	rows := make([]menuPO, 0, len(nodes))
	for _, node := range nodes {
		titles := node.Titles
		if titles == nil {
			titles = map[string]string{}
		}
		rows = append(rows, menuPO{tenant, node.Code, node.Parent, titles, node.SortOrder, node.Enabled})
	}
	if len(rows) == 0 {
		return nil
	}
	return db.Create(&rows).Error
}

func (r *GormRoleRepo) Revision(ctx context.Context, tenant string) (int64, error) {
	var row revisionPO
	err := uow.DBFromContext(ctx, r.db).Where("tenant_id = ?", tenant).Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return 1, nil
	}
	return row.AuthorizationRevision, err
}

func (r *GormRoleRepo) LockRevision(ctx context.Context, tenant string, write bool) (int64, error) {
	db := uow.DBFromContext(ctx, r.db)
	row := revisionPO{TenantID: tenant, AuthorizationRevision: 1}
	mode := "SHARE"
	if write {
		mode = "UPDATE"
	}
	query := db.Clauses(clause.Locking{Strength: mode}).Where("tenant_id = ?", tenant)
	err := query.Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return 0, err
		}
		err = db.Clauses(clause.Locking{Strength: mode}).Where("tenant_id = ?", tenant).Take(&row).Error
	}
	return row.AuthorizationRevision, err
}

func (r *GormRoleRepo) BumpRevision(ctx context.Context, tenant string) error {
	return uow.DBFromContext(ctx, r.db).Model(&revisionPO{}).Where("tenant_id = ?", tenant).
		UpdateColumn("authorization_revision", gorm.Expr("authorization_revision + 1")).Error
}
