import { Bar, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { metricSeries, type DayTotal } from '@/lib/metrics'
import { ChartTooltip } from './ChartTooltip'

export function DailyActivityChart({ data }: { data: DayTotal[] }) {
  const [posts, views] = metricSeries
  return (
    <ResponsiveContainer width="100%" height="100%">
      <ComposedChart data={data} margin={{ top: 8, right: 16, bottom: 0, left: 0 }}>
        <CartesianGrid vertical={false} stroke="var(--border)" strokeDasharray="3 4" />
        <XAxis
          dataKey="date"
          tickLine={false}
          axisLine={false}
          tickMargin={10}
          tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
          tickFormatter={(d: string) => d.slice(5)}
        />
        <YAxis
          yAxisId="posts"
          width={36}
          allowDecimals={false}
          tickLine={false}
          axisLine={false}
          tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
        />
        <YAxis
          yAxisId="views"
          orientation="right"
          width={44}
          allowDecimals={false}
          tickLine={false}
          axisLine={false}
          tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
        />
        <Tooltip content={<ChartTooltip />} cursor={{ fill: 'var(--muted)', opacity: 0.35 }} />
        <Bar
          yAxisId="posts"
          dataKey={posts.key}
          name={posts.name}
          fill={posts.color}
          radius={[4, 4, 0, 0]}
          maxBarSize={36}
        />
        <Line
          yAxisId="views"
          type="monotone"
          dataKey={views.key}
          name={views.name}
          stroke={views.color}
          strokeWidth={2}
          dot={data.length < 2 ? { r: 3.5, fill: views.color, strokeWidth: 0 } : false}
          activeDot={{ r: 4, strokeWidth: 2, stroke: 'var(--card)' }}
        />
      </ComposedChart>
    </ResponsiveContainer>
  )
}
