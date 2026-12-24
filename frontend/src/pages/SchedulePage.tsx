import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { toast } from 'sonner'
import {
  Ban,
  CalendarClock,
  CircleAlert,
  CircleCheck,
  ExternalLink,
  Hourglass,
  Loader2,
  Plus,
  Radio,
  RefreshCw,
  RotateCcw,
} from 'lucide-react'
import { api, type Account, type Post, type PublishTask, type StudioSchedule, platformLabel } from '@/api/client'
import { formatDateTime } from '@/lib/format'
import { DataCard } from '@/components/shared/DataCard'
import { PageHeader } from '@/components/shared/PageHeader'
import { PlatformMark } from '@/components/shared/PlatformBadge'
import { StatGrid, type Stat } from '@/components/shared/StatGrid'
import { StatusBadge, taskStatusMeta } from '@/components/shared/StatusBadge'
import { TableEmpty, TableSkeleton } from '@/components/shared/TableState'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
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

function toLocalInputValue(d = new Date()) {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function scheduleKindLabel(kind: string, rrule?: string) {
  switch (kind) {
    case 'daily':
      return '每天'
    case 'rrule':
      return '重复'
    case 'once':
      return '一次'
    case 'timer':
      return rrule || '主机定时'
    default:
      return kind || '—'
  }
}

function scheduleRunMeta(status?: string) {
  switch (status) {
    case 'success':
      return { label: '成功', tone: 'success' as const }
    case 'failed':
      return { label: '失败', tone: 'danger' as const }
    case 'running':
      return { label: '执行中', tone: 'info' as const, pulse: true }
    case 'skipped':
      return { label: '未发布', tone: 'warning' as const }
    case 'completed':
      return { label: '已完成', tone: 'info' as const }
    case 'delivered':
      return { label: '已触发', tone: 'neutral' as const }
    case 'none':
      return { label: '尚未执行', tone: 'neutral' as const }
    default:
      return { label: status || '未知', tone: 'neutral' as const }
  }
}

function scheduleStatusMeta(status: string) {
  switch (status) {
    case 'active':
      return { label: '启用', tone: 'success' as const }
    case 'paused':
      return { label: '暂停', tone: 'warning' as const }
    case 'cancelled':
    case 'canceled':
      return { label: '已取消', tone: 'neutral' as const }
    case 'inactive':
    case 'ended':
      return { label: '已结束', tone: 'neutral' as const }
    default:
      return { label: status || '未知', tone: 'neutral' as const }
  }
}

function shortUrl(url: string) {
  try {
    const u = new URL(url)
    return u.host + (u.pathname === '/' ? '' : u.pathname)
  } catch {
    return url
  }
}

export default function SchedulePage() {
  const [rows, setRows] = useState<PublishTask[]>([])
  const [schedules, setSchedules] = useState<StudioSchedule[]>([])
  const [selectedSchedule, setSelectedSchedule] = useState<StudioSchedule | null>(null)
  const [scheduleDialogOpen, setScheduleDialogOpen] = useState(false)
  const [accounts, setAccounts] = useState<Account[]>([])
  const [posts, setPosts] = useState<Post[]>([])
  const [loading, setLoading] = useState(true)
  const [open, setOpen] = useState(false)
  const [postId, setPostId] = useState('')
  const [accountId, setAccountId] = useState('')
  const [scheduledAt, setScheduledAt] = useState(toLocalInputValue())

  const load = async () => {
    setLoading(true)
    try {
      const [t, a, p, s] = await Promise.all([
        api.get<PublishTask[]>('/publish-tasks'),
        api.get<Account[]>('/accounts'),
        api.get<Post[]>('/posts'),
        api.get<StudioSchedule[]>('/studio/schedules'),
      ])
      const nextSchedules = s.data ?? []
      setRows(t.data)
      setAccounts(a.data)
      setPosts(p.data)
      setSchedules(nextSchedules)
      setSelectedSchedule((current) => current ? nextSchedules.find((item) => item.id === current.id) ?? current : current)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { load() }, [])

  const stats = useMemo<Stat[]>(() => {
    const count = (s: PublishTask['status']) => rows.filter((r) => r.status === s).length
    const pending = count('pending')
    const running = count('running')
    const success = count('success')
    const failed = count('failed')
    const cancelled = count('cancelled')
    const finished = success + failed
    return [
      { label: '待执行', value: pending, hint: pending ? '到点后自动发布' : '队列里没有待发任务', icon: Hourglass, tone: 'warning' },
      { label: '执行中', value: running, hint: running ? 'Worker 正在处理' : '当前没有运行中的任务', icon: Radio, tone: 'info' },
      { label: '成功', value: success, hint: finished ? `成功率 ${Math.round((success / finished) * 100)}%` : '暂无已完成任务', icon: CircleCheck, tone: 'success' },
      { label: '失败', value: failed, hint: cancelled ? `另有 ${cancelled} 个已取消` : failed ? '可在列表中重试' : '没有失败任务', icon: CircleAlert, tone: 'danger' },
    ]
  }, [rows])

  const openCreate = () => setOpen(true)

  const create = async (e: FormEvent) => {
    e.preventDefault()
    if (!postId || !accountId || !scheduledAt) {
      toast.error('请完整填写任务')
      return
    }
    await api.post('/publish-tasks', {
      post_id: postId,
      account_id: accountId,
      scheduled_at: new Date(scheduledAt).toISOString(),
    })
    toast.success('任务已创建')
    setOpen(false)
    setPostId('')
    setAccountId('')
    setScheduledAt(toLocalInputValue())
    load()
  }

  const initialLoading = loading && rows.length === 0
  const studioSchedules = schedules.filter((item) => item.source !== 'host')
  const hostSchedules = schedules.filter((item) => item.source === 'host')
  const selectedRuns = selectedSchedule?.runs ?? []

  return (
    <div className="space-y-6">
      <PageHeader
        index="03"
        eyebrow="Schedule"
        title="发布调度"
        description="把内容定时发布到指定账号，失败的任务可以直接重试。"
        actions={
          <>
            <Button variant="outline" onClick={load} disabled={loading}>
              {loading ? <Loader2 className="animate-spin" /> : <RefreshCw />}
              刷新
            </Button>
            <Button onClick={openCreate}>
              <Plus />
              新建任务
            </Button>
          </>
        }
      />

      <StatGrid stats={stats} loading={initialLoading} />

      <ScheduleTaskCard
        title="工作室定时任务"
        description="创作里已经登记的定时任务。点击任务可查看执行情况。"
        emptyTitle="还没有工作室定时任务"
        emptyDescription="在创作里创建的定时任务会出现在这里。"
        items={studioSchedules}
        loading={loading}
        onOpen={(item) => {
          setSelectedSchedule(item)
          setScheduleDialogOpen(true)
        }}
      />

      <DataCard title="任务队列" description="按计划时间执行的发布任务" count={initialLoading ? undefined : rows.length}>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>内容</TableHead>
              <TableHead>账号</TableHead>
              <TableHead>计划时间</TableHead>
              <TableHead>状态</TableHead>
              <TableHead>结果</TableHead>
              <TableHead className="text-right">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {initialLoading ? (
              <TableSkeleton cols={COLS} />
            ) : rows.length === 0 ? (
              <TableEmpty
                cols={COLS}
                icon={CalendarClock}
                title="还没有发布任务"
                description="选择一篇内容和一个账号，设定时间即可排入队列。"
                action={<Button size="sm" onClick={openCreate}><Plus />新建任务</Button>}
              />
            ) : rows.map((r) => (
              <TableRow key={r.id}>
                <TableCell>
                  <div className="max-w-[240px] truncate font-medium">{r.post_title || '（无标题）'}</div>
                </TableCell>
                <TableCell>
                  <div className="flex items-center gap-2.5">
                    <PlatformMark platform={r.account_platform} />
                    <div className="min-w-0">
                      <div className="max-w-[160px] truncate text-sm">{r.account_name || '—'}</div>
                      <div className="text-[11px] text-muted-foreground">
                        {r.account_platform ? platformLabel[r.account_platform] : ''}
                      </div>
                    </div>
                  </div>
                </TableCell>
                <TableCell className="font-mono text-xs text-muted-foreground tabular-nums">
                  {formatDateTime(r.scheduled_at)}
                </TableCell>
                <TableCell>
                  <StatusBadge {...taskStatusMeta[r.status]} />
                </TableCell>
                <TableCell>
                  {r.remote_url ? (
                    <a
                      className="inline-flex max-w-[240px] items-center gap-1 text-xs text-primary underline-offset-4 hover:underline"
                      href={r.remote_url}
                      target="_blank"
                      rel="noreferrer"
                      title={r.remote_url}
                    >
                      <span className="truncate">{shortUrl(r.remote_url)}</span>
                      <ExternalLink className="size-3 shrink-0" />
                    </a>
                  ) : r.error ? (
                    <span className="block max-w-[240px] truncate text-xs text-destructive" title={r.error}>
                      {r.error}
                    </span>
                  ) : (
                    <span className="text-xs text-muted-foreground">—</span>
                  )}
                </TableCell>
                <TableCell>
                  <div className="flex min-h-8 items-center justify-end gap-1">
                    {(r.status === 'failed' || r.status === 'cancelled') && (
                      <Button size="sm" variant="outline" onClick={async () => {
                        await api.post(`/publish-tasks/${r.id}/retry`)
                        toast.success('已重试')
                        load()
                      }}>
                        <RotateCcw />
                        重试
                      </Button>
                    )}
                    {r.status === 'pending' && (
                      <Button
                        size="sm"
                        variant="ghost"
                        className="text-destructive hover:bg-destructive/10 hover:text-destructive"
                        onClick={async () => {
                          await api.post(`/publish-tasks/${r.id}/cancel`)
                          load()
                        }}
                      >
                        <Ban />
                        取消
                      </Button>
                    )}
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </DataCard>

      {hostSchedules.length > 0 ? (
        <ScheduleTaskCard
          title="主机定时任务"
          description="主机上已经启用的定时任务。点击任务可查看执行情况。"
          emptyTitle="还没有主机定时任务"
          emptyDescription="主机上启用的定时任务会出现在这里。"
          items={hostSchedules}
          loading={loading}
          onOpen={(item) => {
            setSelectedSchedule(item)
            setScheduleDialogOpen(true)
          }}
        />
      ) : null}

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <form onSubmit={create} className="space-y-4">
            <DialogHeader>
              <DialogTitle className="font-display text-xl">新建发布任务</DialogTitle>
              <DialogDescription>到达计划时间后由 Worker 自动执行。</DialogDescription>
            </DialogHeader>
            <div className="space-y-2">
              <Label>内容</Label>
              <Select value={postId} onValueChange={setPostId}>
                <SelectTrigger className="w-full">
                  <SelectValue placeholder="选择内容" />
                </SelectTrigger>
                <SelectContent>
                  {posts.map((p) => (
                    <SelectItem key={p.id} value={p.id}>{p.title || p.id}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label>账号</Label>
              <Select value={accountId} onValueChange={setAccountId}>
                <SelectTrigger className="w-full">
                  <SelectValue placeholder="选择账号" />
                </SelectTrigger>
                <SelectContent>
                  {accounts.map((a) => (
                    <SelectItem key={a.id} value={a.id}>
                      <span className="inline-flex items-center gap-2">
                        <PlatformMark platform={a.platform} />
                        {a.display_name}
                        <span className="text-muted-foreground">· {platformLabel[a.platform]}</span>
                      </span>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label htmlFor="scheduled_at">计划时间</Label>
              <Input id="scheduled_at" type="datetime-local" value={scheduledAt} onChange={(e) => setScheduledAt(e.target.value)} />
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)}>取消</Button>
              <Button type="submit">创建</Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={scheduleDialogOpen} onOpenChange={setScheduleDialogOpen}>
        <DialogContent className="sm:max-w-xl">
          <DialogHeader>
            <DialogTitle className="font-display text-xl">{selectedSchedule?.title || '执行情况'}</DialogTitle>
            <DialogDescription>
              {selectedSchedule?.account_name ? `${selectedSchedule.account_name} · ` : ''}
              下次执行 {selectedSchedule?.scheduled_at ? formatDateTime(selectedSchedule.scheduled_at) : '—'}
            </DialogDescription>
          </DialogHeader>
          {selectedRuns.length === 0 ? (
            <p className="text-sm text-muted-foreground">还没有执行记录。</p>
          ) : (
            <div className="max-h-[60vh] space-y-3 overflow-y-auto">
              {selectedRuns.map((run, index) => (
                <div key={`${selectedSchedule?.id}-${run.finished_at || run.scheduled_at || index}`} className="rounded-lg border px-3 py-2.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-xs text-muted-foreground tabular-nums">
                      {formatDateTime(run.finished_at || run.scheduled_at)}
                    </span>
                    <StatusBadge {...scheduleRunMeta(run.status)} />
                  </div>
                  <p className="mt-1.5 text-sm text-muted-foreground">{run.summary || '—'}</p>
                </div>
              ))}
            </div>
          )}
        </DialogContent>
      </Dialog>
    </div>
  )
}

function ScheduleTaskCard({
  title,
  description,
  emptyTitle,
  emptyDescription,
  items,
  loading,
  onOpen,
}: {
  title: string
  description: string
  emptyTitle: string
  emptyDescription: string
  items: StudioSchedule[]
  loading: boolean
  onOpen: (item: StudioSchedule) => void
}) {
  return (
    <DataCard title={title} description={description} count={loading && items.length === 0 ? undefined : items.length}>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>任务</TableHead>
            <TableHead>账号</TableHead>
            <TableHead>下次执行</TableHead>
            <TableHead>最近执行</TableHead>
            <TableHead>执行情况</TableHead>
            <TableHead>周期</TableHead>
            <TableHead>状态</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {loading && items.length === 0 ? (
            <TableSkeleton cols={7} />
          ) : items.length === 0 ? (
            <TableEmpty
              cols={7}
              icon={CalendarClock}
              title={emptyTitle}
              description={emptyDescription}
            />
          ) : items.map((item) => (
            <TableRow key={item.id} className="cursor-pointer" onClick={() => onOpen(item)}>
              <TableCell>
                <div className="max-w-[280px] truncate font-medium">{item.title}</div>
              </TableCell>
              <TableCell>
                {item.account_name ? (
                  <div className="flex items-center gap-2.5">
                    {item.platform ? <PlatformMark platform={item.platform} /> : null}
                    <div className="min-w-0">
                      <div className="max-w-[160px] truncate text-sm">{item.account_name}</div>
                      <div className="text-[11px] text-muted-foreground">
                        {item.platform ? platformLabel[item.platform] : ''}
                      </div>
                    </div>
                  </div>
                ) : (
                  <span className="text-sm text-muted-foreground">—</span>
                )}
              </TableCell>
              <TableCell className="font-mono text-xs text-muted-foreground tabular-nums">
                {item.scheduled_at ? formatDateTime(item.scheduled_at) : '—'}
              </TableCell>
              <TableCell className="font-mono text-xs text-muted-foreground tabular-nums">
                {item.last_run_at ? formatDateTime(item.last_run_at) : '—'}
              </TableCell>
              <TableCell>
                <div className="space-y-1">
                  <StatusBadge {...scheduleRunMeta(item.last_result)} />
                  {item.last_summary ? (
                    <div className="max-w-[220px] truncate text-[11px] text-muted-foreground" title={item.last_summary}>
                      {item.last_summary}
                    </div>
                  ) : null}
                </div>
              </TableCell>
              <TableCell className="max-w-[180px] truncate text-xs text-muted-foreground" title={item.rrule}>
                {scheduleKindLabel(item.kind, item.rrule)}
              </TableCell>
              <TableCell>
                <StatusBadge {...scheduleStatusMeta(item.status)} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </DataCard>
  )
}
