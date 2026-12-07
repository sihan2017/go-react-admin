import { useEffect, useMemo, useRef, useState } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { followLoginDestination, loginDestination } from '@/features/auth/sign-in/login-destination'
import { readSSOCallback } from '@/features/auth/sign-in/sso-callback-params'

export const Route = createFileRoute('/auth/sso-callback')({
  component: SSOCallbackPage,
})

function SSOCallbackPage() {
  const navigate = useNavigate()
  const { t } = useI18n()
  const result = useMemo(
    () => readSSOCallback(window.location.search, window.location.hash),
    []
  )
  const [failed, setFailed] = useState<string | null>(null)
  const started = useRef(false)
  const error = result.error || failed

  useEffect(() => {
    if (result.error || started.current) return
    started.current = true
    ;(async () => {
      try {
        const auth = useAuthStore.getState().auth
        await auth.restoreSession(true)
        const current = useAuthStore.getState().auth
        if (!current.authenticated) throw new Error('SSO session is not active')
        await current.hydrate()
        const hydrated = useAuthStore.getState().auth
        const destination = loginDestination(
          result.returnTo,
          hydrated.pageAccess,
          hydrated.applications.map((application) => application.id)
        )
        window.history.replaceState(null, '', window.location.pathname)
        toast.success(t('auth.welcomeBack', { name: '' }))
        await followLoginDestination(
          destination,
          async (path) => {
            await navigate({ to: path, replace: true })
          },
          (path) => window.location.assign(path)
        )
      } catch (e) {
        setFailed(e instanceof Error ? e.message : 'SSO callback failed')
      }
    })()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return (
    <div className='flex min-h-svh items-center justify-center p-6'>
      <div className='w-full max-w-md rounded-lg border bg-card p-6 text-center shadow-sm'>
        {error ? (
          <div className='space-y-3'>
            <p className='font-medium text-destructive'>
              {t('auth.ssoCallbackFail')}
            </p>
            <p className='text-sm text-muted-foreground'>{error}</p>
            <button
              className='text-sm underline'
              onClick={() => navigate({ to: '/sign-in' })}
            >
              {t('auth.backToSignIn')}
            </button>
          </div>
        ) : (
          <div className='flex flex-col items-center gap-3'>
            <Loader2 className='h-6 w-6 animate-spin text-primary' />
            <p className='text-sm text-muted-foreground'>
              {t('auth.ssoExchanging')}
            </p>
          </div>
        )}
      </div>
    </div>
  )
}
