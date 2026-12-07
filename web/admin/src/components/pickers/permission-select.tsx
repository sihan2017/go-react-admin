import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useI18n } from '@/i18n'
import { ChevronsUpDown, Search } from 'lucide-react'
import { apiGet } from '@/lib/api-client'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'

export interface PermissionDef {
  code: string
  name: string
  type: string
  resource_type: string
}

interface PermissionMultiSelectProps {
  value: string[]
  onChange: (perms: string[]) => void
  className?: string
  options?: PermissionDef[]
}

export function PermissionMultiSelect({
  value,
  onChange,
  className,
  options,
}: PermissionMultiSelectProps) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')

  const { data } = useQuery({
    queryKey: ['permissions'],
    enabled: !options,
    queryFn: () => apiGet<PermissionDef[]>('/api/v1/permissions'),
    staleTime: 60_000,
  })

  const filtered = useMemo(() => {
    const permissions = options ?? data ?? []
    const kw = keyword.trim().toLowerCase()
    if (!kw) return permissions
    return permissions.filter(
      (p) =>
        p.code.toLowerCase().includes(kw) || p.name.toLowerCase().includes(kw)
    )
  }, [data, keyword, options])

  const toggle = (code: string) => {
    onChange(
      value.includes(code) ? value.filter((x) => x !== code) : [...value, code]
    )
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          type='button'
          variant='outline'
          className={cn(
            'h-auto min-h-9 w-full justify-between font-normal',
            className
          )}
        >
          <div className='flex flex-wrap gap-1'>
            {value.length === 0 ? (
              <span className='text-muted-foreground'>
                {t('common.selectPermissions')}
              </span>
            ) : (
              value.slice(0, 3).map((code) => (
                <Badge
                  key={code}
                  variant='secondary'
                  className='font-mono text-[10px]'
                >
                  {code}
                </Badge>
              ))
            )}
            {value.length > 3 && (
              <Badge variant='outline'>+{value.length - 3}</Badge>
            )}
          </div>
          <ChevronsUpDown className='h-3.5 w-3.5 shrink-0 opacity-50' />
        </Button>
      </PopoverTrigger>
      <PopoverContent className='w-80 p-2' align='start'>
        <div className='relative mb-2'>
          <Search className='absolute top-2.5 left-2 h-3.5 w-3.5 text-muted-foreground' />
          <Input
            placeholder={t('common.search')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            className='h-8 pl-7 text-xs'
          />
        </div>
        <div className='max-h-64 space-y-1 overflow-y-auto'>
          {filtered.map((p) => (
            <label
              key={p.code}
              className='flex cursor-pointer items-center gap-2 rounded px-2 py-1 text-xs hover:bg-accent'
            >
              <input
                type='checkbox'
                checked={value.includes(p.code)}
                onChange={() => toggle(p.code)}
              />
              <div className='min-w-0 flex-1'>
                <div className='truncate font-medium'>{p.name}</div>
                <div className='truncate font-mono text-[10px] text-muted-foreground'>
                  {p.code}
                </div>
              </div>
              <Badge variant='outline' className='text-[9px]'>
                {p.type}
              </Badge>
            </label>
          ))}
        </div>
      </PopoverContent>
    </Popover>
  )
}
