import { cn } from '@/lib/utils'
import type { Account, Post, PublishTask } from '@/api/client'
import type { Tone } from './StatGrid'

const tones: Record<Tone, string> = {
  neutral: 'border-border bg-muted text-muted-foreground',
  primary: 'border-primary/20 bg-primary/8 text-primary',
  success: 'border-success/25 bg-success/10 text-success',
  warning: 'border-warning/30 bg-warning/10 text-warning',
  danger: 'border-destructive/25 bg-destructive/8 text-destructive',
  info: 'border-info/25 bg-info/8 text-info',
}

type Meta = { label: string; tone: Tone; pulse?: boolean }

export const accountStatusMeta: Record<Account['status'], Meta> = {
  login_ok: { label: '已登录', tone: 'success' },
  pending: { label: '待登录', tone: 'warning' },
  expired: { label: '已过期', tone: 'danger' },
  disabled: { label: '已停用', tone: 'neutral' },
}

export const postStatusMeta: Record<Post['status'], Meta> = {
  draft: { label: '草稿', tone: 'neutral' },
  ready: { label: '可发布', tone: 'success' },
  archived: { label: '已归档', tone: 'info' },
}

export const taskStatusMeta: Record<PublishTask['status'], Meta> = {
  pending: { label: '待执行', tone: 'warning' },
  running: { label: '执行中', tone: 'info', pulse: true },
  success: { label: '成功', tone: 'success' },
  failed: { label: '失败', tone: 'danger' },
  cancelled: { label: '已取消', tone: 'neutral' },
}

export function StatusBadge({ label, tone, pulse, className }: Meta & { className?: string }) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-xs font-medium whitespace-nowrap',
        tones[tone],
        className,
      )}
    >
      <span className={cn('size-1.5 rounded-full bg-current', pulse && 'animate-pulse')} />
      {label}
    </span>
  )
}
