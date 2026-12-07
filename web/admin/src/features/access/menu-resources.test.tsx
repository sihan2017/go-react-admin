import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { menuTitle } from '@/components/layout/menu-title'
import { MenuEditor } from './menu-editor'
import { menuConfigurationQuery } from './queries'
import { ResourcePolicy } from './resource-policy'
import { type Catalog, type MenuConfigNode } from './types'

const group: MenuConfigNode = {
  code: 'menu:org',
  name: '组织与人员',
  title_key: 'nav.orgGroup',
  route_key: '',
  path: '',
  icon: '',
  parent_code: '',
  sort_order: 1,
  enabled: true,
}
const users: MenuConfigNode = {
  code: 'menu:users',
  name: '用户管理',
  title_key: 'nav.users',
  route_key: 'users',
  path: '/users',
  icon: '',
  parent_code: group.code,
  sort_order: 2,
  enabled: true,
}

describe('menu resources', () => {
  it('puts a page under its group and fills both default titles independently', async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { staleTime: Infinity } },
    })
    client.setQueryData(menuConfigurationQuery.queryKey, {
      authorization_revision: 1,
      nodes: [users, group],
    })
    const screen = await render(
      <QueryClientProvider client={client}>
        <MenuEditor canEdit />
      </QueryClientProvider>
    )
    const disclosure = screen.getByRole('button', { name: '收起组织与人员' })
    const selectUsers = screen.getByRole('button', {
      name: '用户管理',
      exact: true,
    })
    await expect.element(selectUsers).toBeVisible()
    await disclosure.click()
    await expect.element(selectUsers).not.toBeInTheDocument()
    await screen.getByRole('button', { name: '展开组织与人员' }).click()
    await selectUsers.click()
    await expect
      .element(screen.getByRole('textbox', { name: '中文标题' }))
      .toHaveValue('用户管理')
    await expect
      .element(screen.getByRole('textbox', { name: '英文标题' }))
      .toHaveValue('Users')
    const english = screen.getByRole('textbox', { name: '英文标题' })
    await english.fill('Directory')
    await screen.getByRole('button', { name: '恢复默认' }).click()
    await expect.element(english).toHaveValue('Users')
  })

  it('renders a new module from its catalog and uses the published menu label', async () => {
    const tickets: MenuConfigNode = {
      ...users,
      code: 'menu:tickets',
      name: '工单管理',
      title_key: undefined,
      route_key: 'tickets',
      path: '/tickets',
      title_overrides: { 'zh-CN': '工单中心' },
      required_permission: 'api:support.ticket.update',
    }
    const other = {
      ...users,
      code: 'menu:other',
      name: '其他',
      title_key: undefined,
      route_key: 'other',
      path: '/other',
    }
    const action = 'support:ticket:update'
    const endpoint = 'support.ticket.update'
    const resource = 'support.ticket'
    const catalog: Catalog = {
      resource_types: [{ name: resource, display_name: '工单' }],
      permissions: [
        {
          code: action,
          name: '编辑工单',
          type: 'action',
          resource_type: resource,
          parent_code: tickets.code,
          scope_options: ['ORG_ONLY'],
        },
        {
          code: `api:${endpoint}`,
          name: '工单更新接口',
          type: 'api',
          resource_type: resource,
          parent_code: tickets.code,
        },
        {
          code: 'ui:tickets:edit',
          name: '工单编辑按钮',
          type: 'button',
          resource_type: resource,
          parent_code: tickets.code,
          action_code: action,
        },
        {
          code: 'ui:tickets:summary',
          name: '工单摘要卡片',
          type: 'block',
          resource_type: resource,
          parent_code: tickets.code,
        },
        {
          code: 'other:item:read',
          name: '查看其他资源',
          type: 'action',
          resource_type: 'other.item',
          parent_code: other.code,
        },
      ],
      endpoints: [
        {
          key: endpoint,
          method: 'PUT',
          path: '/api/v1/tickets/:id',
          action_code: action,
          resource_type: resource,
        },
      ],
      fields: [
        {
          key: 'support.ticket.subject',
          name: '工单主题',
          resource_type: resource,
          parent_code: tickets.code,
          write_actions: [action],
        },
      ],
    }
    const toggle = vi.fn()
    const menus = [other, group, tickets]
    function View() {
      const { locale, t } = useI18n()
      return (
        <ResourcePolicy
          catalog={catalog}
          menus={menus}
          policy={{
            policy_version: 1,
            permission_codes: [
              tickets.code,
              action,
              `api:${endpoint}`,
              'ui:tickets:edit',
            ],
            data_rules: [
              {
                resource_type: resource,
                action_code: action,
                scope_kind: 'ORG_ONLY',
              },
            ],
            field_rules: [],
          }}
          title={(code) => {
            const node = menus.find((item) => item.code === code)
            return node
              ? menuTitle(node, locale, t)
              : (catalog.permissions.find((item) => item.code === code)?.name ??
                  catalog.fields.find((item) => item.key === code)?.name ??
                  code)
          }}
          fullAccess={false}
          editable
          toggle={toggle}
          setDataRule={vi.fn()}
          setFieldRule={vi.fn()}
        />
      )
    }
    const screen = await render(<View />)
    await screen.getByRole('button', { name: '工单中心' }).click()
    await expect
      .element(screen.getByRole('heading', { name: '组织与人员 / 工单中心' }))
      .toBeVisible()
    await expect
      .element(screen.getByRole('checkbox', { name: '允许进入页面' }))
      .toBeChecked()
    await expect
      .element(screen.getByRole('combobox', { name: /数据范围/ }))
      .toHaveTextContent('本人主组织')
    await expect.element(screen.getByText('工单编辑按钮')).toBeVisible()
    await expect.element(screen.getByText('工单摘要卡片')).toBeVisible()
    await expect
      .element(screen.getByText('查看其他资源'))
      .not.toBeInTheDocument()
    await screen.getByText(/^接口\s*1\/1$/).click()
    await expect
      .element(screen.getByText('PUT /api/v1/tickets/:id'))
      .toBeVisible()
    await screen.getByText('表单字段权限', { exact: true }).click()
    await expect.element(screen.getByText('工单主题')).toBeVisible()
    await expect
      .element(screen.getByRole('checkbox', { name: '「编辑工单」时可写入' }))
      .toBeEnabled()
    await screen
      .getByRole('checkbox', { name: '编辑工单', exact: true })
      .click()
    expect(toggle).toHaveBeenCalledWith(
      [action, `api:${endpoint}`, 'ui:tickets:edit'],
      false
    )
  })
})
