package org

import "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"

func registerPersonnelPermissions(reg *domain.Registry) {
	const resource = "org.user"
	const users = "menu:users"
	const dashboard = "menu:dashboard"
	const create = "org:user:create"
	const update = "org:user:update"
	const stats = "org:user:stats"

	orgScopes := []domain.DataScope{domain.ScopeOrgOnly, domain.ScopeOrgAndChildren, domain.ScopeCustomOrgs, domain.ScopeAll}
	recordScopes := append([]domain.DataScope{domain.ScopeSelf}, orgScopes...)
	reg.RegisterPermission(
		domain.PermissionDef{Code: "org:user:read", Name: "查看人员", TitleKey: "access.actions.read", Type: domain.PermAction, ResourceType: resource, ParentCode: users, SortOrder: 101, ScopeOptions: recordScopes},
		domain.PermissionDef{Code: create, Name: "创建人员", TitleKey: "access.actions.create", Type: domain.PermAction, ResourceType: resource, ParentCode: users, ScopeOptions: orgScopes},
		domain.PermissionDef{Code: update, Name: "编辑资料", TitleKey: "access.actions.update", Type: domain.PermAction, ResourceType: resource, ParentCode: users, ScopeOptions: recordScopes},
		domain.PermissionDef{Code: "org:user:transfer", Name: "调动人员", TitleKey: "access.actions.transfer", Type: domain.PermAction, ResourceType: resource, ParentCode: users, ScopeOptions: recordScopes},
		domain.PermissionDef{Code: "org:user:change_status", Name: "修改人员状态", TitleKey: "access.actions.changeStatus", Type: domain.PermAction, ResourceType: resource, ParentCode: users, ScopeOptions: recordScopes},
		domain.PermissionDef{Code: "org:user:reset_password", Name: "重置人员密码", TitleKey: "access.actions.resetPassword", Type: domain.PermAction, ResourceType: resource, ParentCode: users, ScopeOptions: recordScopes},
		domain.PermissionDef{Code: stats, Name: "查看人员统计", TitleKey: "access.actions.stats", Type: domain.PermAction, ResourceType: resource, ParentCode: dashboard, ScopeOptions: recordScopes},
		domain.PermissionDef{Code: "ui:users:edit_button", Name: "人员编辑按钮", TitleKey: "access.actions.editButton", Type: domain.PermButton, ResourceType: resource, ParentCode: users, ActionCode: update},
		domain.PermissionDef{Code: "ui:dashboard:user_stats", Name: "人员统计卡片", TitleKey: "access.actions.statsCard", Type: domain.PermBlock, ResourceType: resource, ParentCode: dashboard, ActionCode: stats},
	)
	endpoints := []struct {
		key, method, path, action, name, menu string
		preview                               domain.PreviewTarget
	}{
		{"list", "GET", "/users", "org:user:read", "人员列表", users, domain.PreviewUser},
		{"detail", "GET", "/users/:id", "org:user:read", "人员详情", users, domain.PreviewUser},
		{"create", "POST", "/users", create, "创建人员", users, domain.PreviewOrganization},
		{"update", "PUT", "/users/:id", update, "编辑资料", users, domain.PreviewUser},
		{"transfer", "POST", "/users/:id/transfer", "org:user:transfer", "调动人员", users, domain.PreviewUser},
		{"batch_status", "POST", "/users/batch-status", "org:user:change_status", "修改人员状态", users, domain.PreviewUser},
		{"reset_password", "POST", "/users/:id/reset-password", "org:user:reset_password", "重置人员密码", users, domain.PreviewUser},
		{"stats", "GET", "/stats/users", stats, "查看人员统计", dashboard, domain.PreviewUser},
	}
	for _, d := range endpoints {
		reg.RegisterEndpoint(domain.Endpoint{Key: resource + "." + d.key, Method: d.method, Path: "/api/v1" + d.path, Action: d.action, ResourceType: resource, PreviewTarget: d.preview, ScopeManaged: true}, d.name, d.menu)
	}
	reg.RegisterFields(
		domain.FieldDef{Key: "org.user.phone", ResourceType: resource, Name: "手机号", TitleKey: "users.phone", ParentCode: users, WriteActions: []string{create, update}},
		domain.FieldDef{Key: "org.user.email", ResourceType: resource, Name: "邮箱", TitleKey: "users.email", ParentCode: users, WriteActions: []string{create, update}},
	)
}
