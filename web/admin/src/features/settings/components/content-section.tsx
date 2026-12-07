import { Separator } from '@/components/ui/separator'

type ContentSectionProps = {
  title: string
  desc: string
  children: React.JSX.Element
}

export function ContentSection({ title, desc, children }: ContentSectionProps) {
  return (
    <div className='flex flex-1 flex-col overflow-hidden'>
      <div className='flex-none'>
        <h3 className='text-base font-semibold'>{title}</h3>
        <p className='text-xs text-muted-foreground'>{desc}</p>
      </div>
      <Separator className='my-2.5 flex-none' />
      <div className='h-full w-full overflow-y-auto scroll-smooth pe-2 pb-6'>
        <div className='max-w-2xl'>{children}</div>
      </div>
    </div>
  )
}
