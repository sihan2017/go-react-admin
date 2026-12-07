package audit

import authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"

func registerPageResources(reg *authzdomain.Registry) {
	reg.RegisterPageResources("menu:audit", []authzdomain.PageEndpoint{
		{Key: "audit.log.list", Method: "GET", Path: "/audit-logs", Action: "audit:read", ResourceType: "audit.log", Name: "审计日志"},
	})
}
