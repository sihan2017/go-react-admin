import React from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import {
  ArrowRight,
  ChevronRight,
  Languages,
  Laptop,
  Moon,
  Sun,
} from 'lucide-react'
import { useSearch } from '@/context/search-provider'
import { useTheme } from '@/context/theme-provider'
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from '@/components/ui/command'
import { openNavItem, useAuthorizedNavGroups } from './layout/use-authorized-nav-groups'
import { ScrollArea } from './ui/scroll-area'

export function CommandMenu() {
  const navigate = useNavigate()
  const { setTheme } = useTheme()
  const { open, setOpen } = useSearch()
  const { t, setLocale } = useI18n()
  const navGroups = useAuthorizedNavGroups()

  const runCommand = React.useCallback(
    (command: () => unknown) => {
      setOpen(false)
      command()
    },
    [setOpen]
  )

  return (
    <CommandDialog modal open={open} onOpenChange={setOpen}>
      <CommandInput placeholder={t('common.searchPlaceholder')} />
      <CommandList>
        <ScrollArea type='hover' className='h-72 pe-1'>
          <CommandEmpty>{t('common.noResults')}</CommandEmpty>
          {navGroups.map((group) => {
            const gTitle = group.titleKey ? t(group.titleKey) : group.title
            return (
              <CommandGroup key={gTitle} heading={gTitle}>
                {group.items.map((navItem, i) => {
                  const label = navItem.titleKey
                    ? t(navItem.titleKey)
                    : navItem.title
                  if (navItem.url)
                    return (
                      <CommandItem
                        key={`${navItem.url}-${i}`}
                        value={`${label} ${navItem.title} ${navItem.url}`}
                        onSelect={() => {
                          runCommand(() =>
                            openNavItem(
                              navItem,
                              (url) => void navigate({ to: url }),
                              (url) => window.location.assign(url)
                            )
                          )
                        }}
                      >
                        <div className='flex size-4 items-center justify-center'>
                          <ArrowRight className='size-2 text-muted-foreground/80' />
                        </div>
                        {label}
                      </CommandItem>
                    )

                  return navItem.items?.map((subItem, j) => {
                    const subLabel = subItem.titleKey
                      ? t(subItem.titleKey)
                      : subItem.title
                    return (
                      <CommandItem
                        key={`${navItem.title}-${subItem.url}-${j}`}
                        value={`${label}-${subLabel}-${subItem.url}`}
                        onSelect={() => {
                          runCommand(() =>
                            openNavItem(
                              subItem,
                              (url) => void navigate({ to: url }),
                              (url) => window.location.assign(url)
                            )
                          )
                        }}
                      >
                        <div className='flex size-4 items-center justify-center'>
                          <ArrowRight className='size-2 text-muted-foreground/80' />
                        </div>
                        {label} <ChevronRight /> {subLabel}
                      </CommandItem>
                    )
                  })
                })}
              </CommandGroup>
            )
          })}
          <CommandSeparator />
          <CommandGroup heading={t('theme.toggle')}>
            <CommandItem onSelect={() => runCommand(() => setTheme('light'))}>
              <Sun /> <span>{t('theme.light')}</span>
            </CommandItem>
            <CommandItem onSelect={() => runCommand(() => setTheme('dark'))}>
              <Moon className='scale-90' />
              <span>{t('theme.dark')}</span>
            </CommandItem>
            <CommandItem onSelect={() => runCommand(() => setTheme('system'))}>
              <Laptop />
              <span>{t('theme.system')}</span>
            </CommandItem>
          </CommandGroup>
          <CommandSeparator />
          <CommandGroup heading={t('lang.toggle')}>
            <CommandItem onSelect={() => runCommand(() => setLocale('zh-CN'))}>
              <Languages /> <span>{t('lang.zhCN')}</span>
            </CommandItem>
            <CommandItem onSelect={() => runCommand(() => setLocale('en-US'))}>
              <Languages /> <span>{t('lang.enUS')}</span>
            </CommandItem>
          </CommandGroup>
        </ScrollArea>
      </CommandList>
    </CommandDialog>
  )
}
