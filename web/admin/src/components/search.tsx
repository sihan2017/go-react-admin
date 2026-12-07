import { useI18n } from '@/i18n'
import { SearchIcon } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useSearch } from '@/context/search-provider'
import { Button } from './ui/button'

export function Search({
  className = '',
  placeholder,
  ...props
}: React.ComponentProps<'button'> & { placeholder?: string }) {
  const { setOpen } = useSearch()
  const { t } = useI18n()
  return (
    <Button
      {...props}
      variant='outline'
      className={cn(
        'group relative h-8 w-full flex-1 justify-start rounded-md bg-muted/25 text-sm font-normal text-muted-foreground shadow-none hover:bg-accent sm:w-40 sm:pe-12 md:flex-none lg:w-52 xl:w-64',
        'enterprise:size-9 enterprise:flex-none enterprise:justify-center enterprise:border-transparent enterprise:bg-transparent enterprise:hover:bg-accent enterprise:has-[>svg]:px-0',
        'enterprise:@xl/content:w-44 enterprise:@xl/content:justify-start enterprise:@xl/content:border-border enterprise:@xl/content:bg-muted/45 enterprise:@xl/content:has-[>svg]:px-2.5',
        className
      )}
      aria-label={placeholder ?? t('common.search')}
      aria-keyshortcuts='Meta+K Control+K'
      onClick={() => setOpen(true)}
    >
      <SearchIcon
        aria-hidden='true'
        className='absolute inset-s-1.5 top-1/2 -translate-y-1/2 enterprise:static enterprise:translate-y-0'
        size={16}
      />
      <span className='ms-4 enterprise:ms-0 enterprise:hidden enterprise:@xl/content:inline'>
        {placeholder ?? t('common.search')}
      </span>
      <kbd
        aria-hidden='true'
        className='pointer-events-none absolute inset-e-[0.3rem] top-[0.3rem] hidden h-5 items-center gap-1 rounded border bg-muted px-1.5 font-mono text-[10px] font-medium opacity-100 select-none group-hover:bg-accent sm:flex enterprise:static enterprise:ms-auto enterprise:hidden enterprise:bg-card enterprise:@xl/content:flex'
      >
        <span className='text-xs'>⌘</span>K
      </kbd>
    </Button>
  )
}
