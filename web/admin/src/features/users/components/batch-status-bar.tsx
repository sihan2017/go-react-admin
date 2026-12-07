import { useI18n } from '@/i18n'
import { UserCheck, UserX, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Can } from '@/components/can'

interface BatchStatusBarProps {
  count: number
  isPending: boolean
  onEnable: () => void
  onDisable: () => void
  onClear: () => void
}

export function BatchStatusBar({
  count,
  isPending,
  onEnable,
  onDisable,
  onClear,
}: BatchStatusBarProps) {
  const { t } = useI18n()
  if (count === 0) return null

  return (
    <div className='flex flex-wrap items-center justify-between gap-2 rounded border border-primary/30 bg-primary/5 px-3 py-2 text-xs'>
      <span className='font-medium'>{t('users.batchSelected', { count })}</span>
      <Can perm='org:user:write'>
        <div className='flex items-center gap-1.5'>
          <Button
            size='sm'
            variant='outline'
            className='h-7'
            disabled={isPending}
            onClick={onEnable}
          >
            <UserCheck className='mr-1 h-3.5 w-3.5' />
            {t('users.batchEnable')}
          </Button>
          <Button
            size='sm'
            variant='outline'
            className='h-7'
            disabled={isPending}
            onClick={onDisable}
          >
            <UserX className='mr-1 h-3.5 w-3.5 text-destructive' />
            {t('users.batchDisable')}
          </Button>
          <Button
            size='sm'
            variant='ghost'
            className='h-7'
            aria-label={t('users.batchClear')}
            onClick={onClear}
          >
            <X className='h-3.5 w-3.5' />
          </Button>
        </div>
      </Can>
    </div>
  )
}
