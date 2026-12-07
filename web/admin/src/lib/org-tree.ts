export interface OrgTreeNode {
  id: string
  parent_id?: string | null
  code: string
  name: string
  org_type: string
  description?: string
  path: string
  depth: number
  sort_order: number
  status: string
  leader_id?: string | null
  leader_name?: string
  leader_code?: string
  direct_user_count?: number
  total_user_count?: number
  source: string
  children?: OrgTreeNode[]
}

export function flattenOrgTree(nodes: OrgTreeNode[]): OrgTreeNode[] {
  const out: OrgTreeNode[] = []
  const walk = (arr: OrgTreeNode[]) => {
    for (const n of arr) {
      out.push(n)
      if (n.children?.length) walk(n.children)
    }
  }
  walk(nodes)
  return out
}
