import { useI18n } from '@/i18n'
import { Check, Languages } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

export function LanguageSwitch() {
  const { locale, setLocale, t } = useI18n()

  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        <Button
          variant='ghost'
          size='sm'
          className='gap-1.5 rounded-full px-2.5 enterprise:h-9 enterprise:rounded-md enterprise:text-muted-foreground'
          aria-label={t('lang.toggle')}
          title={t('lang.toggle')}
        >
          <Languages className='size-4' aria-hidden='true' />
          <span className='text-xs font-medium enterprise:@max-2xl/content:hidden'>
            {t('lang.short')}
          </span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align='end'>
        <DropdownMenuItem onClick={() => setLocale('zh-CN')}>
          {t('lang.zhCN')}
          <Check
            size={14}
            className={cn('ms-auto', locale !== 'zh-CN' && 'hidden')}
          />
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => setLocale('en-US')}>
          {t('lang.enUS')}
          <Check
            size={14}
            className={cn('ms-auto', locale !== 'en-US' && 'hidden')}
          />
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
