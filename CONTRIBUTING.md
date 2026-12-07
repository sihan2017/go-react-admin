# 贡献指南

感谢参与 go-react-admin。本文档说明本地开发流程、必须遵守的架构约束和提交要求。

技术细节（分层规范、权限登记、动态模型）见 [AGENTS.md](AGENTS.md) 与 `docs/`。

## 环境要求

| 组件 | 版本 |
|---|---|
| Go | 1.27+（`server/go.mod` 声明的版本） |
| Node.js | 22 |
| pnpm | 由 `packageManager` 字段锁定（`web/admin/package.json`） |
| PostgreSQL | 14+ |
| Redis | 仅 distributed 模式需要 |

## 本地启动

```bash
# 1. 复制环境变量模板，按需修改连接参数
cp .env.example .env

# 2. 准备数据库：确保 .env 中 PG_NAME 指定的库已存在，且 PG_USER 对其有建表权限
#    需要容器化 PostgreSQL 时可执行 make db-up

# 3. 迁移并初始化数据
cd server && go run ./cmd/cli migrate && go run ./cmd/cli seed && cd ..

# 4. 构建并启动（前端内嵌进二进制）
make build-standalone
./scripts/start.sh
```

访问 `http://localhost:8080`，默认账号 `admin` / `Admin@123456`。**登录后请立即修改初始密码。**

前后端分离开发：

```bash
make dev-server   # 后端 :8080
make dev-web      # 前端 :5173，已配置代理到 :8080
```

连接参数全部集中在 `.env`，可用 `LOCAL_PG_*` 环境变量临时覆盖，无需改动 `config.yaml`。`.env.example` 中逐项注释了所有可用变量，包括 `FDE_` 前缀的后端配置覆盖项。

## 常用命令

```bash
make db-up             # Docker 启动 PostgreSQL
make db-up-full        # PostgreSQL + Redis + API + Web + APISIX
make migrate           # 执行迁移
make seed              # 初始化 admin / demo 账号、OIDC 客户端、示例同步配置
make seed-scale        # 生成 600 组织 / 10000 员工的规模数据
make build-web         # 前端类型检查 + 构建，并同步到 go:embed 目录
make build-server      # 仅编译后端
make build-standalone  # 前端 + 后端，产出单二进制
make test              # 后端全量测试
```

## 架构约束

违反以下约束的改动不会被合并。

### 后端分层

每个模块内部严格遵循依赖方向：

```
interfaces/http  →  application  →  domain  ←  infrastructure
```

- `domain` 只放实体、值对象、领域服务和仓储接口，**禁止 import `gin`、`gorm`、`pgx`**
- `application` 负责用例编排、事务（`uow.UnitOfWork`）和发布领域事件
- `infrastructure` 实现仓储与外部 HTTP/OIDC 适配器
- 跨模块调用只能依赖对方的 `application` 服务，或在 `bootstrap/app.go` 通过适配器注入端口，不得直接访问其他模块的表或 infrastructure

### 统一错误与响应

- 业务错误一律使用 `apperr.*`（`Validation` / `BadRequest` / `NotFound` / `Conflict` / `Forbidden` / `Unauthorized` / `TooManyRequests` / `Internal`）
- Handler 使用 `response.OK` / `response.Created` / `response.Fail`，返回体为 `{ code, message, data, request_id }`
- JSON 字段统一 **snake_case**

### 权限登记

- 新模块需提供 `RegisterPermissions(reg *authzdomain.Registry)`，并在 `bootstrap/app.go` 中于 `authzMod.Service.Bootstrap` **之前**调用
- 权限码命名：菜单 `menu:<name>`，操作 `<module>:<resource>:<action>`
- 人员端点用 `Registry.RegisterEndpoint` 登记稳定的 `endpoint_key`、HTTP 方法、完整路径与动作，再用 `authzhttp.RequireEndpoint` 保护路由
- 菜单、控件、接口或字段有变动时，按 `.agents/skills/sync-permission-catalog/SKILL.md` 的流程同步权限目录

### 数据库迁移

- **只新增** `server/migrations/0000N_<name>.sql`（goose 格式，含 `-- +goose Up` 与 `-- +goose Down`），**不要修改已发布的迁移文件**
- 新表必须包含 `tenant_id VARCHAR(64) NOT NULL DEFAULT 'default'`
- 服务启动时会自动执行未应用的迁移

### 有状态能力

新增需要状态的能力时，**先在 `platform` 定义端口，再分别实现 memory/postgres 与 redis 驱动**，业务代码不得直接依赖 Redis。

### 动态模型

- 模型与字段标识须满足 `^[a-z][a-z0-9_]{1,40}$`，且不能是保留字
- 表达式只能使用沙箱白名单（`seq()`、`today()`、`now()`、`uuid()`、`len()`、`contains()`、`matches()`、`in()`、`isEmpty()`、`principal.*`），禁止引入通用脚本引擎；复杂逻辑用 Go `ModelHook`
- 物理表命名 `dyn_t_<model>`，列名 `c_<field>`

## 前端约定

- **国际化**：所有用户可见文案必须走 `useI18n()` 的 `t('namespace.key')`，并**同时**在 `src/i18n/zh-CN.ts` 与 `src/i18n/en-US.ts` 添加同名 key（默认语言 `zh-CN`）。不允许硬编码中英文
- **数据请求**：使用 `@/lib/api-client` 的 `apiGet/apiPost/apiPut/apiDelete` 配合 TanStack Query，不要直接用 `fetch` 或裸 `axios`
- **权限控制**：全局能力用 `<Can perm='...>`，人员操作与字段使用记录的 `capabilities`
- **大数据量选择器**：组织用 `OrgTreeSelect` / `OrgTreeMultiSelect`，人员用 `UserSelect`，权限点用 `PermissionSelect`。禁止把万级数据塞进普通下拉
- **新增路由**：在 `src/routes/_authenticated/` 新建文件后，需先运行一次 `pnpm exec vite build`（或 `pnpm dev`）让 TanStack Router 插件重新生成 `src/routeTree.gen.ts`，否则 `tsc -b` 会报路由类型错误

## 提交前检查

CI 会在每个 PR 上执行以下检查，请先在本地跑通。

**后端**

```bash
cd server
go build ./...
go vet ./...
go test -count=1 ./...
```

需要真实 PostgreSQL 的集成测试默认跳过，设置连接串后启用：

```bash
# 权限中心用例
GRA_AUTHZ_TEST_DSN="postgres://user:pass@127.0.0.1:5432/testdb?sslmode=disable" \
  go test -count=1 ./internal/bootstrap -run TestEnterprise

# 调度器用例
GRA_SCHEDULER_TEST_DSN="postgres://user:pass@127.0.0.1:5432/testdb?sslmode=disable" \
  go test -count=1 ./internal/platform/scheduler
```

测试会在指定库中创建并清理独立 schema，请使用专用测试库。

**前端**

```bash
cd web/admin
pnpm install --frozen-lockfile
pnpm lint          # ESLint
pnpm format:check  # Prettier 格式校验
pnpm knip          # 检测未使用的文件与依赖
pnpm build         # 类型检查 + 构建
pnpm test          # 浏览器模式单元测试
```

`pnpm test` 使用无头浏览器，首次执行需先 `pnpm test:browser:install`。

**自检清单**

1. 后端测试全部通过，前端检查项全部通过
2. 新增文案已同时补齐 `zh-CN.ts` 与 `en-US.ts`
3. `domain` 层没有引入 `gin` / `gorm` / `pgx`
4. 新增表含 `tenant_id`，迁移为新文件且包含 Down
5. 新接口挂了 `RequirePerm` 或在 service 内做了 `Check`/`Filter`，并在 `RegisterPermissions` 中声明了权限码
6. 涉及接口或架构变化时已同步更新 `docs/` 与 `AGENTS.md`
7. 未提交 `.env`、构建产物或任何真实凭据

## 提交信息

建议使用 Conventional Commits 格式：

```
<type>(<scope>): <subject>

<body>

<footer>
```

常用 type：`feat`（新功能）、`fix`（缺陷修复）、`docs`（文档）、`refactor`（重构）、`test`（测试）、`chore`（构建或辅助工具）。

标题使用祈使语气，不超过 72 字符。正文说明改动的动机与影响，而非罗列实现细节。

## Pull Request

1. 从 `main` 拉取最新代码后创建特性分支
2. 保持单个 PR 聚焦一件事；不相关的改动请拆分
3. PR 描述中说明：改动动机、影响范围、验证方式；修复缺陷时附上复现步骤
4. 涉及架构或接口变化时，同步更新相关文档
5. 等待 CI 全部通过后再请求评审

## 报告问题

提交 Issue 时请包含：

- 复现步骤（越具体越好）
- 预期行为与实际行为
- 运行环境：操作系统、Go 与 Node 版本、部署模式（standalone / distributed）
- 相关日志片段。**请先移除日志中的密码、令牌、Cookie 和内网地址**

## 安全问题

发现安全漏洞请不要公开提交 Issue，请通过私下渠道联系维护者。

## 许可

提交贡献即表示你同意你的贡献以 [MIT License](LICENSE) 发布。
