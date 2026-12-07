import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import {
  Check,
  ChevronDown,
  ChevronRight,
  ChevronsUpDown,
  FolderTree,
  Search,
  X,
} from 'lucide-react'
import { apiGet } from '@/lib/api-client'
import { flattenOrgTree, type OrgTreeNode } from '@/lib/org-tree'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'

function filterTree(nodes: OrgTreeNode[], q: string): OrgTreeNode[] {
  if (!q) return nodes
  const kw = q.toLowerCase()
  const out: OrgTreeNode[] = []
  for (const n of nodes) {
    const matched =
      n.name.toLowerCase().includes(kw) || n.code.toLowerCase().includes(kw)
    const filteredChildren = n.children ? filterTree(n.children, q) : []
    if (matched || filteredChildren.length > 0) {
      out.push({ ...n, children: filteredChildren })
    }
  }
  return out
}

interface OrgTreeSelectProps {
  value?: string | null
  onChange: (orgId: string | null, node?: OrgTreeNode) => void
  placeholder?: string
  allowClear?: boolean
  className?: string
}

export function OrgTreeSelect({
  value,
  onChange,
  placeholder,
  allowClear = true,
  className,
}: OrgTreeSelectProps) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})

  const { data: tree = [] } = useQuery({
    queryKey: ['orgs-tree'],
    queryFn: () => apiGet<OrgTreeNode[]>('/api/v1/orgs/tree'),
    staleTime: 60_000,
  })

  const flat = useMemo(() => flattenOrgTree(tree), [tree])
  const selectedNode = useMemo(
    () => flat.find((o) => o.id === value),
    [flat, value]
  )
  const visibleTree = useMemo(
    () => filterTree(tree, keyword.trim()),
    [tree, keyword]
  )

  const isExpanded = (node: OrgTreeNode) => {
    if (keyword.trim() !== '') return true
    if (node.id in expanded) return expanded[node.id]
    return node.depth < 2 // default expand L0 & L1 so 600 nodes never lag
  }

  const renderNodes = (nodes: OrgTreeNode[]) =>
    nodes.map((n) => {
      const hasKids = !!n.children?.length
      const openNode = isExpanded(n)
      const isSelected = value === n.id
      return (
        <div key={n.id}>
          <div
            className={cn(
              'flex cursor-pointer items-center gap-1.5 rounded-sm px-2 py-1.5 text-xs hover:bg-accent',
              isSelected && 'bg-accent font-medium'
            )}
            style={{ paddingLeft: `${n.depth * 14 + 6}px` }}
            onClick={() => {
              onChange(n.id, n)
              setOpen(false)
            }}
          >
            <button
              type='button'
              className={cn(
                'flex h-4 w-4 shrink-0 items-center justify-center rounded hover:bg-muted',
                !hasKids && 'invisible'
              )}
              onClick={(e) => {
                e.stopPropagation()
                setExpanded((prev) => ({ ...prev, [n.id]: !openNode }))
              }}
            >
              {openNode ? (
                <ChevronDown className='h-3.5 w-3.5' />
              ) : (
                <ChevronRight className='h-3.5 w-3.5' />
              )}
            </button>
            <span className='flex-1 truncate'>
              {t('common.orgNameCode', { name: n.name, code: n.code })}
            </span>
            <span className='text-[10px] text-muted-foreground'>
              {n.total_user_count}
            </span>
            {isSelected && <Check className='h-3.5 w-3.5 text-primary' />}
          </div>
          {hasKids && openNode && renderNodes(n.children!)}
        </div>
      )
    })

  return (
    <div className={cn('flex min-w-0 gap-1.5', className)}>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button
            type='button'
            variant='outline'
            role='combobox'
            className='min-w-0 flex-1 justify-between font-normal'
          >
            <span className='flex items-center gap-1.5 truncate'>
              <FolderTree className='h-3.5 w-3.5 shrink-0 text-muted-foreground' />
              {selectedNode ? (
                <span className='truncate'>
                  {t('common.orgNameCode', {
                    name: selectedNode.name,
                    code: selectedNode.code,
                  })}
                </span>
              ) : (
                <span className='text-muted-foreground'>
                  {placeholder || t('common.selectOrg')}
                </span>
              )}
            </span>
            <ChevronsUpDown className='h-3.5 w-3.5 shrink-0 opacity-50' />
          </Button>
        </PopoverTrigger>
        <PopoverContent className='w-80 p-2' align='start'>
          <div className='relative mb-2'>
            <Search className='absolute top-2.5 left-2 h-3.5 w-3.5 text-muted-foreground' />
            <Input
              placeholder={t('common.searchOrg')}
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              className='h-8 pl-7 text-xs'
            />
          </div>
          <div className='max-h-72 overflow-y-auto'>
            {visibleTree.length === 0 ? (
              <div className='py-6 text-center text-xs text-muted-foreground'>
                {t('common.noResults')}
              </div>
            ) : (
              renderNodes(visibleTree)
            )}
          </div>
        </PopoverContent>
      </Popover>
      {allowClear && value && (
        <Button
          type='button'
          size='icon'
          variant='outline'
          className='shrink-0 text-muted-foreground'
          aria-label={t('common.clearOrg')}
          title={t('common.clearOrg')}
          onClick={() => {
            setOpen(false)
            setKeyword('')
            onChange(null)
          }}
        >
          <X />
        </Button>
      )}
    </div>
  )
}

interface OrgTreeMultiSelectProps {
  value: string[]
  onChange: (ids: string[]) => void
  className?: string
}

export function OrgTreeMultiSelect({
  value,
  onChange,
  className,
}: OrgTreeMultiSelectProps) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})

  const { data: tree = [] } = useQuery({
    queryKey: ['orgs-tree'],
    queryFn: () => apiGet<OrgTreeNode[]>('/api/v1/orgs/tree'),
    staleTime: 60_000,
  })

  const flat = useMemo(() => flattenOrgTree(tree), [tree])
  const visibleTree = useMemo(
    () => filterTree(tree, keyword.trim()),
    [tree, keyword]
  )

  const isExpanded = (node: OrgTreeNode) => {
    if (keyword.trim() !== '') return true
    if (node.id in expanded) return expanded[node.id]
    return node.depth < 2
  }

  const toggleVal = (id: string) => {
    onChange(
      value.includes(id) ? value.filter((x) => x !== id) : [...value, id]
    )
  }

  const renderNodes = (nodes: OrgTreeNode[]) =>
    nodes.map((n) => {
      const hasKids = !!n.children?.length
      const openNode = isExpanded(n)
      const checked = value.includes(n.id)
      return (
        <div key={n.id}>
          <div
            className='flex cursor-pointer items-center gap-1.5 rounded-sm px-2 py-1.5 text-xs hover:bg-accent'
            style={{ paddingLeft: `${n.depth * 14 + 6}px` }}
            onClick={() => toggleVal(n.id)}
          >
            <button
              type='button'
              className={cn(
                'flex h-4 w-4 shrink-0 items-center justify-center rounded hover:bg-muted',
                !hasKids && 'invisible'
              )}
              onClick={(e) => {
                e.stopPropagation()
                setExpanded((p) => ({ ...p, [n.id]: !openNode }))
              }}
            >
              {openNode ? (
                <ChevronDown className='h-3.5 w-3.5' />
              ) : (
                <ChevronRight className='h-3.5 w-3.5' />
              )}
            </button>
            <input
              type='checkbox'
              readOnly
              checked={checked}
              className='h-3.5 w-3.5'
            />
            <span className='font-mono text-[10px] text-muted-foreground'>
              {n.code}
            </span>
            <span className='flex-1 truncate'>{n.name}</span>
          </div>
          {hasKids && openNode && renderNodes(n.children!)}
        </div>
      )
    })

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          type='button'
          variant='outline'
          className={cn(
            'h-auto min-h-9 w-full justify-between font-normal',
            className
          )}
        >
          <div className='flex flex-wrap gap-1'>
            {value.length === 0 ? (
              <span className='text-muted-foreground'>
                {t('common.selectOrg')}
              </span>
            ) : (
              value.slice(0, 4).map((id) => {
                const n = flat.find((x) => x.id === id)
                return (
                  <Badge key={id} variant='secondary' className='text-xs'>
                    {n ? `${n.code} ${n.name}` : id}
                  </Badge>
                )
              })
            )}
            {value.length > 4 && (
              <Badge variant='outline'>+{value.length - 4}</Badge>
            )}
          </div>
          <ChevronsUpDown className='h-3.5 w-3.5 shrink-0 opacity-50' />
        </Button>
      </PopoverTrigger>
      <PopoverContent className='w-80 p-2' align='start'>
        <div className='relative mb-2'>
          <Search className='absolute top-2.5 left-2 h-3.5 w-3.5 text-muted-foreground' />
          <Input
            placeholder={t('common.searchOrg')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            className='h-8 pl-7 text-xs'
          />
        </div>
        <div className='max-h-72 overflow-y-auto'>
          {visibleTree.length === 0 ? (
            <div className='py-6 text-center text-xs text-muted-foreground'>
              {t('common.noResults')}
            </div>
          ) : (
            renderNodes(visibleTree)
          )}
        </div>
      </PopoverContent>
    </Popover>
  )
}
