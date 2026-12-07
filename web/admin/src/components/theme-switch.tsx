import { useEffect } from 'react'
import { useI18n } from '@/i18n'
import { Check, Moon, Sun } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useTheme } from '@/context/theme-provider'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

export function ThemeSwitch() {
  const { theme, setTheme, palette, setPalette, resolvedTheme } = useTheme()
  const { t } = useI18n()

  useEffect(() => {
    const themeColor =
      resolvedTheme === 'dark'
        ? '#101b2d'
        : palette === 'enterprise'
          ? '#f3f6fb'
          : '#fff'
    const metaThemeColor = document.querySelector("meta[name='theme-color']")
    if (metaThemeColor) metaThemeColor.setAttribute('content', themeColor)
  }, [palette, resolvedTheme])

  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        <Button
          variant='ghost'
          size='icon'
          className='scale-95 rounded-full enterprise:scale-100 enterprise:rounded-md enterprise:text-muted-foreground'
          title={t('theme.toggle')}
        >
          <Sun
            className='size-[1.2rem] scale-100 rotate-0 transition-all dark:scale-0 dark:-rotate-90 enterprise:size-4'
            aria-hidden='true'
          />
          <Moon
            className='absolute size-[1.2rem] scale-0 rotate-90 transition-all dark:scale-100 dark:rotate-0 enterprise:size-4'
            aria-hidden='true'
          />
          <span className='sr-only'>{t('theme.toggle')}</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align='end'>
        <DropdownMenuItem onClick={() => setTheme('light')}>
          {t('theme.light')}
          <Check
            size={14}
            className={cn('ms-auto', theme !== 'light' && 'hidden')}
          />
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => setTheme('dark')}>
          {t('theme.dark')}
          <Check
            size={14}
            className={cn('ms-auto', theme !== 'dark' && 'hidden')}
          />
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => setTheme('system')}>
          {t('theme.system')}
          <Check
            size={14}
            className={cn('ms-auto', theme !== 'system' && 'hidden')}
          />
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuLabel>{t('catalog.palette')}</DropdownMenuLabel>
        <DropdownMenuItem onClick={() => setPalette('enterprise')}>
          {t('catalog.enterprisePalette')}
          <Check
            size={14}
            className={cn('ms-auto', palette !== 'enterprise' && 'hidden')}
          />
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => setPalette('classic')}>
          {t('catalog.classicPalette')}
          <Check
            size={14}
            className={cn('ms-auto', palette !== 'classic' && 'hidden')}
          />
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
