import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { toast } from 'sonner'
import { useAuthStore, type AuthUser } from '@/stores/auth-store'
import { apiPut } from '@/lib/api-client'
import { useLayout } from '@/context/layout-provider'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'

export function DisplayForm() {
  const { t } = useI18n()
  const { variant, setVariant, collapsible, setCollapsible } = useLayout()
  const { user, setUser } = useAuthStore((s) => s.auth)
  const prefs =
    (user?.ext?.preferences as Record<string, boolean> | undefined) || {}

  const [overrides, setOverrides] = useState<{
    compactTables?: boolean
    showContextTags?: boolean
  }>({})
  const compactTables = overrides.compactTables ?? prefs.compactTables ?? true
  const showContextTags =
    overrides.showContextTags ?? prefs.showContextTags ?? true
  const isDirty = Object.keys(overrides).length > 0

  const saveMut = useMutation({
    mutationFn: () =>
      apiPut<AuthUser>('/api/v1/me/profile', {
        ext: {
          preferences: {
            ...prefs,
            compactTables,
            showContextTags,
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

  return (
    <div className='space-y-4'>
      <div className='grid gap-3 sm:grid-cols-2'>
        <div className='space-y-1.5'>
          <Label>{t('settings.sidebarVariantLabel')}</Label>
          <Select
            value={variant}
            onValueChange={(v) =>
              setVariant(v as 'inset' | 'sidebar' | 'floating')
            }
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='inset'>
                {t('settings.sidebarInset')}
              </SelectItem>
              <SelectItem value='sidebar'>
                {t('settings.sidebarClassic')}
              </SelectItem>
              <SelectItem value='floating'>
                {t('settings.sidebarFloating')}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div className='space-y-1.5'>
          <Label>{t('settings.collapsibleLabel')}</Label>
          <Select
            value={collapsible}
            onValueChange={(v) =>
              setCollapsible(v as 'icon' | 'offcanvas' | 'none')
            }
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='icon'>
                {t('settings.collapsibleIcon')}
              </SelectItem>
              <SelectItem value='offcanvas'>
                {t('settings.collapsibleOffcanvas')}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>

      <div className='divide-y rounded-lg border'>
        <div className='flex items-center justify-between gap-4 px-4 py-3'>
          <span className='text-sm'>{t('settings.displayCompactMode')}</span>
          <Switch
            checked={compactTables}
            onCheckedChange={(v) =>
              setOverrides((prev) => ({ ...prev, compactTables: v }))
            }
          />
        </div>
        <div className='flex items-center justify-between gap-4 px-4 py-3'>
          <span className='text-sm'>
            {t('settings.displayShowBreadcrumbs')}
          </span>
          <Switch
            checked={showContextTags}
            onCheckedChange={(v) =>
              setOverrides((prev) => ({ ...prev, showContextTags: v }))
            }
          />
        </div>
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
