package authz

import authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"

func registerPageResources(reg *authzdomain.Registry) {
	reg.RegisterPageResources("menu:roles", []authzdomain.PageEndpoint{
		{Key: "authz.role.list", Method: "GET", Path: "/roles", Action: "authz:role:read", ResourceType: "authz.role", Name: "角色列表"},
		{Key: "authz.role.policy", Method: "GET", Path: "/roles/:id/policy", Action: "authz:role:read", ResourceType: "authz.role", Name: "查看角色策略"},
		{Key: "authz.permission.list", Method: "GET", Path: "/permissions", Action: "authz:role:read", ResourceType: "authz.permission", Name: "权限点列表"},
		{Key: "authz.resource.list", Method: "GET", Path: "/resource-types", Action: "authz:role:read", ResourceType: "authz.resource", Name: "资源类型列表"},
		{Key: "authz.menu.list", Method: "GET", Path: "/authz/menus", Action: "authz:role:read", ResourceType: "authz.menu", Name: "菜单配置"},
		{Key: "authz.role.create", Method: "POST", Path: "/roles", Action: "authz:role:write", ResourceType: "authz.role", Name: "新增角色", SuperOnly: true},
		{Key: "authz.role.update", Method: "PUT", Path: "/roles/:id", Action: "authz:role:write", ResourceType: "authz.role", Name: "编辑角色", SuperOnly: true},
		{Key: "authz.role.delete", Method: "DELETE", Path: "/roles/:id", Action: "authz:role:write", ResourceType: "authz.role", Name: "删除角色", SuperOnly: true},
		{Key: "authz.role.save_policy", Method: "PUT", Path: "/roles/:id/policy", Action: "authz:role:write", ResourceType: "authz.role", Name: "保存角色策略", SuperOnly: true},
		{Key: "authz.menu.publish", Method: "PUT", Path: "/authz/menus", Action: "authz:menu:write", ResourceType: "authz.menu", Name: "发布菜单", SuperOnly: true},
		{Key: "authz.binding.grant", Method: "POST", Path: "/role-bindings", Action: "authz:binding:grant", ResourceType: "authz.binding", Name: "新增人员授权", SuperOnly: true},
		{Key: "authz.binding.revoke", Method: "DELETE", Path: "/role-bindings/:id", Action: "authz:binding:revoke", ResourceType: "authz.binding", Name: "撤销人员授权", SuperOnly: true},
	},
		authzdomain.PageControl{Key: "roles:bindings", Name: "人员授权区块", TitleKey: "access.personnelGrants", Action: "authz:binding:read", Type: authzdomain.PermBlock},
	)
	reg.RegisterPageResources("menu:simulator", []authzdomain.PageEndpoint{
		{Key: "authz.simulator.run", Method: "POST", Path: "/authz/simulate", Action: "authz:simulate", ResourceType: "authz.simulator", Name: "实时鉴权测算"},
	})
}
