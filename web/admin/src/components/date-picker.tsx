import { Calendar as CalendarIcon } from 'lucide-react'
import { formatDay } from '@/lib/format-date'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Calendar } from '@/components/ui/calendar'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'

type DatePickerProps = {
  selected: Date | undefined
  onSelect: (date: Date | undefined) => void
  placeholder?: string
  className?: string
  /** Latest selectable day; defaults to today so pickers never offer the future. */
  maxDate?: Date
}

export function DatePicker({
  selected,
  onSelect,
  placeholder = 'Pick a date',
  className,
  maxDate,
}: DatePickerProps) {
  const upperBound = maxDate ?? new Date()

  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button
          variant='outline'
          data-empty={!selected}
          className={cn(
            'w-60 justify-start text-start font-normal data-[empty=true]:text-muted-foreground',
            className
          )}
        >
          {selected ? formatDay(selected) : <span>{placeholder}</span>}
          <CalendarIcon className='ms-auto h-4 w-4 opacity-50' />
        </Button>
      </PopoverTrigger>
      <PopoverContent className='w-auto p-0'>
        <Calendar
          mode='single'
          captionLayout='dropdown'
          selected={selected}
          onSelect={onSelect}
          disabled={(date: Date) =>
            date > upperBound || date < new Date('1900-01-01')
          }
        />
      </PopoverContent>
    </Popover>
  )
}
