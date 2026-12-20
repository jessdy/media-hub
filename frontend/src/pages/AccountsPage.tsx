import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import {
  ChartColumnIncreasing,
  CircleAlert,
  CircleCheck,
  Ellipsis,
  KeyRound,
  Loader2,
  LogIn,
  Plus,
  Power,
  RefreshCw,
  ScanSearch,
  Settings,
  Trash2,
  Users,
} from 'lucide-react'
import { api, type Account, type AccountStats, type Platform, platformLabel } from '@/api/client'
import { formatDateTime, formatNumber, formatRelative } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AccountAvatar } from '@/components/accounts/AccountAvatar'
import { LoginDialog, type LoginTarget } from '@/components/accounts/LoginDialog'
import { DataCard } from '@/components/shared/DataCard'
import { PageHeader } from '@/components/shared/PageHeader'
import { PlatformMark } from '@/components/shared/PlatformBadge'
import { StatGrid, type Stat } from '@/components/shared/StatGrid'
import { StatusBadge, accountStatusMeta } from '@/components/shared/StatusBadge'
import { Button } from '@/components/ui/button'
import { Card, CardFooter } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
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
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

const accountAction = 'gap-1 has-[>svg]:px-1.5'

export default function AccountsPage() {
  const [rows, setRows] = useState<Account[]>([])
  const [loading, setLoading] = useState(true)
  const [createOpen, setCreateOpen] = useState(false)
  const [credOpen, setCredOpen] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<Account | null>(null)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [current, setCurrent] = useState<Account | null>(null)
  const [loginTarget, setLoginTarget] = useState<LoginTarget | null>(null)
  const [creating, setCreating] = useState(false)
  const [syncingId, setSyncingId] = useState<string | null>(null)
  const [syncingAll, setSyncingAll] = useState(false)

  const [platform, setPlatform] = useState<Platform | ''>('')
  const [proxyUrl, setProxyUrl] = useState('')
  const [timezone, setTimezone] = useState('Asia/Shanghai')
  const [appId, setAppId] = useState('')
  const [appSecret, setAppSecret] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [apiSecret, setApiSecret] = useState('')
  const [apiProxy, setApiProxy] = useState('')

  const load = async () => {
    setLoading(true)
    try {
      const { data } = await api.get<Account[]>('/accounts')
      setRows(data)
    } catch (e: any) {
      toast.error(e?.response?.data?.error || '加载失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { load() }, [])

  const stats = useMemo<Stat[]>(() => {
    const total = rows.length
    const ok = rows.filter((r) => r.status === 'login_ok').length
    const abnormal = rows.filter((r) => r.status === 'expired' || r.status === 'disabled').length
    const platforms = new Set(rows.map((r) => r.platform)).size
    const fans = rows.reduce((sum, r) => sum + (r.meta?.stats?.followers ?? 0), 0)
    const withStats = rows.filter((r) => r.meta?.stats).length
    return [
      { label: '账号总数', value: total, hint: `覆盖 ${platforms} / ${Object.keys(platformLabel).length} 个平台`, icon: Users, tone: 'primary' },
      { label: '已登录', value: ok, hint: total ? `${Math.round((ok / total) * 100)}% 可直接发布` : '暂无账号', icon: CircleCheck, tone: 'success' },
      { label: '粉丝合计', value: fans, hint: withStats ? `已同步 ${withStats} 个账号` : '点击「同步数据」拉取', icon: ChartColumnIncreasing, tone: 'primary' },
      { label: '异常', value: abnormal, hint: abnormal ? '登录过期或已停用' : '没有异常账号', icon: CircleAlert, tone: 'danger' },
    ]
  }, [rows])

  const resetCreate = () => {
    setPlatform('')
    setProxyUrl('')
    setTimezone('Asia/Shanghai')
  }

  const openCreate = () => {
    resetCreate()
    setCreateOpen(true)
  }

  // Creating an account means logging into it: the account is only a
  // placeholder until the login window reports who logged in.
  const create = async (e: FormEvent) => {
    e.preventDefault()
    if (!platform) {
      toast.error('请选择平台')
      return
    }
    setCreating(true)
    try {
      const { data } = await api.post<Account>('/accounts', {
        platform,
        proxy_url: proxyUrl.trim() || undefined,
        timezone,
      })
      setCreateOpen(false)
      setLoginTarget({ account: data, isNew: true })
    } catch (err: any) {
      toast.error(err?.response?.data?.error || '创建账号失败')
    } finally {
      setCreating(false)
    }
  }

  const startLogin = (row: Account) => setLoginTarget({ account: row, isNew: false })

  const checkLogin = async (row: Account) => {
    const { data } = await api.post(`/accounts/${row.id}/login/check`)
    toast.message(data.ok ? '登录有效' : '未登录或已过期')
    load()
  }

  const refreshStats = async (row: Account) => {
    setSyncingId(row.id)
    try {
      const { data } = await api.post<{ followers: number; following: number; posts: number }>(
        `/accounts/${row.id}/stats/refresh`,
      )
      toast.success(
        `${row.display_name}：粉丝 ${formatNumber(data.followers)} · 关注 ${formatNumber(data.following)} · 发帖 ${formatNumber(data.posts)}`,
      )
      await load()
    } catch (e: any) {
      toast.error(e?.response?.data?.error || '同步账号数据失败')
    } finally {
      setSyncingId(null)
    }
  }

  const refreshAllStats = async () => {
    setSyncingAll(true)
    try {
      const { data } = await api.post<{ total: number; success: number }>('/accounts/stats/refresh')
      toast.success(`已同步 ${data.success}/${data.total} 个账号`)
      await load()
    } catch (e: any) {
      toast.error(e?.response?.data?.error || '批量同步失败')
    } finally {
      setSyncingAll(false)
    }
  }

  const stopSession = async (row: Account) => {
    await api.post(`/accounts/${row.id}/session/stop`)
    toast.success('会话已停止')
    load()
  }

  const openCreds = async (row: Account) => {
    setCurrent(row)
    setAppId(''); setAppSecret(''); setApiKey(''); setApiSecret(''); setApiProxy('')
    setCredOpen(true)
    try {
      const { data } = await api.get<{
        app_id?: string
        api_key?: string
        api_proxy?: string
        extra?: { api_proxy?: string }
      }>(`/accounts/${row.id}/credentials`)
      if (data?.app_id) setAppId(data.app_id)
      if (data?.api_key) setApiKey(data.api_key)
      const proxy = data?.api_proxy || data?.extra?.api_proxy || ''
      if (proxy) setApiProxy(proxy)
    } catch {
      // empty form is fine for first-time setup
    }
  }

  const saveCreds = async (e: FormEvent) => {
    e.preventDefault()
    if (!current) return
    await api.put(`/accounts/${current.id}/credentials`, {
      app_id: appId || undefined,
      app_secret: appSecret || undefined,
      api_key: apiKey || undefined,
      api_secret: apiSecret || undefined,
      api_proxy: apiProxy.trim(),
    })
    toast.success('凭证已保存')
    setCredOpen(false)
  }

  const initialLoading = loading && rows.length === 0

  return (
    <div className="space-y-6">
      <PageHeader
        index="01"
        eyebrow="Accounts"
        title="账号中台"
        description="五平台多账号统一管理，每个账号绑定独立的 Obscura 指纹与持久化会话。"
        actions={
          <>
            <Button variant="outline" onClick={load} disabled={loading || syncingAll}>
              {loading ? <Loader2 className="animate-spin" /> : <RefreshCw />}
              刷新
            </Button>
            <Button variant="outline" onClick={refreshAllStats} disabled={syncingAll || rows.length === 0}>
              {syncingAll ? <Loader2 className="animate-spin" /> : <ChartColumnIncreasing />}
              同步全部数据
            </Button>
            <Button onClick={openCreate}>
              <Plus />
              新增账号
            </Button>
          </>
        }
      />

      <StatGrid stats={stats} loading={initialLoading} />

      <DataCard
        title="账号列表"
        description="登录态、账号数据与会话"
        count={initialLoading ? undefined : rows.length}
        contentClassName="px-4 py-4"
      >
        {initialLoading ? (
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {Array.from({ length: 6 }, (_, i) => (
              <Card key={i} className="gap-0 overflow-hidden py-0 shadow-none">
                <Skeleton className="h-1 rounded-none" />
                <div className="px-4 pt-3 pb-3">
                  <div className="flex items-start gap-3">
                    <Skeleton className="size-12 shrink-0 rounded-full" />
                    <div className="min-w-0 flex-1 space-y-2">
                      <div className="flex items-center gap-2">
                        <Skeleton className="h-4 w-28" />
                        <Skeleton className="ml-auto h-5 w-14 rounded-full" />
                      </div>
                      <Skeleton className="h-3 w-36" />
                    </div>
                  </div>
                  <div className="mt-3 grid grid-cols-3 gap-2">
                    <Skeleton className="h-4 w-14" />
                    <Skeleton className="h-4 w-14" />
                    <Skeleton className="h-4 w-14" />
                  </div>
                  <Skeleton className="mt-2 h-3 w-36" />
                </div>
                <div className="flex items-center justify-between border-t px-4 py-2.5">
                  <Skeleton className="h-8 w-36" />
                  <Skeleton className="size-8 rounded-md" />
                </div>
              </Card>
            ))}
          </div>
        ) : rows.length === 0 ? (
          <div className="flex flex-col items-center py-14 text-center">
            <span className="grid size-11 place-items-center rounded-full border border-dashed border-primary/30 bg-accent/60 text-primary">
              <Users className="size-5" />
            </span>
            <p className="mt-3 font-medium">还没有账号</p>
            <p className="mt-1 text-sm text-muted-foreground">添加第一个账号后，系统会为它生成独立的浏览器指纹。</p>
            <Button size="sm" className="mt-4" onClick={openCreate}><Plus />新增账号</Button>
          </div>
        ) : (
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {rows.map((row) => (
              <Card key={row.id} className="gap-0 overflow-hidden py-0 shadow-none">
                <div className="h-1" style={{ background: platformBanner[row.platform] }} />
                <div className="px-4 pt-3.5 pb-3">
                  <div className="flex items-start gap-3">
                    <AccountAvatar account={row} />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <div className="min-w-0 truncate text-[15px] font-semibold tracking-tight">{row.display_name}</div>
                        <StatusBadge {...accountStatusMeta[row.status]} className="ml-auto shrink-0" />
                      </div>
                      <div className="mt-1 flex min-w-0 items-center gap-1.5 text-muted-foreground">
                        <PlatformMark platform={row.platform} />
                        {row.meta?.platform_uid && (
                          <span className="truncate font-mono text-xs" title={`平台账号 ID：${row.meta.platform_uid}`}>
                            {row.meta.platform_uid.startsWith('@') ? row.meta.platform_uid : `@${row.meta.platform_uid}`}
                          </span>
                        )}
                        {row.proxy_url ? <span className="shrink-0 text-xs">代理</span> : null}
                      </div>
                    </div>
                  </div>
                  <div className="mt-3">
                    <AccountStatsCell stats={row.meta?.stats} syncing={syncingId === row.id} onRefresh={() => refreshStats(row)} />
                  </div>
                  <p className="mt-2 truncate text-xs text-muted-foreground" title={row.last_login_at ? formatDateTime(row.last_login_at) : undefined}>
                    {row.cdp_endpoint ? (
                      <span className="inline-flex items-center gap-1.5 font-medium text-success">
                        <span className="size-1.5 animate-pulse rounded-full bg-current" />
                        会话运行中
                      </span>
                    ) : (
                      <span>会话未启动</span>
                    )}
                    <span aria-hidden> · </span>
                    最近登录 {formatRelative(row.last_login_at)}
                  </p>
                </div>
                <CardFooter className="justify-between gap-1 border-t px-3 py-2.5 [.border-t]:pt-2.5">
                  <div className="flex flex-wrap items-center gap-1">
                    <Button size="sm" variant="outline" className={accountAction} onClick={() => startLogin(row)}>
                      <LogIn />
                      登录
                    </Button>
                    <Button size="sm" variant="ghost" className={accountAction} onClick={() => checkLogin(row)}>
                      <ScanSearch />
                      检测
                    </Button>
                    <Button size="sm" variant="secondary" className={accountAction} asChild>
                      <Link to={`/accounts/${row.id}`} aria-label={`管理 ${row.display_name}`}>
                        <Settings />
                        管理
                      </Link>
                    </Button>
                  </div>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button size="icon-sm" variant="ghost" aria-label={`${row.display_name} 的更多操作`}>
                        <Ellipsis />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" className="w-44">
                      <DropdownMenuItem onSelect={() => refreshStats(row)} disabled={syncingId === row.id}>
                        <ChartColumnIncreasing />
                        同步账号数据
                      </DropdownMenuItem>
                      <DropdownMenuItem onSelect={() => openCreds(row)}>
                        <KeyRound />
                        配置凭证
                      </DropdownMenuItem>
                      <DropdownMenuItem onSelect={() => stopSession(row)}>
                        <Power />
                        停止会话
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem variant="destructive" onSelect={() => { setDeleteTarget(row); setDeleteOpen(true) }}>
                        <Trash2 />
                        删除账号
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </CardFooter>
              </Card>
            ))}
          </div>
        )}
      </DataCard>

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent>
          <form onSubmit={create} className="space-y-5">
            <DialogHeader>
              <DialogTitle className="font-display text-xl">新增账号</DialogTitle>
              <DialogDescription>
                选择平台后直接打开登录页。登录成功即完成添加，账号名称和 ID 使用所登录账号的信息。
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-2">
              <Label id="platform-label">平台</Label>
              <div role="radiogroup" aria-labelledby="platform-label" className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                {(Object.keys(platformLabel) as Platform[]).map((id) => (
                  <button
                    key={id}
                    type="button"
                    role="radio"
                    aria-checked={platform === id}
                    onClick={() => setPlatform(id)}
                    className={cn(
                      'flex items-center gap-2.5 rounded-lg border px-3 py-2.5 text-left text-sm font-medium transition-colors outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50',
                      platform === id
                        ? 'border-primary bg-primary/8 text-primary'
                        : 'bg-background hover:border-primary/40 hover:bg-accent/60',
                    )}
                  >
                    <PlatformMark platform={id} />
                    {platformLabel[id]}
                  </button>
                ))}
              </div>
            </div>
            <div className="grid gap-4 sm:grid-cols-[1fr_180px]">
              <div className="space-y-2">
                <Label htmlFor="proxy">代理（可选）</Label>
                <Input id="proxy" className="font-mono text-xs" value={proxyUrl} onChange={(e) => setProxyUrl(e.target.value)} placeholder="http://user:pass@host:port" />
              </div>
              <div className="space-y-2">
                <Label htmlFor="tz">时区</Label>
                <Input id="tz" value={timezone} onChange={(e) => setTimezone(e.target.value)} />
              </div>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>取消</Button>
              <Button type="submit" disabled={!platform || creating}>
                {creating ? <Loader2 className="animate-spin" /> : <LogIn />}
                打开登录页
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={credOpen} onOpenChange={setCredOpen}>
        <DialogContent>
          <form onSubmit={saveCreds} className="space-y-4">
            <DialogHeader>
              <DialogTitle className="font-display text-xl">
                账号凭证{current ? ` · ${current.display_name}` : ''}
              </DialogTitle>
              <DialogDescription>
                公众号填 app_id / app_secret，可选填接口反代；X 可填 api_key（Bearer）。
              </DialogDescription>
            </DialogHeader>
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <Label htmlFor="app_id">App ID</Label>
                <Input id="app_id" className="font-mono" value={appId} onChange={(e) => setAppId(e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="app_secret">App Secret</Label>
                <Input id="app_secret" type="password" value={appSecret} onChange={(e) => setAppSecret(e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="api_key">API Key</Label>
                <Input id="api_key" type="password" value={apiKey} onChange={(e) => setApiKey(e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="api_secret">API Secret</Label>
                <Input id="api_secret" type="password" value={apiSecret} onChange={(e) => setApiSecret(e.target.value)} />
              </div>
            </div>
            {current?.platform === 'wechat_mp' && (
              <div className="space-y-2">
                <Label htmlFor="api_proxy">接口反代地址（可选）</Label>
                <Input
                  id="api_proxy"
                  className="font-mono text-xs"
                  value={apiProxy}
                  onChange={(e) => setApiProxy(e.target.value)}
                  placeholder="https://your-proxy.example.com"
                />
                <p className="text-xs text-muted-foreground">
                  用于代理 <span className="font-mono">https://api.weixin.qq.com</span>。留空则直连官方地址；填写后请求会发往该地址下的相同路径（如 /cgi-bin/token）。
                </p>
              </div>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setCredOpen(false)}>取消</Button>
              <Button type="submit">保存</Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <AlertDialog open={deleteOpen} onOpenChange={setDeleteOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>删除账号「{deleteTarget?.display_name}」？</AlertDialogTitle>
            <AlertDialogDescription>将同时删除 Obscura identity 与本地 cookies，此操作无法撤销。</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>取消</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={async (e) => {
                e.preventDefault()
                if (!deleteTarget) return
                try {
                  await api.delete(`/accounts/${deleteTarget.id}`)
                  toast.success('已删除')
                  setDeleteOpen(false)
                  load()
                } catch (err: any) {
                  toast.error(err?.response?.data?.error || '删除失败')
                }
              }}
            >
              删除
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <LoginDialog
        target={loginTarget}
        onRecorded={load}
        onClosed={() => {
          setLoginTarget(null)
          load()
        }}
      />
    </div>
  )
}


const platformBanner: Record<Platform, string> = {
  xhs: 'linear-gradient(135deg, #f6d5da 0%, #f8ecee 100%)',
  wechat_mp: 'linear-gradient(135deg, #d5eedf 0%, #eef7f1 100%)',
  baijiahao: 'linear-gradient(135deg, #d9def8 0%, #eef0fb 100%)',
  toutiao: 'linear-gradient(135deg, #f6ddd4 0%, #f8f0ec 100%)',
  x: 'linear-gradient(135deg, #d8dadd 0%, #eef0f2 100%)',
}

function AccountStatsCell({
  stats,
  syncing,
  onRefresh,
}: {
  stats?: AccountStats
  syncing: boolean
  onRefresh: () => void
}) {
  if (!stats) {
    return (
      <Button size="sm" variant="ghost" className="h-auto px-0 py-0 text-sm text-muted-foreground" onClick={onRefresh} disabled={syncing}>
        {syncing ? <Loader2 className="size-3.5 animate-spin" /> : <ChartColumnIncreasing className="size-3.5" />}
        同步数据
      </Button>
    )
  }
  return (
    <button
      type="button"
      onClick={onRefresh}
      disabled={syncing}
      title={stats.fetched_at ? `更新于 ${formatDateTime(stats.fetched_at)}，点击重新同步` : '点击重新同步'}
      className="grid w-full grid-cols-3 gap-2 text-left text-sm transition-colors hover:text-foreground disabled:opacity-60"
    >
      <span className="min-w-0 truncate">
        <span className="font-semibold tabular-nums text-foreground">{formatNumber(stats.followers)}</span>
        <span className="ml-1 text-muted-foreground">粉丝</span>
      </span>
      <span className="min-w-0 truncate">
        <span className="font-semibold tabular-nums text-foreground">{formatNumber(stats.following)}</span>
        <span className="ml-1 text-muted-foreground">关注</span>
      </span>
      <span className="flex min-w-0 items-center gap-1 truncate">
        <span className="font-semibold tabular-nums text-foreground">{formatNumber(stats.posts)}</span>
        <span className="text-muted-foreground">帖子</span>
        {syncing ? <Loader2 className="size-3.5 shrink-0 animate-spin text-muted-foreground" /> : null}
      </span>
    </button>
  )
}
