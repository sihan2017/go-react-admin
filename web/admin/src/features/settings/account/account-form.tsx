import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { ShieldCheck } from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore, type CapabilitiesResp } from '@/stores/auth-store'
import { apiGet, apiPut } from '@/lib/api-client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

export function AccountForm() {
  const { t } = useI18n()
  const { roles, permissions } = useAuthStore((s) => s.auth)
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')

  const { data: meResp } = useQuery({
    queryKey: ['me-principal'],
    queryFn: () =>
      apiGet<{
        principal: {
          kind: string
          id: string
          tenant_id: string
          username: string
          source_ip?: string
        }
      }>('/api/v1/me'),
  })

  const { data: caps } = useQuery({
    queryKey: ['me-caps'],
    queryFn: () => apiGet<CapabilitiesResp>('/api/v1/me/permissions'),
  })

  const pwdMut = useMutation({
    mutationFn: () => {
      if (!currentPassword) {
        throw new Error(t('settings.currentPwdRequired'))
      }
      if (newPassword.length < 8) {
        throw new Error(t('settings.newPwd'))
      }
      if (newPassword !== confirmPassword) {
        throw new Error(t('settings.pwdMismatch'))
      }
      return apiPut('/api/v1/me/password', {
        current_password: currentPassword,
        new_password: newPassword,
      })
    },
    onSuccess: () => {
      toast.success(t('settings.pwdSaved'))
      setCurrentPassword('')
      setNewPassword('')
      setConfirmPassword('')
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const activeRoles = caps?.roles || roles
  const activePerms = caps?.permissions || permissions

  return (
    <div className='space-y-4'>
      <Card>
        <CardHeader className='pb-2'>
          <CardTitle className='flex items-center gap-2 text-sm'>
            <ShieldCheck className='h-4 w-4 text-primary' />
            {t('settings.principalCard')}
          </CardTitle>
        </CardHeader>
        <CardContent className='space-y-2 text-xs'>
          <div className='flex flex-wrap items-center gap-2'>
            <span className='text-muted-foreground'>
              {t('settings.principalKind')}:
            </span>
            <Badge variant='outline' className='font-mono'>
              {meResp?.principal?.kind || 'user'}
            </Badge>
            <span className='text-muted-foreground'>Tenant:</span>
            <Badge variant='secondary' className='font-mono'>
              {meResp?.principal?.tenant_id || 'default'}
            </Badge>
            <span className='text-muted-foreground'>
              {t('settings.effectivePerms')}:
            </span>
            <Badge variant='outline'>{activePerms.length}</Badge>
          </div>
          <div className='flex flex-wrap items-center gap-1.5'>
            <span className='text-muted-foreground'>
              {t('settings.roles')}:
            </span>
            {activeRoles.map((r) => (
              <Badge key={r}>{r}</Badge>
            ))}
          </div>
        </CardContent>
      </Card>

      <div className='space-y-3 rounded-lg border p-4'>
        <div className='space-y-1.5'>
          <Label>{t('settings.currentPwd')}</Label>
          <Input
            type='password'
            value={currentPassword}
            onChange={(e) => setCurrentPassword(e.target.value)}
            placeholder='••••••••'
          />
        </div>
        <div className='grid gap-3 sm:grid-cols-2'>
          <div className='space-y-1.5'>
            <Label>{t('settings.newPwd')}</Label>
            <Input
              type='password'
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              placeholder='••••••••'
            />
          </div>
          <div className='space-y-1.5'>
            <Label>{t('settings.confirmPwd')}</Label>
            <Input
              type='password'
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              placeholder='••••••••'
            />
          </div>
        </div>
        <div className='flex justify-end'>
          <Button
            onClick={() => pwdMut.mutate()}
            disabled={
              pwdMut.isPending ||
              !currentPassword ||
              !newPassword ||
              !confirmPassword
            }
          >
            {pwdMut.isPending ? t('common.saving') : t('settings.pwdBtn')}
          </Button>
        </div>
      </div>
    </div>
  )
}
