import { useEffect, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useNavigate } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { KeyRound, Loader2, LogIn } from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiGet, apiPost } from '@/lib/api-client'
import { getAppConfig } from '@/lib/config'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { PasswordInput } from '@/components/password-input'
import { followLoginDestination, loginDestination } from '../login-destination'

interface UserAuthFormProps extends React.HTMLAttributes<HTMLFormElement> {
  redirectTo?: string
}

interface SSOProvider {
  code: string
  name?: string
}

export function UserAuthForm({
  className,
  redirectTo,
  ...props
}: UserAuthFormProps) {
  const { t } = useI18n()
  const [isLoading, setIsLoading] = useState(false)
  const [ssoProviders, setSsoProviders] = useState<SSOProvider[]>([])
  const navigate = useNavigate()
  const { auth } = useAuthStore()

  useEffect(() => {
    apiGet<SSOProvider[]>('/api/v1/auth/sso/providers')
      .then((list) => setSsoProviders(list ?? []))
      .catch(() => {})
  }, [])

  const formSchema = z.object({
    username: z.string().min(1, t('auth.usernameRequired')),
    password: z.string().min(1, t('auth.passwordRequired')),
  })

  const form = useForm<z.infer<typeof formSchema>>({
    resolver: zodResolver(formSchema),
    defaultValues: {
      username: '',
      password: '',
    },
  })

  async function onSubmit(data: z.infer<typeof formSchema>) {
    setIsLoading(true)
    try {
      const res = await apiPost<{
        expires_in: number
        user: {
          id: string
          code?: string
          username: string
          display_name: string
          email: string
          avatar_url?: string
        }
      }>('/api/v1/auth/login', {
        username: data.username,
        password: data.password,
        client_id: 'admin-web',
      })
      auth.setAuthenticated(true)
      await auth.restoreSession(true)
      auth.setUser(res.user)
      await auth.hydrate()
      toast.success(
        t('auth.welcomeBack', {
          name: res.user.display_name || res.user.username,
        })
      )
      const current = useAuthStore.getState().auth
      const destination = loginDestination(
        redirectTo,
        current.pageAccess,
        current.applications.map((application) => application.id)
      )
      await followLoginDestination(
        destination,
        async (path) => {
          await navigate({ to: path, replace: true })
        },
        (path) => window.location.assign(path)
      )
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('auth.loginFailed'))
    } finally {
      setIsLoading(false)
    }
  }

  return (
    <Form {...form}>
      <form
        onSubmit={form.handleSubmit(onSubmit)}
        className={cn('grid gap-3', className)}
        {...props}
      >
        <FormField
          control={form.control}
          name='username'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('auth.username')}</FormLabel>
              <FormControl>
                <Input autoComplete='username' {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={form.control}
          name='password'
          render={({ field }) => (
            <FormItem className='relative'>
              <FormLabel>{t('auth.password')}</FormLabel>
              <FormControl>
                <PasswordInput
                  placeholder='••••••••'
                  autoComplete='current-password'
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <Button className='mt-2' disabled={isLoading}>
          {isLoading ? <Loader2 className='animate-spin' /> : <LogIn />}
          {t('auth.signInBtn')}
        </Button>

        {ssoProviders.map((provider) => (
          <Button key={provider.code} variant='outline' asChild>
            <a
              href={`${getAppConfig().apiBaseUrl || ''}/api/v1/auth/sso/${provider.code}/login`}
            >
              <KeyRound />
              {provider.name ?? provider.code}
            </a>
          </Button>
        ))}
      </form>
    </Form>
  )
}
