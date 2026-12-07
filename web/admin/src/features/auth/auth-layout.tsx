import { useI18n } from '@/i18n'
import { Logo } from '@/assets/logo'
import { LanguageSwitch } from '@/components/language-switch'
import { ThemeSwitch } from '@/components/theme-switch'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { t } = useI18n()
  return (
    <div className='relative container grid h-svh max-w-none items-center justify-center'>
      <div className='absolute top-4 right-4 flex items-center gap-2'>
        <LanguageSwitch />
        <ThemeSwitch />
      </div>
      <div className='mx-auto flex w-full flex-col justify-center space-y-2 py-8 sm:w-[480px] sm:p-8'>
        <div className='mb-4 flex items-center justify-center'>
          <Logo className='me-2' />
          <h1 className='text-xl font-semibold tracking-tight'>
            {t('common.appName')}
          </h1>
        </div>
        {children}
      </div>
    </div>
  )
}
