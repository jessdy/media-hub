import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { toast } from 'sonner'
import { Archive, FilePen, FileText, Loader2, Pencil, Plus, RefreshCw, Send, Trash2 } from 'lucide-react'
import { api, type Post } from '@/api/client'
import { formatDateTime, formatNumber, formatRelative } from '@/lib/format'
import { DataCard } from '@/components/shared/DataCard'
import { PageHeader } from '@/components/shared/PageHeader'
import { StatGrid, type Stat } from '@/components/shared/StatGrid'
import { StatusBadge, postStatusMeta } from '@/components/shared/StatusBadge'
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
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

const COLS = 5

export default function PostsPage() {
  const [rows, setRows] = useState<Post[]>([])
  const [loading, setLoading] = useState(true)
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<Post | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Post | null>(null)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [status, setStatus] = useState('draft')

  const load = async () => {
    setLoading(true)
    try {
      const { data } = await api.get<Post[]>('/posts')
      setRows(data)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { load() }, [])

  const stats = useMemo<Stat[]>(() => {
    const count = (s: Post['status']) => rows.filter((r) => r.status === s).length
    const ready = count('ready')
    return [
      { label: '全部内容', value: rows.length, hint: '统一内容稿', icon: FileText, tone: 'primary' },
      { label: '草稿', value: count('draft'), hint: '仍在编辑中', icon: FilePen, tone: 'neutral' },
      { label: '可发布', value: ready, hint: ready ? '可加入发布调度' : '暂无待发内容', icon: Send, tone: 'success' },
      { label: '已归档', value: count('archived'), hint: '不再参与发布', icon: Archive, tone: 'info' },
    ]
  }, [rows])

  const openCreate = () => {
    setEditing(null)
    setTitle('')
    setBody('')
    setStatus('draft')
    setOpen(true)
  }

  const openEdit = (row: Post) => {
    setEditing(row)
    setTitle(row.title)
    setBody(row.body)
    setStatus(row.status)
    setOpen(true)
  }

  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (!title.trim() || !body.trim()) {
      toast.error('请填写标题与正文')
      return
    }
    const payload = {
      title: title.trim(),
      body,
      status,
      media_paths: [],
      platform_fields: {},
    }
    if (editing) {
      await api.put(`/posts/${editing.id}`, payload)
      toast.success('已更新')
    } else {
      await api.post('/posts', payload)
      toast.success('已创建')
    }
    setOpen(false)
    load()
  }

  const initialLoading = loading && rows.length === 0

  return (
    <div className="space-y-6">
      <PageHeader
        index="02"
        eyebrow="Content"
        title="内容"
        description="一份统一内容稿，发布时按账号落到各平台适配器。"
        actions={
          <>
            <Button variant="outline" onClick={load} disabled={loading}>
              {loading ? <Loader2 className="animate-spin" /> : <RefreshCw />}
              刷新
            </Button>
            <Button onClick={openCreate}>
              <Plus />
              新建内容
            </Button>
          </>
        }
      />

      <StatGrid stats={stats} loading={initialLoading} />

      <DataCard title="内容列表" description="草稿、可发布与归档" count={initialLoading ? undefined : rows.length}>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>内容</TableHead>
              <TableHead>状态</TableHead>
              <TableHead className="text-right">字数</TableHead>
              <TableHead>更新时间</TableHead>
              <TableHead className="text-right">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {initialLoading ? (
              <TableSkeleton cols={COLS} />
            ) : rows.length === 0 ? (
              <TableEmpty
                cols={COLS}
                icon={FileText}
                title="还没有内容"
                description="先写一篇内容稿，再到调度页把它发布到各个账号。"
                action={<Button size="sm" onClick={openCreate}><Plus />新建内容</Button>}
              />
            ) : rows.map((row) => (
              <TableRow key={row.id}>
                <TableCell className="whitespace-normal">
                  <div className="max-w-[440px]">
                    <div className="truncate font-medium">{row.title}</div>
                    <div className="mt-0.5 truncate text-xs text-muted-foreground">{row.body}</div>
                  </div>
                </TableCell>
                <TableCell>
                  <StatusBadge {...postStatusMeta[row.status]} />
                </TableCell>
                <TableCell className="text-right font-mono text-xs text-muted-foreground tabular-nums">
                  {formatNumber(row.body.length)}
                </TableCell>
                <TableCell className="text-sm text-muted-foreground" title={formatDateTime(row.updated_at)}>
                  {formatRelative(row.updated_at)}
                </TableCell>
                <TableCell>
                  <div className="flex items-center justify-end gap-1">
                    <Button size="sm" variant="outline" onClick={() => openEdit(row)}>
                      <Pencil />
                      编辑
                    </Button>
                    <Button
                      size="icon-sm"
                      variant="ghost"
                      className="text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
                      aria-label={`删除 ${row.title}`}
                      onClick={() => { setDeleteTarget(row); setDeleteOpen(true) }}
                    >
                      <Trash2 />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </DataCard>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-2xl">
          <form onSubmit={save} className="space-y-4">
            <DialogHeader>
              <DialogTitle className="font-display text-xl">{editing ? '编辑内容' : '新建内容'}</DialogTitle>
              <DialogDescription>标题与正文会按平台规则适配后发布。</DialogDescription>
            </DialogHeader>
            <div className="space-y-2">
              <Label htmlFor="post_title">标题</Label>
              <Input id="post_title" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="一句话说清这篇内容" />
            </div>
            <div className="space-y-2">
              <div className="flex items-baseline justify-between">
                <Label htmlFor="post_body">正文</Label>
                <span className="font-mono text-[11px] text-muted-foreground tabular-nums">{formatNumber(body.length)} 字</span>
              </div>
              <Textarea id="post_body" rows={10} className="max-h-[50vh] min-h-48 leading-relaxed" value={body} onChange={(e) => setBody(e.target.value)} />
            </div>
            <div className="space-y-2">
              <Label>状态</Label>
              <Select value={status} onValueChange={setStatus}>
                <SelectTrigger className="w-full sm:w-48">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="draft">草稿</SelectItem>
                  <SelectItem value="ready">可发布</SelectItem>
                  <SelectItem value="archived">归档</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)}>取消</Button>
              <Button type="submit">保存</Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <AlertDialog open={deleteOpen} onOpenChange={setDeleteOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>删除「{deleteTarget?.title}」？</AlertDialogTitle>
            <AlertDialogDescription>内容删除后无法恢复。</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>取消</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={async () => {
                if (!deleteTarget) return
                await api.delete(`/posts/${deleteTarget.id}`)
                toast.success('已删除')
                load()
              }}
            >
              删除
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
