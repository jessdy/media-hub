import { useEffect, useMemo, useState } from 'react'
import { toast } from 'sonner'
import { BarChart3, Eye, FileText, Loader2, RefreshCw, Sparkles } from 'lucide-react'
import { api, type Account, type MetricsSnapshot, platformLabel } from '@/api/client'
import { formatNumber } from '@/lib/format'
import { aggregateDaily, flattenAccountDays, metricSeries as series } from '@/lib/metrics'
import { DailyActivityChart } from '@/components/shared/DailyActivityChart'
import { DataCard } from '@/components/shared/DataCard'
import { PageHeader } from '@/components/shared/PageHeader'
import { PlatformMark } from '@/components/shared/PlatformBadge'
import { StatGrid, type Stat } from '@/components/shared/StatGrid'
import { TableEmpty, TableSkeleton } from '@/components/shared/TableState'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

const COLS = 6

function sumLast(days: ReturnType<typeof aggregateDaily>, key: 'posts_new' | 'views', n: number) {
  return days.slice(-n).reduce((acc, d) => acc + d[key], 0)
}

export default function AnalyticsPage() {
  const [accounts, setAccounts] = useState<Account[]>([])
  const [accountId, setAccountId] = useState<string>('all')
  const [rows, setRows] = useState<MetricsSnapshot[]>([])
  const [loading, setLoading] = useState(true)

  const loadAccounts = async () => {
    const { data } = await api.get<Account[]>('/accounts')
    setAccounts(data)
  }

  const loadMetrics = async (id?: string) => {
    setLoading(true)
    try {
      const { data } = await api.get<MetricsSnapshot[]>('/metrics', {
        params: id && id !== 'all' ? { account_id: id } : {},
      })
      setRows(data)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadAccounts()
    loadMetrics()
  }, [])

  const accountById = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts])

  const chartData = useMemo(() => aggregateDaily(rows), [rows])
  const accountDays = useMemo(() => flattenAccountDays(rows), [rows])

  const stats = useMemo<Stat[]>(() => {
    const latest = chartData.at(-1)
    const fallback = latest ? `快照 ${latest.date}` : '暂无快照'
    const value = (n?: number) => (n === undefined ? '—' : formatNumber(n))
    return [
      {
        label: '当日发帖',
        value: value(latest?.posts_new),
        hint: latest ? `${fallback} · 合计` : fallback,
        icon: FileText,
        tone: 'primary',
      },
      {
        label: '当日阅读',
        value: value(latest?.views),
        hint: latest ? `${fallback} · 合计` : fallback,
        icon: Eye,
        tone: 'warning',
      },
      {
        label: '近 7 日发帖',
        value: chartData.length ? formatNumber(sumLast(chartData, 'posts_new', 7)) : '—',
        hint: '按日发帖合计',
        icon: FileText,
        tone: 'info',
      },
      {
        label: '近 7 日阅读',
        value: chartData.length ? formatNumber(sumLast(chartData, 'views', 7)) : '—',
        hint: '按日阅读合计',
        icon: Eye,
        tone: 'neutral',
      },
    ]
  }, [chartData])

  const collect = async () => {
    await api.post('/metrics/collect', accountId !== 'all' ? { account_id: accountId } : {})
    toast.success('已触发采数任务')
    setTimeout(() => loadMetrics(accountId), 2500)
  }

  const initialLoading = loading && rows.length === 0
  const scope = accountId === 'all' ? '全部账号合计' : accountById.get(accountId)?.display_name ?? '所选账号'

  return (
    <div className="space-y-6">
      <PageHeader
        index="04"
        eyebrow="Analytics"
        title="数据看板"
        description="按账号展示每日发帖数与阅读数，支持定时采集与手动采数。"
        actions={
          <>
            <Select value={accountId} onValueChange={(v) => { setAccountId(v); loadMetrics(v) }}>
              <SelectTrigger className="w-[220px] bg-card" aria-label="筛选账号">
                <SelectValue placeholder="全部账号" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">全部账号</SelectItem>
                {accounts.map((a) => (
                  <SelectItem key={a.id} value={a.id}>
                    <span className="inline-flex items-center gap-2">
                      <PlatformMark platform={a.platform} />
                      {a.display_name}
                    </span>
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Button variant="outline" onClick={() => loadMetrics(accountId)} disabled={loading}>
              {loading ? <Loader2 className="animate-spin" /> : <RefreshCw />}
              刷新
            </Button>
            <Button onClick={collect}>
              <Sparkles />
              立即采数
            </Button>
          </>
        }
      />

      <StatGrid stats={stats} loading={initialLoading} />

      <DataCard
        title="每日发帖 / 阅读"
        description={`${scope} · 柱状为发帖，折线为阅读`}
        contentClassName="px-2 pt-5 pb-3 sm:px-4"
        action={
          <ul className="flex items-center gap-4 text-xs text-muted-foreground">
            {series.map((s) => (
              <li key={s.key} className="flex items-center gap-1.5">
                <span className="size-2 rounded-full" style={{ backgroundColor: s.color }} />
                {s.name}
              </li>
            ))}
          </ul>
        }
      >
        <div className="relative h-[320px]">
          {chartData.length === 0 && !initialLoading && (
            <div className="absolute inset-0 z-10 grid place-items-center text-sm text-muted-foreground">
              暂无趋势数据，点击「立即采数」生成快照
            </div>
          )}
          <DailyActivityChart data={chartData} />
        </div>
      </DataCard>

      <DataCard
        title="账号每日明细"
        description="每个账号每日发帖数与阅读数"
        count={initialLoading ? undefined : accountDays.length}
        delay={340}
      >
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>日期</TableHead>
              <TableHead>账号</TableHead>
              <TableHead className="text-right">发帖</TableHead>
              <TableHead className="text-right">阅读</TableHead>
              <TableHead className="text-right">累计发帖</TableHead>
              <TableHead className="text-right">粉丝</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {initialLoading ? (
              <TableSkeleton cols={COLS} />
            ) : accountDays.length === 0 ? (
              <TableEmpty
                cols={COLS}
                icon={BarChart3}
                title="还没有数据快照"
                description="账号登录后可手动采数，或等待定时任务自动采集。"
              />
            ) : (
              accountDays.map((r) => {
                const account = accountById.get(r.account_id)
                return (
                  <TableRow key={r.key}>
                    <TableCell className="font-mono text-xs text-muted-foreground tabular-nums">
                      {r.date}
                    </TableCell>
                    <TableCell>
                      {account ? (
                        <div className="flex items-center gap-2.5">
                          <PlatformMark platform={account.platform} />
                          <span className="max-w-[200px] truncate font-medium">{account.display_name}</span>
                          <span className="text-xs text-muted-foreground">{platformLabel[account.platform]}</span>
                        </div>
                      ) : (
                        <span className="font-mono text-xs text-muted-foreground" title={r.account_id}>
                          {r.account_id.slice(0, 8)}
                        </span>
                      )}
                    </TableCell>
                    <TableCell className="text-right tabular-nums font-medium">
                      {r.posts_new === 0 ? <span className="text-muted-foreground/60">0</span> : formatNumber(r.posts_new)}
                    </TableCell>
                    <TableCell className="text-right tabular-nums font-medium">
                      {r.views === 0 ? <span className="text-muted-foreground/60">0</span> : formatNumber(r.views)}
                    </TableCell>
                    <TableCell className="text-right tabular-nums text-muted-foreground">
                      {r.posts === 0 ? '—' : formatNumber(r.posts)}
                    </TableCell>
                    <TableCell className="text-right tabular-nums text-muted-foreground">
                      {r.followers === 0 ? '—' : formatNumber(r.followers)}
                    </TableCell>
                  </TableRow>
                )
              })
            )}
          </TableBody>
        </Table>
      </DataCard>
    </div>
  )
}
