# AGENTS.md — 项目协作指南

> 本文件面向 AI 编码助手与新加入的工程师：说明项目定位、目录结构、架构约束、常用命令、编码规范与已知坑点。
> 修改代码前请先通读「架构硬约束」与「提交前检查清单」。

---

## 1. 项目定位

Go (Gin) + React (shadcn-admin) 的**模块化单体**后台管理底座：

- 统一账号：后台与用户端共用同一套账号，**通过角色区分**（不使用 `user_type`）。
- 内置三角色：`super_admin`（全部权限、不可修改）、`admin`（新环境初始业务目录权限、可收窄）、`user`（普通用户，组织同步默认角色）。
- 自研可读权限引擎 `PipelineAuthorizer`（**不使用 Casbin**），权限主体抽象为 `Principal`：`user | service | agent | api_key | scoped_token`，支持委托链交集。
- 认证：内嵌 OIDC OP（`zitadel/oidc/v3`）+ 企业 SSO RP（`coreos/go-oidc/v3` / OAuth2）+ 可复用 `server/pkg/authsdk`（供后续用户端后端接入）。
- 组织同步：`orgsync` 模块，`HTTPSource` 拉取集团主数据，支持 Dry-Run 与删除比例熔断审批。
- 二期：`meta` 动态模型引擎（JSONB / 物理表固化、沙箱表达式、Authz 自动联动）。
- 单租户部署，所有表预留 `tenant_id`（默认 `default`）。

---

## 2. 技术栈

| 层 | 选型 |
|---|---|
| 后端 | Go 1.27、Gin、GORM + pgx/v5、goose 迁移、River（PG 任务队列）、koanf 配置 |
| 数据库 | PostgreSQL（必需）、Redis（可选，distributed 模式或显式开启） |
| 前端 | React 19、TypeScript、Vite、TanStack Router（文件路由）/ Query、Zustand、Tailwind 4、shadcn/ui（Radix） |
| 网关 | APISIX 声明式配置（`deploy/apisix/`，distributed 模式） |

---

## 3. 目录结构

```
.
├── AGENTS.md                 # 本文件
├── Makefile                  # 统一命令入口（见第 5 节）
├── deploy/                   # docker-compose、apisix、nginx
├── docs/                     # 01 架构/DDD、02 认证授权、03 OrgSync 协议、04 动态模型
├── scripts/                  # migrate_to_local_pg.sh 等运维脚本
├── server/
│   ├── cmd/server            # HTTP 服务入口
│   ├── cmd/cli               # migrate | seed | seed-scale | orgsync
│   ├── configs/config.yaml   # 默认配置（可被 FDE_* 环境变量覆盖）
│   ├── migrations/           # goose SQL 迁移（go:embed，启动时自动执行）
│   ├── pkg/authsdk/          # 对外可复用的验签 + Principal 解析 SDK
│   └── internal/
│       ├── bootstrap/        # 依赖装配、驱动选择、路由注册（app.go）
│       ├── platform/         # config/db/cache/kvstore/ratelimit/eventbus/locker/scheduler/web(embed)
│       ├── shared/           # apperr、response、principal、events、uow（共享内核）
│       └── modules/          # org | authz | iam | orgsync | audit | meta | dsh
└── web/admin/                # 前端（基于 shadcn-admin 改造）
    └── src/
        ├── routes/_authenticated/   # 业务页面（文件路由）
        ├── features/                # 较大页面的组件拆分（dashboard/users/settings…）
        ├── components/pickers/      # OrgTreeSelect / UserSelect / PermissionSelect
        ├── i18n/                    # zh-CN.ts / en-US.ts / index.ts
        ├── lib/api-client.ts        # apiGet/apiPost/apiPut/apiDelete
        └── stores/auth-store.ts     # 令牌、用户、权限、菜单
```

---

## 4. 架构硬约束（必须遵守）

### 4.1 后端分层（每个模块内部）

```
interfaces/http  →  application  →  domain  ←  infrastructure
```

- **domain**：实体、值对象、领域服务、仓储接口。**禁止 import `gin`、`gorm`、`pgx`**。
- **application**：用例编排、事务（`uow.UnitOfWork`）、发布领域事件。
- **infrastructure**：GORM/pgx 仓储实现、外部 HTTP/OIDC 适配器。
- **interfaces/http**：Gin 路由、DTO 绑定、权限中间件、统一响应。
- **跨模块调用**只能依赖对方的 `application` 服务或在 `bootstrap/app.go` 中通过**适配器**注入端口（参考 `orgHierarchyAdapter`、`bindingLookupAdapter`），不得直接访问其他模块的表或 infrastructure。

### 4.2 统一错误与响应

- 业务错误一律返回 `apperr.*`：`Validation` / `BadRequest` / `NotFound` / `Conflict` / `Forbidden` / `Unauthorized` / `TooManyRequests` / `SafetyThreshold` / `Internal`。
- Handler 使用 `response.OK` / `response.Created` / `response.Fail`，返回体为 `{ code, message, data, request_id }`。
- JSON 字段统一 **snake_case**。

### 4.3 权限

- 新模块需提供 `RegisterPermissions(reg *authzdomain.Registry)`，并在 `bootstrap/app.go` 中于 `authzMod.Service.Bootstrap` **之前**调用。
- 人员端点用 `Registry.RegisterEndpoint` 登记稳定的 `endpoint_key`、HTTP 方法、完整路径与动作，再用 `authzhttp.RequireEndpoint` 保护路由。同一条绑定同时授予 `api:<endpoint_key>` 与动作。人员列表和聚合使用 `AccessPlan` 转换的 SQL 谓词，详情、字段投影和写入使用同一谓词的记录判定。影响授权的写操作用 `WithAuthorizationLock(..., true, ...)`，在事务中重新校验。
- 旧版路由用 `authzhttp.RequirePerm(authzSvc, "<perm_code>", "<resource_type>")`。列表接口的数据范围用 `authzSvc.Filter(...)`，单条资源用 `authzSvc.Check(...)`，按关系规则提供 `owner_id`、`org_id`。
- `super_admin` 管理角色策略、菜单和逐条绑定。自动建号仅授予基础 `user`。人员变更状态、主组织、密码和绑定分别走专用用例。
- 获取当前主体：`principal.MustFromContext(c.Request.Context())`，租户用 `p.EffectiveTenant()`。
- 菜单权限码命名 `menu:<name>`，操作权限 `<module>:<resource>:<action>`；动态模型为 `dyn.<model>:read|write|delete`。
- 模型发布后，台账接口按模型登记 `api:dyn.<model>.<model_id>.<operation>`，同一角色的动作、接口授权及数据规则共同生成 `AccessPlan`。
- 菜单默认名称通过 `PermissionDef.TitleKey` 引用双语文案。菜单入口可用 `PageRequires` 声明必需权限，用 `PageRequiresAny` 声明可满足首屏的任选权限。动作、按钮、组件和端点通过 `ParentCode` 挂接页面，字段声明所属页面及 `WriteActions`。使用 `AccessPlan` 的动作登记 `ScopeOptions`。权限中心按同一目录渲染各页面的权限。

- 菜单、控件、接口或字段有变动时，执行 `.agents/skills/sync-permission-catalog/SKILL.md` 的维护流程。普通页面接口在对应 `page_resources.go` 登记后用 `RequirePerm` 校验；具有记录级范围的接口用 `ScopeManaged` 和 `RequireEndpoint`。
- 权限目录由启动过程同步。已有角色的访问保持由显式迁移维护。租户发布的菜单标题与层级覆盖继续保留。

### 4.4 双部署模式

- `mode: standalone | distributed` 仅是驱动默认值预设；`cache/kv/ratelimit/eventbus/locker` 可单独覆盖为 `memory|postgres|redis`。
- 新增有状态能力时**先定义 platform 端口，再分别实现内存/PG 与 Redis 驱动**，业务代码不得直接依赖 Redis。
- 前端运行时通过 `/config.js` 读取配置，同一构建产物适用于内嵌与分离部署。

### 4.5 数据库迁移

- 只新增 `server/migrations/0000N_<name>.sql`（goose 格式，含 `-- +goose Up/Down`），**不要修改已发布的迁移文件**。
- 服务启动时会自动执行 `migrate.Up`；也可手动 `make migrate`。
- 新表必须包含 `tenant_id VARCHAR(64) NOT NULL DEFAULT 'default'`。

### 4.6 动态模型（meta）

- 模型/字段标识必须满足 `^[a-z][a-z0-9_]{1,40}$` 且不能是保留字（见 `meta/domain/model.go` 的 `ValidateIdent`）。
- 表达式只能使用沙箱白名单（`seq()`、`today()`、`now()`、`uuid()`、`len()`、`contains()`、`matches()`、`in()`、`isEmpty()`、`principal.*`），**禁止引入通用脚本引擎**；复杂逻辑用 Go `ModelHook`。
- 物理表命名 `dyn_t_<model>`，列名 `c_<field>`。

### 4.7 组织同步（orgsync）

- 人员、组织、组织成员接口共用认证与公共请求头。接口地址、方法、请求体、记录路径和字段映射独立配置。
- 人员沿用 `http_config` 顶层分页与响应选项，组织和成员使用 `orgs_options` / `members_options`。旧配置缺少选项对象时沿用人员成功码和状态映射，默认不分页。
- 抽样预览仅读取人员与组织的首份响应并限制返回数量，跳过成员接口。配置契约见 `docs/03-orgsync-protocol.md`。

---

## 5. 常用命令

```bash
# 依赖与数据库
make db-up              # 通过 Docker 启动 PostgreSQL（映射端口由 FDE_PG_PORT 决定）
make db-up-full         # PostgreSQL + Redis + API + Web + APISIX（distributed profile）
make migrate            # 执行迁移
make seed               # 初始化 admin / demo / OIDC 客户端 / 演示 OrgSync 配置
make seed-scale         # 生成 600 组织（7 层）+ 10000 员工规模数据

# 开发
make dev-server         # 后端 :8080
make dev-web            # Vite :5173（代理到 :8080）

# 构建
make build-web          # tsc -b && vite build，并拷贝到 server/internal/platform/web/dist
make build-server       # 编译 bin/fde-server
make build-standalone   # build-web + build-server（单二进制）

# 测试
cd server && go test -count=1 ./...
```

运行单二进制：

```bash
./scripts/start.sh
# 访问 http://localhost:8080 ，默认账号 admin / Admin@123456
```

---

## 6. 前端开发约定

- **国际化**：所有用户可见文案必须走 `useI18n()` 的 `t('namespace.key')`，并**同时**在 `src/i18n/zh-CN.ts` 与 `src/i18n/en-US.ts` 添加同名 key（默认语言 `zh-CN`）。不允许硬编码中英文。
- **数据请求**：使用 `@/lib/api-client` 的 `apiGet/apiPost/apiPut/apiDelete` + TanStack Query；不要直接用 `fetch` / 裸 `axios`。
- **权限控制**：全局能力用 `<Can perm='...'>`，人员操作与字段使用记录的 `capabilities`，统计卡片同时检查组件与接口授权。`/me/permissions` 提供菜单和 `page_access`。前端在 `components/layout/data/sidebar-data.ts` 维护 `route_key` 对应的 URL 和图标。侧栏与快捷搜索共用 `useAuthorizedNavGroups`，菜单设置和角色策略共用发布的菜单树。
- **大数据量选择器**：组织用 `OrgTreeSelect` / `OrgTreeMultiSelect`，人员用 `UserSelect`（服务端搜索），权限点用 `PermissionSelect`。禁止把万级数据塞进普通下拉。注意这些组件的 `onChange` 回调值类型是 `string | null`。
- **布局密度**：内容优先。页面统一 `<Header fixed><TopBarActions /></Header>` + `<Main className='space-y-3'>`；`Main` 默认 `fluid`（全宽）。不要再加大的外层 padding。
- **新增路由**：在 `src/routes/_authenticated/` 新建文件后，需先运行一次 `pnpm exec vite build`（或 `pnpm dev`）让 TanStack Router 插件重新生成 `src/routeTree.gen.ts`，否则 `tsc -b` 会报路由类型错误。
- **模板残留**：`features/apps`、`features/chats`、`features/tasks`、`routes/_authenticated/{apps,chats,tasks,help-center}` 以及部分注册/找回密码页面来自 shadcn-admin 模板，不属于业务功能；新功能不要依赖它们，后续计划清理。

---

## 7. 环境与常见问题

| 事项 | 说明 |
|---|---|
| Go 依赖拉取 | 网络受限时可设置 `GOPROXY`（例如 `https://goproxy.cn,direct`）。 |
| Docker 镜像 | compose 中使用 `public.ecr.aws/docker/library/...` 镜像以避免部分网络环境拉取超时。 |
| 端口 | 应用默认 `:8080`；PostgreSQL 与 Redis 地址由 `.env` 配置。 |
| Redis | 仅 distributed 模式（或显式开启 Redis 驱动）需要；`standalone` 默认使用内存/PG 驱动。 |
| `dump.rdb` | 若在仓库根目录启动 `redis-server` 会生成 `dump.rdb`，**不要提交**。 |
| 重启服务 | 重新编译后需先停止旧进程再启动，否则端口仍由旧二进制占用。 |
| 配置覆盖 | 环境变量前缀 `FDE_`，如 `FDE_DATABASE_DSN`、`FDE_MODE`、`FDE_CACHE_DRIVER`；连接参数见 `.env`。 |
| Go 字符串截断 | 处理中文时用 `[]rune` 截断，避免按字节切片产生乱码。 |

---

## 8. 提交前检查清单

1. `cd server && go test -count=1 ./...` 全部通过。
2. `make build-web` 通过（`tsc -b` 0 错误）。人员权限和迁移集成用例设置 `GRA_AUTHZ_TEST_DSN` 后运行 `cd server && go test -count=1 ./internal/bootstrap -run TestEnterprise`。测试在指定库创建并清理独立 schema。
3. 新增文案已同时补齐 `zh-CN.ts` 与 `en-US.ts`。
4. `domain` 层没有引入 `gin` / `gorm` / `pgx`。
5. 新增表含 `tenant_id`，迁移为新文件且包含 Down。
6. 新接口挂了 `RequirePerm` 或在 service 内做了 `Check/Filter`，并在 `RegisterPermissions` 中声明了权限码。
7. 涉及接口/架构变化时同步更新 `docs/` 与本文件。

---

## 9. 待办与改进方向

- **P0**：前端 401/403 全局处理、移除生产环境默认凭据提示、危险操作二次确认。
- **P1**：统一页面加载/错误/空状态与表单校验；补齐角色删除、组织同步配置编辑/删除等前端入口。
- **P2**：清理 shadcn-admin 模板页面与未使用依赖；补充后端集成测试与前端业务测试；根目录 CI。
