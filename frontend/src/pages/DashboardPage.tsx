import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { ArrowRight, Bot, Eye, FileText, Maximize, Minimize, RefreshCw, UserCheck, Users } from 'lucide-react'
import { platformLabel, type Platform } from '@/api/client'
import { AnimatedNumber } from '@/components/dashboard/AnimatedNumber'
import { useDashboardData, type DashboardData } from '@/components/dashboard/useDashboardData'
import { DailyActivityChart } from '@/components/shared/DailyActivityChart'
import { DataCard } from '@/components/shared/DataCard'
import { PageHeader } from '@/components/shared/PageHeader'
import { PlatformMark } from '@/components/shared/PlatformBadge'
import { StatGrid, type Stat } from '@/components/shared/StatGrid'
import { StatusBadge, accountStatusMeta, postStatusMeta, taskStatusMeta } from '@/components/shared/StatusBadge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { formatDateTime, formatNumber, formatRelative } from '@/lib/format'
import { aggregateDaily, metricSeries } from '@/lib/metrics'
import { cn } from '@/lib/utils'

function FullscreenButton() {
  const [active, setActive] = useState(() => !!document.fullscreenElement)
  useEffect(() => {
    const sync = () => setActive(!!document.fullscreenElement)
    document.addEventListener('fullscreenchange', sync)
    return () => document.removeEventListener('fullscreenchange', sync)
  }, [])

  if (!document.fullscreenEnabled) return null
  const label = active ? '退出全屏' : '全屏显示'
  return (
    <Button
      variant="outline"
      size="icon"
      aria-label={label}
      title={label}
      onClick={() => {
        const change = active ? document.exitFullscreen() : document.documentElement.requestFullscreen()
        change.catch(() => setActive(!!document.fullscreenElement))
      }}
    >
      {active ? <Minimize /> : <Maximize />}
    </Button>
  )
}

function MoreLink({ to, label }: { to: string; label: string }) {
  return (
    <Link
      to={to}
      className="inline-flex items-center gap-1 rounded-sm py-1 text-xs font-medium whitespace-nowrap text-primary hover:underline focus-visible:ring-2 focus-visible:ring-ring"
    >
      {label}
      <ArrowRight className="size-3.5" />
    </Link>
  )
}

function Empty({ text }: { text: string }) {
  return <p className="grid h-full min-h-28 place-items-center px-4 text-center text-sm text-muted-foreground">{text}</p>
}

function StatusCounts<S extends string>({ rows, meta }: {
  rows: { status: S }[]
  meta: Record<S, { label: string }>
}) {
  return (
    <dl className="flex flex-wrap gap-x-5 gap-y-2 border-b bg-muted/30 px-6 py-3 text-xs">
      {(Object.keys(meta) as S[]).map((status) => (
        <div key={status} className="flex items-baseline gap-1.5">
          <dt className="text-muted-foreground">{meta[status].label}</dt>
          <dd className="text-sm font-semibold tabular-nums">{formatNumber(rows.filter((r) => r.status === status).length)}</dd>
        </div>
      ))}
    </dl>
  )
}

function Publishing({ tasks, posts }: Pick<DashboardData, 'tasks' | 'posts'>) {
  const recentTasks = useMemo(
    () => [...tasks].sort((a, b) => Date.parse(b.scheduled_at) - Date.parse(a.scheduled_at)).slice(0, 12),
    [tasks],
  )
  const recentPosts = useMemo(
    () => [...posts].sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at)).slice(0, 6),
    [posts],
  )
  const success = tasks.filter((t) => t.status === 'success').length
  const finished = success + tasks.filter((t) => t.status === 'failed').length

  return (
    <>
      <DataCard
        title="发布动态"
        count={tasks.length}
        description={finished ? `发布成功率 ${Math.round(success / finished * 100)}%` : '暂无已完成任务'}
        action={<MoreLink to="/schedule" label="查看调度" />}
        contentClassName="flex flex-1 flex-col"
        delay={340}
      >
        <StatusCounts rows={tasks} meta={taskStatusMeta} />
        {recentTasks.length === 0 ? (
          <Empty text="还没有发布任务，可在调度页安排发布时间。" />
        ) : (
          <ul className="scroll-thin max-h-64 divide-y overflow-y-auto px-6">
            {recentTasks.map((task) => (
              <li key={task.id} className="flex items-center gap-3 py-3">
                <PlatformMark platform={task.account_platform} />
                <div className="min-w-0 flex-1">
                  <p className="line-clamp-2 break-all text-sm font-medium" title={task.post_title}>{task.post_title || '（无标题）'}</p>
                  <p className="mt-0.5 flex flex-wrap gap-x-2 text-xs text-muted-foreground">
                    <span className="truncate">{task.account_name || '—'}</span>
                    <time dateTime={task.scheduled_at}>{formatDateTime(task.scheduled_at)}</time>
                  </p>
                </div>
                <StatusBadge {...taskStatusMeta[task.status]} />
              </li>
            ))}
          </ul>
        )}
      </DataCard>

      <DataCard
        title="内容库"
        count={posts.length}
        description="最近更新的稿件"
        action={<MoreLink to="/studio" label="去创作" />}
        contentClassName="flex flex-1 flex-col"
        delay={340}
      >
        <StatusCounts rows={posts} meta={postStatusMeta} />
        {recentPosts.length === 0 ? (
          <Empty text="还没有内容，先写一篇稿件吧。" />
        ) : (
          <ul className="scroll-thin max-h-64 divide-y overflow-y-auto px-6">
            {recentPosts.map((post) => (
              <li key={post.id} className="flex items-center gap-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="line-clamp-2 break-all text-sm font-medium" title={post.title}>{post.title || '（无标题）'}</p>
                  <p className="mt-0.5 text-xs text-muted-foreground">{formatRelative(post.updated_at)}</p>
                </div>
                <StatusBadge {...postStatusMeta[post.status]} />
              </li>
            ))}
          </ul>
        )}
      </DataCard>
    </>
  )
}

function Sessions({ accounts }: Pick<DashboardData, 'accounts'>) {
  const sessions = useMemo(
    () => [...accounts].sort((a, b) => Number(!!b.cdp_endpoint) - Number(!!a.cdp_endpoint)),
    [accounts],
  )
  const running = accounts.filter((a) => a.cdp_endpoint).length
  return (
    <DataCard
      title="账号会话"
      description={`Obscura · ${running} 个会话运行中`}
      action={<MoreLink to="/accounts" label="管理账号" />}
      className="md:col-span-2"
      delay={400}
    >
      <StatusCounts rows={accounts} meta={accountStatusMeta} />
      {sessions.length === 0 ? (
        <Empty text="添加账号后，在这里查看登录和会话状态。" />
      ) : (
        <ul className="scroll-thin max-h-80 divide-y overflow-y-auto px-5 sm:px-6">
          {sessions.map((account) => (
            <li key={account.id} className="flex items-center gap-3 py-3 sm:gap-6">
              <div className="flex min-w-0 flex-1 items-center gap-3">
                <PlatformMark platform={account.platform} />
                <div className="min-w-0">
                  <p className="truncate text-sm font-medium" title={account.display_name}>{account.display_name}</p>
                  <p className="truncate text-xs text-muted-foreground">
                    {platformLabel[account.platform]}
                    {account.last_login_at && ` · ${formatRelative(account.last_login_at)}登录`}
                  </p>
                </div>
              </div>
              <StatusBadge {...accountStatusMeta[account.status]} />
              <span
                className={cn('text-right text-xs sm:w-28', account.cdp_endpoint ? 'text-success' : 'text-muted-foreground')}
                title={account.cdp_endpoint}
              >
                {account.cdp_endpoint ? '运行中' : '未启动'}
                {account.cdp_endpoint && (
                  <span className="ml-1 hidden font-mono text-muted-foreground sm:inline">
                    {account.cdp_endpoint.match(/:\d+(?=\/|$)/)?.[0]}
                  </span>
                )}
              </span>
            </li>
          ))}
        </ul>
      )}
    </DataCard>
  )
}

function Overview({ accounts, metrics, tasks, posts }: DashboardData) {
  const daily = useMemo(() => aggregateDaily(metrics), [metrics])
  const latest = daily.at(-1)
  const previous = daily.at(-2)
  const platforms = (Object.keys(platformLabel) as Platform[]).map((platform) => {
    const list = accounts.filter((a) => a.platform === platform)
    return { platform, total: list.length, online: list.filter((a) => a.status === 'login_ok').length }
  })
  const covered = platforms.filter((p) => p.total > 0).length
  const online = platforms.reduce((sum, p) => sum + p.online, 0)
  const snapshot = latest ? `快照 ${latest.date}` : '暂无数据快照'
  const compare = (key: 'posts_new' | 'views') => {
    if (!latest || !previous) return snapshot
    const change = latest[key] - previous[key]
    const delta = change === 0 ? '持平' : `${change > 0 ? '+' : ''}${formatNumber(change)}`
    return `较 ${previous.date.slice(5)} ${delta}`
  }
  const stats: Stat[] = [
    {
      label: '账号总数', value: <AnimatedNumber value={accounts.length} />, icon: Users, tone: 'primary',
      hint: accounts.length ? `${online} 个已登录 · ${Math.round(online / accounts.length * 100)}% 可用` : '暂无账号',
    },
    {
      label: '粉丝总数', value: latest ? <AnimatedNumber value={latest.followers} /> : '—', icon: UserCheck, tone: 'success',
      hint: snapshot,
    },
    {
      label: '当日发帖', value: latest ? <AnimatedNumber value={latest.posts_new} /> : '—', icon: FileText, tone: 'info',
      hint: compare('posts_new'),
    },
    {
      label: '当日阅读', value: latest ? <AnimatedNumber value={latest.views} /> : '—', icon: Eye, tone: 'warning',
      hint: compare('views'),
    },
  ]

  return (
    <>
      <StatGrid stats={stats} />
      <div className="grid gap-5 md:grid-cols-[minmax(0,3fr)_minmax(18rem,2fr)]">
        <DataCard
          title="数据趋势"
          description={
            <span className="flex flex-wrap gap-x-4 gap-y-1">
              {metricSeries.map((series) => (
                <span key={series.key} className="inline-flex items-center gap-1.5">
                  <span className={cn('w-2.5 rounded-xs', series.key === 'views' ? 'h-0.5' : 'h-2.5')} style={{ backgroundColor: series.color }} />
                  {series.name}（{series.key === 'views' ? '右轴' : '左轴'}）
                </span>
              ))}
            </span>
          }
          action={<MoreLink to="/analytics" label="数据看板" />}
          contentClassName="px-1 pt-5 pb-3 sm:px-3"
        >
          <div className="h-56">
            {daily.length ? <DailyActivityChart data={daily} /> : <Empty text="暂无趋势数据，可在数据看板手动采数。" />}
          </div>
        </DataCard>

        <DataCard
          title="平台分布"
          description={`已覆盖 ${covered} / ${platforms.length} 个平台`}
          action={<span className="text-xs text-muted-foreground">已登录 / 总数</span>}
          contentClassName="flex flex-1 flex-col px-6 py-2"
        >
          <ul className="flex flex-1 flex-col justify-evenly">
            {platforms.map(({ platform, online, total }) => (
              <li key={platform} className="flex items-center gap-3 py-3">
                <PlatformMark platform={platform} />
                <span className="w-12 text-sm font-medium">{platformLabel[platform]}</span>
                <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-muted">
                  <div
                    className="h-full rounded-full bg-primary/80 transition-[width]"
                    style={{ width: `${total ? online / total * 100 : 0}%` }}
                  />
                </div>
                <span className="min-w-12 text-right text-sm tabular-nums">
                  <span className={cn('font-semibold', online < total && 'text-warning')}>{online}</span>
                  <span className="text-muted-foreground"> / {total}</span>
                </span>
              </li>
            ))}
          </ul>
        </DataCard>

        <Publishing tasks={tasks} posts={posts} />
        <Sessions accounts={accounts} />
      </div>
    </>
  )
}

export default function DashboardPage() {
  const { data, state, updatedAt, refreshing, refresh } = useDashboardData()
  const date = new Date().toLocaleDateString('zh-CN', { month: 'long', day: 'numeric', weekday: 'long' })
  const updated = updatedAt?.toLocaleTimeString('zh-CN', { hour12: false })

  return (
    <div className="space-y-6">
      <PageHeader
        index="00"
        eyebrow="Overview"
        title="运营总览"
        description={`${date} · ${updated ? `上次更新 ${updated}` : '每 30 秒自动刷新'}`}
        actions={
          <>
            <FullscreenButton />
            <Button variant="outline" onClick={refresh} disabled={refreshing} aria-label="刷新数据">
              <RefreshCw className={cn(refreshing && 'animate-spin')} />
              刷新
            </Button>
            <Button asChild>
              <Link to="/studio"><Bot />进入创作</Link>
            </Button>
          </>
        }
      />
      {state === 'offline' && (
        <p role="alert" className="rounded-lg border border-destructive/25 bg-destructive/5 px-4 py-3 text-sm text-destructive">
          {data ? '刷新失败，当前展示上次加载的数据。' : '总览数据加载失败，请检查网络后刷新。'}
        </p>
      )}
      {data ? <Overview {...data} /> : state === 'loading' && (
        <div role="status" aria-label="正在加载总览" className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          {[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-32 rounded-xl" />)}
          <Skeleton className="col-span-full h-80 rounded-xl" />
        </div>
      )}
    </div>
  )
}
