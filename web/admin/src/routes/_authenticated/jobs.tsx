import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { Ban, Eye, Play, PlayCircle, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { apiGet, apiPost } from '@/lib/api-client'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { QueryState } from '@/components/query-state'
import { StatusBadge } from '@/components/status-badge'
import { TopBarActions } from '@/components/top-bar-actions'
import { JobDetailDialog } from '@/features/jobs/job-detail-dialog'

export const Route = createFileRoute('/_authenticated/jobs')({
  component: JobsPage,
})

interface Task {
  task_name: string
  config_id: string
  name: string
  enabled: boolean
  runnable: boolean
}
interface Job {
  id: number
  kind: string
  state: string
  task_name: string
  name?: string
  config_id?: string
  attempt: number
  max_attempts: number
  created_at: string
}
interface JobsResponse {
  tasks: Task[]
  recent_jobs: Job[]
  total: number
  page_size: number
}

type JobAction =
  | { kind: 'trigger'; task: Task }
  | { kind: 'retry' | 'cancel'; jobID: number }
const canCancelStates = new Set([
  'available',
  'scheduled',
  'pending',
  'retryable',
  'running',
])
const jobStates = [
  'available',
  'scheduled',
  'pending',
  'running',
  'retryable',
  'completed',
  'cancelled',
  'discarded',
]

function JobsPage() {
  const { t, locale } = useI18n()
  const qc = useQueryClient()
  const { hasPermission: can } = useAuthStore((state) => state.auth)
  const [detailJobId, setDetailJobId] = useState<number | null>(null)
  const [target, setTarget] = useState<JobAction | null>(null)
  const [page, setPage] = useState(1)
  const [status, setStatus] = useState('all')
  const [config, setConfig] = useState('all')
  const canManage = can('ui:jobs:manage')
  const canRetry = canManage && can('api:platform.jobs.retry')
  const canCancel = canManage && can('api:platform.jobs.cancel')
  const canTrigger = canManage && can('api:platform.jobs.trigger')
  const jobs = useQuery({
    queryKey: ['river-jobs', page, status, config],
    queryFn: () =>
      apiGet<JobsResponse>('/api/v1/jobs', {
        page,
        status: status === 'all' ? undefined : status,
        config_id: config === 'all' ? undefined : config,
      }),
    refetchInterval: 15_000,
  })
  const action = useMutation({
    mutationFn: (selection: JobAction) =>
      selection.kind === 'trigger'
        ? apiPost<{ job_id: number }>('/api/v1/jobs/trigger', {
            task_name: selection.task.task_name,
            config_id: selection.task.config_id,
          })
        : apiPost<{ job_id: number }>(
            `/api/v1/jobs/${selection.jobID}/${selection.kind}`
          ),
    onSuccess: (result, selection) => {
      toast.success(
        selection.kind === 'trigger'
          ? t('catalog.syncQueued', { id: result.job_id })
          : t(selection.kind === 'retry' ? 'jobs.retried' : 'jobs.cancelled')
      )
      setTarget(null)
      void qc.invalidateQueries({ queryKey: ['river-jobs'] })
      void qc.invalidateQueries({ queryKey: ['river-job', result.job_id] })
    },
    onError: (error) => toast.error(error.message),
  })
  const total = jobs.data?.total ?? 0
  const pageCount = Math.max(1, Math.ceil(total / (jobs.data?.page_size ?? 20)))
  const taskName = (task: { name?: string; task_name: string }) =>
    task.name ||
    (task.task_name === 'orgsync.run'
      ? t('nav.orgsync')
      : task.task_name || t('catalog.backgroundJob'))
  const tasks = jobs.data?.tasks ?? []
  const executions = jobs.data?.recent_jobs ?? []

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>
      <Main className='space-y-3'>
        <div className='flex items-start justify-between gap-2'>
          <h1 className='text-2xl font-bold tracking-tight'>
            {t('jobs.title')}
          </h1>
          <Button
            variant='outline'
            size='sm'
            disabled={jobs.isFetching}
            onClick={() => void jobs.refetch()}
          >
            <RefreshCw />
            {t('common.refresh')}
          </Button>
        </div>
        <Card>
          <CardHeader>
            <CardTitle className='text-base'>
              {t('catalog.jobDefinitions')}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <QueryState
              isLoading={jobs.isLoading}
              error={jobs.error}
              isEmpty={!tasks.length}
              onRetry={() => void jobs.refetch()}
            >
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('catalog.jobName')}</TableHead>
                    <TableHead>{t('catalog.jobCategory')}</TableHead>
                    <TableHead>{t('common.status')}</TableHead>
                    <TableHead className='text-end'>
                      {t('common.actions')}
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {tasks.map((task) => (
                    <TableRow key={task.config_id}>
                      <TableCell className='font-medium'>{task.name}</TableCell>
                      <TableCell>{t('nav.orgsync')}</TableCell>
                      <TableCell>
                        <StatusBadge
                          status={task.enabled ? 'enabled' : 'disabled'}
                        />
                      </TableCell>
                      <TableCell className='text-end'>
                        {canTrigger && (
                          <Button
                            size='sm'
                            variant='outline'
                            disabled={!task.runnable}
                            onClick={() => setTarget({ kind: 'trigger', task })}
                          >
                            <Play />
                            {t('jobs.triggerTask')}
                          </Button>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </QueryState>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className='flex flex-wrap items-start justify-between gap-3 sm:flex-row'>
            <CardTitle className='text-base'>
              {t('jobs.historyTitle')}
            </CardTitle>
            <div className='flex flex-wrap gap-2'>
              <Select
                value={config}
                onValueChange={(value) => {
                  setConfig(value)
                  setPage(1)
                }}
              >
                <SelectTrigger
                  aria-label={t('catalog.jobName')}
                  className='min-w-32'
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='all'>{t('catalog.allJobs')}</SelectItem>
                  {tasks.map((task) => (
                    <SelectItem key={task.config_id} value={task.config_id}>
                      {task.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Select
                value={status}
                onValueChange={(value) => {
                  setStatus(value)
                  setPage(1)
                }}
              >
                <SelectTrigger
                  aria-label={t('common.status')}
                  className='min-w-28'
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='all'>
                    {t('catalog.allStatuses')}
                  </SelectItem>
                  {jobStates.map((state) => (
                    <SelectItem key={state} value={state}>
                      {t(`common.statusValues.${state}`)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </CardHeader>
          <CardContent className='space-y-3'>
            <QueryState
              isLoading={jobs.isLoading}
              error={jobs.error}
              isEmpty={!executions.length}
              emptyText={t('jobs.emptyHistory')}
              onRetry={() => void jobs.refetch()}
            >
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('catalog.jobName')}</TableHead>
                    <TableHead>{t('common.status')}</TableHead>
                    <TableHead>{t('jobs.attempts')}</TableHead>
                    <TableHead>{t('jobs.createdAt')}</TableHead>
                    <TableHead className='text-end'>
                      {t('common.actions')}
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {executions.map((job) => (
                    <TableRow key={job.id}>
                      <TableCell className='font-medium'>
                        {taskName(job)}{' '}
                        <span className='ms-1 text-xs font-normal text-muted-foreground'>
                          #{job.id}
                        </span>
                      </TableCell>
                      <TableCell>
                        <StatusBadge status={job.state} />
                      </TableCell>
                      <TableCell className='tabular-nums'>
                        {job.attempt}/{job.max_attempts}
                      </TableCell>
                      <TableCell className='text-muted-foreground'>
                        {new Date(job.created_at).toLocaleString(locale)}
                      </TableCell>
                      <TableCell className='text-end'>
                        {can('api:platform.jobs.detail') && (
                          <Button
                            size='icon'
                            variant='ghost'
                            aria-label={t('jobs.viewDetail')}
                            onClick={() => setDetailJobId(job.id)}
                          >
                            <Eye />
                          </Button>
                        )}
                        {canRetry &&
                          job.task_name === 'orgsync.run' &&
                          job.state !== 'running' && (
                            <Button
                              size='icon'
                              variant='ghost'
                              aria-label={t('jobs.retry')}
                              onClick={() =>
                                setTarget({ kind: 'retry', jobID: job.id })
                              }
                            >
                              <PlayCircle />
                            </Button>
                          )}
                        {canCancel &&
                          job.task_name === 'orgsync.run' &&
                          canCancelStates.has(job.state) && (
                            <Button
                              size='icon'
                              variant='ghost'
                              aria-label={t('jobs.cancel')}
                              onClick={() =>
                                setTarget({ kind: 'cancel', jobID: job.id })
                              }
                            >
                              <Ban />
                            </Button>
                          )}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </QueryState>
            {(pageCount > 1 || page > 1) && (
              <div className='flex items-center justify-end gap-2 text-sm text-muted-foreground'>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={page <= 1}
                  onClick={() => setPage(page - 1)}
                >
                  {t('common.prevPage')}
                </Button>
                {page} / {pageCount}
                <Button
                  size='sm'
                  variant='outline'
                  disabled={page >= pageCount}
                  onClick={() => setPage(page + 1)}
                >
                  {t('common.nextPage')}
                </Button>
              </div>
            )}
          </CardContent>
        </Card>
        {target && (
          <ConfirmDialog
            open
            onOpenChange={(open) => !open && setTarget(null)}
            title={t(
              target.kind === 'trigger'
                ? 'jobs.confirmTriggerTitle'
                : target.kind === 'retry'
                  ? 'jobs.confirmRetryTitle'
                  : 'jobs.confirmCancelTitle'
            )}
            desc={
              target.kind === 'trigger'
                ? t('jobs.confirmTriggerDesc', { task: target.task.name })
                : t(
                    target.kind === 'retry'
                      ? 'jobs.confirmRetryDesc'
                      : 'jobs.confirmCancelDesc',
                    { id: target.jobID }
                  )
            }
            confirmText={t(
              target.kind === 'trigger'
                ? 'jobs.triggerTask'
                : target.kind === 'retry'
                  ? 'jobs.retry'
                  : 'jobs.cancel'
            )}
            destructive={target.kind === 'cancel'}
            isLoading={action.isPending}
            handleConfirm={() => action.mutate(target)}
          />
        )}
        <JobDetailDialog
          jobId={detailJobId}
          onOpenChange={(open) => !open && setDetailJobId(null)}
          canRetry={canRetry}
          canCancel={canCancel}
          onRetry={(jobID) => setTarget({ kind: 'retry', jobID })}
          onCancel={(jobID) => setTarget({ kind: 'cancel', jobID })}
        />
      </Main>
    </>
  )
}
