import { fonts } from '@/config/fonts'
import { useI18n, type Locale } from '@/i18n'
import { toast } from 'sonner'
import { useFont } from '@/context/font-provider'
import { useLayout } from '@/context/layout-provider'
import { useTheme } from '@/context/theme-provider'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

export function AppearanceForm() {
  const { t, locale, setLocale } = useI18n()
  const { font, setFont } = useFont()
  const { theme, setTheme, palette, setPalette } = useTheme()
  const { variant, setVariant, collapsible, setCollapsible, resetLayout } =
    useLayout()

  return (
    <div className='space-y-4'>
      <div className='grid gap-4 sm:grid-cols-2'>
        <div className='space-y-1.5'>
          <Label>{t('settings.langLabel')}</Label>
          <Select value={locale} onValueChange={(v) => setLocale(v as Locale)}>
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='zh-CN'>{t('lang.zhCN')}</SelectItem>
              <SelectItem value='en-US'>{t('lang.enUS')}</SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div className='space-y-1.5'>
          <Label>{t('settings.themeLabel')}</Label>
          <Select
            value={theme}
            onValueChange={(v) => setTheme(v as 'light' | 'dark' | 'system')}
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='light'>{t('settings.themeLight')}</SelectItem>
              <SelectItem value='dark'>{t('settings.themeDark')}</SelectItem>
              <SelectItem value='system'>
                {t('settings.themeSystem')}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div className='space-y-1.5'>
          <Label htmlFor='appearance-palette'>{t('catalog.palette')}</Label>
          <Select
            value={palette}
            onValueChange={(value: 'enterprise' | 'classic') =>
              setPalette(value)
            }
          >
            <SelectTrigger id='appearance-palette'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='enterprise'>
                {t('catalog.enterprisePalette')}
              </SelectItem>
              <SelectItem value='classic'>
                {t('catalog.classicPalette')}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div className='space-y-1.5'>
          <Label>{t('settings.fontLabel')}</Label>
          <Select
            value={font}
            onValueChange={(v) => setFont(v as (typeof fonts)[number])}
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {fonts.map((f) => (
                <SelectItem key={f} value={f} className='capitalize'>
                  {f}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>

        <div className='space-y-1.5'>
          <Label>{t('settings.sidebarVariantLabel')}</Label>
          <Select
            value={variant}
            onValueChange={(v) =>
              setVariant(v as 'inset' | 'sidebar' | 'floating')
            }
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='inset'>
                {t('settings.sidebarInset')}
              </SelectItem>
              <SelectItem value='sidebar'>
                {t('settings.sidebarClassic')}
              </SelectItem>
              <SelectItem value='floating'>
                {t('settings.sidebarFloating')}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div className='space-y-1.5 sm:col-span-2'>
          <Label>{t('settings.collapsibleLabel')}</Label>
          <Select
            value={collapsible}
            onValueChange={(v) =>
              setCollapsible(v as 'icon' | 'offcanvas' | 'none')
            }
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='icon'>
                {t('settings.collapsibleIcon')}
              </SelectItem>
              <SelectItem value='offcanvas'>
                {t('settings.collapsibleOffcanvas')}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>

      <div className='flex items-center justify-between pt-2'>
        <Button
          type='button'
          variant='outline'
          onClick={() => {
            resetLayout()
            setTheme('system')
            setPalette('enterprise')
            toast.success(t('settings.prefsSaved'))
          }}
        >
          {t('settings.resetDefaults')}
        </Button>
        <Button
          type='button'
          onClick={() => toast.success(t('settings.prefsSaved'))}
        >
          {t('settings.savePrefs')}
        </Button>
      </div>
    </div>
  )
}
