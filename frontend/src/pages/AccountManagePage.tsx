import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Bot, ExternalLink, FileText, Loader2, RefreshCw, Send, Users } from 'lucide-react'
import { api, platformLabel, type Account, type Post, type PublishTask, type StudioStaff } from '@/api/client'
import { AccountAvatar } from '@/components/accounts/AccountAvatar'
import { DataCard } from '@/components/shared/DataCard'
import { PlatformMark } from '@/components/shared/PlatformBadge'
import { StatGrid, type Stat } from '@/components/shared/StatGrid'
import { StatusBadge, accountStatusMeta, postStatusMeta, taskStatusMeta } from '@/components/shared/StatusBadge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { accountArticles, accountStaff, taskTime, type AccountArticle } from '@/lib/accountOverview'
import { formatDateTime, formatNumber, formatRelative } from '@/lib/format'

type Team = ReturnType<typeof accountStaff>
type Details = {
  account: Account
  articles: AccountArticle[] | null
  team: Team | 'disabled' | 'error'
}

async function loadDetails(id: string): Promise<Details> {
  const { data: account } = await api.get<Account>(`/accounts/${encodeURIComponent(id)}`)
  const [articles, team] = await Promise.all([
    Promise.all([api.get<Post[]>('/posts'), api.get<PublishTask[]>('/publish-tasks')])
      .then(([posts, tasks]) => accountArticles(account.id, posts.data ?? [], tasks.data ?? []))
      .catch(() => null),
    api.get<StudioStaff>('/studio/staff')
      .then(({ data }) => accountStaff(account.id, data))
      .catch((err) => err.response?.status === 503 ? 'disabled' as const : 'error' as const),
  ])
  return { account, articles, team }
}

function OriginalLink({ url }: { url?: string }) {
  if (!url || !/^https?:\/\//i.test(url)) return null
  return (
    <a href={url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline">
      查看原文 <ExternalLink className="size-3" />
    </a>
  )
}

function ArticleRow({ article }: { article: AccountArticle }) {
  const { post, task, history, published, date } = article
  const status = task ? taskStatusMeta[task.status] : postStatusMeta[post.status]
  const title = post.title || '（无标题）'
  const timeLabel = published ? '发布于' : task?.status === 'pending' ? '计划于' : task ? '任务时间' : '更新于'
  return (
    <li className="space-y-2 py-5">
      <Dialog>
        <DialogTrigger asChild>
          <button
            type="button"
            aria-label={`查看稿件：${title}，${published ? '已发布' : status.label}`}
            className="group block w-full cursor-pointer space-y-2 rounded-md text-left focus-visible:ring-2 focus-visible:ring-ring"
          >
            <span className="flex items-start justify-between gap-3">
              <span className="line-clamp-2 min-w-0 text-[15px] font-semibold wrap-anywhere group-hover:text-primary group-hover:underline">
                {title}
              </span>
              <StatusBadge {...status} label={published ? '已发布' : status.label} />
            </span>
            <span className="line-clamp-2 text-sm leading-relaxed wrap-anywhere text-muted-foreground">
              {post.body || '暂无正文'}
            </span>
          </button>
        </DialogTrigger>
        <DialogContent className="max-h-[85dvh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader className="min-w-0 pr-6 text-left">
            <DialogTitle className="leading-snug wrap-anywhere">{title}</DialogTitle>
            <DialogDescription>稿件更新于 {formatDateTime(post.updated_at)}</DialogDescription>
          </DialogHeader>
          <p className="min-w-0 text-sm leading-7 wrap-anywhere whitespace-pre-wrap">{post.body || '暂无正文'}</p>
          {history.length > 0 && (
            <section className="min-w-0 space-y-3 border-t pt-4">
              <h3 className="text-sm font-semibold">本账号的发布记录</h3>
              {history.map((item) => (
                <div key={item.id} className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                  <StatusBadge {...taskStatusMeta[item.status]} />
                  <time>{formatDateTime(taskTime(item))}</time>
                  {item.status === 'success' && <OriginalLink url={item.remote_url} />}
                  {item.status === 'failed' && item.error && <p className="w-full wrap-anywhere text-destructive">{item.error}</p>}
                </div>
              ))}
            </section>
          )}
        </DialogContent>
      </Dialog>
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
        <time dateTime={date}>{timeLabel} {formatDateTime(date)}</time>
        <OriginalLink url={published?.remote_url} />
      </div>
    </li>
  )
}

function Articles({ articles }: Pick<Details, 'articles'>) {
  const [filter, setFilter] = useState('全部')
  const visible = articles?.filter((item) => filter === '全部' || !!item.published === (filter === '已发布'))
  return (
    <DataCard
      title="账号发文"
      count={articles?.length}
      description="工作台内关联的稿件，点击可查看正文和发布记录"
      className="min-w-0"
    >
      {!articles ? (
        <p role="alert" className="px-6 py-8 text-sm text-destructive">发文加载失败，请刷新重试。</p>
      ) : articles.length === 0 ? (
        <div className="px-6 py-12 text-center">
          <FileText className="mx-auto mb-3 size-6 text-muted-foreground" />
          <p className="text-sm font-medium">还没有关联的稿件</p>
          <p className="mt-2 text-xs text-muted-foreground">这里展示本账号的创作稿件和发布任务，不含仅在平台发布的历史文章。</p>
        </div>
      ) : (
        <>
          <div className="flex gap-1 border-b px-4 py-2" role="group" aria-label="筛选发文">
            {['全部', '已发布', '未发布'].map((label) => (
              <Button key={label} size="sm" variant={filter === label ? 'secondary' : 'ghost'}
                aria-pressed={filter === label} onClick={() => setFilter(label)}>
                {label}
              </Button>
            ))}
          </div>
          {visible?.length ? (
            <ul className="divide-y px-5 sm:px-6">
              {visible.map((article) => <ArticleRow key={article.post.id} article={article} />)}
            </ul>
          ) : (
            <p className="py-10 text-center text-sm text-muted-foreground">没有符合条件的稿件</p>
          )}
        </>
      )}
    </DataCard>
  )
}

function Staff({ team }: Pick<Details, 'team'>) {
  return (
    <DataCard
      title="AI 员工"
      count={typeof team === 'object' ? team.hires.length : undefined}
      description="本账号的创作团队"
      contentClassName="px-5 sm:px-6"
    >
      {team === 'disabled' ? (
        <p className="py-6 text-sm text-muted-foreground">创作工作室未启用，暂时无法查看员工。</p>
      ) : team === 'error' ? (
        <p role="alert" className="py-6 text-sm text-destructive">员工信息加载失败，请刷新重试。</p>
      ) : (
        <>
          {team.hires.length === 0 ? (
            <p className="py-6 text-sm text-muted-foreground">暂未雇佣员工，可在「创作 → 员工市场」为此账号雇佣。</p>
          ) : (
            <ul className="divide-y">
              {team.hires.map((hire) => (
                <li key={hire.id} className="space-y-3 py-5">
                  <div className="flex items-center gap-3">
                    <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-accent text-primary">
                      <Bot className="size-5" />
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="text-sm font-semibold wrap-anywhere">{hire.name}</p>
                      <p className="mt-0.5 text-xs wrap-anywhere text-muted-foreground">{hire.role}</p>
                    </div>
                    <StatusBadge label={hire.ready ? '已就绪' : '未就绪'} tone={hire.ready ? 'success' : 'warning'} />
                  </div>
                  <div className="flex flex-wrap gap-1.5 text-xs text-muted-foreground">
                    {hire.skills?.map((skill) => (
                      <span key={skill.id} className="rounded-md bg-muted px-2 py-1 wrap-anywhere">{skill.name}</span>
                    ))}
                    {!!hire.mcp?.length && <span className="rounded-md border px-2 py-1">{hire.mcp.length} 个 MCP</span>}
                  </div>
                </li>
              ))}
            </ul>
          )}
          <section className="border-t py-5">
            <h3 className="text-sm font-semibold">创作定位</h3>
            <p className="mt-2 text-sm leading-relaxed wrap-anywhere whitespace-pre-wrap text-muted-foreground">
              {team.positioning || '暂未设置创作定位'}
            </p>
          </section>
        </>
      )}
    </DataCard>
  )
}

function AccountDetails({ account, articles, team }: Details) {
  const counters = account.meta?.stats
  const published = articles?.filter((a) => a.published).length
  const hires = typeof team === 'object' ? team.hires : null
  const stats: Stat[] = [
    {
      label: '粉丝', icon: Users, tone: 'primary', value: counters ? formatNumber(counters.followers) : '—',
      hint: counters ? `关注 ${formatNumber(counters.following)}` : '暂无平台数据',
    },
    {
      label: '平台累计发文', icon: FileText, tone: 'info', value: counters ? formatNumber(counters.posts) : '—',
      hint: counters?.fetched_at ? `${formatRelative(counters.fetched_at)}同步` : '平台统计',
    },
    {
      label: '工作台已发布', icon: Send, tone: 'success', value: published ?? '—',
      hint: articles ? `共关联 ${articles.length} 篇稿件` : '暂时无法统计',
    },
    {
      label: 'AI 员工', icon: Bot, tone: 'warning', value: hires?.length ?? '—',
      hint: hires ? `${hires.filter((h) => h.ready).length} 位已就绪` : team === 'disabled' ? '创作未启用' : '暂时无法统计',
    },
  ]
  return (
    <>
      <header className="flex items-center gap-4 border-b pb-6">
        <AccountAvatar account={account} />
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="font-display text-2xl font-bold tracking-tight wrap-anywhere sm:text-3xl">{account.display_name}</h1>
            <StatusBadge {...accountStatusMeta[account.status]} />
          </div>
          <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1.5"><PlatformMark platform={account.platform} />{platformLabel[account.platform]}</span>
            {account.meta?.platform_uid && (
              <span className="font-mono wrap-anywhere">
                {account.meta.platform_uid.startsWith('@') ? account.meta.platform_uid : `@${account.meta.platform_uid}`}
              </span>
            )}
            <span>最近登录 {formatRelative(account.last_login_at)}</span>
          </div>
        </div>
      </header>
      <StatGrid stats={stats} />
      <div className="grid items-start gap-5 md:grid-cols-[minmax(0,3fr)_minmax(18rem,2fr)]">
        <Articles articles={articles} />
        <Staff team={team} />
      </div>
    </>
  )
}

function ManageAccount({ id }: { id: string }) {
  const [details, setDetails] = useState<Details | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [revision, setRevision] = useState(0)

  useEffect(() => {
    let active = true
    setLoading(true)
    setError('')
    loadDetails(id)
      .then((result) => { if (active) setDetails(result) })
      .catch((err) => {
        if (!active) return
        const missing = [400, 404].includes(err.response?.status)
        if (missing) setDetails(null)
        setError(missing ? '账号不存在或已删除。' : '账号加载失败，请刷新重试。')
      })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [id, revision])

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-sm">
          <Link to="/accounts" className="inline-flex items-center gap-1.5 text-muted-foreground hover:text-primary">
            <ArrowLeft className="size-4" />账号列表
          </Link>
          <span aria-hidden className="text-muted-foreground/50">/</span>
          <span className="font-medium">账号管理</span>
        </div>
        <Button variant="outline" size="sm" disabled={loading} onClick={() => setRevision((n) => n + 1)}>
          {loading ? <Loader2 className="animate-spin" /> : <RefreshCw />}刷新
        </Button>
      </div>
      {error && <p role="alert" className="rounded-xl border bg-card p-6 text-sm text-destructive">{error}</p>}
      {details ? <AccountDetails {...details} /> : loading && (
        <div role="status" aria-label="正在加载账号" className="space-y-5">
          <Skeleton className="h-20 w-64" />
          <Skeleton className="h-32 w-full" />
          <Skeleton className="h-72 w-full" />
        </div>
      )}
    </div>
  )
}

export default function AccountManagePage() {
  const { accountId = '' } = useParams()
  return <ManageAccount key={accountId} id={accountId} />
}
