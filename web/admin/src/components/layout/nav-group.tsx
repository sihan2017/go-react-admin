import { type ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { ChevronRight, Folder } from 'lucide-react'
import { cn } from '@/lib/utils'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from '@/components/ui/sidebar'
import { Badge } from '../ui/badge'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../ui/dropdown-menu'
import {
  type NavCollapsible,
  type NavItem,
  type NavLink,
  type NavGroup as NavGroupProps,
} from './types'
import { useActiveNavUrl } from './use-authorized-nav-groups'

const navSelectionStyles = cn(
  'enterprise:relative enterprise:data-[active=true]:bg-sidebar-active enterprise:data-[active=true]:font-semibold enterprise:data-[active=true]:text-sidebar-active-foreground',
  'enterprise:data-[active=true]:before:absolute enterprise:data-[active=true]:before:inset-y-2 enterprise:data-[active=true]:before:inset-s-0 enterprise:data-[active=true]:before:w-[3px] enterprise:data-[active=true]:before:rounded-e-sm enterprise:data-[active=true]:before:bg-sidebar-primary'
)
const navButtonStyles = cn(
  'enterprise:h-9 enterprise:gap-2.5 enterprise:px-2.5',
  navSelectionStyles
)

export function NavGroup({ title, items }: NavGroupProps) {
  const { state, isMobile } = useSidebar()
  const href = useActiveNavUrl()
  return (
    <SidebarGroup className='enterprise:px-3 enterprise:py-1.5 enterprise:group-data-[collapsible=icon]:px-0'>
      {title && (
        <SidebarGroupLabel className='enterprise:h-6 enterprise:px-2.5 enterprise:font-semibold enterprise:text-sidebar-muted-foreground enterprise:group-data-[collapsible=icon]:-mt-6'>
          {title}
        </SidebarGroupLabel>
      )}
      <SidebarMenu className='enterprise:group-data-[collapsible=icon]:items-center'>
        {items.map((item) => {
          const key = `${item.title}-${item.url}`

          if (!item.items)
            return <SidebarMenuLink key={key} item={item} href={href} />

          if (state === 'collapsed' && !isMobile)
            return (
              <SidebarMenuCollapsedDropdown key={key} item={item} href={href} />
            )

          return <SidebarMenuCollapsible key={key} item={item} href={href} />
        })}
      </SidebarMenu>
    </SidebarGroup>
  )
}

function NavBadge({ children }: { children: ReactNode }) {
  return <Badge className='rounded-full px-1 py-0 text-xs'>{children}</Badge>
}

function NavLinkAnchor({
  item,
  onNavigate,
  className,
  children,
}: {
  item: NavLink
  onNavigate?: () => void
  className?: string
  children: ReactNode
}) {
  if (item.external) {
    return (
      <a href={String(item.url)} onClick={onNavigate} className={className}>
        {children}
      </a>
    )
  }
  return (
    <Link to={item.url} onClick={onNavigate} className={className}>
      {children}
    </Link>
  )
}

function SidebarMenuLink({ item, href }: { item: NavLink; href: string }) {
  const { setOpenMobile } = useSidebar()
  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        asChild
        isActive={checkIsActive(href, item)}
        tooltip={item.title}
        className={navButtonStyles}
      >
        <NavLinkAnchor item={item} onNavigate={() => setOpenMobile(false)}>
          {item.icon && <item.icon />}
          <span>{item.title}</span>
          {item.badge && <NavBadge>{item.badge}</NavBadge>}
        </NavLinkAnchor>
      </SidebarMenuButton>
    </SidebarMenuItem>
  )
}

function SidebarMenuCollapsible({
  item,
  href,
}: {
  item: NavCollapsible
  href: string
}) {
  const { setOpenMobile } = useSidebar()
  return (
    <Collapsible
      asChild
      defaultOpen={checkIsActive(href, item)}
      className='group/collapsible'
    >
      <SidebarMenuItem>
        <CollapsibleTrigger asChild>
          <SidebarMenuButton tooltip={item.title} className={navButtonStyles}>
            {item.icon ? (
              <item.icon />
            ) : (
              <Folder className='hidden enterprise:block' />
            )}
            <span>{item.title}</span>
            {item.badge && <NavBadge>{item.badge}</NavBadge>}
            <ChevronRight className='ms-auto transition-transform duration-200 group-data-[state=open]/collapsible:rotate-90 rtl:rotate-180' />
          </SidebarMenuButton>
        </CollapsibleTrigger>
        <CollapsibleContent className='CollapsibleContent'>
          <SidebarMenuSub>
            {item.items.map((subItem) => (
              <SidebarMenuSubItem key={subItem.title}>
                <SidebarMenuSubButton
                  asChild
                  isActive={checkIsActive(href, subItem)}
                  className={cn('enterprise:h-8', navSelectionStyles)}
                >
                  <NavLinkAnchor item={subItem} onNavigate={() => setOpenMobile(false)}>
                    {subItem.icon && <subItem.icon />}
                    <span>{subItem.title}</span>
                    {subItem.badge && <NavBadge>{subItem.badge}</NavBadge>}
                  </NavLinkAnchor>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            ))}
          </SidebarMenuSub>
        </CollapsibleContent>
      </SidebarMenuItem>
    </Collapsible>
  )
}

function SidebarMenuCollapsedDropdown({
  item,
  href,
}: {
  item: NavCollapsible
  href: string
}) {
  return (
    <SidebarMenuItem>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <SidebarMenuButton
            tooltip={item.title}
            isActive={checkIsActive(href, item)}
            className={navButtonStyles}
          >
            {item.icon ? (
              <item.icon />
            ) : (
              <Folder className='hidden enterprise:block' />
            )}
            <span className='enterprise:sr-only'>{item.title}</span>
            {item.badge && <NavBadge>{item.badge}</NavBadge>}
            <ChevronRight className='ms-auto transition-transform duration-200 group-data-[state=open]/collapsible:rotate-90 enterprise:hidden' />
          </SidebarMenuButton>
        </DropdownMenuTrigger>
        <DropdownMenuContent side='right' align='start' sideOffset={4}>
          <DropdownMenuLabel>
            {item.title} {item.badge ? `(${item.badge})` : ''}
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          {item.items.map((sub) => (
            <DropdownMenuItem key={`${sub.title}-${sub.url}`} asChild>
              <NavLinkAnchor
                item={sub}
                className={`${checkIsActive(href, sub) ? 'bg-secondary' : ''}`}
              >
                {sub.icon && <sub.icon />}
                <span className='max-w-52 text-wrap'>{sub.title}</span>
                {sub.badge && (
                  <span className='ms-auto text-xs'>{sub.badge}</span>
                )}
              </NavLinkAnchor>
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
    </SidebarMenuItem>
  )
}

function checkIsActive(href: string, item: NavItem) {
  return (
    item.url === href ||
    item.items?.some((entry) => entry.url === href) === true
  )
}
