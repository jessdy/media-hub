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
import { api, type Account, type Post, type PublishTask, platformLabel } from '@/api/client'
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
      const [t, a, p] = await Promise.all([
        api.get<PublishTask[]>('/publish-tasks'),
        api.get<Account[]>('/accounts'),
        api.get<Post[]>('/posts'),
      ])
      setRows(t.data)
      setAccounts(a.data)
      setPosts(p.data)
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
    </div>
  )
}
