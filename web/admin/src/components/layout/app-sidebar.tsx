import { useI18n } from '@/i18n'
import { Command } from 'lucide-react'
import { useAuthStore } from '@/stores/auth-store'
import { useLayout } from '@/context/layout-provider'
import { useTheme } from '@/context/theme-provider'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarRail,
} from '@/components/ui/sidebar'
import { NavGroup } from './nav-group'
import { NavUser } from './nav-user'
import { useAuthorizedNavGroups } from './use-authorized-nav-groups'

export function AppSidebar() {
  const { collapsible, variant } = useLayout()
  const { palette } = useTheme()
  const { t } = useI18n()
  const { user, roles } = useAuthStore((s) => s.auth)
  const filteredGroups = useAuthorizedNavGroups()

  const navUser = {
    name: user?.display_name || user?.username || t('nav.settings'),
    email: user?.email || roles.join(', '),
    avatar:
      user?.avatar_url ||
      `/api/v1/avatar/${user?.code || user?.username || 'ADMIN'}`,
  }

  return (
    <Sidebar collapsible={collapsible} variant={variant}>
      <SidebarHeader className='enterprise:h-14 enterprise:shrink-0 enterprise:justify-center enterprise:border-b enterprise:border-sidebar-border enterprise:px-3 enterprise:py-0 enterprise:group-data-[collapsible=icon]:px-0'>
        <div className='flex h-12 min-w-0 items-center gap-2 px-2 group-data-[collapsible=icon]:justify-center group-data-[collapsible=icon]:px-0 enterprise:gap-2.5 enterprise:px-1'>
          <div className='flex size-8 shrink-0 items-center justify-center rounded-lg bg-sidebar-primary text-sidebar-primary-foreground'>
            <Command className='size-4' aria-hidden='true' />
          </div>
          <div className='grid min-w-0 flex-1 text-sm leading-tight group-data-[collapsible=icon]:sr-only'>
            <span className='truncate font-semibold'>
              {t('common.appName')}
            </span>
            {palette === 'classic' && (
              <span className='truncate text-xs text-muted-foreground'>
                {t('common.appSubTitle')}
              </span>
            )}
          </div>
        </div>
      </SidebarHeader>
      <SidebarContent
        role='navigation'
        aria-label={t('nav.sidebar')}
        className='enterprise:gap-0 enterprise:pt-1 enterprise:pb-2 enterprise:group-data-[collapsible=icon]:overflow-y-auto'
      >
        {filteredGroups.map((props) => (
          <NavGroup key={props.id || props.title} {...props} />
        ))}
      </SidebarContent>
      {palette === 'classic' && (
        <SidebarFooter>
          <NavUser user={navUser} />
        </SidebarFooter>
      )}
      <SidebarRail
        aria-label={t('nav.toggleSidebar')}
        title={t('nav.toggleSidebar')}
      />
    </Sidebar>
  )
}
