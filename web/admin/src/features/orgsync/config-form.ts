export interface SyncConfig {
  id: string
  name: string
  source_type: string
  default_role: string
  enabled: boolean
  cron_expr: string
  safety_threshold: number
  http_config: Record<string, unknown> & {
    endpoint?: string
    auth_type?: string
  }
  field_mapping?: Record<string, unknown>
  last_synced_at?: string
}

type Values = Record<string, unknown>
const text = (value: unknown) => (value == null ? '' : String(value))
const jsonText = (value: unknown) =>
  value == null ? '' : JSON.stringify(value, null, 2)
const mapText = (value: unknown) =>
  Object.entries(asObject(value))
    .map(([key, value]) => `${key}=${String(value)}`)
    .join('\n')

function asObject(value: unknown): Values {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Values)
    : {}
}

function keyValues(value: string) {
  const lines = value
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
  return Object.fromEntries(
    lines.map((line) => {
      const separator = line.indexOf('=')
      if (separator < 1 || !line.slice(0, separator).trim())
        throw new Error('map')
      return [line.slice(0, separator).trim(), line.slice(separator + 1).trim()]
    })
  )
}

function jsonObject(value: string) {
  if (!value.trim()) return undefined
  const parsed: unknown = JSON.parse(value)
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed))
    throw new Error('json')
  return parsed
}

export function readEndpoint(
  base: Values,
  fieldsKey: string,
  mapping: Values,
  prefix = '',
  defaults: Values = {}
) {
  const options = prefix ? (base[`${prefix}options`] ?? defaults) : base
  const opts = asObject(options)
  return {
    url: text(base[`${prefix}endpoint`]),
    method:
      text(base[`${prefix}method`]) || (prefix === 'members_' ? 'POST' : 'GET'),
    body: jsonText(base[`${prefix}request_body`]),
    recordsPath: text(base[`${prefix}records_path`]),
    successPath: text(opts.success_path),
    successValue: text(opts.success_value),
    totalPath: text(opts.total_path),
    statusValues: mapText(opts.status_values),
    paging: text(opts.pagination_type) || 'none',
    pagingInBody: opts.pagination_in_body === true,
    pageParam: text(opts.page_param),
    sizeParam: text(opts.size_param),
    pageSize: text(opts.page_size),
    cursorParam: text(opts.cursor_param),
    cursorPath: text(opts.cursor_path),
    fields: mapText(mapping[fieldsKey]),
  }
}

export type EndpointDraft = ReturnType<typeof readEndpoint>

export function configDraft(config?: SyncConfig) {
  const http = config?.http_config ?? {}
  const mapping = config?.field_mapping ?? {}
  const inherited = {
    success_path: http.success_path,
    success_value: http.success_value,
    status_values: http.status_values,
  }
  return {
    name: config?.name ?? '',
    enabled: config?.enabled ?? true,
    cron: config?.cron_expr ?? '0 */6 * * *',
    threshold: String(config?.safety_threshold ?? 0.2),
    previewLimit: text(http.preview_limit),
    auth: text(http.auth_type) || 'none',
    token: '',
    headerName: text(http.header_name),
    tokenUrl: text(http.oauth2_token_url),
    clientId: text(http.oauth2_client_id),
    clientSecret: '',
    grantType: text(http.oauth2_grant_type),
    tokenPath: text(http.oauth2_token_path),
    extraForm: mapText(http.oauth2_extra_form),
    tokenHeaders: mapText(http.oauth2_headers),
    users: readEndpoint(http, 'user_fields', mapping),
    orgs: readEndpoint(http, 'org_fields', mapping, 'orgs_', inherited),
    members: readEndpoint(
      http,
      'membership_fields',
      mapping,
      'members_',
      inherited
    ),
    memberOrgField: text(http.members_org_field),
    memberOrgInBody: http.members_org_in_body === true,
    memberOrgAsArray: http.members_org_as_array === true,
  }
}

export type ConfigDraft = ReturnType<typeof configDraft>

function endpointOptions(endpoint: EndpointDraft) {
  const paged = endpoint.paging !== 'none'
  return {
    success_path: endpoint.successPath.trim(),
    success_value: endpoint.successPath.trim()
      ? endpoint.successValue.trim() || '0'
      : undefined,
    total_path: endpoint.totalPath.trim() || undefined,
    status_values: keyValues(endpoint.statusValues),
    pagination_type: endpoint.paging,
    pagination_in_body: paged && endpoint.pagingInBody,
    page_param:
      paged && endpoint.paging !== 'cursor'
        ? endpoint.pageParam.trim()
        : undefined,
    size_param: paged ? endpoint.sizeParam.trim() : undefined,
    // Preview also uses the configured personnel page size as a ceiling.
    page_size: endpoint.pageSize ? Number(endpoint.pageSize) : undefined,
    cursor_param:
      endpoint.paging === 'cursor' ? endpoint.cursorParam.trim() : undefined,
    cursor_path:
      endpoint.paging === 'cursor' ? endpoint.cursorPath.trim() : undefined,
  }
}

export function syncConfigPayload(draft: ConfigDraft, config?: SyncConfig) {
  const common = {
    name: draft.name.trim(),
    source_type: config?.source_type || 'http',
    enabled: draft.enabled,
    cron_expr: draft.cron.trim(),
    default_role: config?.default_role || 'user',
    safety_threshold: Number(draft.threshold) || 0.2,
  }
  if (common.source_type !== 'http') {
    return {
      ...common,
      http_config: config?.http_config,
      field_mapping: config?.field_mapping,
    }
  }
  const { users, orgs, members } = draft
  return {
    ...common,
    http_config: {
      ...config?.http_config,
      auth_type: draft.auth,
      header_name: draft.headerName.trim(),
      token: draft.token || undefined,
      oauth2_client_secret: draft.clientSecret || undefined,
      ...(draft.auth === 'oauth2_client_credentials' && {
        oauth2_token_url: draft.tokenUrl.trim(),
        oauth2_client_id: draft.clientId.trim(),
        oauth2_grant_type: draft.grantType.trim(),
        oauth2_token_path: draft.tokenPath.trim(),
        oauth2_extra_form: keyValues(draft.extraForm),
        oauth2_headers: keyValues(draft.tokenHeaders),
      }),
      preview_limit: draft.previewLimit
        ? Number(draft.previewLimit)
        : undefined,
      endpoint: users.url.trim(),
      method: users.method,
      request_body: jsonObject(users.body),
      records_path: users.recordsPath.trim(),
      ...endpointOptions(users),
      orgs_endpoint: orgs.url.trim(),
      orgs_method: orgs.method,
      orgs_request_body: orgs.url.trim() ? jsonObject(orgs.body) : undefined,
      orgs_records_path: orgs.recordsPath.trim(),
      orgs_options: orgs.url.trim() ? endpointOptions(orgs) : undefined,
      members_endpoint: members.url.trim(),
      members_method: members.method,
      members_request_body: members.url.trim()
        ? jsonObject(members.body)
        : undefined,
      members_records_path: members.recordsPath.trim(),
      members_options: members.url.trim()
        ? endpointOptions(members)
        : undefined,
      members_org_field: draft.memberOrgField.trim(),
      members_org_in_body: draft.memberOrgInBody,
      members_org_as_array: draft.memberOrgInBody && draft.memberOrgAsArray,
    },
    field_mapping: {
      ...config?.field_mapping,
      user_fields: keyValues(users.fields),
      org_fields: keyValues(orgs.fields),
      membership_fields: keyValues(members.fields),
    },
  }
}

export function syncDemoDraft(draft: ConfigDraft): ConfigDraft {
  const success = {
    successPath: 'code',
    successValue: '0',
    statusValues: '1=active\n2=disabled',
  }
  const origin = 'https://<sync-origin>'
  const api = `${origin}/api/sync-demo-directory`
  return {
    ...draft,
    auth: 'oauth2_client_credentials',
    tokenUrl: `${origin}/api/sync-demo-auth/auth/r/token`,
    grantType: 'client_credentials',
    extraForm: 'scope=directory.read',
    tokenHeaders: 'X-Tenant-Id=<tenant-id>',
    tokenPath: 'data.accessToken',
    users: {
      ...draft.users,
      ...success,
      url: `${api}/user/inner/user-page`,
      method: 'POST',
      body: '{"userCodeOrName":"","showChild":true}',
      recordsPath: 'data.records',
      totalPath: 'data.total',
      paging: 'page',
      pagingInBody: true,
      pageParam: 'pageIndex',
      sizeParam: 'pageSize',
      pageSize: '2000',
      fields:
        'external_id=id\ncode=userCode\nusername=userCode\ndisplay_name=userName\nemail=userEmail\nphone=userMobilePhone\navatar_url=userPictureUrl\nstatus=userStatus\next.sex=sex',
    },
    orgs: {
      ...draft.orgs,
      ...success,
      url: `${api}/org/inner/query-org-tree?status=1`,
      method: 'GET',
      recordsPath: 'data',
      fields:
        'external_id=id\ncode=orgCode\nname=orgName\nparent_external_id=parentCode\nstatus=status\next.display_code=displayOrgCode\next.contact_email=mail',
    },
    members: {
      ...draft.members,
      ...success,
      url: `${api}/org/inner/query-org-users`,
      method: 'POST',
      body: '{"userStatus":1,"isSelectChild":false}',
      recordsPath: 'data',
      fields: 'user_external_id=userCode',
    },
    memberOrgField: 'orgCodes',
    memberOrgInBody: true,
    memberOrgAsArray: true,
  }
}
