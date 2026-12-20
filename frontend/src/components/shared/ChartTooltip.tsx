import { formatNumber } from '@/lib/format'

type Props = {
  active?: boolean
  label?: string
  payload?: Array<{ dataKey?: string | number; name?: string; value?: number; color?: string }>
}

export function ChartTooltip({ active, label, payload }: Props) {
  if (!active || !payload?.length) return null
  return (
    <div className="min-w-36 rounded-lg border bg-popover px-3 py-2.5 text-xs text-popover-foreground shadow-lg">
      {label && <p className="mb-1.5 font-mono text-[11px] text-muted-foreground">{label}</p>}
      {payload.map((p) => (
        <div key={String(p.dataKey ?? p.name)} className="flex items-center justify-between gap-6 py-0.5">
          <span className="flex items-center gap-1.5 text-muted-foreground">
            <span className="size-2 rounded-full" style={{ backgroundColor: p.color }} />
            {p.name}
          </span>
          <span className="font-medium tabular-nums">{formatNumber(p.value ?? 0)}</span>
        </div>
      ))}
    </div>
  )
}
