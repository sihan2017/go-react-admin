import { Link } from '@tanstack/react-router'
import { useI18n } from '@/i18n'
import { ChevronDown } from 'lucide-react'
import { useAuthStore } from '@/stores/auth-store'
import useDialogState from '@/hooks/use-dialog-state'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { SignOutDialog } from '@/components/sign-out-dialog'

export function ProfileDropdown() {
  const [open, setOpen] = useDialogState()
  const { t } = useI18n()
  const user = useAuthStore((s) => s.auth.user)
  const roles = useAuthStore((s) => s.auth.roles)
  const displayName = user?.display_name || user?.username || t('auth.account')
  const subtitle = user?.email || roles.join(', ')
  const avatarSrc =
    user?.avatar_url ||
    `/api/v1/avatar/${user?.code || user?.username || 'ADMIN'}`
  const initials = displayName.slice(0, 2).toUpperCase()

  return (
    <>
      <DropdownMenu modal={false}>
        <DropdownMenuTrigger asChild>
          <Button
            variant='ghost'
            className='relative size-8 rounded-full enterprise:h-9 enterprise:w-auto enterprise:gap-2 enterprise:rounded-md enterprise:px-1 enterprise:has-[>svg]:px-1 enterprise:@xl/content:px-2 enterprise:@xl/content:has-[>svg]:px-2'
            aria-label={t('auth.accountMenu', { name: displayName })}
          >
            <Avatar className='size-8 enterprise:size-7' aria-hidden='true'>
              <AvatarImage src={avatarSrc} alt='' />
              <AvatarFallback>{initials}</AvatarFallback>
            </Avatar>
            <span className='hidden max-w-28 truncate text-sm font-medium enterprise:@xl/content:inline'>
              {displayName}
            </span>
            <ChevronDown
              aria-hidden='true'
              className='hidden size-3.5 text-muted-foreground enterprise:@xl/content:block'
            />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent className='w-56' align='end' forceMount>
          <DropdownMenuLabel className='font-normal'>
            <div className='flex flex-col gap-1.5'>
              <p className='text-sm leading-none font-medium'>
                {displayName}{' '}
                {user?.code ? (
                  <span className='font-mono text-xs text-muted-foreground'>
                    ({user.code})
                  </span>
                ) : null}
              </p>
              {subtitle && (
                <p
                  className='truncate text-xs text-muted-foreground'
                  title={subtitle}
                >
                  {subtitle}
                </p>
              )}
            </div>
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <DropdownMenuGroup>
            <DropdownMenuItem asChild>
              <Link to='/settings'>{t('auth.profile')}</Link>
            </DropdownMenuItem>
            <DropdownMenuItem asChild>
              <Link to='/settings/account'>{t('auth.account')}</Link>
            </DropdownMenuItem>
            <DropdownMenuItem asChild>
              <Link to='/settings/appearance'>{t('auth.appearance')}</Link>
            </DropdownMenuItem>
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuItem variant='destructive' onClick={() => setOpen(true)}>
            {t('auth.signOutBtn')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <SignOutDialog open={!!open} onOpenChange={setOpen} />
    </>
  )
}
