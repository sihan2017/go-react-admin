import {
  type Catalog,
  type MenuConfigNode,
  type Permission,
  type Policy,
} from './types'

export const miscellaneousResource = 'other-resources'

export function groupPolicyResources(
  catalog: Catalog,
  menus: MenuConfigNode[]
) {
  const menuCodes = new Set(menus.map((node) => node.code))
  const groups = new Map<
    string,
    { permissions: Catalog['permissions']; fields: Catalog['fields'] }
  >()
  const groupFor = (parent: string) => {
    const code = menuCodes.has(parent) ? parent : miscellaneousResource
    const group = groups.get(code) ?? { permissions: [], fields: [] }
    groups.set(code, group)
    return group
  }
  for (const permission of catalog.permissions) {
    if (permission.type !== 'menu')
      groupFor(permission.parent_code).permissions.push(permission)
  }
  for (const field of catalog.fields) {
    groupFor(field.parent_code).fields.push(field)
  }
  return groups
}

export function actionDefaults(action: Permission, catalog: Catalog) {
  const endpoints = catalog.endpoints
    .filter(
      (endpoint) => endpoint.action_code === action.code && !endpoint.super_only
    )
    .map((endpoint) => `api:${endpoint.key}`)
  const controls = catalog.permissions
    .filter(
      (permission) =>
        (permission.type === 'button' || permission.type === 'block') &&
        permission.parent_code === action.parent_code &&
        permission.action_code === action.code
    )
    .map((permission) => permission.code)
  return { codes: [action.code, ...endpoints, ...controls], endpoints }
}

// Endpoints are independently selectable. An endpoint needs its business action,
// and removing that action also removes its endpoints and field write rights.
export function changeGrants(
  policy: Policy,
  catalog: Catalog,
  codes: string[],
  grant: boolean
): Policy {
  const next = new Set(policy.permission_codes)
  for (const code of codes) {
    if (grant) {
      const endpoint = catalog.endpoints.find(
        (item) => `api:${item.key}` === code
      )
      if (endpoint?.super_only) continue
      if (endpoint) next.add(endpoint.action_code)
      next.add(code)
    } else {
      next.delete(code)
      for (const endpoint of catalog.endpoints) {
        if (endpoint.action_code === code) next.delete(`api:${endpoint.key}`)
      }
    }
  }
  return {
    ...policy,
    permission_codes: [...next],
    data_rules: policy.data_rules.filter((item) => next.has(item.action_code)),
    field_rules: policy.field_rules.map((item) => ({
      ...item,
      write_actions: item.write_actions.filter((action) => next.has(action)),
    })),
  }
}
