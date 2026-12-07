package bootstrap

import authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"

func registerPageResources(reg *authzdomain.Registry) {
	reg.RegisterPageResources("menu:dashboard", []authzdomain.PageEndpoint{
		{Key: "platform.overview.stats", Method: "GET", Path: "/stats/overview", Action: "platform:overview:read", ResourceType: "platform.overview", Name: "全租户统计"},
		{Key: "platform.system.info", Method: "GET", Path: "/system/info", Action: "org:user:read", ResourceType: "org.user", Name: "系统信息"},
	},
		authzdomain.PageControl{Key: "dashboard:overview", Name: "概览统计区块", TitleKey: "catalog.overview", Action: "platform:overview:read", Type: authzdomain.PermBlock},
		authzdomain.PageControl{Key: "dashboard:org_depth", Name: "组织层级区块", TitleKey: "catalog.orgDepth", Action: "platform:overview:read", Type: authzdomain.PermBlock},
		authzdomain.PageControl{Key: "dashboard:activity", Name: "近期审计区块", TitleKey: "catalog.auditActivity", Action: "audit:read", Type: authzdomain.PermBlock},
	)
	reg.RegisterPageResources("menu:jobs", []authzdomain.PageEndpoint{
		{Key: "platform.jobs.list", Method: "GET", Path: "/jobs", Action: "audit:read", ResourceType: "audit.log", Name: "任务列表"},
		{Key: "platform.jobs.detail", Method: "GET", Path: "/jobs/:id", Action: "audit:read", ResourceType: "audit.log", Name: "任务详情"},
		{Key: "platform.jobs.retry", Method: "POST", Path: "/jobs/:id/retry", Action: "orgsync:run", ResourceType: "orgsync.run", Name: "重试任务"},
		{Key: "platform.jobs.cancel", Method: "POST", Path: "/jobs/:id/cancel", Action: "orgsync:run", ResourceType: "orgsync.run", Name: "取消任务"},
		{Key: "platform.jobs.trigger", Method: "POST", Path: "/jobs/trigger", Action: "orgsync:run", ResourceType: "orgsync.run", Name: "触发任务"},
	},
		authzdomain.PageControl{Key: "jobs:manage", Name: "任务操作", TitleKey: "catalog.jobManage", Action: "orgsync:run", Type: authzdomain.PermButton},
	)
}
