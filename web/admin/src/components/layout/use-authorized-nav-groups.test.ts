import { describe, expect, it, vi } from 'vitest'
import type { MenuNode } from '@/stores/auth-store'
import { buildNavGroups, openNavItem } from './use-authorized-nav-groups'
import { getRouteKey, navigationRoutes } from './data/sidebar-data'
import type { NavLink } from './types'

function menu(routeKey: string): MenuNode {
  return {
    code: `menu:${routeKey}`,
    name: routeKey,
    path: '',
    icon: '',
    sort_order: 1,
    route_key: routeKey,
  }
}

describe('authorized navigation', () => {
  it('maps authorized routes to internal navigation links', () => {
    const groups = buildNavGroups([menu('users')], 'zh-CN', (key) => key)
    const users = groups[0]?.items[0] as NavLink
    expect(users.url).toBe('/users')
    expect(users.external).not.toBe(true)
  })

  it('keeps the dynamic meta model route registered', () => {
    expect(navigationRoutes.get('models')?.url).toBe('/models')
    expect(getRouteKey('/models')).toBe('models')
  })

  it('opens external entries as documents and internal entries through the router', () => {
    const openInternal = vi.fn()
    const openExternal = vi.fn()
    openNavItem({ title: 'External', url: '/external', external: true }, openInternal, openExternal)
    expect(openExternal).toHaveBeenCalledWith('/external')
    expect(openInternal).not.toHaveBeenCalled()

    openNavItem({ title: 'Users', url: '/users' }, openInternal, openExternal)
    expect(openInternal).toHaveBeenCalledWith('/users')
    expect(openExternal).toHaveBeenCalledTimes(1)
  })
})
