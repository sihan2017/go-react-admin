# 认证与授权设计

## 1. 单应用统一账号 + 内置三角色
- 后台管理与未来用户端共用 `sys_users` 表，不引入易混淆的 `user_type` 或多应用接入（如 Casdoor 模式）。
- 内置角色：
  - `super_admin`：不可修改（`is_immutable=true`），拥有系统权限，主体与令牌约束在进入资源判定前生效。
  - `admin`：内置管理员，新环境默认授予现有业务权限与 `ALL` 数据范围，后续可按角色策略收窄。
  - `user`：普通用户，默认仅个人基础权限与 `SELF` 数据范围。
- **业务对象关系权限（第二套逻辑）**：如“项目负责人”“创建人”“部门负责人”等通过 `authz/domain.RelationRule` 注册，不污染全局角色表。

## 2. 通用主体 `Principal` 与自研可读鉴权管线（无 Casbin）
`shared/principal.Principal` 统一抽象以下主体类型：
- `user`（自然人）
- `service` / `api_key`（服务与 API 密钥）
- `agent`（AI Agent，通过 `Actor` 字段记录委托链：Agent 代表哪位用户执行）
- `scoped_token`（短效受限令牌，通过 `Constraints` 限定 `ExpiresAt`、`AllowedIPs`、`AllowedResources`）

`PipelineAuthorizer.Check` 按顺序执行：
1. `constraints`（过期时间、来源 IP CIDR、资源白名单）
2. `scope_cap`（令牌允许的 Scope 上限）
3. `subject_grant`（RBAC 角色 + 组织作用域 + `RelationRule`）
4. `delegation_intersection`（若存在 `Actor` 委托方，递归检查委托方并将数据范围取交集）

**有效权限** = `主体角色权限 ∩ Token Scopes ∩ 委托方权限 ∩ 约束条件`。每次判定均返回可解释的 `Decision`（含逐阶段 `Trace`），可在后台“权限模拟器”直接调试。

### 人员作用域与权限中心

人员端点使用 `AccessPlan`。每条生效绑定同时匹配接口权限与动作权限，数据范围再与绑定的组织上限取交集。不同绑定按动作合并，字段权限按记录评估。永久超管使用权限中心维护角色、菜单及逐条角色绑定。导航和页面准入分别由 `/me/permissions` 的 `menus` 和 `page_access` 返回。接口、迁移及验收用例见[企业权限中心落地方案](05-enterprise-authz-rollout.md)。

## 3. 双向 OIDC / OAuth2 与 `pkg/authsdk`
- **作为 OP**：内嵌 `zitadel/oidc/v3`，RSA-2048 密钥持久化在 `iam_signing_keys`，提供 `/.well-known/openid-configuration`、`/.well-known/jwks.json`、Authorization Code + PKCE、`client_credentials`、Refresh Token 轮换与 `/api/v1/auth/token-exchange`。
- **作为 RP**：通过 `IdentityConnector` 接入标准 OIDC 与 OAuth2 提供方（如企微、钉钉、飞书等），按 `external_id` 匹配连接器绑定目录中已同步的账号。

## 4. 企业 SSO 连接器（RP）配置能力
`iam_sso_connectors` 支持 `oidc` 与 `oauth2` 两类连接器，全部字段可在管理端「企业 SSO」页配置，非标 IdP 无需写代码：

- **标准 OIDC**：`issuer` 发现 + `claim_*` 映射。
- **OAuth2 高级协议选项**：
  - `token_method: GET` —— 授权码换令牌走 GET + 查询参数（适用于部分非标 OAuth2 提供方）；
  - `userinfo_token_in: query`（`userinfo_token_param` 默认 `access_token`）—— userinfo 令牌走查询参数而非 Bearer 头；
  - `userinfo_success_path` / `userinfo_success_value` —— 业务成功码校验（如 `code = 0`）；
  - `claim_sub` / `claim_username` / `claim_name` / `claim_email` / `claim_external_id` / `claim_phone` / `claim_avatar_url` —— 点路径 claim 映射（如 `data.uniqueNo`）。
- **登录流程**：`GET /api/v1/auth/sso/:code/login` 跳转上游 → 上游回调 `GET /api/v1/auth/sso/:code/callback` → 校验 state、换取令牌、拉取 userinfo、按 `iam_external_identities` 绑定或 `external_id` 自动关联 → 302 到前端 `/auth/sso-callback`（令牌走 URL fragment，不落服务端日志）。`?mode=json` 保留 JSON 行为供 API 调用方使用。
- **自动关联契约**：连接器的 `claim_external_id` 须匹配组织同步写入的 `sys_users.external_id`（例如连接器 claim 中的 subject 字段与目录 `id` 对齐），且账号的 `sync_config_id` 须与连接器绑定的同步目录一致。已有登录绑定的账号同样校验目录归属。

从目录绑定功能上线前的版本升级时，旧连接器和旧同步记录的目录字段初始为空。在「企业 SSO」为连接器选择对应的同步目录，再到「组织与人员同步」对该配置执行正式同步，给已同步的人员和组织补齐目录归属。自注册关闭时，完成这两步后该目录的员工即可通过 SSO 登录。

- **未来用户端微服务接入**：引入 `github.com/zhoujian/go-react-admin/server/pkg/authsdk`：

```go
verifier := authsdk.NewVerifier(authsdk.VerifierConfig{
    Issuer:  "http://localhost:8080",
    JWKSURL: "http://localhost:8080/.well-known/jwks.json",
})
r.Use(authsdk.GinMiddleware(verifier, nil, nil))
```
