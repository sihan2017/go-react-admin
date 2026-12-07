---
name: sync-permission-catalog
description: Keep the admin permission catalog synchronized when adding, moving, renaming, or removing a business menu, page, endpoint, protected control, field, or record scope. Use for repository changes that affect role policy or effective access. Routine role assignments use the permission center.
---

# 同步权限目录

先读仓库的 `AGENTS.md` 和 `docs/05-enterprise-authz-rollout.md`，再看改动模块的 `module.go`、`page_resources.go`、HTTP Handler 和前端页面。用实际页面控件与路由核对登记内容。

1. 为页面登记稳定的 `menu:<key>`、双语 `TitleKey`、`ParentCode` 和实际路由。用 `PageRequires` 指定页面首屏所需的能力。有多个独立入口时用 `PageRequiresAny` 登记任选权限。更新客户端路由白名单。移动菜单时保留资源码及租户已发布的覆盖配置。
2. 为独立配置的接口登记稳定的 `api:<key>`、HTTP 方法、路由模板和业务动作。普通接口通过 `RequirePerm` 同时校验动作和接口。同一个角色授予两者。具备记录范围的接口用 `ScopeManaged`、`RequireEndpoint` 和 `AccessPlan`。将数据范围用于查询、计数、分页及写入。具备独立权限的超级管理员操作登记 `SuperOnly`。
3. 为实际可隐藏的按钮或区块登记 `PageControl`，页面同时检查 `ui:*` 和对应接口能力。对独立控制的字段登记 `FieldDef` 和允许的写动作。接口按权限裁剪响应和验证写入，表单同步隐藏或禁用。密码一类的字段用 `WriteOnly`。
4. `AuthzService.Bootstrap` 将代码目录同步到数据库。新权限由角色管理员按需授予。需要为已有角色保持原行为时，按旧业务动作设计一次性迁移并检查授权差异。退役资源使用新迁移清理必要的旧授权记录，后续资源采用新的权限码。
5. 验证有权账号能操作、无权账号访问接口得到拒绝、撤回接口后页面入口适当收起、查询总数符合可见范围。运行 `cd server && go test -count=1 ./...`、`cd web/admin && pnpm test` 和 `make build-web`。需要真实 PostgreSQL 时设置 `GRA_AUTHZ_TEST_DSN`，再运行 `cd server && go test -count=1 ./internal/bootstrap -run TestEnterprise`。
