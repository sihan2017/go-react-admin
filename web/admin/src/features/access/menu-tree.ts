import { type MenuConfigNode } from './types'

export interface MenuBranch extends MenuConfigNode {
  children: MenuBranch[]
  visible: boolean
}

export function buildMenuTree(nodes: MenuConfigNode[]): MenuBranch[] {
  const childrenByParent = new Map<string, MenuConfigNode[]>()
  const ordered = [...nodes].sort(
    (a, b) => a.sort_order - b.sort_order || a.code.localeCompare(b.code)
  )
  for (const node of ordered) {
    const siblings = childrenByParent.get(node.parent_code) ?? []
    siblings.push(node)
    childrenByParent.set(node.parent_code, siblings)
  }
  const build = (parent: string, parentVisible: boolean): MenuBranch[] =>
    (childrenByParent.get(parent) ?? []).map((node) => {
      const visible = parentVisible && node.enabled
      return { ...node, visible, children: build(node.code, visible) }
    })
  return build('', true)
}

export function flattenMenuTree(nodes: MenuBranch[]): MenuBranch[] {
  return nodes.flatMap((node) => [node, ...flattenMenuTree(node.children)])
}

export function menuAncestors(nodes: MenuConfigNode[], code: string) {
  const byCode = new Map(nodes.map((node) => [node.code, node]))
  const ancestry: MenuConfigNode[] = []
  const visited = new Set<string>()
  let current = byCode.get(code)
  while (current && !visited.has(current.code)) {
    visited.add(current.code)
    ancestry.unshift(current)
    current = byCode.get(current.parent_code)
  }
  return ancestry
}

export function menuParentOptions(nodes: MenuBranch[], activeCode: string) {
  const flat = flattenMenuTree(nodes)
  return flat.filter(
    (candidate) =>
      !candidate.route_key &&
      !menuAncestors(flat, candidate.code).some(
        (parent) => parent.code === activeCode
      )
  )
}

export function visibleMenuTree(nodes: MenuBranch[]): MenuBranch[] {
  return nodes.flatMap((node) => {
    if (!node.visible) return []
    const children = visibleMenuTree(node.children)
    return node.route_key || children.length ? [{ ...node, children }] : []
  })
}
