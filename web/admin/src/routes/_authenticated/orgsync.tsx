import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import {
  Check,
  Eye,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Trash2,
  Ellipsis,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiDelete, apiGet, apiPost } from '@/lib/api-client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { QueryState } from '@/components/query-state'
import { TopBarActions } from '@/components/top-bar-actions'
import { SyncConfigEditor } from '@/features/orgsync/config-editor'
import type { SyncConfig } from '@/features/orgsync/config-form'

export const Route = createFileRoute('/_authenticated/orgsync')({
  component: OrgSyncPage,
})

interface SyncSample {
  limit: number
  organizations: { code: string; name: string }[]
  users: { code: string; name: string }[]
  memberships_skipped: boolean
}

interface SyncRun {
  id: string
  config_id: string
  trigger_type: string
  dry_run: boolean
  status: string
  started_at: string
  error_msg?: string
  diff_report: {
    orgs: { create: number; update: number; disable: number; total: number }
    users: { create: number; update: number; disable: number; total: number }
    disabled_ratio: number
    threshold_hit: boolean
    items: Array<{
      entity: string
      action: string
      external_id: string
      name: string
    }>
  }
}

function OrgSyncPage() {
  const { t, locale } = useI18n()
  const { hasPermission: can } = useAuthStore((state) => state.auth)
  const canManage = can('ui:orgsync:manage')
  const canRun = can('ui:orgsync:run')
  const canReadRuns = can('ui:orgsync:history') && can('api:orgsync.run.list')
  const [editor, setEditor] = useState<{ config?: SyncConfig } | null>(null)
  const [sample, setSample] = useState<{
    name: string
    result: SyncSample
  } | null>(null)
  const qc = useQueryClient()
  const [deleteTarget, setDeleteTarget] = useState<SyncConfig | null>(null)
  const [syncTarget, setSyncTarget] = useState<SyncConfig | null>(null)
  const [approveTarget, setApproveTarget] = useState<SyncRun | null>(null)

  const {
    data: configs = [],
    isLoading: configsLoading,
    error: configsError,
    refetch: refetchConfigs,
  } = useQuery({
    queryKey: ['orgsync-configs'],
    queryFn: () => apiGet<SyncConfig[]>('/api/v1/orgsync/configs'),
  })

  const {
    data: runs = [],
    isLoading: runsLoading,
    error: runsError,
    refetch: refetchRuns,
  } = useQuery({
    queryKey: ['orgsync-runs'],
    enabled: canReadRuns,
    queryFn: () => apiGet<SyncRun[]>('/api/v1/orgsync/runs'),
  })

  const deleteMut = useMutation({
    mutationFn: (id: string) => apiDelete(`/api/v1/orgsync/configs/${id}`),
    onSuccess: () => {
      toast.success(t('common.delete'))
      setDeleteTarget(null)
      qc.invalidateQueries({ queryKey: ['orgsync-configs'] })
    },
    onError: (e: Error) => toast.error(e.message),
  })

  const previewMut = useMutation({
    mutationFn: (config: SyncConfig) =>
      apiPost<SyncSample>(`/api/v1/orgsync/configs/${config.id}/preview`),
    onSuccess: (result, config) => setSample({ name: config.name, result }),
    onError: (error) => toast.error(error.message),
  })

  const runMut = useMutation({
    mutationFn: (config: SyncConfig) =>
      apiPost<{ job_id: number }>(
        `/api/v1/orgsync/configs/${config.id}/enqueue`
      ),
    onSuccess: (result) => {
      setSyncTarget(null)
      toast.success(t('catalog.syncQueued', { id: result.job_id }))
      void qc.invalidateQueries({ queryKey: ['river-jobs'] })
      void qc.invalidateQueries({ queryKey: ['orgsync-runs'] })
    },
    onError: (error) => toast.error(error.message),
  })

  const approveMut = useMutation({
    mutationFn: (runId: string) =>
      apiPost<SyncRun>(`/api/v1/orgsync/runs/${runId}/approve`),
    onSuccess: () => {
      setApproveTarget(null)
      toast.success(t('common.confirm'))
      qc.invalidateQueries({ queryKey: ['orgsync-runs'] })
      qc.invalidateQueries({ queryKey: ['orgsync-configs'] })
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
            {t('orgsync.title')}
          </h1>
          <p className='text-sm text-muted-foreground'>
            {t('orgsync.subtitle')}
          </p>
        </div>

        <Card>
          <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
            <CardTitle className='flex items-center gap-2 text-base'>
              <RefreshCw className='h-4 w-4' /> {t('orgsync.configsTitle')}
            </CardTitle>
            {canManage && can('api:orgsync.config.create') && (
              <Button size='sm' onClick={() => setEditor({})}>
                <Plus />
                {t('orgsync.addConfig')}
              </Button>
            )}
          </CardHeader>
          <CardContent className='space-y-3'>
            <QueryState
              isLoading={configsLoading}
              error={configsError}
              isEmpty={configs.length === 0}
              emptyText={t('orgsync.emptyConfigs')}
              onRetry={() => refetchConfigs()}
            >
              {configs.map((cfg) => (
                <div
                  key={cfg.id}
                  className='flex flex-wrap items-center justify-between gap-2 rounded border p-3 text-sm'
                >
                  <div>
                    <div className='flex items-center gap-2 font-medium'>
                      {cfg.name}
                      <Badge variant='secondary'>{cfg.default_role}</Badge>
                      <Badge variant='outline'>
                        {cfg.http_config?.auth_type || 'none'}
                      </Badge>
                      <Badge variant='outline'>
                        {Math.round(cfg.safety_threshold * 100)}%
                      </Badge>
                    </div>
                    <div className='font-mono text-xs text-muted-foreground'>
                      {cfg.http_config?.endpoint}
                    </div>
                  </div>
                  <div className='flex flex-wrap items-center gap-1.5'>
                    {canRun &&
                      can('api:orgsync.run.preview') &&
                      cfg.source_type === 'http' && (
                        <Button
                          size='sm'
                          variant='outline'
                          disabled={previewMut.isPending}
                          onClick={() => previewMut.mutate(cfg)}
                        >
                          <Eye />
                          {t('catalog.samplePreview')}
                        </Button>
                      )}
                    {canRun &&
                      can('api:orgsync.run.enqueue') &&
                      cfg.source_type === 'http' && (
                        <Button
                          size='sm'
                          disabled={!cfg.enabled || runMut.isPending}
                          onClick={() => setSyncTarget(cfg)}
                        >
                          <Play />
                          {t('catalog.runSync')}
                        </Button>
                      )}
                    {canManage &&
                      (can('api:orgsync.config.update') ||
                        can('api:orgsync.config.delete')) && (
                        <DropdownMenu modal={false}>
                          <DropdownMenuTrigger asChild>
                            <Button
                              size='icon'
                              variant='ghost'
                              aria-label={t('catalog.moreActions')}
                            >
                              <Ellipsis />
                            </Button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align='end'>
                            {can('api:orgsync.config.update') && (
                              <DropdownMenuItem
                                onSelect={() => setEditor({ config: cfg })}
                              >
                                <Pencil />
                                {t('common.edit')}
                              </DropdownMenuItem>
                            )}
                            {can('api:orgsync.config.delete') && (
                              <DropdownMenuItem
                                variant='destructive'
                                onSelect={() => setDeleteTarget(cfg)}
                              >
                                <Trash2 />
                                {t('common.delete')}
                              </DropdownMenuItem>
                            )}
                          </DropdownMenuContent>
                        </DropdownMenu>
                      )}
                  </div>
                </div>
              ))}
            </QueryState>
          </CardContent>
        </Card>

        {editor && (
          <SyncConfigEditor
            config={editor.config}
            onClose={() => setEditor(null)}
            onSaved={() => {
              toast.success(
                t(editor.config ? 'common.saved' : 'common.created')
              )
              setEditor(null)
              qc.invalidateQueries({ queryKey: ['orgsync-configs'] })
            }}
          />
        )}

        {sample && (
          <Card className='border-primary/30'>
            <CardHeader>
              <div className='flex items-center justify-between gap-2'>
                <CardTitle>
                  {t('catalog.sampleTitle', { name: sample.name })}
                </CardTitle>
                <Button
                  variant='ghost'
                  size='sm'
                  onClick={() => setSample(null)}
                >
                  {t('common.close')}
                </Button>
              </div>
              <CardDescription>
                {t('catalog.sampleHint', { count: sample.result.limit })}
                {sample.result.memberships_skipped &&
                  ` ${t('catalog.sampleMemberships')}`}
              </CardDescription>
            </CardHeader>
            <CardContent className='grid gap-3 md:grid-cols-2'>
              {[
                { key: 'nav.orgs', items: sample.result.organizations },
                { key: 'catalog.samplePeople', items: sample.result.users },
              ].map(({ key, items }) => (
                <div key={key} className='space-y-2 rounded-md border p-3'>
                  <h3 className='text-sm font-medium'>
                    {t(key)} <Badge variant='secondary'>{items.length}</Badge>
                  </h3>
                  <div className='max-h-52 space-y-1 overflow-y-auto text-sm text-muted-foreground'>
                    {items.length
                      ? items.map((item, index) => (
                          <div key={`${item.code}-${index}`}>
                            {item.name} {item.code && `(${item.code})`}
                          </div>
                        ))
                      : t('common.noData')}
                  </div>
                </div>
              ))}
            </CardContent>
          </Card>
        )}

        {canReadRuns && (
          <Card>
            <CardHeader>
              <CardTitle className='text-base'>
                {t('orgsync.runsTitle')}
              </CardTitle>
            </CardHeader>
            <CardContent className='space-y-2 text-sm'>
              <QueryState
                isLoading={runsLoading}
                error={runsError}
                isEmpty={runs.length === 0}
                emptyText={t('orgsync.emptyRuns')}
                onRetry={() => refetchRuns()}
              >
                {runs.map((r) => (
                  <div
                    key={r.id}
                    className='flex items-center justify-between rounded border p-3'
                  >
                    <div>
                      <div className='flex items-center gap-2 font-medium'>
                        <Badge
                          variant={
                            r.status === 'completed'
                              ? 'default'
                              : r.status === 'pending_approval'
                                ? 'secondary'
                                : 'destructive'
                          }
                        >
                          {t(`common.statusValues.${r.status}`)}
                        </Badge>
                        {r.dry_run && (
                          <Badge variant='outline'>{t('catalog.dryRun')}</Badge>
                        )}
                        <span className='font-mono text-xs text-muted-foreground'>
                          {new Date(r.started_at).toLocaleString(locale)}
                        </span>
                      </div>
                      <div className='mt-1 text-xs text-muted-foreground'>
                        {configs.find((config) => config.id === r.config_id)
                          ?.name ?? t('catalog.deletedConfig')}{' '}
                        · {t('catalog.samplePeople')}: +
                        {r.diff_report?.users?.create ?? 0} / ~
                        {r.diff_report?.users?.update ?? 0} / -
                        {r.diff_report?.users?.disable ?? 0}
                        {r.error_msg ? ` · ${r.error_msg}` : ''}
                      </div>
                    </div>
                    {r.status === 'pending_approval' &&
                      canRun &&
                      can('api:orgsync.run.approve') && (
                        <Button size='sm' onClick={() => setApproveTarget(r)}>
                          <Check className='mr-1 h-3.5 w-3.5' />{' '}
                          {t('orgsync.approveBtn')}
                        </Button>
                      )}
                  </div>
                ))}
              </QueryState>
            </CardContent>
          </Card>
        )}

        <ConfirmDialog
          open={!!syncTarget}
          onOpenChange={(open) => !open && setSyncTarget(null)}
          title={t('orgsync.confirmSyncTitle')}
          desc={t('catalog.confirmQueuedSync', {
            name: syncTarget?.name || '',
          })}
          confirmText={t('catalog.runSync')}
          destructive
          isLoading={runMut.isPending}
          handleConfirm={() => {
            if (syncTarget) runMut.mutate(syncTarget)
          }}
        />

        <ConfirmDialog
          open={!!deleteTarget}
          onOpenChange={(open) => !open && setDeleteTarget(null)}
          title={t('orgsync.deleteConfigTitle')}
          desc={t('common.dangerConfirmDesc', {
            name: deleteTarget?.name || '',
          })}
          confirmText={t('common.delete')}
          destructive
          isLoading={deleteMut.isPending}
          handleConfirm={() =>
            deleteTarget && deleteMut.mutate(deleteTarget.id)
          }
        />

        <ConfirmDialog
          open={!!approveTarget}
          onOpenChange={(open) => !open && setApproveTarget(null)}
          title={t('orgsync.confirmApproveTitle')}
          desc={t('orgsync.confirmApproveDesc', {
            users: approveTarget?.diff_report?.users?.disable ?? 0,
            orgs: approveTarget?.diff_report?.orgs?.disable ?? 0,
          })}
          confirmText={t('orgsync.approveBtn')}
          destructive
          isLoading={approveMut.isPending}
          handleConfirm={() => {
            if (approveTarget) approveMut.mutate(approveTarget.id)
          }}
        />
      </Main>
    </>
  )
}
