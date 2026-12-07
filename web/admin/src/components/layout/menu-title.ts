import { type MenuNode } from '@/stores/auth-store'
import { menuTitleKey } from './data/sidebar-data'

export function defaultMenuTitle(node: MenuNode, t: (key: string) => string) {
  const key = node.title_key ?? menuTitleKey(node.code, node.route_key)
  const title = key ? t(key) : ''
  return title && title !== key ? title : node.name || node.code
}

export function menuTitle(
  node: MenuNode,
  locale: string,
  t: (key: string) => string
) {
  return node.title_overrides?.[locale]?.trim() || defaultMenuTitle(node, t)
}
