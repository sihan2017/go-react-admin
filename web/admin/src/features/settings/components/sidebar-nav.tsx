import { type JSX } from 'react'
import { useLocation, useNavigate, Link } from '@tanstack/react-router'
import { cn } from '@/lib/utils'
import { buttonVariants } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

type SidebarNavProps = React.HTMLAttributes<HTMLElement> & {
  items: {
    href: string
    title: string
    icon: JSX.Element
  }[]
}

export function SidebarNav({ className, items, ...props }: SidebarNavProps) {
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const val = pathname ?? '/settings'

  const handleSelect = (e: string) => {
    navigate({ to: e })
  }

  return (
    <>
      <div className='md:hidden'>
        <Select value={val} onValueChange={handleSelect}>
          <SelectTrigger className='h-9 w-full'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {items.map((item) => (
              <SelectItem key={item.href} value={item.href}>
                <div className='flex items-center gap-2'>
                  {item.icon}
                  <span>{item.title}</span>
                </div>
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <nav
        className={cn(
          'hidden space-x-1 md:flex lg:flex-col lg:space-y-1 lg:space-x-0',
          className
        )}
        {...props}
      >
        {items.map((item) => (
          <Link
            key={item.href}
            to={item.href}
            className={cn(
              buttonVariants({ variant: 'ghost', size: 'sm' }),
              pathname === item.href
                ? 'bg-muted font-medium hover:bg-muted'
                : 'hover:bg-accent/70',
              'justify-start'
            )}
          >
            <span className='me-2'>{item.icon}</span>
            {item.title}
          </Link>
        ))}
      </nav>
    </>
  )
}
