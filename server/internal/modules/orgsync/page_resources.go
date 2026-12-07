package orgsync

import authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"

func registerPageResources(reg *authzdomain.Registry) {
	reg.RegisterPageResources("menu:orgsync", []authzdomain.PageEndpoint{
		{Key: "orgsync.config.list", Method: "GET", Path: "/orgsync/configs", Action: "orgsync:read", ResourceType: "orgsync.config", Name: "同步配置列表"},
		{Key: "orgsync.config.create", Method: "POST", Path: "/orgsync/configs", Action: "orgsync:write", ResourceType: "orgsync.config", Name: "新增同步配置"},
		{Key: "orgsync.config.update", Method: "PUT", Path: "/orgsync/configs/:id", Action: "orgsync:write", ResourceType: "orgsync.config", Name: "编辑同步配置"},
		{Key: "orgsync.config.delete", Method: "DELETE", Path: "/orgsync/configs/:id", Action: "orgsync:write", ResourceType: "orgsync.config", Name: "删除同步配置"},
		{Key: "orgsync.run.list", Method: "GET", Path: "/orgsync/runs", Action: "orgsync:read", ResourceType: "orgsync.run", Name: "同步记录"},
		{Key: "orgsync.run.run", Method: "POST", Path: "/orgsync/configs/:id/run", Action: "orgsync:run", ResourceType: "orgsync.run", Name: "执行同步或完整试运行"},
		{Key: "orgsync.run.enqueue", Method: "POST", Path: "/orgsync/configs/:id/enqueue", Action: "orgsync:run", ResourceType: "orgsync.run", Name: "提交后台同步"},
		{Key: "orgsync.run.approve", Method: "POST", Path: "/orgsync/runs/:id/approve", Action: "orgsync:run", ResourceType: "orgsync.run", Name: "审批同步记录"},
		{Key: "orgsync.run.preview", Method: "POST", Path: "/orgsync/configs/:id/preview", Action: "orgsync:run", ResourceType: "orgsync.run", Name: "抽样预览"},
	},
		authzdomain.PageControl{Key: "orgsync:manage", Name: "同步配置操作", TitleKey: "catalog.syncManage", Action: "orgsync:write", Type: authzdomain.PermButton},
		authzdomain.PageControl{Key: "orgsync:run", Name: "运行同步操作", TitleKey: "catalog.syncRun", Action: "orgsync:run", Type: authzdomain.PermButton},
		authzdomain.PageControl{Key: "orgsync:history", Name: "同步记录区块", TitleKey: "catalog.syncHistory", Action: "orgsync:read", Type: authzdomain.PermBlock},
	)
}
