import { useEffect, useMemo, useRef, useState } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { exchangeOIDCCode } from '@/lib/oidc'

export const Route = createFileRoute('/auth/callback')({
  component: OIDCCallbackPage,
})

function OIDCCallbackPage() {
  const navigate = useNavigate()
  const { t } = useI18n()
  const paramError = useMemo(() => {
    const params = new URLSearchParams(window.location.search)
    const errParam = params.get('error')
    if (errParam) return params.get('error_description') || errParam
    if (!params.get('code')) return 'Missing authorization code'
    return null
  }, [])
  const [exchangeError, setExchangeError] = useState<string | null>(null)
  const started = useRef(false)
  const error = paramError || exchangeError

  useEffect(() => {
    if (paramError || started.current) return
    started.current = true
    const params = new URLSearchParams(window.location.search)
    const code = params.get('code')!
    const state = params.get('state') || ''

    exchangeOIDCCode(code, state)
      .then(async () => {
        // The browser never persists the OAuth token response. A first-party
        // deployment must establish the same HttpOnly admin session as the
        // password and enterprise SSO login paths.
        const { restoreSession, hydrate } = useAuthStore.getState().auth
        await restoreSession(true)
        if (!useAuthStore.getState().auth.authenticated) {
          throw new Error('OIDC browser session is not active')
        }
        await hydrate()
        toast.success(t('auth.welcomeBack', { name: '' }))
        navigate({ to: '/', replace: true })
      })
      .catch((err) => {
        setExchangeError(
          err instanceof Error ? err.message : 'OIDC callback failed'
        )
      })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return (
    <div className='flex min-h-svh items-center justify-center p-6'>
      <div className='w-full max-w-md rounded-lg border bg-card p-6 text-center shadow-sm'>
        {error ? (
          <div className='space-y-3'>
            <p className='font-medium text-destructive'>
              {t('auth.oidcCallbackFail')}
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
              {t('auth.oidcExchanging')}
            </p>
          </div>
        )}
      </div>
    </div>
  )
}
