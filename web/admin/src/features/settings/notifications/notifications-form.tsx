import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { toast } from 'sonner'
import { useAuthStore, type AuthUser } from '@/stores/auth-store'
import { apiPut } from '@/lib/api-client'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'

type PrefKey = 'auditAlert' | 'jobApproval' | 'jobFailed' | 'weeklyDigest'

export function NotificationsForm() {
  const { t } = useI18n()
  const { user, setUser } = useAuthStore((s) => s.auth)
  const prefs =
    (user?.ext?.preferences as Record<string, boolean> | undefined) || {}
  const [overrides, setOverrides] = useState<Partial<Record<PrefKey, boolean>>>(
    {}
  )

  const valueOf = (key: PrefKey, fallback: boolean) =>
    overrides[key] ?? prefs[key] ?? fallback
  const auditAlert = valueOf('auditAlert', true)
  const jobApproval = valueOf('jobApproval', true)
  const jobFailed = valueOf('jobFailed', true)
  const weeklyDigest = valueOf('weeklyDigest', false)
  const isDirty = Object.keys(overrides).length > 0

  const saveMut = useMutation({
    mutationFn: () =>
      apiPut<AuthUser>('/api/v1/me/profile', {
        ext: {
          preferences: {
            ...prefs,
            auditAlert,
            jobApproval,
            jobFailed,
            weeklyDigest,
          },
        },
      }),
    onSuccess: (updated) => {
      setUser(updated)
      setOverrides({})
      toast.success(t('settings.prefsSaved'))
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const rows: Array<{ key: PrefKey; label: string; val: boolean }> = [
    {
      key: 'auditAlert',
      label: t('settings.notifyAuditAlert'),
      val: auditAlert,
    },
    {
      key: 'jobApproval',
      label: t('settings.notifyJobApproval'),
      val: jobApproval,
    },
    { key: 'jobFailed', label: t('settings.notifyJobFailed'), val: jobFailed },
    {
      key: 'weeklyDigest',
      label: t('settings.notifyWeeklyDigest'),
      val: weeklyDigest,
    },
  ]

  return (
    <div className='space-y-3'>
      <div className='divide-y rounded-lg border'>
        {rows.map((r) => (
          <div
            key={r.key}
            className='flex items-center justify-between gap-4 px-4 py-3'
          >
            <span className='text-sm'>{r.label}</span>
            <Switch
              checked={r.val}
              onCheckedChange={(v) =>
                setOverrides((prev) => ({ ...prev, [r.key]: v }))
              }
            />
          </div>
        ))}
      </div>
      <div className='flex justify-end gap-2'>
        {isDirty && (
          <Button
            variant='outline'
            onClick={() => setOverrides({})}
            disabled={saveMut.isPending}
          >
            {t('common.reset')}
          </Button>
        )}
        <Button
          onClick={() => saveMut.mutate()}
          disabled={saveMut.isPending || !isDirty}
        >
          {saveMut.isPending ? t('common.saving') : t('settings.savePrefs')}
        </Button>
      </div>
    </div>
  )
}
