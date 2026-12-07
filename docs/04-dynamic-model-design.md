# 二期：受控元数据动态模型设计 (`meta` 模块 — 已实现)

## 1. 设计定位：Clean Core + 受控扩展
核心领域（组织、人员、权限、认证）保持强类型 DDD Go 代码实现；二期 `meta` 模块为现场交付提供类似 **SAP Clean Core / 金蝶苍穹** 的模型驱动扩展能力：

1. **内置实体扩展字段**：`sys_users`（含个人签名与偏好）与 `sys_organizations` 均支持 `ext JSONB` 动态扩展。
2. **动态资源联动授权**：
   - 模型通过 `POST /api/v1/meta/models` 新建草稿，通过 `PUT /api/v1/meta/models/:name` 编辑。新增、编辑、发布和固化分别授权。
   - 发布模型会注册 `dyn.<model>` 资源，以及读取、维护、删除动作和对应的独立接口权限。超级管理员自动获得完整访问权，普通角色由管理员分配。
   - 台账按模型和接口计算 `AccessPlan`。列表总数和分页使用同一套范围条件。详情、编辑、删除校验目标记录，涉及归属变更的编辑要求变更前后均命中同一授权范围。
3. **双存储策略与一键固化**（`server/internal/modules/meta`）：
   - `jsonb`（默认）：写入通用 `meta_records` 表 + PostgreSQL GIN 索引，零 DDL 变更即时生效。
   - `table`（固化）：调用 `POST /api/v1/meta/models/:name/materialize` 自动生成 `dyn_t_<model>` 物理表并迁移历史 JSONB 数据。
4. **受控沙箱逻辑与 Go Hook**：
   - 基于 Go 标准库 `go/parser` + AST 白名单解释器（`domain/evaluator.go`），支持字段默认值表达式（`seq("CUST")`、`today()`、`now()`、`uuid()`、`principal.username`）与跨字段校验规则（如战略客户授信额度校验），禁止不安全的通用图灵完备脚本。
   - 支持通过 `MetaService.RegisterHook(domain.ModelHook)` 在 Go 代码中挂载 `BeforeSave` / `AfterSave` 扩展点。
5. **前后端接口与页面**：
   - 模型设计器接口：`/api/v1/meta/models`、`/:name/publish`、`/:name/materialize`、`/:name/ddl`。
   - 动态业务数据接口：`/api/v1/dyn/:model`（支持搜索、组织树过滤、字段精确筛选与分页）。
   - 前端页面：**模型设计器 (`/models`)** 与 **业务数据台账 (`/data`)**，内置示例模型 `customer`（JSONB）、`project_delivery`（独立物理表 `dyn_t_project_delivery`）、`it_asset`（JSONB）。

## 2. 给角色配置台账

在「角色策略 → 动态模型引擎 → 业务数据台账」启用页面，再按模型选择接口及其动作的数据范围。以客户台账只读为例，授予客户的查询列表和查询详情，给「查看客户」选择「本组织及下级」即可。仅授权接口的集成调用可省略页面授权。

| 业务动作 | 独立授权的接口 |
| --- | --- |
| 查看 | `GET /api/v1/dyn/:model` 列表，`GET /api/v1/dyn/:model/:id` 详情，`GET /api/v1/dyn/:model/schema` 结构 |
| 维护 | `POST /api/v1/dyn/:model` 新增，`PUT /api/v1/dyn/:model/:id` 编辑 |
| 删除 | `DELETE /api/v1/dyn/:model/:id` 删除 |

台账首页通过 `GET /api/v1/dyn/_models` 发现当前用户有列表权限且数据范围有效的已发布模型。数据范围按业务动作配置，可选本人记录、本组织、本组织及下级、自定义组织和全部。列表与详情响应已携带模型结构，独立的结构接口主要用于单独查询。

升级时，迁移 `00007` 将已有角色的动态模型动作与数据范围映射到新接口，模型定义 ID 避免同名模型重建后继承原接口授权。
