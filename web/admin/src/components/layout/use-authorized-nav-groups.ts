import { useLocation } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { useAuthStore, type MenuNode } from '@/stores/auth-store'
import { getRouteKey, navigationRoutes } from './data/sidebar-data'
import { menuTitle } from './menu-title'
import { type NavGroup, type NavItem, type NavLink } from './types'

export function buildNavGroups(
  menus: MenuNode[],
  locale: string,
  t: (key: string) => string
): NavGroup[] {
  const title = (node: MenuNode) => menuTitle(node, locale, t)
  const link = (node: MenuNode): NavLink[] => {
    const route = navigationRoutes.get(node.route_key)
    return route
      ? [{ url: route.url, icon: route.icon, title: title(node), external: route.external }]
      : []
  }
  const descendants = (nodes: MenuNode[], prefix = ''): NavLink[] =>
    nodes.flatMap((node) => {
      if (!node.route_key) {
        return descendants(node.children ?? [], `${prefix}${title(node)} / `)
      }
      return link(node).map((item) => ({
        ...item,
        title: `${prefix}${item.title}`,
      }))
    })
  return menus.flatMap((node): NavGroup[] => {
    if (node.route_key) {
      const items = link(node)
      return items.length ? [{ id: node.code, title: '', items }] : []
    }
    const items = (node.children ?? []).flatMap<NavItem>((child) => {
      if (child.route_key) return link(child)
      const items = descendants(child.children ?? [])
      return items.length ? [{ title: title(child), items }] : []
    })
    return items.length ? [{ id: node.code, title: title(node), items }] : []
  })
}

export function openNavItem(
  item: NavLink,
  openInternal: (url: NavLink['url']) => void,
  openExternal: (url: string) => void
): void {
  if (item.external) {
    openExternal(String(item.url))
    return
  }
  openInternal(item.url)
}

export function useAuthorizedNavGroups(): NavGroup[] {
  const { locale, t } = useI18n()
  const menus = useAuthStore((s) => s.auth.menus)
  const ready = useAuthStore((s) => s.auth.loaded)
  return ready ? buildNavGroups(menus, locale, t) : []
}

export function useActiveNavUrl() {
  const pathname = useLocation({ select: (location) => location.pathname })
  const routeKey = getRouteKey(pathname)
  return navigationRoutes.get(routeKey ?? '')?.url ?? pathname
}
