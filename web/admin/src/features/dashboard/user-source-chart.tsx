import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from 'recharts'

interface UserSourceChartProps {
  data: Array<{ key: string; count: number }>
}

const SERIES = [
  'var(--chart-1)',
  'var(--chart-2)',
  'var(--chart-3)',
  'var(--chart-4)',
  'var(--chart-5)',
]

const tooltipStyle = {
  background: 'var(--popover)',
  border: '1px solid var(--border)',
  borderRadius: 8,
  fontSize: 12,
  color: 'var(--popover-foreground)',
  boxShadow: 'var(--shadow-sm)',
} as const

export function UserSourceChart({ data }: UserSourceChartProps) {
  const total = data.reduce((sum, item) => sum + item.count, 0)

  return (
    <div className='flex items-center gap-4'>
      <div className='relative shrink-0' style={{ width: 150, height: 150 }}>
        <ResponsiveContainer width='100%' height='100%'>
          <PieChart aria-label='user source distribution'>
            <Pie
              data={data}
              dataKey='count'
              nameKey='key'
              innerRadius={44}
              outerRadius={70}
              paddingAngle={2}
              strokeWidth={0}
              isAnimationActive={false}
            >
              {data.map((item, index) => (
                <Cell key={item.key} fill={SERIES[index % SERIES.length]} />
              ))}
            </Pie>
            <Tooltip contentStyle={tooltipStyle} />
          </PieChart>
        </ResponsiveContainer>
        <div className='pointer-events-none absolute inset-0 flex flex-col items-center justify-center'>
          <span className='text-lg font-bold'>{total.toLocaleString()}</span>
          <span className='text-[10px] text-muted-foreground'>total</span>
        </div>
      </div>

      <ul className='flex-1 space-y-1.5 text-xs'>
        {data.map((item, index) => (
          <li key={item.key} className='flex items-center gap-2'>
            <span
              aria-hidden
              className='size-2 shrink-0 rounded-full'
              style={{ background: SERIES[index % SERIES.length] }}
            />
            <span className='flex-1 truncate font-mono uppercase'>
              {item.key}
            </span>
            <span className='font-mono text-muted-foreground'>
              {item.count.toLocaleString()}
            </span>
            <span className='w-10 text-right font-mono text-muted-foreground'>
              {total ? `${Math.round((item.count / total) * 100)}%` : '-'}
            </span>
          </li>
        ))}
      </ul>
    </div>
  )
}
