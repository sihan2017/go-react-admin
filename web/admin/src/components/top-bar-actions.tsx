import { LanguageSwitch } from '@/components/language-switch'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'

export function TopBarActions() {
  return (
    <div className='ms-auto flex shrink-0 items-center gap-2 sm:gap-3 enterprise:gap-1 enterprise:sm:gap-2'>
      <Search />
      <div className='contents enterprise:flex enterprise:items-center enterprise:gap-0.5'>
        <LanguageSwitch />
        <ThemeSwitch />
      </div>
      <div className='contents enterprise:flex enterprise:items-center enterprise:border-s enterprise:ps-2'>
        <ProfileDropdown />
      </div>
    </div>
  )
}
