import { useNavigate, useLocation } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { useAuthStore } from '@/stores/auth-store'
import { adminPublicPath } from '@/features/auth/sign-in/login-destination'
import { ConfirmDialog } from '@/components/confirm-dialog'

interface SignOutDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function SignOutDialog({ open, onOpenChange }: SignOutDialogProps) {
  const navigate = useNavigate()
  const location = useLocation()
  const { auth } = useAuthStore()
  const { t } = useI18n()

  const handleSignOut = async () => {
    await auth.logout()
    const currentPath = adminPublicPath(location.href)
    navigate({
      to: '/sign-in',
      search: { redirect: currentPath },
      replace: true,
    })
  }

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('auth.signOutTitle')}
      desc={t('auth.signOutDesc')}
      confirmText={t('auth.signOutBtn')}
      cancelBtnText={t('common.cancel')}
      destructive
      handleConfirm={handleSignOut}
      className='sm:max-w-sm'
    />
  )
}
