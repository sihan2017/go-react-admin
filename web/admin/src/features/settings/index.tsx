import { Outlet } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { Monitor, Bell, Palette, ShieldCheck, UserCog } from 'lucide-react'
import { Separator } from '@/components/ui/separator'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { TopBarActions } from '@/components/top-bar-actions'
import { SidebarNav } from './components/sidebar-nav'

export function Settings() {
  const { t } = useI18n()

  const sidebarNavItems = [
    {
      title: t('settings.navProfile'),
      href: '/settings',
      icon: <UserCog size={16} />,
    },
    {
      title: t('settings.navAccount'),
      href: '/settings/account',
      icon: <ShieldCheck size={16} />,
    },
    {
      title: t('settings.navAppearance'),
      href: '/settings/appearance',
      icon: <Palette size={16} />,
    },
    {
      title: t('settings.navNotifications'),
      href: '/settings/notifications',
      icon: <Bell size={16} />,
    },
    {
      title: t('settings.navDisplay'),
      href: '/settings/display',
      icon: <Monitor size={16} />,
    },
  ]

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>

      <Main fixed>
        <div className='space-y-0.5'>
          <h1 className='text-xl font-bold tracking-tight'>
            {t('settings.title')}
          </h1>
          <p className='text-xs text-muted-foreground'>
            {t('settings.subtitle')}
          </p>
        </div>
        <Separator className='my-3' />
        <div className='flex flex-1 flex-col gap-3 overflow-hidden lg:flex-row lg:gap-6'>
          <aside className='lg:w-52 lg:shrink-0'>
            <SidebarNav items={sidebarNavItems} />
          </aside>
          <div className='flex min-w-0 flex-1 overflow-y-hidden'>
            <Outlet />
          </div>
        </div>
      </Main>
    </>
  )
}
