package iam

import authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"

func registerPageResources(reg *authzdomain.Registry) {
	reg.RegisterFields(authzdomain.FieldDef{Key: "iam.sso.client_secret", ResourceType: "iam.sso", Name: "客户端密钥", TitleKey: "sso.clientSecret", ParentCode: "menu:sso", WriteActions: []string{"iam:sso:write"}, WriteOnly: true})
	reg.RegisterPageResources("menu:sso", []authzdomain.PageEndpoint{
		{Key: "iam.sso.directories", Method: "GET", Path: "/sso/directories", Action: "iam:sso:read", ResourceType: "iam.sso", Name: "可绑定同步目录"},
		{Key: "iam.sso.list", Method: "GET", Path: "/sso/connectors", Action: "iam:sso:read", ResourceType: "iam.sso", Name: "SSO 连接器列表"},
		{Key: "iam.sso.create", Method: "POST", Path: "/sso/connectors", Action: "iam:sso:write", ResourceType: "iam.sso", Name: "新增 SSO 连接器"},
		{Key: "iam.sso.update", Method: "PUT", Path: "/sso/connectors/:id", Action: "iam:sso:write", ResourceType: "iam.sso", Name: "编辑 SSO 连接器"},
		{Key: "iam.sso.delete", Method: "DELETE", Path: "/sso/connectors/:id", Action: "iam:sso:write", ResourceType: "iam.sso", Name: "删除 SSO 连接器"},
		{Key: "iam.client.list", Method: "GET", Path: "/iam/clients", Action: "iam:sso:read", ResourceType: "iam.client", Name: "OAuth 客户端列表"},
		{Key: "iam.client.create", Method: "POST", Path: "/iam/clients", Action: "iam:sso:write", ResourceType: "iam.client", Name: "新增 OAuth 客户端"},
		{Key: "iam.client.update", Method: "PUT", Path: "/iam/clients/:id", Action: "iam:sso:write", ResourceType: "iam.client", Name: "编辑 OAuth 客户端"},
		{Key: "iam.client.rotate", Method: "POST", Path: "/iam/clients/:id/rotate-secret", Action: "iam:sso:write", ResourceType: "iam.client", Name: "轮换 OAuth 密钥"},
		{Key: "iam.client.delete", Method: "DELETE", Path: "/iam/clients/:id", Action: "iam:sso:write", ResourceType: "iam.client", Name: "删除 OAuth 客户端"},
	},
		authzdomain.PageControl{Key: "sso:manage", Name: "企业登录配置操作", TitleKey: "catalog.ssoManage", Action: "iam:sso:write", Type: authzdomain.PermButton},
		authzdomain.PageControl{Key: "sso:oauth", Name: "OAuth 客户端区块", TitleKey: "oauthClients.title", Action: "iam:sso:read", Type: authzdomain.PermBlock},
		authzdomain.PageControl{Key: "sso:oauth_manage", Name: "OAuth 客户端管理操作", TitleKey: "catalog.oauthManage", Action: "iam:sso:write", Type: authzdomain.PermButton},
	)
	reg.RegisterPageResources("menu:apikeys", []authzdomain.PageEndpoint{
		{Key: "iam.api_key.list", Method: "GET", Path: "/api-keys", Action: "iam:apikey:read", ResourceType: "iam.api_key", Name: "API 密钥列表"},
		{Key: "iam.api_key.create", Method: "POST", Path: "/api-keys", Action: "iam:apikey:write", ResourceType: "iam.api_key", Name: "签发 API 密钥"},
		{Key: "iam.api_key.delete", Method: "DELETE", Path: "/api-keys/:id", Action: "iam:apikey:write", ResourceType: "iam.api_key", Name: "撤销 API 密钥"},
		{Key: "iam.token.issue", Method: "POST", Path: "/auth/token-exchange", Action: "iam:token-exchange:write", ResourceType: "iam.token", Name: "签发 Agent 或委托令牌"},
	},
		authzdomain.PageControl{Key: "credentials:manage", Name: "API 密钥和服务账号操作", TitleKey: "catalog.credentialsManage", Action: "iam:apikey:write", Type: authzdomain.PermButton},
		authzdomain.PageControl{Key: "credentials:issue", Name: "Agent 签发按钮", TitleKey: "catalog.issueAgent", Action: "iam:token-exchange:write", Type: authzdomain.PermButton},
	)
}
