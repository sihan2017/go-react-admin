# 集团组织与人员同步协议 (OrgSync)

## 1. 数据源与 HTTPSource
`orgsync` 以 `HTTPSource` 为主实现，支持：
- 认证：`none` / `bearer` / `api_key` / `basic` / `oauth2_client_credentials` / `hmac`
- 分页：`none` / `page` / `offset` / `cursor`，参数可放在 query 或 JSON 请求体（`pagination_in_body`）
- 增量游标：`updated_since` 参数 + `next_cursor`
- 自定义字段映射：`FieldMapping` 支持点路径抽取（如 `data.employees`），`ext.<名称>` 前缀可把任意源字段透传到实体 `Ext` JSONB
- 业务包装校验：`success_path` / `success_value`（如 `code = "0"`）
- 记录位置与完整性：`records_path`（如 `data.records`）、`total_path`（如 `data.total`，分页结束按总数对账，缺失即失败）
- 状态值映射：`status_values`（如 `1=active`、`2=disabled`）
- 固定请求体：`request_body`（JSON，合并进每次请求）
- 非标 OAuth2 客户端凭证：`oauth2_grant_type` / `oauth2_extra_form` / `oauth2_headers` / `oauth2_token_path`（适配自定义令牌端点）
- 传输层重试：EOF / 连接重置等网络错误最多重试 3 次（100/200ms 退避）

### 1.1 多端点目录模式
当配置了 `orgs_endpoint` 或 `members_endpoint` 时进入多端点模式，适配"人员分页 + 部门树 + 按部门拉成员"的 OA 目录（企微、钉钉等风格）：

1. `endpoint` 分页拉取人员（`records_path` + `total_path`）；**空人员快照直接失败**，防止误禁用全员。
2. `orgs_endpoint` 拉取平铺部门记录（`orgs_records_path`），`parent_external_id` 若引用的是部门编码而非外部 ID，会自动按 `code` 对齐；`-1` 视为根。
3. `members_endpoint` 按部门逐个扇出请求：部门编码注入 `members_org_field`（query 或 body，可选单元素数组）；成员记录未提供 `org_external_id` 时由请求上下文推导。
4. 对齐与主部门：成员引用按 `外部 ID → 工号(code) → username` 解析；部门 `leader_external_id` 同样按工号解析并在落库时写入 `Organization.LeaderID`；仅有一个部门的成员自动标记 `is_primary` 并推导用户主部门。

管理台按认证方式、人员接口、组织接口、组织成员接口和同步规则分区。三个接口共用 `http_config` 中的认证、公共请求头与超时设置。接口地址、HTTP 方法、固定请求体、响应记录路径和字段映射分别配置。

| 接口 | 请求与响应记录 | 映射 | 分页及响应校验 |
| --- | --- | --- | --- |
| 人员 | `endpoint`、`method`、`request_body`、`records_path` | `field_mapping.user_fields` | `http_config` 顶层的 `pagination_*`、页码/游标参数、`total_path`、`success_*` 与 `status_values` |
| 组织 | `orgs_endpoint`、`orgs_method`、`orgs_request_body`、`orgs_records_path` | `field_mapping.org_fields` | `http_config.orgs_options` |
| 组织成员 | `members_endpoint`、`members_method`、`members_request_body`、`members_records_path`、`members_org_*` | `field_mapping.membership_fields` | `http_config.members_options`，每个组织独立遍历分页 |

`orgs_options` 和 `members_options` 分别支持 `pagination_type`（`none`、`page`、`offset`、`cursor`）、`pagination_in_body`、`page_param`、`size_param`、`page_size`、`cursor_param`、`cursor_path`、`total_path`、`success_path`、`success_value` 和 `status_values`。历史配置未保存该选项对象时，组织和成员沿用顶层成功码与状态映射，默认不分页。显式保存的对象使用自身的选项。业务成功校验可通过留空 `success_path` 关闭。

抽样预览默认为每类最多 30 条，`preview_limit` 可配置为 1 到 100，实际限额还受人员页大小约束。预览仅读取人员、组织接口各自的首份响应，按限额截取结果，跳过逐组织的成员请求。支持分页的接口会使用缩小后的页大小。正式同步使用各接口完整的分页与对账设置。

## 2. 标准交换模型 (`SyncSnapshot`)
```json
{
  "version": "1.0",
  "full_sync": true,
  "organizations": [{ "external_id": "hq-fde", "parent_external_id": "hq-root", "code": "HQ", "name": "总部", "leader_external_id": "emp-1001" }],
  "positions": [{ "external_id": "pos-1", "code": "HQ_LEAD", "name": "部门负责人" }],
  "users": [{ "external_id": "emp-1001", "code": "E0001", "username": "zhangsan", "display_name": "张三", "email": "zhangsan@example.com", "phone": "13800001001", "avatar_url": "https://cdn.example.com/a.png", "primary_org_external_id": "hq-fde", "ext": { "sex": "1" } }],
  "memberships": [{ "user_external_id": "emp-1001", "org_external_id": "hq-fde", "position_external_id": "pos-1", "is_primary": true, "is_leader": true }]
}
```

用户字段与业务模型对应：`code` → `sys_users.code`（工号），`avatar_url` → `avatar_url`，`ext.*` → `sys_users.ext` JSONB；部门 `ext.*` → `sys_organizations.ext`。

## 3. 安全护栏与默认角色
- 新同步用户默认授予 `user` 角色，可在同步配置中选择 `admin`。
- 上游移除用户时**仅禁用（`status=disabled`）不物理删除**。
- 当 `full_sync=true` 且待禁用比例超过 `safety_threshold`（默认 `0.20`）时，自动暂停为 `pending_approval` 并保存快照与差异报告，由管理员在后台审批后应用。
- 由 River 调度器提供异步入队（`orgsync.run`）与定时执行能力。

## 4. 示例：SyncDemo 模板

管理端「组织同步」页选择 **SyncDemo 模板** 后，替换 `<sync-origin>` 与凭据即可接入一个多端点目录。模板字段映射为演示值，按实际上游调整。

| 配置 | 值 |
| --- | --- |
| 人员接口 | `POST {origin}/api/sync-demo-directory/user/inner/user-page`，固定请求体 `{"userCodeOrName":"","showChild":true}`，body 分页 `pageIndex`/`pageSize` |
| 部门接口 | `GET {origin}/api/sync-demo-directory/org/inner/query-org-tree?status=1`（平铺记录，`parentCode=-1` 为根） |
| 成员接口 | `POST {origin}/api/sync-demo-directory/org/inner/query-org-users`，部门编码以 `orgCodes: [code]` 注入请求体，固定体 `{"userStatus":1,"isSelectChild":false}` |
| 认证 | `oauth2_client_credentials`：`grant_type=client_credentials`、附加表单 `scope=directory.read`、附加头 `X-Tenant-Id`，令牌路径 `data.accessToken` |
| 包装 | 成功码 `code="0"`；人员记录 `data.records`、总数 `data.total`；部门/成员记录 `data` |
| 人员映射 | `external_id=id`、`code=userCode`、`username=userCode`、`display_name=userName`、`email=userEmail`、`phone=userMobilePhone`、`avatar_url=userPictureUrl`、`status=userStatus`、`ext.sex=sex` |
| 部门映射 | `external_id=id`、`code=orgCode`、`name=orgName`、`parent_external_id=parentCode`、`status=status`、`ext.display_code=displayOrgCode`、`ext.contact_email=mail` |
| 成员映射 | `user_external_id=userCode`（按工号自动对齐到人员外部 ID） |
| 状态映射 | `1=active`、`2=disabled` |

**与登录实现的绑定**：组织同步只负责写入账号与外部 ID。要让员工用上游账号登录，还需在「企业 SSO」页配置一个 OIDC / OAuth2 连接器（见 `02-auth-and-authz.md` 第 4 节），使连接器的 `claim_external_id` 与目录同步写入的 `external_id` 指向同一上游字段，并为该连接器绑定同一个同步目录。两端契约一致时，员工首次 SSO 登录才会自动关联到已同步账号；仅配置组织同步不会启用 SSO 登录。
