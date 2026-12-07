import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import {
  Copy,
  Fingerprint,
  KeyRound,
  Pencil,
  Plus,
  ShieldCheck,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiDelete, apiGet, apiPost, apiPut } from '@/lib/api-client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Can } from '@/components/can'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { QueryState } from '@/components/query-state'
import { OAuthClientDialog } from './oauth-client-dialog'
import { type OAuthClientForm, splitLines, splitList } from './validate'

interface OAuthClient {
  id: string
  tenant_id: string
  name: string
  is_confidential: boolean
  redirect_uris: string[]
  post_logout_uris: string[]
  grant_types: string[]
  scopes: string[]
  dev_mode: boolean
  created_at: string
}

/** Built-in console client: deleting it would break the current login flow. */
const PROTECTED_CLIENT_IDS = new Set(['admin-web'])
const builtInPurpose = new Map([
  ['admin-web', 'oauthClients.adminPurpose'],
  ['portal-web', 'oauthClients.portalPurpose'],
  ['demo-service', 'oauthClients.demoPurpose'],
])

const EMPTY_FORM: OAuthClientForm = {
  id: '',
  name: '',
  is_confidential: false,
  redirect_uris: '',
  post_logout_uris: '',
  grant_types: ['authorization_code', 'refresh_token'],
  scopes: 'openid, profile, email, offline_access',
}

export function OAuthClientsCard() {
  const { t } = useI18n()
  const { hasPermission: can } = useAuthStore((state) => state.auth)
  const qc = useQueryClient()
  const [form, setForm] = useState<OAuthClientForm>(EMPTY_FORM)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<OAuthClient | null>(null)
  const [rotateTarget, setRotateTarget] = useState<OAuthClient | null>(null)
  const [revealedSecret, setRevealedSecret] = useState<{
    clientId: string
    secret: string
  } | null>(null)

  const {
    data: clients = [],
    isLoading,
    error,
    refetch,
  } = useQuery({
    queryKey: ['oauth-clients'],
    queryFn: () => apiGet<OAuthClient[]>('/api/v1/iam/clients'),
  })

  const closeDialog = () => {
    setDialogOpen(false)
    setEditingId(null)
    setForm(EMPTY_FORM)
  }

  const saveMut = useMutation({
    mutationFn: (payload: OAuthClientForm & { id: string }) => {
      const body = {
        name: payload.name.trim(),
        is_confidential: payload.is_confidential,
        redirect_uris: splitLines(payload.redirect_uris),
        post_logout_uris: splitLines(payload.post_logout_uris),
        grant_types: payload.grant_types,
        scopes: splitList(payload.scopes),
      }
      return editingId
        ? apiPut<{ client: OAuthClient; client_secret: string }>(
            `/api/v1/iam/clients/${editingId}`,
            { ...body, id: editingId }
          )
        : apiPost<{ client: OAuthClient; client_secret: string }>(
            '/api/v1/iam/clients',
            { ...body, id: payload.id.trim() }
          )
    },
    onSuccess: (res) => {
      toast.success(
        editingId ? t('oauthClients.updated') : t('oauthClients.created')
      )
      if (res.client_secret) {
        setRevealedSecret({
          clientId: res.client.id,
          secret: res.client_secret,
        })
      }
      closeDialog()
      qc.invalidateQueries({ queryKey: ['oauth-clients'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const deleteMut = useMutation({
    mutationFn: (id: string) => apiDelete(`/api/v1/iam/clients/${id}`),
    onSuccess: () => {
      toast.success(t('oauthClients.deleted'))
      setDeleteTarget(null)
      qc.invalidateQueries({ queryKey: ['oauth-clients'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const rotateMut = useMutation({
    mutationFn: (id: string) =>
      apiPost<{ client: OAuthClient; client_secret: string }>(
        `/api/v1/iam/clients/${id}/rotate-secret`
      ),
    onSuccess: (res) => {
      setRotateTarget(null)
      setRevealedSecret({ clientId: res.client.id, secret: res.client_secret })
      qc.invalidateQueries({ queryKey: ['oauth-clients'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  return (
    <Card>
      <CardHeader className='flex flex-row items-center justify-between space-y-0'>
        <CardTitle className='flex items-center gap-2 text-base'>
          <Fingerprint className='h-4 w-4' /> {t('oauthClients.title')}
        </CardTitle>
        <Can perm='ui:sso:oauth_manage'>
          {can('api:iam.client.create') && (
            <Button
              size='sm'
              variant='outline'
              onClick={() => {
                setEditingId(null)
                setForm(EMPTY_FORM)
                setDialogOpen(true)
              }}
            >
              <Plus className='mr-1 h-3.5 w-3.5' /> {t('oauthClients.create')}
            </Button>
          )}
        </Can>
      </CardHeader>
      <CardContent className='space-y-2'>
        <p className='text-xs text-muted-foreground'>
          {t('oauthClients.subtitle')}
        </p>
        <QueryState
          isLoading={isLoading}
          error={error}
          isEmpty={clients.length === 0}
          emptyText={t('oauthClients.empty')}
          onRetry={() => refetch()}
        >
          <div className='space-y-2'>
            {clients.map((c) => (
              <div
                key={c.id}
                className='flex flex-wrap items-start justify-between gap-2 rounded border p-3 text-xs'
              >
                <div className='min-w-0 space-y-1'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <span className='font-mono font-semibold'>{c.id}</span>
                    {c.is_confidential ? (
                      <Badge variant='default'>
                        {t('oauthClients.confidential')}
                      </Badge>
                    ) : (
                      <Badge variant='outline'>
                        {t('oauthClients.public')}
                      </Badge>
                    )}
                    {c.id === 'demo-service' && (
                      <Badge variant='outline'>{t('catalog.devClient')}</Badge>
                    )}
                    {builtInPurpose.has(c.id) && (
                      <Badge variant='secondary'>
                        {t('catalog.seededClient')}
                      </Badge>
                    )}
                    {PROTECTED_CLIENT_IDS.has(c.id) && (
                      <Badge variant='secondary'>
                        <ShieldCheck className='mr-1 h-3 w-3' />
                        {t('catalog.protectedClient')}
                      </Badge>
                    )}
                  </div>
                  <div className='text-muted-foreground'>
                    {builtInPurpose.has(c.id)
                      ? t(builtInPurpose.get(c.id)!)
                      : c.name}
                  </div>
                  <div className='text-muted-foreground'>
                    {t('oauthClients.grants')} ·{' '}
                    {(c.grant_types || []).join(', ') || '-'}
                  </div>
                  <div className='truncate text-muted-foreground'>
                    {t('oauthClients.redirects')}:{' '}
                    {(c.redirect_uris || []).join(', ') || '-'}
                  </div>
                  <div className='truncate text-muted-foreground'>
                    {t('oauthClients.scopes')}:{' '}
                    {(c.scopes || []).join(', ') || '-'}
                  </div>
                </div>
                <Can perm='ui:sso:oauth_manage'>
                  <div className='flex shrink-0 gap-1'>
                    {can('api:iam.client.update') && (
                      <Button
                        size='sm'
                        variant='ghost'
                        aria-label={t('common.edit')}
                        title={t('common.edit')}
                        onClick={() => {
                          setEditingId(c.id)
                          setForm({
                            id: c.id,
                            name: c.name,
                            is_confidential: c.is_confidential,
                            redirect_uris: (c.redirect_uris || []).join('\n'),
                            post_logout_uris: (c.post_logout_uris || []).join(
                              '\n'
                            ),
                            grant_types: c.grant_types || [],
                            scopes: (c.scopes || []).join(', '),
                          })
                          setDialogOpen(true)
                        }}
                      >
                        <Pencil className='h-3.5 w-3.5' />
                      </Button>
                    )}
                    {c.is_confidential && can('api:iam.client.rotate') && (
                      <Button
                        size='sm'
                        variant='ghost'
                        aria-label={t('oauthClients.rotateSecret')}
                        title={t('oauthClients.rotateSecret')}
                        onClick={() => setRotateTarget(c)}
                      >
                        <KeyRound className='h-3.5 w-3.5' />
                      </Button>
                    )}
                    {!PROTECTED_CLIENT_IDS.has(c.id) &&
                      can('api:iam.client.delete') && (
                        <Button
                          size='sm'
                          variant='ghost'
                          aria-label={t('common.delete')}
                          title={t('common.delete')}
                          onClick={() => setDeleteTarget(c)}
                        >
                          <Trash2 className='h-3.5 w-3.5 text-destructive' />
                        </Button>
                      )}
                  </div>
                </Can>
              </div>
            ))}
          </div>
        </QueryState>
      </CardContent>

      <OAuthClientDialog
        open={dialogOpen}
        onOpenChange={(open) => (open ? setDialogOpen(true) : closeDialog())}
        editing={!!editingId}
        form={form}
        onFormChange={setForm}
        isPending={saveMut.isPending}
        onSubmit={() => saveMut.mutate({ ...form, id: editingId ?? form.id })}
      />

      <ConfirmDialog
        open={!!deleteTarget}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        title={t('oauthClients.confirmDeleteTitle')}
        desc={t('oauthClients.confirmDeleteDesc', {
          name: deleteTarget ? `${deleteTarget.name} (${deleteTarget.id})` : '',
        })}
        confirmText={t('common.delete')}
        destructive
        isLoading={deleteMut.isPending}
        handleConfirm={() => deleteTarget && deleteMut.mutate(deleteTarget.id)}
      />

      <ConfirmDialog
        open={!!rotateTarget}
        onOpenChange={(open) => !open && setRotateTarget(null)}
        title={t('oauthClients.confirmRotateTitle')}
        desc={t('oauthClients.confirmRotateDesc', {
          name: rotateTarget ? `${rotateTarget.name} (${rotateTarget.id})` : '',
        })}
        confirmText={t('oauthClients.rotateSecret')}
        isLoading={rotateMut.isPending}
        handleConfirm={() => rotateTarget && rotateMut.mutate(rotateTarget.id)}
      />

      <ConfirmDialog
        open={!!revealedSecret}
        onOpenChange={(open) => !open && setRevealedSecret(null)}
        title={t('oauthClients.secretTitle')}
        desc={
          <div className='space-y-2'>
            <p>{t('oauthClients.secretDesc')}</p>
            <div className='flex items-center gap-2 rounded border bg-muted/40 p-2'>
              <code className='min-w-0 flex-1 truncate font-mono text-xs'>
                {revealedSecret?.secret}
              </code>
              <Button
                size='sm'
                variant='ghost'
                className='h-7 px-2'
                aria-label={t('common.copied')}
                onClick={() => {
                  if (!revealedSecret) return
                  navigator.clipboard.writeText(revealedSecret.secret)
                  toast.success(t('common.copied'))
                }}
              >
                <Copy className='h-3.5 w-3.5' />
              </Button>
            </div>
            <p className='font-mono text-xs text-muted-foreground'>
              {t('oauthClients.secretOwner')}: {revealedSecret?.clientId}
            </p>
          </div>
        }
        confirmText={t('common.confirm')}
        handleConfirm={() => setRevealedSecret(null)}
      />
    </Card>
  )
}
