# 落地套件

本项目是 Go (Gin) + React (shadcn-admin) 的模块化单体管理底座，可直接克隆后二次开发。仓库中不含本地环境产物（`.git`、`bin/`、`node_modules/`、构建输出、Redis dump 等）。

## 套件内容

| 目录 | 说明 |
|---|---|
| `server/` | Go 后端：IAM（内嵌 OIDC OP + SSO RP + API Key + 委托令牌）、Authz 可读权限引擎、Org、OrgSync、Meta 动态模型、Audit |
| `web/admin/` | React 管理端（含与后端对接的自研集成层） |
| `deploy/` | docker-compose（PG / Redis / API / Web / APISIX）、APISIX 与 Nginx 声明式配置 |
| `docs/` | 架构、认证授权、OrgSync 协议、动态模型设计 |
| `scripts/` | `rename-module.sh`（改模块名）、`make-kit.sh`（重新打包） |
| `AGENTS.md` | 面向 AI 助手与新成员的协作规范（分层约束、检查清单） |

## 前置要求

- Go 1.27+、Node 20+、pnpm 9+
- PostgreSQL 14+（可用 `make db-up` 通过 Docker 启动，默认映射端口由 `FDE_PG_PORT` 控制）
- Redis 仅 distributed 模式需要

## 快速开始（standalone，仅需 PostgreSQL）

```bash
# 0. 二开第一步：把 Go 模块路径改为你的项目路径
./scripts/rename-module.sh your.module/path

# 1. 准备数据库：复制环境变量模板并按需编辑，或使用 Docker 启动 PostgreSQL
cp .env.example .env
make db-up

# 2. 迁移与初始数据
make migrate
make seed          # 创建 admin / demo 账号、OIDC 客户端、演示 OrgSync 配置

# 3. 构建单二进制（含内嵌前端）并运行
make build-standalone
./scripts/start.sh
# 访问 http://localhost:8080  （admin / Admin@123456）
```

开发模式：`make dev-server`（:8080）+ `make dev-web`（:5173，已配代理）。

## 生产落地检查清单

1. `server.mode: release`（release 模式会强制校验 `op_crypto_secret`）。
2. `auth.op_crypto_secret` 改为独立的随机 32 字节密钥。
3. `database.dsn` 指向托管数据库，启用 TLS；`server.cors_origins` 配置真实来源（留空将拒绝所有跨域）。
4. 登录后立即修改 `admin` / `demo` 初始密码；不需要演示账号时从数据库中删除。
5. `auth.dev_mock_upstream: false`；删除或保护 `/orgsync/mock-upstream`。
6. 启用网关前设置 `gateway.shared_secret`；distributed 模式参考 `deploy/` 与 `docs/01`。
7. 配置项均可用 `FDE_` 前缀环境变量覆盖（如 `FDE_DATABASE_DSN`、`FDE_MODE`、`FDE_CACHE_DRIVER`）。

## 二次开发入口

- 新增业务模块：参照 `server/internal/modules/` 现有分层（interfaces/http → application → domain ← infrastructure），在 `bootstrap/app.go` 装配，并按 `AGENTS.md` 第 4 节注册权限。
- 动态表单类需求优先评估 `meta` 动态模型，避免直接加表。
- 前端新增页面：`web/admin/src/routes/_authenticated/` 下建文件路由，文案必须同时写入 `i18n/zh-CN.ts` 与 `en-US.ts`。
