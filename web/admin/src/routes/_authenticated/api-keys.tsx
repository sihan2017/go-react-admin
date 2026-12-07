import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { Copy, Key, Plus, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiDelete, apiGet, apiPost } from '@/lib/api-client'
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { PermissionMultiSelect } from '@/components/pickers/permission-select'
import { QueryState } from '@/components/query-state'
import { TopBarActions } from '@/components/top-bar-actions'
import { CredentialCurlExample } from '@/features/credentials/credential-curl-example'
import { DelegatedCredentials } from '@/features/credentials/delegated-credentials'

export const Route = createFileRoute('/_authenticated/api-keys')({
  component: APIKeysPage,
})

interface APIKeyItem {
  id: string
  name: string
  kind: string
  key_prefix: string
  scopes: string[]
  status: string
  created_at: string
}

function APIKeysPage() {
  const { t } = useI18n()
  const { hasPermission: can, isSuperAdmin } = useAuthStore(
    (state) => state.auth
  )
  const canList = can('api:iam.api_key.list')
  const canCreate =
    isSuperAdmin &&
    can('ui:credentials:manage') &&
    can('api:iam.api_key.create')
  const canRevoke =
    can('ui:credentials:manage') && can('api:iam.api_key.delete')
  const canIssue = can('ui:credentials:issue') && can('api:iam.token.issue')
  const qc = useQueryClient()
  const [form, setForm] = useState({
    name: '',
    kind: 'api_key',
    scopes: ['org:user:read'],
    role_code: '',
  })
  const [createdSecret, setCreatedSecret] = useState('')
  const [revokeTarget, setRevokeTarget] = useState<APIKeyItem | null>(null)

  const {
    data: keys = [],
    isLoading: keysLoading,
    error: keysError,
    refetch: refetchKeys,
  } = useQuery({
    queryKey: ['api-keys'],
    enabled: canList,
    queryFn: () => apiGet<APIKeyItem[]>('/api/v1/api-keys'),
  })

  const { data: roles = [] } = useQuery({
    queryKey: ['roles'],
    enabled: canCreate,
    queryFn: () =>
      apiGet<Array<{ id: string; code: string; name: string }>>(
        '/api/v1/roles'
      ),
  })

  const createMut = useMutation({
    mutationFn: () =>
      apiPost<{ secret: string }>('/api/v1/api-keys', {
        name: form.name,
        kind: form.kind,
        scopes: form.scopes,
        role_codes: [form.role_code],
      }),
    onSuccess: (res) => {
      setCreatedSecret(res.secret)
      setForm({
        name: '',
        kind: 'api_key',
        scopes: ['org:user:read'],
        role_code: '',
      })
      toast.success(t('common.save'))
      qc.invalidateQueries({ queryKey: ['api-keys'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const revokeMut = useMutation({
    mutationFn: (id: string) => apiDelete(`/api/v1/api-keys/${id}`),
    onSuccess: () => {
      toast.success(t('apiKeys.revoke'))
      setRevokeTarget(null)
      qc.invalidateQueries({ queryKey: ['api-keys'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>

      <Main className='space-y-3'>
        <div>
          <h1 className='text-2xl font-bold tracking-tight'>
            {t('catalog.credentialsTitle')}
          </h1>
          <p className='text-sm text-muted-foreground'>
            {t('catalog.credentialsHint')}
          </p>
        </div>

        <Tabs defaultValue={canList ? 'keys' : 'delegated'}>
          <TabsList>
            {canList && (
              <TabsTrigger value='keys'>
                {t('catalog.keysAndServices')}
              </TabsTrigger>
            )}
            {canIssue && (
              <TabsTrigger value='delegated'>
                {t('catalog.delegatedTab')}
              </TabsTrigger>
            )}
          </TabsList>
          {canList && (
            <TabsContent value='keys' className='space-y-3'>
              {createdSecret && (
                <Card className='border-emerald-500 bg-emerald-500/5'>
                  <CardContent className='flex items-center justify-between gap-2 pt-4 text-sm'>
                    <div>
                      <div className='font-semibold'>
                        {t('apiKeys.secretBanner')}
                      </div>
                      <code className='mt-1 block rounded bg-background p-2 font-mono text-xs'>
                        {createdSecret}
                      </code>
                    </div>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => {
                        navigator.clipboard.writeText(createdSecret)
                        toast.success(t('common.copied'))
                      }}
                    >
                      <Copy className='h-3.5 w-3.5' />
                    </Button>
                  </CardContent>
                </Card>
              )}

              <div
                className={
                  canCreate ? 'grid gap-4 lg:grid-cols-3' : 'grid gap-4'
                }
              >
                <Card className='lg:col-span-2'>
                  <CardHeader>
                    <CardTitle className='flex items-center gap-2 text-base'>
                      <Key className='h-4 w-4' /> {t('apiKeys.listTitle')}
                    </CardTitle>
                  </CardHeader>
                  <CardContent className='space-y-2'>
                    <QueryState
                      isLoading={keysLoading}
                      error={keysError}
                      isEmpty={keys.length === 0}
                      emptyText={t('apiKeys.empty')}
                      onRetry={() => refetchKeys()}
                    >
                      {keys.map((k) => (
                        <div
                          key={k.id}
                          className='flex items-center justify-between rounded border p-3 text-sm'
                        >
                          <div>
                            <div className='flex items-center gap-2 font-medium'>
                              {k.name}
                              <Badge variant='outline'>
                                {t(
                                  k.kind === 'service'
                                    ? 'catalog.serviceKind'
                                    : 'catalog.keyKind'
                                )}
                              </Badge>
                              <Badge
                                variant={
                                  k.status === 'active'
                                    ? 'default'
                                    : 'destructive'
                                }
                              >
                                {t(`common.statusValues.${k.status}`)}
                              </Badge>
                            </div>
                            <div className='font-mono text-xs text-muted-foreground'>
                              {k.key_prefix}... · scopes:{' '}
                              {(k.scopes || []).join(', ') || '*'}
                            </div>
                          </div>
                          {k.status === 'active' && canRevoke && (
                            <Button
                              size='sm'
                              variant='ghost'
                              aria-label={t('apiKeys.revoke')}
                              onClick={() => setRevokeTarget(k)}
                            >
                              <Trash2 className='h-4 w-4 text-destructive' />
                            </Button>
                          )}
                        </div>
                      ))}
                    </QueryState>
                  </CardContent>
                </Card>

                {canCreate && (
                  <Card>
                    <CardHeader>
                      <CardTitle className='text-base'>
                        {t('apiKeys.createTitle')}
                      </CardTitle>
                    </CardHeader>
                    <CardContent className='space-y-3'>
                      <div className='grid gap-1'>
                        <Label className='text-xs'>
                          {t('catalog.credentialName')}
                        </Label>
                        <Input
                          placeholder='CRM Integration Key'
                          value={form.name}
                          onChange={(e) =>
                            setForm({ ...form, name: e.target.value })
                          }
                        />
                      </div>
                      <div className='grid gap-1'>
                        <Label className='text-xs'>
                          {t('simulator.principalKind')}
                        </Label>
                        <Select
                          value={form.kind}
                          onValueChange={(v) => setForm({ ...form, kind: v })}
                        >
                          <SelectTrigger>
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value='api_key'>
                              {t('catalog.keyKind')}
                            </SelectItem>
                            <SelectItem value='service'>
                              {t('catalog.serviceKind')}
                            </SelectItem>
                          </SelectContent>
                        </Select>
                      </div>
                      <div className='grid gap-1'>
                        <Label className='text-xs'>
                          {t('simulator.scopeCeiling')}
                        </Label>
                        <PermissionMultiSelect
                          value={form.scopes}
                          onChange={(scopes) => setForm({ ...form, scopes })}
                        />
                      </div>
                      <div className='grid gap-1'>
                        <Label className='text-xs'>{t('users.colRoles')}</Label>
                        <Select
                          value={form.role_code}
                          onValueChange={(v) =>
                            setForm({ ...form, role_code: v })
                          }
                        >
                          <SelectTrigger>
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            {roles
                              .filter((r) => r.code !== 'super_admin')
                              .map((r) => (
                                <SelectItem key={r.id} value={r.code}>
                                  {r.name} ({r.code})
                                </SelectItem>
                              ))}
                          </SelectContent>
                        </Select>
                      </div>
                      <Button
                        className='w-full'
                        onClick={() => createMut.mutate()}
                        disabled={
                          createMut.isPending ||
                          !form.name.trim() ||
                          !form.role_code ||
                          form.scopes.length === 0
                        }
                      >
                        <Plus className='mr-1 h-4 w-4' /> {t('common.create')}
                      </Button>
                    </CardContent>
                  </Card>
                )}
              </div>
              <CredentialCurlExample kind='keys' />
            </TabsContent>
          )}
          {canIssue && (
            <TabsContent value='delegated' className='space-y-3'>
              <DelegatedCredentials />
              <CredentialCurlExample kind='delegated' />
            </TabsContent>
          )}
        </Tabs>
        {!canList && !canIssue && <QueryState isEmpty />}

        <ConfirmDialog
          open={!!revokeTarget}
          onOpenChange={(o) => !o && setRevokeTarget(null)}
          title={t('apiKeys.confirmRevokeTitle')}
          desc={t('apiKeys.confirmRevokeDesc', {
            name: revokeTarget
              ? `${revokeTarget.name} (${revokeTarget.key_prefix}...)`
              : '',
          })}
          confirmText={t('apiKeys.revoke')}
          destructive
          isLoading={revokeMut.isPending}
          handleConfirm={() =>
            revokeTarget && revokeMut.mutate(revokeTarget.id)
          }
        />
      </Main>
    </>
  )
}
