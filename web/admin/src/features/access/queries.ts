import { queryOptions } from '@tanstack/react-query'
import { useAuthStore } from '@/stores/auth-store'
import { apiGet } from '@/lib/api-client'
import {
  type Binding,
  type Catalog,
  type MenuConfig,
  type Policy,
  type Role,
} from './types'

export const rolesQuery = queryOptions({
  queryKey: ['roles'],
  queryFn: () => apiGet<Role[]>('/api/v1/roles'),
})
export const catalogQuery = queryOptions({
  queryKey: ['authz-catalog'],
  queryFn: () => apiGet<Catalog>('/api/v1/authz/catalog'),
})
export const menuConfigurationQuery = queryOptions({
  queryKey: ['menu-configuration'],
  queryFn: () => apiGet<MenuConfig>('/api/v1/authz/menus'),
})
export function rolePolicyQuery(roleID: string) {
  return queryOptions({
    queryKey: ['role-policy', roleID],
    queryFn: async () => {
      const policy = await apiGet<Policy>(`/api/v1/roles/${roleID}/policy`)
      return {
        ...policy,
        data_rules: policy.data_rules ?? [],
        field_rules: policy.field_rules ?? [],
      }
    },
  })
}

export async function refreshAuthorization() {
  const auth = useAuthStore.getState().auth
  try {
    await auth.hydrate(true)
  } catch (error) {
    const current = useAuthStore.getState().auth
    if (current.session === auth.session) current.expireCapabilities(error)
  }
}

export const bindingsPageSize = 15

interface BindingFilters {
  role_id?: string
  subject_id?: string
  scope_org_id?: string
  status?: string
  source?: string
}

export function bindingsQuery(filters: BindingFilters = {}, page = 1) {
  return queryOptions({
    queryKey: ['role-bindings', filters, page],
    queryFn: () =>
      apiGet<{ items: Binding[]; total: number }>('/api/v1/role-bindings', {
        ...filters,
        page,
        page_size: bindingsPageSize,
      }),
  })
}

export function roleBindingsQuery(roleID: string, page = 1) {
  return bindingsQuery({ role_id: roleID }, page)
}
