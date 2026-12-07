import { type MenuNode } from '@/stores/auth-store'

export const scopes = [
  'SELF',
  'ORG_ONLY',
  'ORG_AND_CHILDREN',
  'CUSTOM_ORGS',
  'ALL',
] as const
export type Scope = (typeof scopes)[number]
export const readModes = ['hidden', 'masked', 'plain'] as const
export type ReadMode = (typeof readModes)[number]
export interface FieldAccess {
  read_mode: ReadMode
  writable: boolean
}
export type FieldAccessMap = Record<string, FieldAccess>
export interface Role {
  id: string
  code: string
  name: string
  description: string
  is_builtin: boolean
  is_immutable: boolean
  status: string
  data_scope: Scope
  custom_org_ids: string[] | null
}
export interface Permission {
  code: string
  name: string
  name_en?: string
  type: string
  resource_type: string
  parent_code: string
  title_key?: string
  scope_options?: Scope[]
  action_code?: string
}
export interface Endpoint {
  key: string
  action_code: string
  method: string
  path: string
  resource_type: string
  scope_managed?: boolean
  super_only?: boolean
  preview_target?: 'user' | 'organization'
}
export interface Field {
  key: string
  resource_type: string
  name: string
  title_key?: string
  parent_code: string
  write_only?: boolean
  write_actions: string[] | null
}
export interface Catalog {
  permissions: Permission[]
  endpoints: Endpoint[]
  fields: Field[]
  resource_types: {
    name: string
    display_name: string
    display_name_en?: string
  }[]
}
export interface MenuConfigNode extends MenuNode {
  parent_code: string
  enabled: boolean
  required_permission?: string
  required_any_permissions?: string[]
  open_to_authenticated?: boolean
}
export interface MenuConfig {
  authorization_revision: number
  nodes: MenuConfigNode[]
}
export interface DataRule {
  resource_type: string
  action_code: string
  scope_kind: Scope
  custom_org_ids?: string[]
}
export interface FieldRule {
  field_key: string
  read_mode: ReadMode
  write_actions: string[]
}
export interface Policy {
  policy_version: number
  permission_codes: string[]
  data_rules: DataRule[]
  field_rules: FieldRule[]
}

export interface Binding {
  id: string
  role_id: string
  subject_kind: string
  subject_id: string
  role_name: string
  role_code: string
  role_status: string
  subject_code?: string
  subject_name?: string
  subject_username?: string
  scope_org_id?: string
  scope_org_name?: string
  scope_org_code?: string
  include_children: boolean
  expires_at?: string
  source: string
  created_at: string
}
