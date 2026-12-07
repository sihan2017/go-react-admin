import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { Copy, Edit, Link2, Plus, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiDelete, apiGet, apiPost, apiPut } from '@/lib/api-client'
import { getAppConfig } from '@/lib/config'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { Can } from '@/components/can'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { QueryState } from '@/components/query-state'
import { TopBarActions } from '@/components/top-bar-actions'
import { OAuthClientsCard } from '@/features/oauth-clients'

export const Route = createFileRoute('/_authenticated/sso')({
  component: SSOPage,
})

interface Connector {
  id: string
  code: string
  name: string
  type: string
  enabled: boolean
  auto_create_user: boolean
  sync_config_id: string
  default_role: string
  config: Record<string, string>
}

const PRESETS: Record<string, Partial<FormState> & { type: string }> = {
  oidc: { type: 'oidc' },
  wecom: {
    type: 'oauth2',
    auth_url: 'https://open.work.weixin.qq.com/wwopen/sso/qrConnect',
    token_url: 'https://qyapi.weixin.qq.com/cgi-bin/gettoken',
    userinfo_url: 'https://qyapi.weixin.qq.com/cgi-bin/user/getuserinfo',
    claim_sub: 'UserId',
  },
  dingtalk: {
    type: 'oauth2',
    auth_url: 'https://login.dingtalk.com/oauth2/auth',
    token_url: 'https://api.dingtalk.com/v1.0/oauth2/userAccessToken',
    userinfo_url: 'https://api.dingtalk.com/v1.0/contact/users/me',
    claim_sub: 'unionId',
  },
  feishu: {
    type: 'oauth2',
    auth_url: 'https://open.feishu.cn/open-apis/authen/v1/authorize',
    token_url: 'https://open.feishu.cn/open-apis/authen/v1/oidc/access_token',
    userinfo_url: 'https://open.feishu.cn/open-apis/authen/v1/user_info',
    claim_sub: 'sub',
  },
}

interface FormState {
  id: string
  code: string
  name: string
  type: string
  enabled: boolean
  auto_create_user: boolean
  sync_config_id: string
  default_role: string
  issuer: string
  client_id: string
  client_secret: string
  auth_url: string
  token_url: string
  userinfo_url: string
  token_method: string
  userinfo_token_in: string
  userinfo_success_path: string
  userinfo_success_value: string
  claim_sub: string
  claim_username: string
  claim_name: string
  claim_email: string
  claim_external_id: string
  claim_phone: string
  claim_avatar_url: string
}

const EMPTY_FORM: FormState = {
  id: '',
  code: '',
  name: '',
  type: 'oidc',
  enabled: true,
  auto_create_user: false,
  sync_config_id: '',
  default_role: 'user',
  issuer: '',
  client_id: '',
  client_secret: '',
  auth_url: '',
  token_url: '',
  userinfo_url: '',
  token_method: 'POST',
  userinfo_token_in: 'header',
  userinfo_success_path: '',
  userinfo_success_value: '',
  claim_sub: '',
  claim_username: '',
  claim_name: '',
  claim_email: '',
  claim_external_id: '',
  claim_phone: '',
  claim_avatar_url: '',
}

function SSOPage() {
  const { t } = useI18n()
  const { hasPermission: can, endpointFields } = useAuthStore(
    (state) => state.auth
  )
  const canWriteConnectors = can('ui:sso:manage')
  const canListDirectories = can('api:iam.sso.directories')
  const canSeeOAuth = can('ui:sso:oauth') && can('api:iam.client.list')
  const qc = useQueryClient()
  const [form, setForm] = useState<FormState>(EMPTY_FORM)
  const [connectorOpen, setConnectorOpen] = useState(false)
  const submitEndpoint = form.id ? 'api:iam.sso.update' : 'api:iam.sso.create'
  const canWriteSecret =
    !!endpointFields[submitEndpoint]?.['iam.sso.client_secret']?.writable
  const canSubmit = canWriteConnectors && can(submitEndpoint)

  const [deleteTarget, setDeleteTarget] = useState<Connector | null>(null)
  function closeConnector() {
    setConnectorOpen(false)
    setForm(EMPTY_FORM)
  }

  const {
    data: connectors = [],
    isLoading: connectorsLoading,
    error: connectorsError,
    refetch: refetchConnectors,
  } = useQuery({
    queryKey: ['sso-connectors'],
    queryFn: () => apiGet<Connector[]>('/api/v1/sso/connectors'),
  })

  const directories = useQuery({
    queryKey: ['sso-directories'],
    enabled: canListDirectories,
    queryFn: () =>
      apiGet<{ id: string; name: string; enabled: boolean }[]>(
        '/api/v1/sso/directories'
      ),
  })
  const directoriesByID = new Map(
    (directories.data ?? []).map((directory) => [directory.id, directory])
  )

  const saveMut = useMutation({
    mutationFn: () => {
      let config: Record<string, string>
      if (form.type === 'oidc') {
        config = {
          issuer: form.issuer,
          client_id: form.client_id,
          client_secret: form.client_secret,
        }
      } else {
        config = {
          client_id: form.client_id,
          client_secret: form.client_secret,
          auth_url: form.auth_url,
          token_url: form.token_url,
          userinfo_url: form.userinfo_url,
        }
        if (form.token_method && form.token_method !== 'POST')
          config.token_method = form.token_method
        if (form.userinfo_token_in && form.userinfo_token_in !== 'header')
          config.userinfo_token_in = form.userinfo_token_in
        if (form.userinfo_success_path) {
          config.userinfo_success_path = form.userinfo_success_path
          config.userinfo_success_value = form.userinfo_success_value || '0'
        }
        const claims: Array<[keyof FormState, string]> = [
          ['claim_sub', 'claim_sub'],
          ['claim_username', 'claim_username'],
          ['claim_name', 'claim_name'],
          ['claim_email', 'claim_email'],
          ['claim_external_id', 'claim_external_id'],
          ['claim_phone', 'claim_phone'],
          ['claim_avatar_url', 'claim_avatar_url'],
        ]
        for (const [key, cfgKey] of claims) {
          const v = form[key]
          if (typeof v === 'string' && v.trim()) config[cfgKey] = v.trim()
        }
      }
      if (form.claim_external_id.trim())
        config.claim_external_id = form.claim_external_id.trim()
      if (!canWriteSecret || !form.client_secret.trim())
        delete config.client_secret
      const payload = {
        code: form.code.trim(),
        name: form.name.trim(),
        type: form.type,
        enabled: form.enabled,
        auto_create_user: form.auto_create_user,
        sync_config_id: form.sync_config_id,
        default_role: 'user',
        config,
      }
      return form.id
        ? apiPut(`/api/v1/sso/connectors/${form.id}`, payload)
        : apiPost('/api/v1/sso/connectors', payload)
    },
    onSuccess: () => {
      toast.success(t('common.save'))
      closeConnector()
      qc.invalidateQueries({ queryKey: ['sso-connectors'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const delMut = useMutation({
    mutationFn: (id: string) => apiDelete(`/api/v1/sso/connectors/${id}`),
    onSuccess: () => {
      toast.success(t('common.delete'))
      setDeleteTarget(null)
      qc.invalidateQueries({ queryKey: ['sso-connectors'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const issuerBase = getAppConfig().oidcIssuer

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>

      <Main className='space-y-3'>
        <div>
          <h1 className='text-2xl font-bold tracking-tight'>
            {t('sso.title')}
          </h1>
          <p className='text-sm text-muted-foreground'>{t('sso.subtitle')}</p>
        </div>

        <Card>
          <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
            <CardTitle className='flex items-center gap-2 text-base'>
              <Link2 className='h-4 w-4' /> {t('sso.connectorsTitle')}
            </CardTitle>
            {canWriteConnectors && can('api:iam.sso.create') && (
              <Button
                size='sm'
                onClick={() => {
                  setForm(EMPTY_FORM)
                  setConnectorOpen(true)
                }}
              >
                <Plus /> {t('sso.addConnector')}
              </Button>
            )}
          </CardHeader>
          <CardContent className='space-y-4'>
            <QueryState
              isLoading={connectorsLoading}
              error={connectorsError}
              isEmpty={connectors.length === 0}
              emptyText={t('sso.emptyConnectors')}
              onRetry={() => refetchConnectors()}
            >
              {connectors.map((c) => (
                <div
                  key={c.id}
                  className='flex items-center justify-between rounded border p-3 text-sm'
                >
                  <div>
                    <div className='flex items-center gap-2 font-medium'>
                      {c.name}
                      {!c.enabled && (
                        <Badge variant='outline'>{t('common.disabled')}</Badge>
                      )}
                    </div>
                    <div className='mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground'>
                      <span>
                        {t('catalog.ssoDirectory')}
                        {' · '}
                        {c.sync_config_id
                          ? (directoriesByID.get(c.sync_config_id)?.name ??
                            (directories.isSuccess
                              ? t('catalog.deletedConfig')
                              : c.sync_config_id))
                          : t('catalog.directoryNone')}
                      </span>
                      <Badge
                        variant={c.auto_create_user ? 'secondary' : 'outline'}
                      >
                        {t(
                          c.auto_create_user
                            ? 'catalog.ssoRegistrationOn'
                            : 'catalog.ssoSyncedOnly'
                        )}
                      </Badge>
                    </div>
                    <div className='font-mono text-xs text-muted-foreground'>
                      {t('oauthClients.redirects')} · {issuerBase}
                      /api/v1/auth/sso/{c.code}/callback
                    </div>
                  </div>
                  <Can perm='ui:sso:manage'>
                    <div className='flex gap-1'>
                      {can('api:iam.sso.update') && (
                        <Button
                          size='sm'
                          variant='ghost'
                          aria-label={t('common.edit')}
                          onClick={() => {
                            setForm({
                              id: c.id,
                              code: c.code,
                              name: c.name,
                              type: c.type,
                              enabled: c.enabled,
                              auto_create_user: c.auto_create_user,
                              sync_config_id: c.sync_config_id || '',
                              default_role: c.default_role,
                              issuer: c.config?.issuer || '',
                              client_id: c.config?.client_id || '',
                              client_secret: '',
                              auth_url: c.config?.auth_url || '',
                              token_url: c.config?.token_url || '',
                              userinfo_url: c.config?.userinfo_url || '',
                              token_method: c.config?.token_method || 'POST',
                              userinfo_token_in:
                                c.config?.userinfo_token_in || 'header',
                              userinfo_success_path:
                                c.config?.userinfo_success_path || '',
                              userinfo_success_value:
                                c.config?.userinfo_success_value || '',
                              claim_sub: c.config?.claim_sub || '',
                              claim_username: c.config?.claim_username || '',
                              claim_name: c.config?.claim_name || '',
                              claim_email: c.config?.claim_email || '',
                              claim_external_id:
                                c.config?.claim_external_id || '',
                              claim_phone: c.config?.claim_phone || '',
                              claim_avatar_url:
                                c.config?.claim_avatar_url || '',
                            })
                            setConnectorOpen(true)
                          }}
                        >
                          <Edit className='h-4 w-4' />
                        </Button>
                      )}
                      {can('api:iam.sso.delete') && (
                        <Button
                          size='sm'
                          variant='ghost'
                          aria-label={t('common.delete')}
                          onClick={() => setDeleteTarget(c)}
                        >
                          <Trash2 className='h-4 w-4 text-destructive' />
                        </Button>
                      )}
                    </div>
                  </Can>
                </div>
              ))}
            </QueryState>
          </CardContent>
        </Card>

        {canSeeOAuth && (
          <>
            <OAuthClientsCard />
            <details className='space-y-2 rounded-md border p-3'>
              <summary className='cursor-pointer text-sm font-semibold'>
                {t('sso.oidcEndpointsTitle')}
              </summary>
              <div className='grid gap-2 sm:grid-cols-2'>
                {[
                  [
                    t('sso.discovery'),
                    `${issuerBase}/.well-known/openid-configuration`,
                  ],
                  [t('sso.publicKeys'), `${issuerBase}/.well-known/jwks.json`],
                ].map(([lbl, url]) => (
                  <div
                    key={lbl}
                    className='flex items-center justify-between rounded border bg-muted/30 px-3 py-2 text-xs'
                  >
                    <span className='truncate font-mono'>
                      {lbl}: {url}
                    </span>
                    <Button
                      size='sm'
                      variant='ghost'
                      className='h-6 px-1.5'
                      onClick={() => {
                        navigator.clipboard.writeText(url)
                        toast.success(t('common.copied'))
                      }}
                    >
                      <Copy className='h-3 w-3' />
                    </Button>
                  </div>
                ))}
              </div>
            </details>
          </>
        )}

        <Can perm='ui:sso:manage'>
          <Sheet
            open={connectorOpen}
            onOpenChange={(open) =>
              !open && !saveMut.isPending && closeConnector()
            }
          >
            <SheetContent className='w-full gap-0 sm:max-w-2xl'>
              <SheetHeader className='shrink-0 border-b pr-12'>
                <SheetTitle>
                  {t(form.id ? 'sso.editConnector' : 'sso.addConnector')}
                </SheetTitle>
                <SheetDescription>{t('sso.connectorHint')}</SheetDescription>
              </SheetHeader>
              <div className='min-h-0 flex-1 space-y-3 overflow-y-auto p-4'>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('sso.presetLabel')}</Label>
                  <Select
                    onValueChange={(k) => {
                      const p = PRESETS[k]
                      if (p)
                        setForm((f) => ({
                          ...EMPTY_FORM,
                          ...f,
                          ...p,
                        }))
                    }}
                  >
                    <SelectTrigger>
                      <SelectValue placeholder='OIDC / OAuth2 / WeCom / DingTalk / Feishu' />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value='oidc'>
                        Standard OIDC (Keycloak / Azure AD / Okta)
                      </SelectItem>
                      <SelectItem value='wecom'>
                        企业微信 (WeCom OAuth2)
                      </SelectItem>
                      <SelectItem value='dingtalk'>
                        钉钉 (DingTalk OAuth2)
                      </SelectItem>
                      <SelectItem value='feishu'>
                        飞书 (Feishu OAuth2)
                      </SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className='grid grid-cols-2 gap-2'>
                  <div className='grid gap-1'>
                    <Label className='text-xs'>{t('sso.code')}</Label>
                    <Input
                      placeholder='corp-oidc'
                      value={form.code}
                      onChange={(e) =>
                        setForm({ ...form, code: e.target.value })
                      }
                    />
                  </div>
                  <div className='grid gap-1'>
                    <Label className='text-xs'>{t('sso.protocol')}</Label>
                    <Select
                      value={form.type}
                      onValueChange={(v) => setForm({ ...form, type: v })}
                    >
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value='oidc'>OIDC</SelectItem>
                        <SelectItem value='oauth2'>OAuth2</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                </div>
                <div className='grid gap-1'>
                  <Label className='text-xs'>{t('sso.name')}</Label>
                  <Input
                    value={form.name}
                    onChange={(e) => setForm({ ...form, name: e.target.value })}
                  />
                </div>
                {form.type === 'oidc' ? (
                  <div className='grid gap-1'>
                    <Label className='text-xs'>{t('sso.issuer')}</Label>
                    <Input
                      placeholder='https://idp.corp.com/realms/main'
                      value={form.issuer}
                      onChange={(e) =>
                        setForm({ ...form, issuer: e.target.value })
                      }
                    />
                  </div>
                ) : (
                  <>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>Auth URL</Label>
                      <Input
                        value={form.auth_url}
                        onChange={(e) =>
                          setForm({ ...form, auth_url: e.target.value })
                        }
                      />
                    </div>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>Token URL</Label>
                      <Input
                        value={form.token_url}
                        onChange={(e) =>
                          setForm({ ...form, token_url: e.target.value })
                        }
                      />
                    </div>
                    <div className='grid gap-1'>
                      <Label className='text-xs'>UserInfo URL</Label>
                      <Input
                        value={form.userinfo_url}
                        onChange={(e) =>
                          setForm({ ...form, userinfo_url: e.target.value })
                        }
                      />
                    </div>
                    <details className='rounded border bg-muted/20 p-2.5'>
                      <summary className='cursor-pointer text-xs font-medium text-muted-foreground'>
                        {t('sso.advancedTitle')}
                      </summary>
                      <div className='mt-2.5 space-y-2.5'>
                        <p className='text-xs text-muted-foreground'>
                          {t('sso.advancedHint')}
                        </p>
                        <div className='grid grid-cols-2 gap-2'>
                          <div className='grid gap-1'>
                            <Label className='text-xs'>
                              {t('sso.tokenMethod')}
                            </Label>
                            <Select
                              value={form.token_method}
                              onValueChange={(v) =>
                                setForm({ ...form, token_method: v })
                              }
                            >
                              <SelectTrigger>
                                <SelectValue />
                              </SelectTrigger>
                              <SelectContent>
                                <SelectItem value='POST'>POST</SelectItem>
                                <SelectItem value='GET'>GET</SelectItem>
                              </SelectContent>
                            </Select>
                          </div>
                          <div className='grid gap-1'>
                            <Label className='text-xs'>
                              {t('sso.userinfoTokenIn')}
                            </Label>
                            <Select
                              value={form.userinfo_token_in}
                              onValueChange={(v) =>
                                setForm({ ...form, userinfo_token_in: v })
                              }
                            >
                              <SelectTrigger>
                                <SelectValue />
                              </SelectTrigger>
                              <SelectContent>
                                <SelectItem value='header'>
                                  Authorization: Bearer
                                </SelectItem>
                                <SelectItem value='query'>
                                  Query (?access_token=)
                                </SelectItem>
                              </SelectContent>
                            </Select>
                          </div>
                        </div>
                        <div className='grid grid-cols-2 gap-2'>
                          <div className='grid gap-1'>
                            <Label className='text-xs'>
                              {t('sso.successPath')}
                            </Label>
                            <Input
                              placeholder='code'
                              value={form.userinfo_success_path}
                              onChange={(e) =>
                                setForm({
                                  ...form,
                                  userinfo_success_path: e.target.value,
                                })
                              }
                            />
                          </div>
                          <div className='grid gap-1'>
                            <Label className='text-xs'>
                              {t('sso.successValue')}
                            </Label>
                            <Input
                              placeholder='0'
                              value={form.userinfo_success_value}
                              onChange={(e) =>
                                setForm({
                                  ...form,
                                  userinfo_success_value: e.target.value,
                                })
                              }
                            />
                          </div>
                        </div>
                        <div className='grid gap-1'>
                          <Label className='text-xs font-medium'>
                            {t('sso.claimMappingTitle')}
                          </Label>
                          <p className='text-xs text-muted-foreground'>
                            {t('sso.claimMappingHint')}
                          </p>
                        </div>
                        {(
                          [
                            ['claim_sub', 'sub (uniqueNo)'],
                            ['claim_username', 'username'],
                            ['claim_name', 'name / displayName'],
                            ['claim_email', 'email'],
                            ['claim_phone', 'phone'],
                            ['claim_avatar_url', 'avatar'],
                          ] as Array<[keyof FormState, string]>
                        ).map(([key, ph]) => (
                          <div key={key} className='grid gap-1'>
                            <Label className='text-xs'>{key}</Label>
                            <Input
                              placeholder={ph}
                              value={form[key] as string}
                              onChange={(e) =>
                                setForm({ ...form, [key]: e.target.value })
                              }
                            />
                          </div>
                        ))}
                      </div>
                    </details>
                  </>
                )}
                <div className='grid grid-cols-2 gap-2'>
                  <div className='grid gap-1'>
                    <Label className='text-xs'>{t('sso.clientId')}</Label>
                    <Input
                      value={form.client_id}
                      onChange={(e) =>
                        setForm({ ...form, client_id: e.target.value })
                      }
                    />
                  </div>
                  {canWriteSecret && (
                    <div className='grid gap-1'>
                      <Label htmlFor='sso-secret' className='text-xs'>
                        {t('sso.clientSecret')}
                      </Label>
                      <Input
                        id='sso-secret'
                        type='password'
                        autoComplete='new-password'
                        placeholder={
                          form.id ? t('catalog.keepSecret') : undefined
                        }
                        value={form.client_secret}
                        onChange={(event) =>
                          setForm({
                            ...form,
                            client_secret: event.target.value,
                          })
                        }
                      />
                    </div>
                  )}
                </div>
                <div className='space-y-3 rounded-md border bg-muted/30 p-3'>
                  <div className='space-y-1'>
                    <Label htmlFor='sso-directory'>
                      {t('catalog.ssoDirectory')}
                    </Label>
                    <Select
                      value={form.sync_config_id || 'none'}
                      disabled={!canListDirectories}
                      onValueChange={(value) =>
                        setForm({
                          ...form,
                          sync_config_id: value === 'none' ? '' : value,
                        })
                      }
                    >
                      <SelectTrigger id='sso-directory' className='w-full'>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value='none'>
                          {t('catalog.directoryNone')}
                        </SelectItem>
                        {!!form.sync_config_id &&
                          !directoriesByID.has(form.sync_config_id) && (
                            <SelectItem value={form.sync_config_id}>
                              {form.sync_config_id}
                            </SelectItem>
                          )}
                        {(directories.data ?? []).map((directory) => (
                          <SelectItem key={directory.id} value={directory.id}>
                            {directory.name}
                            {!directory.enabled && ` (${t('common.disabled')})`}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    {directories.error && (
                      <p className='text-xs text-destructive'>
                        {directories.error.message}
                      </p>
                    )}
                  </div>
                  {form.sync_config_id && (
                    <div className='space-y-1'>
                      <Label htmlFor='sso-external-id'>
                        {t('catalog.directoryIDClaim')}
                      </Label>
                      <Input
                        id='sso-external-id'
                        placeholder={
                          form.type === 'oidc' ? 'employee_id' : 'data.uniqueNo'
                        }
                        value={form.claim_external_id}
                        onChange={(event) =>
                          setForm({
                            ...form,
                            claim_external_id: event.target.value,
                          })
                        }
                      />
                      <p className='text-xs text-muted-foreground'>
                        {t('catalog.directoryMatchHint')}
                      </p>
                    </div>
                  )}
                  <div className='flex items-start justify-between gap-2'>
                    <div className='space-y-1'>
                      <Label htmlFor='sso-registration'>
                        {t('catalog.allowRegistration')}
                      </Label>
                      <p className='text-xs text-muted-foreground'>
                        {t('catalog.registrationHint')}
                      </p>
                    </div>
                    <Switch
                      id='sso-registration'
                      checked={form.auto_create_user}
                      onCheckedChange={(value) =>
                        setForm({ ...form, auto_create_user: value })
                      }
                    />
                  </div>
                </div>
              </div>
              <SheetFooter className='shrink-0 border-t sm:flex-row sm:justify-end'>
                <Button
                  variant='outline'
                  onClick={closeConnector}
                  disabled={saveMut.isPending}
                >
                  {t('common.cancel')}
                </Button>
                <Button
                  onClick={() => saveMut.mutate()}
                  disabled={
                    !canSubmit ||
                    saveMut.isPending ||
                    !form.code.trim() ||
                    !form.name.trim() ||
                    !form.client_id.trim()
                  }
                >
                  {t('common.save')}
                </Button>
              </SheetFooter>
            </SheetContent>
          </Sheet>
        </Can>

        <ConfirmDialog
          open={!!deleteTarget}
          onOpenChange={(o) => !o && setDeleteTarget(null)}
          title={t('sso.confirmDeleteTitle')}
          desc={t('sso.confirmDeleteDesc', {
            name: deleteTarget
              ? `${deleteTarget.name} (${deleteTarget.code})`
              : '',
          })}
          confirmText={t('common.delete')}
          destructive
          isLoading={delMut.isPending}
          handleConfirm={() => deleteTarget && delMut.mutate(deleteTarget.id)}
        />
      </Main>
    </>
  )
}
