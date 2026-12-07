import { useState } from 'react'
import { useI18n } from '@/i18n'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { menuTitle } from '@/components/layout/menu-title'
import {
  buildMenuTree,
  flattenMenuTree,
  menuAncestors,
  type MenuBranch,
} from './menu-tree'
import {
  actionDefaults,
  groupPolicyResources,
  miscellaneousResource,
} from './policy-resources'
import { ResourceTree, type ResourceTreeItem } from './resource-tree'
import { ScopeSelect } from './scope-select'
import {
  readModes,
  type Catalog,
  type DataRule,
  type Field,
  type FieldRule,
  type MenuConfigNode,
  type Permission,
  type Policy,
  type ReadMode,
} from './types'

interface ResourcePolicyProps {
  catalog: Catalog
  menus: MenuConfigNode[]
  policy: Policy
  title: (code: string) => string
  fullAccess: boolean
  editable: boolean
  toggle: (codes: string[], grant: boolean) => void
  setDataRule: (rule: DataRule) => void
  setFieldRule: (rule: FieldRule) => void
}

export function ResourcePolicy(props: ResourcePolicyProps) {
  const { catalog, menus, title } = props
  const { t, locale } = useI18n()
  const [selectedCode, setSelectedCode] = useState('')
  const [search, setSearch] = useState('')
  const tree = buildMenuTree(menus)
  const groups = groupPolicyResources(catalog, menus)
  const endpoints = new Map(
    catalog.endpoints.map((endpoint) => [`api:${endpoint.key}`, endpoint])
  )
  const keyword = search.trim().toLowerCase()
  const matches = (code: string) => {
    if (!keyword) return true
    if (`${code} ${title(code)}`.toLowerCase().includes(keyword)) return true
    const group = groups.get(code)
    return (
      group?.fields.some((field) =>
        `${field.key} ${title(field.key)}`.toLowerCase().includes(keyword)
      ) ||
      group?.permissions.some(({ code, name }) => {
        const endpoint = endpoints.get(code)
        return `${code} ${name} ${title(code)} ${endpoint?.method ?? ''} ${endpoint?.path ?? ''}`
          .toLowerCase()
          .includes(keyword)
      })
    )
  }
  const menuItems = (
    branches: MenuBranch[],
    showAll = false
  ): ResourceTreeItem[] =>
    branches.flatMap((node) => {
      const show = showAll || matches(node.code)
      const children = menuItems(node.children, show)
      if (!show && !children.length) return []
      return [
        {
          code: node.code,
          title: menuTitle(node, locale, t),
          group: !node.route_key,
          status: node.visible ? undefined : t('access.hidden'),
          children,
        },
      ]
    })
  const items = menuItems(tree)
  if (groups.has(miscellaneousResource) && matches(miscellaneousResource)) {
    items.push({
      code: miscellaneousResource,
      title: t('access.otherResources'),
      group: true,
      children: [],
    })
  }
  const visibleCodes = new Set<string>()
  const collect = (nodes: ResourceTreeItem[]) => {
    for (const item of nodes) {
      visibleCodes.add(item.code)
      collect(item.children)
    }
  }
  collect(items)
  const flat = flattenMenuTree(tree)
  const code = visibleCodes.has(selectedCode)
    ? selectedCode
    : (flat.find((item) => item.route_key && visibleCodes.has(item.code))
        ?.code ?? items[0]?.code)
  const node = flat.find((item) => item.code === code)
  const group = code ? groups.get(code) : undefined
  const breadcrumb = node
    ? menuAncestors(menus, node.code)
        .map((item) => menuTitle(item, locale, t))
        .join(' / ')
    : t('access.otherResources')

  return (
    <div className='grid min-w-0 items-start gap-3 md:grid-cols-[minmax(11rem,1fr)_minmax(0,2.85fr)]'>
      <aside
        className='min-w-0 space-y-2 rounded-lg border p-2'
        aria-label={t('access.menuResources')}
      >
        <Input
          aria-label={t('access.resourceSearch')}
          placeholder={t('access.resourceSearch')}
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
        <div className='max-h-60 overflow-auto md:max-h-[59svh]'>
          <ResourceTree
            key={keyword ? 'search' : 'browse'}
            nodes={items}
            selection={{ code: code ?? '', onSelect: setSelectedCode }}
          />
        </div>
      </aside>
      {code ? (
        <ResourcePolicyPanel
          {...props}
          node={node}
          breadcrumb={breadcrumb}
          permissions={group?.permissions ?? []}
          fields={group?.fields ?? []}
        />
      ) : (
        <p className='rounded-lg border p-3 text-sm text-muted-foreground'>
          {t('common.noResults')}
        </p>
      )}
    </div>
  )
}

function ResourcePolicyPanel({
  node,
  breadcrumb,
  permissions,
  fields,
  catalog,
  policy,
  title,
  fullAccess,
  editable,
  toggle,
  setDataRule,
  setFieldRule,
}: ResourcePolicyProps & {
  node?: MenuBranch
  breadcrumb: string
  permissions: Permission[]
  fields: Field[]
}) {
  const { t, locale } = useI18n()
  const grants = new Set(policy.permission_codes)
  const hasGrant = (code: string) => fullAccess || grants.has(code)
  const endpointByCode = new Map(
    catalog.endpoints.map((endpoint) => [`api:${endpoint.key}`, endpoint])
  )
  const actionsByResource = new Map<string, Permission[]>()
  for (const action of permissions.filter((item) => item.type === 'action')) {
    const group = actionsByResource.get(action.resource_type) ?? []
    group.push(action)
    actionsByResource.set(action.resource_type, group)
  }
  const prerequisite = node?.required_permission
  const missingPrerequisite =
    prerequisite && node && hasGrant(node.code) && !hasGrant(prerequisite)
  const sharedPrerequisite =
    prerequisite && !permissions.some((item) => item.code === prerequisite)
  const alternatives = node?.required_any_permissions ?? []
  const missingAlternative =
    node && hasGrant(node.code) && !alternatives.some(hasGrant)
  const manualSections = ['button', 'block', 'api'] as const

  return (
    <section className='min-w-0 space-y-3 rounded-lg border p-3'>
      <div className='space-y-1'>
        <h3 className='font-medium break-words'>{breadcrumb}</h3>
        {node && (
          <div className='flex flex-wrap items-center gap-2 text-xs text-muted-foreground'>
            {node.path && <code className='break-all'>{node.path}</code>}
            {!node.visible && (
              <Badge variant='outline'>
                {t('access.hiddenFromNavigation')}
              </Badge>
            )}
          </div>
        )}
      </div>
      {node?.route_key && (
        <div className='space-y-2 rounded-md bg-muted/35 p-2.5'>
          <Label>
            <Checkbox
              checked={node.open_to_authenticated || hasGrant(node.code)}
              disabled={!editable || node.open_to_authenticated}
              onCheckedChange={(value) => toggle([node.code], value === true)}
            />
            {t(
              node.open_to_authenticated
                ? 'access.authenticatedPage'
                : 'access.pageGrant'
            )}
          </Label>
          {prerequisite && (
            <p
              className={`text-xs ${missingPrerequisite ? 'text-destructive' : 'text-muted-foreground'}`}
            >
              {t(
                missingPrerequisite
                  ? 'access.missingPageRequirement'
                  : 'access.pageRequirement',
                { name: title(prerequisite) }
              )}
            </p>
          )}
          {alternatives.length > 0 && (
            <p
              className={`text-xs ${missingAlternative ? 'text-destructive' : 'text-muted-foreground'}`}
            >
              {t(
                missingAlternative
                  ? 'access.missingAnyPageRequirement'
                  : 'access.anyPageRequirement',
                {
                  names: alternatives.map(title).join(' / '),
                }
              )}
            </p>
          )}
          {sharedPrerequisite && (
            <Label>
              <Checkbox
                checked={hasGrant(prerequisite)}
                disabled={!editable}
                onCheckedChange={(value) =>
                  toggle([prerequisite], value === true)
                }
              />
              {t('access.sharedPageRequirement', { name: title(prerequisite) })}
            </Label>
          )}
        </div>
      )}
      {!permissions.length && !fields.length && !node?.route_key && (
        <p className='text-sm text-muted-foreground'>
          {t('access.choosePage')}
        </p>
      )}
      {!!actionsByResource.size && (
        <div className='space-y-2'>
          <h4 className='text-sm font-medium'>{t('access.types.action')}</h4>
          {[...actionsByResource].map(([resource, actions]) => {
            const resourceType = catalog.resource_types.find(
              (item) => item.name === resource
            )
            const groupName =
              (locale === 'en-US' && resourceType?.display_name_en) ||
              resourceType?.display_name
            return (
              <div className='space-y-1' key={resource}>
                {actionsByResource.size > 1 && groupName && (
                  <p className='text-xs font-medium text-muted-foreground'>
                    {groupName}
                  </p>
                )}
                {actions.map((action) => {
                  const { codes, endpoints } = actionDefaults(action, catalog)
                  const enabled = hasGrant(action.code)
                  const checked = codes.every(hasGrant)
                    ? true
                    : codes.some(hasGrant)
                      ? 'indeterminate'
                      : false
                  const rule = policy.data_rules.find(
                    (item) => item.action_code === action.code
                  )
                  const options = action.scope_options
                  return (
                    <div
                      key={action.code}
                      className='grid gap-2 border-t py-2 sm:grid-cols-[minmax(8rem,1fr)_1.2fr]'
                    >
                      <div className='space-y-1'>
                        <Label className='min-h-8'>
                          <Checkbox
                            checked={checked}
                            disabled={!editable}
                            onCheckedChange={(value) =>
                              toggle(codes, value === true)
                            }
                          />
                          {title(action.code)}
                        </Label>
                        {endpoints.length > 0 && (
                          <p className='ps-6 text-xs text-muted-foreground'>
                            {t('access.actionEndpoints', {
                              granted: endpoints.filter(hasGrant).length,
                              total: endpoints.length,
                            })}
                          </p>
                        )}
                      </div>
                      {enabled && !!options?.length && (
                        <ScopeSelect
                          scope={fullAccess ? 'ALL' : rule?.scope_kind}
                          options={options}
                          orgs={rule?.custom_org_ids ?? []}
                          disabled={!editable}
                          onChange={(scope_kind, custom_org_ids) =>
                            setDataRule({
                              resource_type: action.resource_type,
                              action_code: action.code,
                              scope_kind,
                              custom_org_ids,
                            })
                          }
                        />
                      )}
                    </div>
                  )
                })}
              </div>
            )
          })}
        </div>
      )}
      {manualSections.map((kind) => {
        const rows = permissions.filter((item) => item.type === kind)
        if (!rows.length) return null
        return (
          <details
            key={kind}
            className='rounded-md border'
            open={kind !== 'api' || undefined}
          >
            <summary className='cursor-pointer px-2.5 py-2 text-sm font-medium'>
              {t(`access.types.${kind}`)}{' '}
              <span className='ms-1 font-normal text-muted-foreground'>
                {rows.filter((item) => hasGrant(item.code)).length}/
                {rows.length}
              </span>
            </summary>
            <div className='space-y-2 px-2.5 pb-2.5'>
              {rows.map((item) => {
                const endpoint = endpointByCode.get(item.code)
                const action = endpoint?.action_code ?? item.action_code
                return (
                  <Label
                    key={item.code}
                    className='items-start gap-2 border-t pt-2'
                  >
                    <Checkbox
                      checked={
                        endpoint?.super_only ? fullAccess : hasGrant(item.code)
                      }
                      disabled={!editable || endpoint?.super_only}
                      onCheckedChange={(value) =>
                        toggle([item.code], value === true)
                      }
                    />
                    <span className='min-w-0 space-y-0.5'>
                      <span className='block break-words'>
                        {endpoint
                          ? `${title(item.code)} · ${endpoint.method} ${endpoint.path}`
                          : title(item.code)}
                      </span>
                      {endpoint?.super_only && (
                        <span className='block text-xs text-muted-foreground'>
                          {t('catalog.superOnly')}
                        </span>
                      )}
                      {action && (
                        <span className='block text-xs break-words text-muted-foreground'>
                          {t('access.relatedAction', { name: title(action) })}
                        </span>
                      )}
                    </span>
                  </Label>
                )
              })}
            </div>
          </details>
        )
      })}
      {!!fields.length && (
        <details className='rounded-md border'>
          <summary className='cursor-pointer px-2.5 py-2 text-sm font-medium'>
            {t('access.fieldRules')}
          </summary>
          <div className='space-y-2 px-2.5 pb-2.5'>
            <p className='text-xs text-muted-foreground'>
              {t('access.fieldHint')}
            </p>
            {fields.map((field) => {
              const rule = policy.field_rules.find(
                (item) => item.field_key === field.key
              ) ?? {
                field_key: field.key,
                read_mode: 'hidden' as const,
                write_actions: [],
              }
              return (
                <div
                  key={field.key}
                  className='grid gap-2 border-t pt-2 sm:grid-cols-2'
                >
                  <div className='space-y-1'>
                    <p className='text-sm font-medium'>{title(field.key)}</p>
                    <Select
                      value={
                        field.write_only
                          ? 'hidden'
                          : fullAccess
                            ? 'plain'
                            : rule.read_mode
                      }
                      onValueChange={(read_mode: ReadMode) =>
                        setFieldRule({ ...rule, read_mode })
                      }
                      disabled={!editable || field.write_only}
                    >
                      <SelectTrigger
                        aria-label={`${title(field.key)} · ${t('access.readMode')}`}
                        className='w-full'
                      >
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {readModes.map((mode) => (
                          <SelectItem key={mode} value={mode}>
                            {t(`access.modes.${mode}`)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                  <div className='space-y-2 self-end pb-1'>
                    {(field.write_actions ?? []).map((action) => (
                      <Label key={action} className='items-start'>
                        <Checkbox
                          checked={
                            fullAccess || rule.write_actions.includes(action)
                          }
                          disabled={!editable || !hasGrant(action)}
                          onCheckedChange={(value) =>
                            setFieldRule({
                              ...rule,
                              write_actions: value
                                ? [...rule.write_actions, action]
                                : rule.write_actions.filter(
                                    (item) => item !== action
                                  ),
                            })
                          }
                        />
                        {t('access.fieldWriteAction', { name: title(action) })}
                      </Label>
                    ))}
                  </div>
                </div>
              )
            })}
          </div>
        </details>
      )}
    </section>
  )
}
