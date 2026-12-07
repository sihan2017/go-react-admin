package infrastructure

import (
	"context"
	"strings"

	"github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
)

// SearchUserBindings applies the access plan to the assigned person and the grant's
// organization boundary before counting or paginating.
func (r *GormRoleRepo) SearchUserBindings(ctx context.Context, tenant string, search domain.BindingSearch, plan domain.AccessPlan) ([]domain.BindingWithRole, int64, error) {
	out := []domain.BindingWithRole{}
	query := uow.DBFromContext(ctx, r.db).Table("authz_role_bindings AS b").
		Joins("JOIN authz_roles AS role ON role.id = b.role_id AND role.tenant_id = b.tenant_id").
		Where("b.tenant_id = ? AND b.subject_kind = 'user'", tenant)
	var alternatives []string
	var args []any
	all := false
	for _, branch := range plan.Branches {
		if !branch.Clause.Possible() {
			continue
		}
		var conditions []string
		if branch.Clause.UserIDs != nil {
			conditions = append(conditions, "b.subject_id IN ?")
			args = append(args, branch.Clause.UserIDs)
		}
		if branch.Clause.OrgIDs != nil {
			conditions = append(conditions, "b.scope_org_id IN ?")
			args = append(args, branch.Clause.OrgIDs)
		}
		if len(conditions) == 0 {
			all = true
			break
		}
		alternatives = append(alternatives, "("+strings.Join(conditions, " AND ")+")")
	}
	if !all {
		if len(alternatives) == 0 {
			return out, 0, nil
		}
		query = query.Where("("+strings.Join(alternatives, " OR ")+")", args...)
	}
	if search.SubjectID != "" {
		query = query.Where("b.subject_id = ?", search.SubjectID)
	}
	if search.RoleID != "" {
		query = query.Where("b.role_id = ?", search.RoleID)
	}
	if search.OrgID != "" {
		query = query.Where("b.scope_org_id = ?", search.OrgID)
	}
	if search.Source != "" {
		query = query.Where("b.source = ?", search.Source)
	}
	switch search.Status {
	case "active":
		query = query.Where("(b.expires_at IS NULL OR b.expires_at > ?) AND role.status = 'active'", search.At)
	case "disabled":
		query = query.Where("(b.expires_at IS NULL OR b.expires_at > ?) AND role.status <> 'active'", search.At)
	case "expired":
		query = query.Where("b.expires_at <= ?", search.At)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []struct {
		Binding                        roleBindingPO `gorm:"embedded"`
		RoleCode, RoleName, RoleStatus string
	}
	query = query.Select("b.*, role.code AS role_code, role.name AS role_name, role.status AS role_status").Order("b.created_at DESC, b.id DESC")
	if search.Limit > 0 {
		query = query.Offset(search.Offset).Limit(search.Limit)
	}
	if err := query.Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	for _, row := range rows {
		binding := toBindingDomain(row.Binding)
		out = append(out, domain.BindingWithRole{Binding: binding, Role: domain.Role{ID: binding.RoleID,
			TenantID: tenant, Code: row.RoleCode, Name: row.RoleName, Status: row.RoleStatus}})
	}
	return out, total, nil
}
