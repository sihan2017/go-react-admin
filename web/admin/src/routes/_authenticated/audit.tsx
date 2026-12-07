import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { Copy, Search, X } from 'lucide-react'
import { toast } from 'sonner'
import { apiGet } from '@/lib/api-client'
import {
  dayEndExclusiveIso,
  dayStartIso,
  formatDateTime,
} from '@/lib/format-date'
import { useDebouncedValue } from '@/hooks/use-debounced-value'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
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
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { DatePicker } from '@/components/date-picker'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { TopBarActions } from '@/components/top-bar-actions'

export const Route = createFileRoute('/_authenticated/audit')({
  component: AuditPage,
})

interface AuditItem {
  id: string
  principal_kind: string
  principal_id: string
  actor_id?: string
  action: string
  path: string
  method: string
  status_code: number
  ip: string
  request_id: string
  detail?: Record<string, unknown>
  created_at: string
}

function AuditPage() {
  const { t } = useI18n()
  const [page, setPage] = useState(1)
  const [keyword, setKeyword] = useState('')
  const [method, setMethod] = useState('')
  const [statusGroup, setStatusGroup] = useState('')
  const [startDate, setStartDate] = useState<Date | undefined>()
  const [endDate, setEndDate] = useState<Date | undefined>()
  const [detailItem, setDetailItem] = useState<AuditItem | null>(null)

  const debouncedKeyword = useDebouncedValue(keyword.trim(), 350)

  const startTime = startDate ? dayStartIso(startDate) : ''
  const endTime = endDate ? dayEndExclusiveIso(endDate) : ''
  const hasRange = Boolean(startDate || endDate)

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: [
      'audit-logs',
      page,
      debouncedKeyword,
      method,
      statusGroup,
      startTime,
      endTime,
    ],
    queryFn: () =>
      apiGet<{ items: AuditItem[]; total: number }>('/api/v1/audit-logs', {
        page,
        page_size: 20,
        ...(debouncedKeyword ? { keyword: debouncedKeyword } : {}),
        ...(method ? { method } : {}),
        ...(statusGroup ? { status_group: statusGroup } : {}),
        ...(startTime ? { start_time: startTime } : {}),
        ...(endTime ? { end_time: endTime } : {}),
      }),
    placeholderData: (prev) => prev,
  })

  const total = data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / 20))

  return (
    <>
      <Header fixed>
        <TopBarActions />
      </Header>

      <Main className='space-y-3'>
        <div>
          <h1 className='text-2xl font-bold tracking-tight'>
            {t('audit.title')}
          </h1>
          <p className='text-sm text-muted-foreground'>{t('audit.subtitle')}</p>
        </div>

        <Card>
          <CardHeader className='flex flex-row flex-wrap items-center gap-2 space-y-0'>
            <div className='relative min-w-[220px] flex-1'>
              <Search className='absolute top-2.5 left-2.5 h-4 w-4 text-muted-foreground' />
              <Input
                placeholder={t('common.search')}
                className='pl-8'
                value={keyword}
                onChange={(e) => {
                  setKeyword(e.target.value)
                  setPage(1)
                }}
              />
            </div>
            <Select
              value={method || '__all__'}
              onValueChange={(v) => {
                setMethod(v === '__all__' ? '' : v)
                setPage(1)
              }}
            >
              <SelectTrigger className='w-32'>
                <SelectValue placeholder={t('audit.methodFilter')} />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='__all__'>
                  {t('audit.methodFilter')}: {t('common.all')}
                </SelectItem>
                <SelectItem value='POST'>POST</SelectItem>
                <SelectItem value='PUT'>PUT</SelectItem>
                <SelectItem value='DELETE'>DELETE</SelectItem>
              </SelectContent>
            </Select>
            <Select
              value={statusGroup || '__all__'}
              onValueChange={(v) => {
                setStatusGroup(v === '__all__' ? '' : v)
                setPage(1)
              }}
            >
              <SelectTrigger className='w-32'>
                <SelectValue placeholder={t('audit.statusFilter')} />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='__all__'>
                  {t('audit.statusFilter')}: {t('common.all')}
                </SelectItem>
                <SelectItem value='2xx'>2xx</SelectItem>
                <SelectItem value='4xx'>4xx</SelectItem>
                <SelectItem value='5xx'>5xx</SelectItem>
              </SelectContent>
            </Select>
            <div className='flex items-center gap-1.5'>
              <DatePicker
                selected={startDate}
                onSelect={(date) => {
                  setStartDate(date)
                  if (date && endDate && date > endDate) setEndDate(date)
                  setPage(1)
                }}
                placeholder={t('audit.startDate')}
                className='w-[140px]'
              />
              <span className='text-xs text-muted-foreground'>~</span>
              <DatePicker
                selected={endDate}
                onSelect={(date) => {
                  setEndDate(date)
                  if (date && startDate && date < startDate) setStartDate(date)
                  setPage(1)
                }}
                placeholder={t('audit.endDate')}
                className='w-[140px]'
              />
            </div>
            {hasRange && (
              <Button
                variant='ghost'
                size='sm'
                aria-label={t('audit.clearRange')}
                title={t('audit.clearRange')}
                onClick={() => {
                  setStartDate(undefined)
                  setEndDate(undefined)
                  setPage(1)
                }}
              >
                <X className='h-4 w-4' />
              </Button>
            )}
          </CardHeader>
          <CardContent className='space-y-3'>
            <div className='overflow-x-auto'>
              <table className='w-full text-xs'>
                <thead>
                  <tr className='border-b text-left text-muted-foreground'>
                    <th className='py-2 pr-3'>Time</th>
                    <th className='py-2 pr-3'>Action</th>
                    <th className='py-2 pr-3'>Principal</th>
                    <th className='py-2 pr-3'>Actor</th>
                    <th className='py-2 pr-3'>IP</th>
                    <th className='py-2'>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {isLoading ? (
                    <tr>
                      <td
                        colSpan={6}
                        className='py-10 text-center text-muted-foreground'
                      >
                        {t('common.loading')}
                      </td>
                    </tr>
                  ) : error ? (
                    <tr>
                      <td colSpan={6} className='py-10 text-center'>
                        <p className='text-destructive'>
                          {error instanceof Error
                            ? error.message
                            : t('common.loadFailed')}
                        </p>
                        <Button
                          size='sm'
                          variant='outline'
                          className='mt-2'
                          onClick={() => refetch()}
                        >
                          {t('common.retry')}
                        </Button>
                      </td>
                    </tr>
                  ) : (data?.items || []).length === 0 ? (
                    <tr>
                      <td
                        colSpan={6}
                        className='py-10 text-center text-muted-foreground'
                      >
                        {t('audit.empty')}
                      </td>
                    </tr>
                  ) : (
                    (data?.items || []).map((it) => (
                      <tr
                        key={it.id}
                        className='cursor-pointer border-b last:border-0 hover:bg-muted/40'
                        onClick={() => setDetailItem(it)}
                      >
                        <td className='py-2 pr-3 font-mono text-muted-foreground'>
                          {formatDateTime(it.created_at)}
                        </td>
                        <td className='py-2 pr-3 font-mono font-medium'>
                          {it.action || it.path}
                        </td>
                        <td className='py-2 pr-3 font-mono'>
                          {it.principal_kind}:{it.principal_id || '-'}
                        </td>
                        <td className='py-2 pr-3 font-mono'>
                          {it.actor_id || '-'}
                        </td>
                        <td className='py-2 pr-3 font-mono'>{it.ip || '-'}</td>
                        <td className='py-2'>
                          <Badge
                            variant={
                              it.status_code < 400 ? 'secondary' : 'destructive'
                            }
                          >
                            {it.status_code}
                          </Badge>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
            <div className='flex items-center justify-between text-xs'>
              <span className='text-muted-foreground'>
                {t('common.pageInfo', { page, totalPages, total })}
              </span>
              <div className='flex gap-2'>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={page <= 1}
                  onClick={() => setPage(page - 1)}
                >
                  {t('common.prevPage')}
                </Button>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={page >= totalPages}
                  onClick={() => setPage(page + 1)}
                >
                  {t('common.nextPage')}
                </Button>
              </div>
            </div>
          </CardContent>
        </Card>

        <Sheet
          open={!!detailItem}
          onOpenChange={(o) => !o && setDetailItem(null)}
        >
          <SheetContent className='sm:max-w-md'>
            <SheetHeader>
              <SheetTitle>{t('audit.detailTitle')}</SheetTitle>
            </SheetHeader>
            {detailItem && (
              <div className='mt-4 space-y-3'>
                <div className='flex items-center justify-between rounded-md border px-3 py-2 text-xs'>
                  <span className='font-mono text-muted-foreground'>
                    {t('common.requestId')}: {detailItem.request_id}
                  </span>
                  <Button
                    size='sm'
                    variant='ghost'
                    className='h-6 px-1.5'
                    aria-label={t('common.copy')}
                    onClick={async () => {
                      try {
                        await navigator.clipboard.writeText(
                          detailItem.request_id
                        )
                        toast.success(t('common.copied'))
                      } catch {
                        toast.error(t('common.copyFailed'))
                      }
                    }}
                  >
                    <Copy className='h-3 w-3' />
                  </Button>
                </div>
                <pre className='overflow-auto rounded-md border bg-muted p-3 font-mono text-xs'>
                  {JSON.stringify(detailItem, null, 2)}
                </pre>
              </div>
            )}
          </SheetContent>
        </Sheet>
      </Main>
    </>
  )
}
