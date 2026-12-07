import { useI18n } from '@/i18n'
import { ChevronRight } from 'lucide-react'
import { type NavGroup } from './types'
import {
  useActiveNavUrl,
  useAuthorizedNavGroups,
} from './use-authorized-nav-groups'

function getMenuPath(groups: NavGroup[], url: string) {
  for (const { title, items } of groups) {
    for (const item of items) {
      if (item.url === url) return [title, item.title].filter(Boolean)
      const child = item.items?.find((entry) => entry.url === url)
      if (child) return [title, item.title, child.title].filter(Boolean)
    }
  }
  return []
}

export function NavigationBreadcrumb() {
  const { t } = useI18n()
  const url = useActiveNavUrl()
  const groups = useAuthorizedNavGroups()
  const path = getMenuPath(groups, url)
  const currentTitle = path[path.length - 1]
  if (!currentTitle) return null

  return (
    <nav aria-label={t('nav.breadcrumb')} className='min-w-0'>
      <ol className='flex min-w-0 items-center gap-1.5 text-sm'>
        {path.slice(0, -1).map((title, index) => (
          <li
            key={`${index}-${title}`}
            className='hidden min-w-0 items-center gap-1.5 text-muted-foreground @xl/content:flex'
          >
            <span className='max-w-36 truncate' title={title}>
              {title}
            </span>
            <ChevronRight
              aria-hidden='true'
              className='size-3.5 shrink-0 rtl:rotate-180'
            />
          </li>
        ))}
        <li
          aria-current='page'
          className='min-w-0 truncate font-semibold'
          title={currentTitle}
        >
          {currentTitle}
        </li>
      </ol>
    </nav>
  )
}
