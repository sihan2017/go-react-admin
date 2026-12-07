# go-react-admin

Go (Gin) + React (shadcn-admin) 后台管理底座，基于 **DDD + 整洁架构** 的模块化单体工程，面向需要快速落地的管理系统提供开箱即用的账号、权限、组织与审计能力。

连接参数集中在 `.env`（`PG_HOST/PG_PORT/PG_USER/PG_PASS/PG_NAME/REDIS_ADDR`），也可用 `LOCAL_PG_*` / `LOCAL_REDIS_ADDR` 环境变量覆盖。首次使用执行 `cp .env.example .env`，文件内逐项注释了所有可用变量（含 `FDE_*` 后端配置覆盖项）。需要更换模块路径时执行 `./scripts/rename-module.sh <your.module/path>`。

## 核心特性
- **双部署模式一套代码**：
  - `standalone`：前端 `go:embed` 内嵌进单个 Go 二进制，仅需 PostgreSQL（内存 Cache / PG KVStore / PG Advisory Lock / River PG 队列）。
  - `distributed`：前后端分离 + Redis（Cache/KV/RateLimit/EventBus/Locker）+ APISIX 网关声明式配置。
- **统一账号与可读权限引擎（无 Casbin）**：内置 `super_admin`、`admin`、`user`；支持组织树数据范围、`RelationRule` 对象关系规则、通用 `Principal`（`user` / `service` / `agent` / `api_key` / `scoped_token` + 委托链交集）与可视化权限模拟器。
- **双向身份认证**：内嵌 `zitadel/oidc/v3` OIDC OP（Discovery/JWKS/AuthCode+PKCE/ClientCredentials）+ 企业 SSO RP（OIDC/OAuth2）+ Token Exchange（签发 Agent / 短效令牌）+ 可复用 `pkg/authsdk`。
- **集团组织同步 (OrgSync)**：基于 `HTTPSource` 拉取，拓扑排序建树，支持 Dry-Run 差异预览、删除比例熔断审批与 River 后台任务调度。

## 快速开始（Standalone 模式）

前提：PostgreSQL 14+ 已就绪，且账号对目标库有建表权限。

```bash
# 1. 复制环境变量模板，按需修改连接参数（或使用 LOCAL_PG_* 环境变量覆盖）
cp .env.example .env

# 2. 迁移并初始化数据
cd server && go run ./cmd/cli migrate && go run ./cmd/cli seed && cd ..

# 3. 构建并启动（前端已 go:embed 进二进制）
make build-standalone
./scripts/start.sh
```

服务启动时也会自动执行未应用的迁移。连接参数改动只需编辑 `.env`，无需改 `config.yaml`。

访问 `http://localhost:8080`，使用 `admin` / `Admin@123456` 登录。

### 前后端开发模式
```bash
make dev-server   # 后端 :8080
make dev-web      # Vite :5173（已配置代理到 :8080）
```

### Distributed 模式（PostgreSQL + Redis + APISIX + Nginx）
```bash
make db-up-full
# 通过 APISIX 入口访问：http://localhost:9080
```

## 文档索引
- [架构与 DDD 分层规范](docs/01-architecture-and-ddd.md)
- [认证与授权设计](docs/02-auth-and-authz.md)
- [企业权限中心落地方案](docs/05-enterprise-authz-rollout.md)
- [集团组织同步协议](docs/03-orgsync-protocol.md)
- [二期动态模型设计](docs/04-dynamic-model-design.md)

## 参与贡献

提交 PR 前请阅读[贡献指南](CONTRIBUTING.md)，其中包含本地开发流程、架构约束和提交前检查清单。

## 许可

基于 [MIT License](LICENSE) 开源。前端管理端源自 [shadcn-admin](https://github.com/satnaing/shadcn-admin)，同样采用 MIT 许可。
