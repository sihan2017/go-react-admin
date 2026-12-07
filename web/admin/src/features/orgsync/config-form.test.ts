import { describe, expect, it } from 'vitest'
import { configDraft, syncConfigPayload, type SyncConfig } from './config-form'

const legacyConfig: SyncConfig = {
  id: 'syncdemo',
  name: 'SyncDemo',
  enabled: true,
  source_type: 'http',
  default_role: 'user',
  cron_expr: '0 */6 * * *',
  safety_threshold: 0.2,
  http_config: {
    auth_type: 'oauth2_client_credentials',
    endpoint: 'https://example.test/users',
    pagination_type: 'page',
    page_param: 'pageIndex',
    oauth2_client_secret: '******',
    success_path: 'code',
    success_value: '0',
    orgs_endpoint: 'https://example.test/orgs',
    members_endpoint: 'https://example.test/members',
    headers: { 'X-Source': 'directory' },
  },
  field_mapping: {
    users_path: 'employees',
    user_fields: { external_id: 'id' },
  },
}

describe('synchronization editor', () => {
  it('keeps legacy success checks and endpoint settings without resubmitting a masked credential', () => {
    const draft = configDraft(legacyConfig)
    const payload = syncConfigPayload(draft, legacyConfig)
    expect(payload.http_config).toMatchObject({
      page_param: 'pageIndex',
      oauth2_client_secret: undefined,
      headers: { 'X-Source': 'directory' },
      orgs_options: { pagination_type: 'none', success_path: 'code' },
      members_options: { pagination_type: 'none', success_path: 'code' },
    })
    expect(payload.field_mapping).toMatchObject(legacyConfig.field_mapping!)
  })

  it('persists organization paging and member response options independently', () => {
    const draft = configDraft(legacyConfig)
    draft.orgs.paging = 'offset'
    draft.orgs.pageParam = 'start'
    draft.members.successPath = ''
    const payload = syncConfigPayload(draft, legacyConfig)
    expect(payload.http_config).toMatchObject({
      pagination_type: 'page',
      orgs_options: { pagination_type: 'offset', page_param: 'start' },
      members_options: { pagination_type: 'none', success_path: '' },
    })
  })
})
