import { useEffect, useState } from 'react'
import { useI18n } from '@/i18n'
import { cn } from '@/lib/utils'
import { useTheme } from '@/context/theme-provider'
import { Separator } from '@/components/ui/separator'
import { SidebarTrigger } from '@/components/ui/sidebar'
import { NavigationBreadcrumb } from './navigation-breadcrumb'

type HeaderProps = React.HTMLAttributes<HTMLElement> & {
  fixed?: boolean
  ref?: React.Ref<HTMLElement>
}

export function Header({ className, fixed, children, ...props }: HeaderProps) {
  const [offset, setOffset] = useState(0)
  const { palette } = useTheme()
  const { t } = useI18n()

  useEffect(() => {
    const onScroll = () => {
      setOffset(document.body.scrollTop || document.documentElement.scrollTop)
    }

    // Add scroll listener to the body
    document.addEventListener('scroll', onScroll, { passive: true })

    // Clean up the event listener on unmount
    return () => document.removeEventListener('scroll', onScroll)
  }, [])

  return (
    <header
      className={cn(
        'z-50 h-12 border-b border-border/60 bg-background/95 enterprise:h-14 enterprise:shrink-0 enterprise:rounded-t-[inherit] enterprise:border-border enterprise:bg-card',
        fixed && 'header-fixed peer/header sticky top-0 w-[inherit]',
        offset > 10 && fixed ? 'shadow-xs' : 'shadow-none',
        className
      )}
      {...props}
    >
      <div
        className={cn(
          'relative flex h-full min-w-0 items-center gap-2 px-3 py-1.5 sm:gap-3 sm:px-4',
          offset > 10 &&
            fixed &&
            palette === 'classic' &&
            'after:absolute after:inset-0 after:-z-10 after:bg-background/40 after:backdrop-blur-md'
        )}
      >
        <SidebarTrigger
          variant={palette === 'enterprise' ? 'ghost' : 'outline'}
          className='max-md:scale-110 enterprise:size-9 enterprise:text-muted-foreground enterprise:max-md:scale-100'
          aria-label={t('nav.toggleSidebar')}
          title={t('nav.toggleSidebar')}
        />
        {palette === 'enterprise' ? (
          <NavigationBreadcrumb />
        ) : (
          <Separator orientation='vertical' className='h-5' />
        )}
        {children}
      </div>
    </header>
  )
}
