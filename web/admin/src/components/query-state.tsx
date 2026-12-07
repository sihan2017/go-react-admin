import { type ReactNode } from 'react'
import { useI18n } from '@/i18n'
import { AlertCircle, RefreshCw } from 'lucide-react'
import { ApiError } from '@/lib/api-client'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

interface QueryStateProps {
  isLoading?: boolean
  isEmpty?: boolean
  error?: unknown
  onRetry?: () => void
  emptyText?: string
  children?: ReactNode
}

export function QueryState({
  isLoading,
  isEmpty,
  error,
  onRetry,
  emptyText,
  children,
}: QueryStateProps) {
  const { t } = useI18n()

  if (isLoading) {
    return (
      <div
        className='space-y-3 py-2'
        role='status'
        aria-label={t('common.loading')}
      >
        <Skeleton className='h-4 w-2/5' />
        <Skeleton className='h-20 w-full' />
        <Skeleton className='h-20 w-full' />
      </div>
    )
  }

  if (error) {
    const message =
      error instanceof Error ? error.message : t('common.loadFailed')
    const requestId = error instanceof ApiError ? error.requestId : undefined
    return (
      <Alert variant='destructive' className='my-3'>
        <AlertCircle />
        <AlertTitle>{t('common.loadFailed')}</AlertTitle>
        <AlertDescription>
          <p>{message}</p>
          {requestId && (
            <p className='font-mono text-xs'>
              {t('common.requestId')}: {requestId}
            </p>
          )}
          {onRetry && (
            <Button type='button' size='sm' variant='outline' onClick={onRetry}>
              <RefreshCw /> {t('common.retry')}
            </Button>
          )}
        </AlertDescription>
      </Alert>
    )
  }

  if (isEmpty) {
    return (
      <div className='rounded-lg border border-dashed py-8 text-center text-sm text-muted-foreground'>
        {emptyText || t('common.noResults')}
      </div>
    )
  }

  return children
}
