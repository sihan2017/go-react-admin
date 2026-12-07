import {
  Bar,
  BarChart,
  CartesianGrid,
  LabelList,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'

interface OrgDepthChartProps {
  data: Array<{ key: string; count: number }>
}

const tooltipStyle = {
  background: 'var(--popover)',
  border: '1px solid var(--border)',
  borderRadius: 8,
  fontSize: 12,
  color: 'var(--popover-foreground)',
  boxShadow: 'var(--shadow-sm)',
} as const

/**
 * Horizontal bars read better than vertical ones here: depth labels are short
 * and the card is wide, so the eye scans left-to-right without tilting.
 */
function depthLabel(value: string) {
  return `L${value.replace(/^L+/i, '')}`
}

export function OrgDepthChart({ data }: OrgDepthChartProps) {
  return (
    <div className='w-full' style={{ height: 220 }}>
      <ResponsiveContainer width='100%' height='100%'>
        <BarChart
          data={data}
          layout='vertical'
          margin={{ top: 4, right: 28, bottom: 4, left: 0 }}
          aria-label='org depth distribution'
        >
          <CartesianGrid
            horizontal={false}
            strokeDasharray='3 3'
            stroke='var(--border)'
          />
          <XAxis
            type='number'
            allowDecimals={false}
            axisLine={false}
            tickLine={false}
            tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
          />
          <YAxis
            type='category'
            dataKey='key'
            width={48}
            axisLine={false}
            tickLine={false}
            tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
            tickFormatter={depthLabel}
          />
          <Tooltip
            cursor={{ fill: 'var(--muted)', opacity: 0.4 }}
            labelFormatter={(value) => depthLabel(String(value))}
            contentStyle={tooltipStyle}
          />
          <Bar
            dataKey='count'
            fill='var(--chart-1)'
            radius={[0, 4, 4, 0]}
            barSize={14}
            isAnimationActive={false}
          >
            <LabelList
              dataKey='count'
              position='right'
              fill='var(--muted-foreground)'
              fontSize={11}
            />
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}
