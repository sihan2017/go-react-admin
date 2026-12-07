import { useQuery } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { Ban, PlayCircle, RefreshCw } from 'lucide-react'
import { apiGet } from '@/lib/api-client'
import { formatDateTime, formatRelativeTime } from '@/lib/format-date'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { QueryState } from '@/components/query-state'
import { StatusBadge } from '@/components/status-badge'

interface JobAttemptError {
  at: string
  attempt: number
  error: string
  trace?: string
}

interface JobDetail {
  id: number
  kind: string
  state: string
  queue: string
  attempt: number
  max_attempts: number
  priority: number
  task_name: string
  name?: string
  args: unknown
  errors: JobAttemptError[]
  metadata?: unknown
  tags: string[]
  created_at: string
  scheduled_at: string
  attempted_at?: string | null
  finalized_at?: string | null
  attempted_by: string[]
  can_retry: boolean
  can_cancel: boolean
}

interface JobDetailDialogProps {
  jobId: number | null
  onOpenChange: (open: boolean) => void
  canRetry: boolean
  canCancel: boolean
  onRetry: (id: number) => void
  onCancel: (id: number) => void
}

export function JobDetailDialog({
  jobId,
  onOpenChange,
  canRetry,
  canCancel,
  onRetry,
  onCancel,
}: JobDetailDialogProps) {
  const { t } = useI18n()
  const open = jobId !== null
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['river-job', jobId],
    queryFn: () => apiGet<JobDetail>(`/api/v1/jobs/${jobId}`),
    enabled: open,
    refetchInterval: (query) =>
      query.state.data?.state === 'running' ? 3_000 : false,
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className='max-h-[90vh] overflow-y-auto sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle className='flex items-center gap-2'>
            {data?.name || t('jobs.detailTitle')}
            {data && (
              <span className='font-mono text-sm text-muted-foreground'>
                #{data.id}
              </span>
            )}
          </DialogTitle>
          <DialogDescription>{t('jobs.detailDesc')}</DialogDescription>
        </DialogHeader>

        <QueryState
          isLoading={isLoading}
          error={error}
          onRetry={() => refetch()}
        >
          {data && (
            <div className='space-y-3 text-xs'>
              <div className='flex flex-wrap items-center gap-2'>
                <StatusBadge status={data.state} />
                <Badge variant='secondary' className='font-mono'>
                  {data.kind}
                </Badge>
                {data.task_name && (
                  <Badge variant='outline' className='font-mono'>
                    {data.task_name}
                  </Badge>
                )}
                <span className='text-muted-foreground'>
                  {t('jobs.queue')}: {data.queue} · {t('jobs.priority')}:{' '}
                  {data.priority} · attempt {data.attempt}/{data.max_attempts}
                </span>
              </div>

              <dl className='grid gap-1 sm:grid-cols-2'>
                <Field
                  label={t('jobs.createdAt')}
                  value={fmt(data.created_at)}
                />
                <Field
                  label={t('jobs.scheduledAt')}
                  value={fmt(data.scheduled_at)}
                />
                <Field
                  label={t('jobs.attemptedAt')}
                  value={fmt(data.attempted_at)}
                />
                <Field
                  label={t('jobs.finalizedAt')}
                  value={fmtWithRelative(data.finalized_at)}
                />
                <Field
                  label={t('jobs.attemptedBy')}
                  value={data.attempted_by?.join(', ') || '-'}
                  mono
                />
                <Field
                  label={t('jobs.tags')}
                  value={(data.tags || []).join(', ') || '-'}
                />
              </dl>

              <Section title={t('jobs.args')}>
                <pre className='max-h-40 overflow-auto rounded bg-muted/50 p-2 font-mono text-[11px] leading-relaxed'>
                  {pretty(data.args)}
                </pre>
              </Section>

              <Section title={t('jobs.errorsTitle')}>
                {data.errors.length === 0 ? (
                  <p className='text-muted-foreground'>{t('jobs.noErrors')}</p>
                ) : (
                  <div className='space-y-2'>
                    {data.errors.map((e) => (
                      <div
                        key={`${e.attempt}-${e.at}`}
                        className='rounded border border-destructive/40 bg-destructive/5 p-2'
                      >
                        <div className='flex items-center justify-between text-[11px] text-muted-foreground'>
                          <span>
                            attempt #{e.attempt} · {fmt(e.at)}
                          </span>
                        </div>
                        <p className='mt-1 font-mono text-[11px] text-destructive'>
                          {e.error}
                        </p>
                        {e.trace && (
                          <details className='mt-1'>
                            <summary className='cursor-pointer text-[11px] text-muted-foreground'>
                              {t('jobs.stackTrace')}
                            </summary>
                            <pre className='mt-1 max-h-48 overflow-auto rounded bg-muted/60 p-2 font-mono text-[10px] leading-relaxed whitespace-pre-wrap'>
                              {e.trace}
                            </pre>
                          </details>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </Section>
            </div>
          )}
        </QueryState>

        <DialogFooter className='flex-wrap gap-2'>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
          {data && (
            <>
              {canRetry && (
                <Button
                  variant='outline'
                  disabled={!data.can_retry}
                  onClick={() => onRetry(data.id)}
                >
                  <PlayCircle className='mr-1 h-4 w-4' /> {t('jobs.retry')}
                </Button>
              )}
              {canCancel && (
                <Button
                  variant='outline'
                  disabled={!data.can_cancel}
                  onClick={() => onCancel(data.id)}
                >
                  <Ban className='mr-1 h-4 w-4 text-destructive' />{' '}
                  {t('jobs.cancel')}
                </Button>
              )}
            </>
          )}
          <Button variant='ghost' size='icon' onClick={() => refetch()}>
            <RefreshCw className='h-4 w-4' />
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function Field({
  label,
  value,
  mono,
}: {
  label: string
  value: string
  mono?: boolean
}) {
  return (
    <div className='flex justify-between gap-2 border-b border-dashed py-1'>
      <dt className='text-muted-foreground'>{label}</dt>
      <dd className={mono ? 'truncate font-mono' : 'truncate'}>{value}</dd>
    </div>
  )
}

function Section({
  title,
  children,
}: {
  title: string
  children: React.ReactNode
}) {
  return (
    <div className='space-y-1'>
      <h4 className='font-semibold'>{title}</h4>
      {children}
    </div>
  )
}

function fmt(value?: string | null): string {
  return formatDateTime(value)
}

/** Absolute timestamp plus a human "3 minutes ago" suffix, for terminal states. */
function fmtWithRelative(value?: string | null): string {
  if (!value) return '-'
  return `${formatDateTime(value)} · ${formatRelativeTime(value)}`
}

function pretty(value: unknown): string {
  if (value === null || value === undefined) return '-'
  try {
    return JSON.stringify(value, null, 2)
  } catch {
    return String(value)
  }
}
