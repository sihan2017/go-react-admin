package meta

import authzdomain "github.com/zhoujian/go-react-admin/server/internal/modules/authz/domain"

func registerPageResources(reg *authzdomain.Registry) {
	reg.RegisterPageResources("menu:models", []authzdomain.PageEndpoint{
		{Key: "meta.model.list", Method: "GET", Path: "/meta/models", Action: "meta:model:read", ResourceType: "meta.model", Name: "模型列表"},
		{Key: "meta.model.detail", Method: "GET", Path: "/meta/models/:name", Action: "meta:model:read", ResourceType: "meta.model", Name: "模型详情"},
		{Key: "meta.model.ddl", Method: "GET", Path: "/meta/models/:name/ddl", Action: "meta:model:read", ResourceType: "meta.model", Name: "查看建表 SQL"},
		{Key: "meta.model.create", Method: "POST", Path: "/meta/models", Action: "meta:model:write", ResourceType: "meta.model", Name: "新增模型"},
		{Key: "meta.model.update", Method: "PUT", Path: "/meta/models/:name", Action: "meta:model:write", ResourceType: "meta.model", Name: "编辑模型"},
		{Key: "meta.model.delete", Method: "DELETE", Path: "/meta/models/:name", Action: "meta:model:write", ResourceType: "meta.model", Name: "删除模型"},
		{Key: "meta.model.publish", Method: "POST", Path: "/meta/models/:name/publish", Action: "meta:model:write", ResourceType: "meta.model", Name: "发布模型"},
		{Key: "meta.model.materialize", Method: "POST", Path: "/meta/models/:name/materialize", Action: "meta:model:write", ResourceType: "meta.model", Name: "固化模型"},
	},
		authzdomain.PageControl{Key: "models:manage", Name: "模型管理操作", TitleKey: "catalog.modelManage", Action: "meta:model:write", Type: authzdomain.PermButton},
	)
}
