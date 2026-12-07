import { useMemo, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { toast } from 'sonner'
import { useAuthStore, type AuthUser } from '@/stores/auth-store'
import { apiGet, apiPut } from '@/lib/api-client'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'

type Gender = 'male' | 'female' | 'unknown'

interface ProfileDraft {
  display_name: string
  gender: Gender
  phone: string
  email: string
  title: string
  avatar_url: string
  bio: string
}

function toDraft(user: AuthUser | null | undefined): ProfileDraft {
  return {
    display_name: user?.display_name || '',
    gender: (user?.gender as Gender) || 'unknown',
    phone: user?.phone || '',
    email: user?.email || '',
    title: user?.title || '',
    avatar_url:
      user?.avatar_url ||
      `/api/v1/avatar/${user?.code || user?.username || 'ADMIN'}`,
    bio: typeof user?.ext?.bio === 'string' ? user.ext.bio : '',
  }
}

export function ProfileForm() {
  const { t } = useI18n()
  const { user, roles, setUser } = useAuthStore((s) => s.auth)

  const { data: meData } = useQuery({
    queryKey: ['me-profile'],
    queryFn: () => apiGet<{ user: AuthUser }>('/api/v1/me'),
  })

  const activeUser = meData?.user || user
  const serverDraft = useMemo(() => toDraft(activeUser), [activeUser])
  const [edits, setEdits] = useState<Partial<ProfileDraft>>({})
  const form = { ...serverDraft, ...edits }
  const update = <K extends keyof ProfileDraft>(
    key: K,
    value: ProfileDraft[K]
  ) => setEdits((prev) => ({ ...prev, [key]: value }))

  const saveMut = useMutation({
    mutationFn: () =>
      apiPut<AuthUser>('/api/v1/me/profile', {
        display_name: form.display_name,
        gender: form.gender,
        phone: form.phone,
        email: form.email,
        title: form.title,
        avatar_url: form.avatar_url,
        ext: { bio: form.bio },
      }),
    onSuccess: (updated) => {
      setUser(updated)
      setEdits({})
      toast.success(t('settings.profileSaved'))
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const isDirty = Object.keys(edits).length > 0

  return (
    <div className='space-y-4'>
      <Card>
        <CardContent className='flex flex-wrap items-center gap-4 pt-1'>
          <Avatar className='h-14 w-14 border'>
            <AvatarImage src={form.avatar_url} />
            <AvatarFallback>
              {(form.display_name || 'AD').slice(0, 2).toUpperCase()}
            </AvatarFallback>
          </Avatar>
          <div className='min-w-0 flex-1 space-y-1.5'>
            <div className='flex flex-wrap items-center gap-2'>
              <span className='text-sm font-semibold'>
                {activeUser?.display_name || activeUser?.username}
              </span>
              {activeUser?.code && (
                <Badge variant='outline' className='font-mono text-xs'>
                  {activeUser.code}
                </Badge>
              )}
              <Badge variant='secondary' className='text-xs'>
                {activeUser?.source || 'local'}
              </Badge>
              {roles.map((r) => (
                <Badge key={r} className='text-xs'>
                  {r}
                </Badge>
              ))}
            </div>
          </div>
        </CardContent>
      </Card>

      <div className='grid gap-3 sm:grid-cols-2'>
        <div className='space-y-1.5'>
          <Label>{t('settings.employeeCode')}</Label>
          <Input
            value={activeUser?.code || ''}
            disabled
            className='bg-muted/40 font-mono'
          />
        </div>
        <div className='space-y-1.5'>
          <Label>{t('settings.username')}</Label>
          <Input
            value={activeUser?.username || ''}
            disabled
            className='bg-muted/40 font-mono'
          />
        </div>
        <div className='space-y-1.5'>
          <Label>{t('settings.displayName')}</Label>
          <Input
            value={form.display_name}
            onChange={(e) => update('display_name', e.target.value)}
          />
        </div>
        <div className='space-y-1.5'>
          <Label>{t('settings.gender')}</Label>
          <Select
            value={form.gender}
            onValueChange={(v) => update('gender', v as Gender)}
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value='male'>{t('settings.genderMale')}</SelectItem>
              <SelectItem value='female'>
                {t('settings.genderFemale')}
              </SelectItem>
              <SelectItem value='unknown'>
                {t('settings.genderUnknown')}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className='space-y-1.5'>
          <Label>{t('settings.phone')}</Label>
          <Input
            value={form.phone}
            onChange={(e) => update('phone', e.target.value)}
          />
        </div>
        <div className='space-y-1.5'>
          <Label>{t('settings.email')}</Label>
          <Input
            type='email'
            value={form.email}
            onChange={(e) => update('email', e.target.value)}
          />
        </div>
        <div className='space-y-1.5 sm:col-span-2'>
          <Label>{t('settings.jobTitle')}</Label>
          <Input
            value={form.title}
            onChange={(e) => update('title', e.target.value)}
          />
        </div>
        <div className='space-y-1.5 sm:col-span-2'>
          <Label>{t('settings.bio')}</Label>
          <Textarea
            rows={3}
            value={form.bio}
            placeholder={t('settings.bioPlaceholder')}
            onChange={(e) => update('bio', e.target.value)}
          />
        </div>
      </div>

      <div className='flex justify-end gap-2'>
        {isDirty && (
          <Button
            variant='outline'
            onClick={() => setEdits({})}
            disabled={saveMut.isPending}
          >
            {t('common.reset')}
          </Button>
        )}
        <Button
          onClick={() => saveMut.mutate()}
          disabled={saveMut.isPending || !isDirty || !form.display_name.trim()}
        >
          {saveMut.isPending ? t('common.saving') : t('settings.saveProfile')}
        </Button>
      </div>
    </div>
  )
}
