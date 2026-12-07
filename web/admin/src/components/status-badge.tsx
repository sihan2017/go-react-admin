import { useI18n } from '@/i18n'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'

const statusStyles: Record<string, string> = {
  active: 'border-transparent bg-success text-success-foreground',
  enabled: 'border-transparent bg-success text-success-foreground',
  completed: 'border-transparent bg-success text-success-foreground',
  success: 'border-transparent bg-success text-success-foreground',
  pending: 'border-transparent bg-warning text-warning-foreground',
  pending_approval: 'border-transparent bg-warning text-warning-foreground',
  running: 'border-transparent bg-info text-info-foreground',
  available: 'border-transparent bg-info text-info-foreground',
  disabled: 'border-transparent bg-destructive text-white',
  failed: 'border-transparent bg-destructive text-white',
  revoked: 'border-transparent bg-destructive text-white',
  discarded: 'border-transparent bg-destructive text-white',
}

export function StatusBadge({
  status,
  className,
}: {
  status: string
  className?: string
}) {
  const { t } = useI18n()
  const normalized = status.toLowerCase()
  return (
    <Badge
      variant='outline'
      className={cn(statusStyles[normalized], className)}
    >
      {t(`common.statusValues.${normalized}`)}
    </Badge>
  )
}
