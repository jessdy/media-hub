import type { ReactNode } from 'react'
import type { LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Skeleton } from '@/components/ui/skeleton'

export type Tone = 'neutral' | 'primary' | 'success' | 'warning' | 'danger' | 'info'

export type Stat = {
  label: string
  value: ReactNode
  hint?: ReactNode
  icon: LucideIcon
  tone?: Tone
}

const iconTone: Record<Tone, string> = {
  neutral: 'bg-muted text-muted-foreground',
  primary: 'bg-primary/10 text-primary',
  success: 'bg-success/12 text-success',
  warning: 'bg-warning/12 text-warning',
  danger: 'bg-destructive/10 text-destructive',
  info: 'bg-info/10 text-info',
}

export function StatGrid({ stats, loading }: { stats: Stat[]; loading?: boolean }) {
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      {stats.map((s, i) => (
        <div
          key={s.label}
          className="reveal rounded-xl border bg-card px-4 py-4 shadow-card"
          style={{ animationDelay: `${80 + i * 60}ms` }}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-medium text-muted-foreground">{s.label}</span>
            <span className={cn('grid size-7 place-items-center rounded-md', iconTone[s.tone ?? 'neutral'])}>
              <s.icon className="size-3.5" />
            </span>
          </div>
          {loading ? (
            <Skeleton className="mt-3 h-9 w-16" />
          ) : (
            <div className="mt-2 font-display text-[2rem] font-semibold leading-none tracking-tight tabular-nums">
              {s.value}
            </div>
          )}
          <p className="mt-2 min-h-4 truncate text-xs text-muted-foreground">{loading ? null : s.hint}</p>
        </div>
      ))}
    </div>
  )
}
