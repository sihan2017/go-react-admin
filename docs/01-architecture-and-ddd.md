# 架构与 DDD 分层规范

## 1. 模块化单体与限界上下文
后端位于 `server/internal/modules/`，每个业务域为一个独立模块（`org`、`authz`、`iam`、`orgsync`、`audit`、`meta`、`dsh`），内部严格遵循整洁架构依赖方向：

```
interfaces/http  --->  application  --->  domain  <---  infrastructure
```

- **domain**：纯业务实体、聚合、值对象、领域服务、仓储接口（Port），**禁止 import `gin` 或 `gorm`**。
- **application**：用例编排（Command/Query）、事务控制（`uow.UnitOfWork`）、对外暴露模块服务接口。
- **infrastructure**：GORM PO 映射与仓储实现、外部 HTTP/OIDC 适配器。
- **interfaces/http**：Gin 路由、DTO 校验、响应封装与权限中间件。

## 2. 双部署模式（一套代码，配置切换）

通过 `configs/config.yaml` 的 `mode`（或环境变量 `FDE_MODE`）在以下两种模式间切换：

| 基础设施端口 | `standalone`（单二进制 + PG） | `distributed`（分离部署 + Redis + APISIX） |
|---|---|---|
| `Cache` | `memory` | `redis` |
| `KVStore` | `postgres` (`sys_kv_store`) | `redis` |
| `RateLimiter` | `memory` | `redis` (或交由 APISIX `limit-req`) |
| `EventBus` | `memory` | `redis` Pub/Sub |
| `Locker` | `postgres` Advisory Lock | `redis` SetNX |
| `Scheduler` | River (`riverqueue/river` over PG) | River (`riverqueue/river` over PG) |
| `WebStatic` | `go:embed` 单二进制内嵌 | `embed: false`，Nginx 托管 |
| `Gateway` | 关闭，应用内 JWT 验签 | APISIX (`deploy/apisix/apisix.yaml`) + `verify_mode: both` |

前端打包产物通过运行时请求 `/config.js` 获取 `apiBaseUrl`、`oidcIssuer` 与 `mode`，因此同一份前端构建产物同时适用于内嵌单二进制与前后端分离部署。

## 3. DSH 资源授权

`dsh` 模块通过 `dsh_resources` 和 `dsh_resource_grants` 管理 Agent/Skill 的精确资源 ID 与 direct-user/role 使用授权，默认拒绝未授权资源。部署种子登记启用的 `standard` Agent，并向 `super_admin`、`admin` 角色授予 `use`；种子只执行一次，后续撤销或目录编辑不会在重启时恢复。DSH bootstrap 只返回当前用户已授权且启用的目录项，Agent 创建、恢复和首次消息准入继续通过 平台私网授权接口重新判定。





