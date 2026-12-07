import { useState } from 'react'
import { useI18n } from '@/i18n'
import { ChevronDown, ChevronRight, File, Folder } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'

export interface ResourceTreeItem {
  code: string
  title: string
  children: ResourceTreeItem[]
  group?: boolean
  status?: string
}

export function ResourceTree({
  nodes,
  selection,
}: {
  nodes: ResourceTreeItem[]
  selection?: { code: string; onSelect: (code: string) => void }
}) {
  const { t } = useI18n()
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set())
  const renderNodes = (items: ResourceTreeItem[], nested = false) => (
    <ul className={cn('space-y-0.5', nested && 'ms-3 border-s ps-2')}>
      {items.map((item) => {
        const isOpen = !collapsed.has(item.code)
        const isSelected = item.code === selection?.code
        const Icon = item.group ? Folder : File
        const label = (
          <>
            <Icon className='size-3.5 shrink-0 text-muted-foreground' />
            <span className='min-w-0 flex-1 break-words'>{item.title}</span>
            {item.status && (
              <span className='shrink-0 text-xs text-muted-foreground'>
                {item.status}
              </span>
            )}
          </>
        )
        return (
          <li key={item.code}>
            <div className='flex items-start rounded-md'>
              {item.children.length > 0 ? (
                <Button
                  type='button'
                  size='icon'
                  variant='ghost'
                  className='size-8 shrink-0'
                  aria-expanded={isOpen}
                  aria-label={t(
                    isOpen ? 'access.collapseGroup' : 'access.expandGroup',
                    {
                      name: item.title,
                    }
                  )}
                  onClick={() =>
                    setCollapsed((previous) => {
                      const next = new Set(previous)
                      if (isOpen) next.add(item.code)
                      else next.delete(item.code)
                      return next
                    })
                  }
                >
                  {isOpen ? <ChevronDown /> : <ChevronRight />}
                </Button>
              ) : (
                <span className='w-8 shrink-0' />
              )}
              {selection ? (
                <Button
                  type='button'
                  size='sm'
                  variant={isSelected ? 'secondary' : 'ghost'}
                  aria-pressed={isSelected}
                  className='h-auto min-h-8 min-w-0 flex-1 justify-start gap-2 px-2 py-1.5 text-start whitespace-normal'
                  onClick={() => selection.onSelect(item.code)}
                >
                  {label}
                </Button>
              ) : (
                <span className='flex min-h-8 min-w-0 flex-1 items-center gap-2 px-2 py-1.5 text-sm'>
                  {label}
                </span>
              )}
            </div>
            {isOpen &&
              item.children.length > 0 &&
              renderNodes(item.children, true)}
          </li>
        )
      })}
    </ul>
  )
  return renderNodes(nodes)
}
