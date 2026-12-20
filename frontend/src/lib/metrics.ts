import type { MetricsSnapshot } from '@/api/client'

export type DayTotal = {
  date: string
  followers: number
  posts: number
  posts_new: number
  views: number
  likes: number
  comments: number
  shares: number
}

export type AccountDayRow = {
  key: string
  date: string
  account_id: string
  posts_new: number
  views: number
  posts: number
  followers: number
}

/**
 * 账号级快照按日汇总（每个账号每天只有一条），按日期升序返回。
 * 内容级快照（带 post_id）不计入，避免和账号级数据重复累加。
 */
export function aggregateDaily(rows: MetricsSnapshot[]): DayTotal[] {
  const byDate = new Map<string, DayTotal>()
  for (const r of rows) {
    if (r.post_id) continue
    const date = r.metric_date.slice(0, 10)
    const day = byDate.get(date) ?? {
      date,
      followers: 0,
      posts: 0,
      posts_new: 0,
      views: 0,
      likes: 0,
      comments: 0,
      shares: 0,
    }
    day.followers += r.followers
    day.posts += r.posts
    day.posts_new += r.posts_new ?? 0
    day.views += r.views
    day.likes += r.likes
    day.comments += r.comments
    day.shares += r.shares
    byDate.set(date, day)
  }
  return [...byDate.values()].sort((a, b) => a.date.localeCompare(b.date))
}

/** 展开为「账号 × 日」明细，按日期倒序。 */
export function flattenAccountDays(rows: MetricsSnapshot[]): AccountDayRow[] {
  const out: AccountDayRow[] = []
  for (const r of rows) {
    if (r.post_id) continue
    const date = r.metric_date.slice(0, 10)
    out.push({
      key: `${r.account_id}-${date}`,
      date,
      account_id: r.account_id,
      posts_new: r.posts_new ?? 0,
      views: r.views,
      posts: r.posts,
      followers: r.followers,
    })
  }
  return out.sort((a, b) => b.date.localeCompare(a.date) || a.account_id.localeCompare(b.account_id))
}

export const metricSeries = [
  { key: 'posts_new', name: '发帖', color: 'var(--chart-1)' },
  { key: 'views', name: '阅读', color: 'var(--chart-2)' },
] as const
