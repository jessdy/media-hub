import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { toast } from 'sonner'
import {
  Bell,
  Cpu,
  Loader2,
  Plus,
  RefreshCw,
  Save,
  Search,
  Send,
} from 'lucide-react'
import { api } from '@/api/client'
import { PageHeader } from '@/components/shared/PageHeader'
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
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/utils'

type FeishuEvents = {
  publish_success: boolean
  publish_failed: boolean
  login_expired: boolean
  metrics_done: boolean
}

type FeishuSettings = {
  enabled: boolean
  app_id: string
  app_secret?: string
  chat_id: string
  events: FeishuEvents
}

type FeishuChat = {
  chat_id: string
  name: string
}

const eventOptions: { key: keyof FeishuEvents; label: string; hint: string }[] = [
  { key: 'publish_success', label: '发布成功', hint: '任务发布到平台成功时通知' },
  { key: 'publish_failed', label: '发布失败', hint: '任务发布失败时通知' },
  { key: 'login_expired', label: '登录过期', hint: '检测登录态失效时通知' },
  { key: 'metrics_done', label: '采数完成', hint: '定时或手动采数结束后通知' },
]

type ModelSettings = {
  id: string
  alias: string
  label: string
  description: string
  kind: string
  base_url: string
  has_api_key: boolean
  provider_model: string
  strict: boolean
  disabled_at?: string
}

type RemoteModel = {
  id: string
  owned_by?: string
}

type ModelForm = {
  alias: string
  label: string
  description: string
  base_url: string
  api_key: string
  provider_model: string
}

const emptyModel: ModelForm = {
  alias: '',
  label: '',
  description: '',
  base_url: '',
  api_key: '',
  provider_model: '',
}

const empty: FeishuSettings = {
  enabled: false,
  app_id: '',
  app_secret: '',
  chat_id: '',
  events: {
    publish_success: true,
    publish_failed: true,
    login_expired: true,
    metrics_done: false,
  },
}

function Switch({
  checked,
  onCheckedChange,
  label,
}: {
  checked: boolean
  onCheckedChange: (next: boolean) => void
  label: string
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onCheckedChange(!checked)}
      className={cn(
        'relative h-6 w-11 shrink-0 rounded-full transition-colors',
        checked ? 'bg-primary' : 'bg-foreground/15',
      )}
    >
      <span
        className={cn(
          'absolute top-0.5 left-0.5 size-5 rounded-full bg-card shadow-[0_1px_2px_oklch(0.24_0.03_285/0.28)] transition-transform',
          checked && 'translate-x-5',
        )}
      />
    </button>
  )
}

function Ledger({
  id,
  index,
  kicker,
  title,
  description,
  action,
  children,
  delay = 180,
}: {
  id: string
  index: string
  kicker: string
  title: string
  description: string
  action?: ReactNode
  children: ReactNode
  delay?: number
}) {
  return (
    <section
      id={id}
      className="reveal overflow-hidden rounded-2xl border bg-card shadow-card"
      style={{ animationDelay: `${delay}ms` }}
    >
      <header className="flex flex-wrap items-start justify-between gap-4 border-b px-5 py-4 sm:px-6">
        <div className="min-w-0">
          <p className="font-mono text-[11px] tracking-[0.18em] text-primary/75">
            <span className="text-warning">{index}</span>
            <span className="mx-2 text-primary/30">/</span>
            {kicker}
          </p>
          <h2 className="mt-1.5 font-display text-[1.45rem] leading-none tracking-tight">{title}</h2>
          <p className="mt-2 max-w-xl text-xs leading-relaxed text-muted-foreground">{description}</p>
        </div>
        {action}
      </header>
      <div className="px-5 py-5 sm:px-6">{children}</div>
    </section>
  )
}

export default function SettingsPage() {
  const [form, setForm] = useState<FeishuSettings>(empty)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [listingChats, setListingChats] = useState(false)
  const [chats, setChats] = useState<FeishuChat[]>([])
  const [models, setModels] = useState<ModelSettings[]>([])
  const [modelForm, setModelForm] = useState<ModelForm>(emptyModel)
  const [editingId, setEditingId] = useState('')
  const [composerOpen, setComposerOpen] = useState(false)
  const [modelBusy, setModelBusy] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<ModelSettings | null>(null)
  const [remoteModels, setRemoteModels] = useState<RemoteModel[]>([])
  const [selectedModels, setSelectedModels] = useState<string[]>([])
  const [modelQuery, setModelQuery] = useState('')
  const [appVersion, setAppVersion] = useState('')
  const [changelog, setChangelog] = useState('')
  const composerRef = useRef<HTMLDivElement>(null)

  const enabledModels = useMemo(() => models.filter((item) => !item.disabled_at).length, [models])
  const activeEvents = eventOptions.filter((opt) => form.events[opt.key]).length

  const loadModels = async () => {
    const { data } = await api.get<ModelSettings[]>('/settings/models')
    setModels((Array.isArray(data) ? data : []).filter((item) => item.kind === 'http'))
  }

  const load = async () => {
    setLoading(true)
    try {
      const { data } = await api.get<FeishuSettings>('/settings/feishu')
      setForm({
        enabled: Boolean(data.enabled),
        app_id: data.app_id ?? '',
        app_secret: data.app_secret ?? '',
        chat_id: data.chat_id ?? '',
        events: { ...empty.events, ...(data.events ?? {}) },
      })
      await loadModels()
      const version = await api.get<{ version: string; changelog?: string }>('/version')
      setAppVersion(version.data.version || '')
      setChangelog(version.data.changelog || '')
    } catch {
      toast.error('加载设置失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  useEffect(() => {
    if (loading) return
    const id = window.location.hash.replace('#', '')
    if (!id) return
    document.getElementById(id)?.scrollIntoView({ block: 'start' })
  }, [loading])

  const save = async () => {
    setSaving(true)
    try {
      const { data } = await api.put<FeishuSettings>('/settings/feishu', {
        enabled: form.enabled,
        app_id: form.app_id,
        app_secret: form.app_secret,
        chat_id: form.chat_id,
        events: form.events,
      })
      setForm({
        enabled: Boolean(data.enabled),
        app_id: data.app_id ?? '',
        app_secret: data.app_secret ?? '',
        chat_id: data.chat_id ?? '',
        events: { ...empty.events, ...(data.events ?? {}) },
      })
      toast.success('飞书消息配置已保存')
    } catch (e: unknown) {
      const msg = (e as { response?: { data?: { error?: string } } })?.response?.data?.error
      toast.error(msg || '保存失败')
    } finally {
      setSaving(false)
    }
  }

  const resetDiscover = () => {
    setRemoteModels([])
    setSelectedModels([])
    setModelQuery('')
  }

  const openComposer = (item?: ModelSettings) => {
    resetDiscover()
    if (item) {
      setEditingId(item.id)
      setModelForm({
        alias: item.alias,
        label: item.label,
        description: item.description || '',
        base_url: item.base_url || '',
        api_key: item.has_api_key ? '********' : '',
        provider_model: item.provider_model || '',
      })
      if (item.provider_model) setSelectedModels([item.provider_model])
    } else {
      setEditingId('')
      setModelForm(emptyModel)
    }
    setComposerOpen(true)
    window.setTimeout(() => composerRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' }), 40)
  }

  const closeComposer = () => {
    setComposerOpen(false)
    setEditingId('')
    setModelForm(emptyModel)
    resetDiscover()
  }

  const addedProviderKeys = useMemo(() => {
    const base = modelForm.base_url.trim().replace(/\/$/, '')
    return new Set(
      models
        .filter((item) => item.kind === 'http' && (item.base_url || '').replace(/\/$/, '') === base)
        .map((item) => item.provider_model),
    )
  }, [models, modelForm.base_url])

  const visibleRemoteModels = useMemo(() => {
    const q = modelQuery.trim().toLowerCase()
    if (!q) return remoteModels
    return remoteModels.filter((item) => item.id.toLowerCase().includes(q) || (item.owned_by || '').toLowerCase().includes(q))
  }, [remoteModels, modelQuery])

  const discoverModels = async () => {
    if (!modelForm.base_url.trim()) return toast.error('请填写接口地址')
    setModelBusy('discover')
    try {
      const { data } = await api.post<RemoteModel[]>('/settings/models/discover', {
        base_url: modelForm.base_url.trim(),
        api_key: modelForm.api_key.trim(),
        id: editingId || undefined,
      })
      const list = Array.isArray(data) ? data : []
      setRemoteModels(list)
      setSelectedModels((cur) => {
        if (editingId && modelForm.provider_model) return [modelForm.provider_model]
        return cur.filter((id) => list.some((item) => item.id === id) && !addedProviderKeys.has(id))
      })
      toast.success(`已拉取 ${list.length} 个模型`)
    } catch (e: unknown) {
      const msg = (e as { response?: { data?: { error?: string } } })?.response?.data?.error
      toast.error(msg || '拉取模型列表失败')
    } finally {
      setModelBusy('')
    }
  }

  const toggleRemoteModel = (id: string) => {
    if (!editingId && addedProviderKeys.has(id)) return
    if (editingId) {
      setSelectedModels([id])
      setModelForm((cur) => ({ ...cur, provider_model: id }))
      return
    }
    setSelectedModels((cur) => (cur.includes(id) ? cur.filter((item) => item !== id) : [...cur, id]))
  }

  const saveModel = async () => {
    if (!modelForm.base_url.trim()) {
      return toast.error('请填写接口地址')
    }
    const chosen = editingId
      ? [modelForm.provider_model.trim() || selectedModels[0] || '']
      : selectedModels.filter((id) => !addedProviderKeys.has(id))
    if (chosen.filter(Boolean).length === 0) {
      return toast.error(editingId ? '请先拉取模型列表' : '请先拉取并选择要加入的模型')
    }
    setModelBusy('save')
    try {
      const wasEditing = !!editingId
      if (editingId) {
        await api.put(`/settings/models/${editingId}`, {
          alias: modelForm.alias.trim(),
          label: modelForm.label.trim(),
          description: modelForm.description.trim(),
          kind: 'http',
          base_url: modelForm.base_url.trim(),
          api_key: modelForm.api_key.trim(),
          provider_model: chosen[0],
          strict: false,
        })
      } else {
        for (const provider of chosen) {
          await api.post('/settings/models', {
            alias: chosen.length === 1 ? modelForm.alias.trim() : '',
            label: chosen.length === 1 ? modelForm.label.trim() : '',
            description: modelForm.description.trim(),
            kind: 'http',
            base_url: modelForm.base_url.trim(),
            api_key: modelForm.api_key.trim(),
            provider_model: provider,
            strict: false,
          })
        }
      }
      await loadModels()
      closeComposer()
      toast.success(wasEditing ? '模型已更新' : chosen.length > 1 ? `已加入 ${chosen.length} 个模型` : '模型已加入目录')
    } catch (e: unknown) {
      const msg = (e as { response?: { data?: { error?: string } } })?.response?.data?.error
      toast.error(msg || '保存模型失败')
    } finally {
      setModelBusy('')
    }
  }

  const testModel = async (id: string) => {
    setModelBusy(id)
    try {
      await api.post(`/settings/models/${id}/test`, {})
      toast.success('模型测试通过')
    } catch (e: unknown) {
      const msg = (e as { response?: { data?: { error?: string } } })?.response?.data?.error
      toast.error(msg || '模型测试失败')
    } finally {
      setModelBusy('')
    }
  }

  const disableModel = async (id: string) => {
    setModelBusy(id)
    try {
      await api.post(`/settings/models/${id}/disable`, {})
      await loadModels()
      toast.success('模型已停用')
    } catch (e: unknown) {
      const msg = (e as { response?: { data?: { error?: string } } })?.response?.data?.error
      toast.error(msg || '停用失败')
    } finally {
      setModelBusy('')
    }
  }

  const enableModel = async (id: string) => {
    setModelBusy(id)
    try {
      await api.post(`/settings/models/${id}/enable`, {})
      await loadModels()
      toast.success('模型已启用')
    } catch (e: unknown) {
      const msg = (e as { response?: { data?: { error?: string } } })?.response?.data?.error
      toast.error(msg || '启用失败')
    } finally {
      setModelBusy('')
    }
  }

  const deleteModel = async () => {
    if (!deleteTarget) return
    const id = deleteTarget.id
    setModelBusy(id)
    try {
      await api.delete(`/settings/models/${id}`)
      if (editingId === id) closeComposer()
      await loadModels()
      toast.success('模型已删除')
    } catch (e: unknown) {
      const msg = (e as { response?: { data?: { error?: string } } })?.response?.data?.error
      toast.error(msg || '删除失败')
    } finally {
      setModelBusy('')
    }
  }

  const test = async () => {
    setTesting(true)
    try {
      await api.post('/settings/feishu/test', {})
      toast.success('测试消息已发送，请到飞书群查看')
    } catch (e: unknown) {
      const msg = (e as { response?: { data?: { error?: string } } })?.response?.data?.error
      toast.error(msg || '测试发送失败')
    } finally {
      setTesting(false)
    }
  }

  const loadChats = async () => {
    setListingChats(true)
    try {
      const { data } = await api.post<{ items?: FeishuChat[] }>('/settings/feishu/chats', {
        app_id: form.app_id,
        app_secret: form.app_secret,
      })
      const items = Array.isArray(data.items) ? data.items : []
      setChats(items)
      if (items.length === 0) {
        toast.error('机器人还没有加入任何群')
        return
      }
      if (!form.chat_id && items.length === 1) {
        setForm((f) => ({ ...f, chat_id: items[0].chat_id }))
      }
      toast.success(`已读取 ${items.length} 个群`)
    } catch (e: unknown) {
      const msg = (e as { response?: { data?: { error?: string } } })?.response?.data?.error
      toast.error(msg || '读取飞书群失败')
    } finally {
      setListingChats(false)
    }
  }

  return (
    <div className="space-y-8">
      <PageHeader
        index="05"
        eyebrow="Settings"
        title="设置"
        description="飞书消息和模型目录分开记账。工作室里的 Agent 只从这份目录里选模型。当前版本和更新说明在本页下方。"
      />

      <div className="grid gap-6 lg:grid-cols-[220px_minmax(0,1fr)] lg:items-start">
        <aside className="reveal lg:sticky lg:top-10" style={{ animationDelay: '80ms' }}>
          <div className="rounded-2xl border bg-card/80 p-3 shadow-card">
            <p className="px-2 pb-2 font-mono text-[10px] tracking-[0.2em] text-muted-foreground">台账</p>
            <nav className="grid grid-cols-3 gap-1 lg:grid-cols-1">
              <a
                href="#feishu"
                className="rounded-xl px-3 py-2.5 transition-colors hover:bg-accent"
              >
                <span className="flex items-center justify-between gap-2">
                  <span className="whitespace-nowrap text-sm font-medium">飞书消息</span>
                  <span className={cn('size-1.5 shrink-0 rounded-full', form.enabled ? 'bg-success' : 'bg-muted-foreground/40')} />
                </span>
                <span className="mt-1 block font-mono text-[10px] text-muted-foreground">
                  {form.enabled ? '通道开启' : '通道关闭'} · {activeEvents} 项事件
                </span>
              </a>
              <a
                href="#models"
                className="rounded-xl px-3 py-2.5 transition-colors hover:bg-accent"
              >
                <span className="flex items-center justify-between gap-2">
                  <span className="whitespace-nowrap text-sm font-medium">模型目录</span>
                  <span className="font-mono text-[11px] tabular-nums text-muted-foreground">{enabledModels}</span>
                </span>
                <span className="mt-1 block font-mono text-[10px] text-muted-foreground">
                  {enabledModels} 个可用
                </span>
              </a>
              <a
                href="#version"
                className="rounded-xl px-3 py-2.5 transition-colors hover:bg-accent"
              >
                <span className="flex items-center justify-between gap-2">
                  <span className="whitespace-nowrap text-sm font-medium">版本</span>
                  <span className="font-mono text-[11px] tabular-nums text-muted-foreground">{appVersion || '—'}</span>
                </span>
                <span className="mt-1 block font-mono text-[10px] text-muted-foreground">
                  更新说明
                </span>
              </a>
            </nav>
          </div>
        </aside>

        <div className="space-y-6">
          <Ledger
            id="feishu"
            index="01"
            kicker="Notify"
            title="飞书消息"
            description="在飞书开放平台创建企业自建应用，开启机器人能力。填写 App ID 和 App Secret，把机器人拉进接收通知的群，再选择或填入群 ID。"
            action={
              <div className="flex items-center gap-2">
                <Button variant="outline" size="sm" onClick={test} disabled={loading || testing || !form.app_id || !form.chat_id}>
                  {testing ? <Loader2 className="animate-spin" /> : <Send />}
                  发送测试
                </Button>
                <Button size="sm" onClick={save} disabled={loading || saving}>
                  {saving ? <Loader2 className="animate-spin" /> : <Save />}
                  保存
                </Button>
              </div>
            }
          >
            {loading ? (
              <div className="flex items-center gap-2 py-10 text-sm text-muted-foreground">
                <Loader2 className="size-4 animate-spin" />
                加载配置…
              </div>
            ) : (
              <div className="space-y-6">
                <div className="flex items-center justify-between gap-4 rounded-xl border bg-muted/25 px-4 py-3.5">
                  <div className="min-w-0">
                    <p className="flex items-center gap-2 text-sm font-medium">
                      <Bell className="size-3.5 text-primary" />
                      启用飞书消息
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground">关闭后不会发送任何消息，配置仍会保留</p>
                  </div>
                  <Switch
                    checked={form.enabled}
                    label="启用飞书消息"
                    onCheckedChange={(enabled) => setForm((f) => ({ ...f, enabled }))}
                  />
                </div>

                <div className="grid gap-4 sm:grid-cols-2">
                  <div className="space-y-2">
                    <Label htmlFor="app-id">App ID</Label>
                    <Input
                      id="app-id"
                      className="bg-background font-mono text-[13px]"
                      placeholder="cli_…"
                      value={form.app_id}
                      onChange={(e) => setForm((f) => ({ ...f, app_id: e.target.value }))}
                      autoComplete="off"
                    />
                  </div>
                  <div className="space-y-2">
                    <Label htmlFor="app-secret">App Secret</Label>
                    <Input
                      id="app-secret"
                      type="password"
                      className="bg-background"
                      placeholder="未设置可留空；已保存显示为 ********"
                      value={form.app_secret ?? ''}
                      onChange={(e) => setForm((f) => ({ ...f, app_secret: e.target.value }))}
                      autoComplete="new-password"
                    />
                  </div>
                  <div className="space-y-2 sm:col-span-2">
                    <div className="flex items-center justify-between gap-3">
                      <Label htmlFor="chat-id">接收群</Label>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={loadChats}
                        disabled={loading || listingChats || !form.app_id || !form.app_secret}
                      >
                        {listingChats ? <Loader2 className="animate-spin" /> : <RefreshCw />}
                        读取所在群
                      </Button>
                    </div>
                    {chats.length > 0 ? (
                      <select
                        className="flex h-10 w-full rounded-md border border-input bg-background px-3 font-mono text-[13px]"
                        value={chats.some((chat) => chat.chat_id === form.chat_id) ? form.chat_id : ''}
                        onChange={(e) => setForm((f) => ({ ...f, chat_id: e.target.value }))}
                      >
                        <option value="">选择机器人所在的群</option>
                        {chats.map((chat) => (
                          <option key={chat.chat_id} value={chat.chat_id}>
                            {chat.name} · {chat.chat_id}
                          </option>
                        ))}
                      </select>
                    ) : null}
                    <Input
                      id="chat-id"
                      className="bg-background font-mono text-[13px]"
                      placeholder="oc_…"
                      value={form.chat_id}
                      onChange={(e) => setForm((f) => ({ ...f, chat_id: e.target.value }))}
                      autoComplete="off"
                    />
                    <p className="text-xs text-muted-foreground">
                      应用需开通发消息权限。读取群列表还需要获取群组信息权限；读不到时可以直接填写群 ID。
                    </p>
                  </div>
                </div>

                <div>
                  <div className="mb-3 flex items-baseline justify-between gap-3">
                    <p className="text-sm font-medium">推送事件</p>
                    <p className="font-mono text-[11px] text-muted-foreground">{activeEvents} / {eventOptions.length}</p>
                  </div>
                  <ul className="grid gap-2 sm:grid-cols-2">
                    {eventOptions.map((opt) => {
                      const on = form.events[opt.key]
                      return (
                        <li key={opt.key}>
                          <button
                            type="button"
                            aria-pressed={on}
                            onClick={() =>
                              setForm((f) => ({
                                ...f,
                                events: { ...f.events, [opt.key]: !f.events[opt.key] },
                              }))
                            }
                            className={cn(
                              'flex w-full items-start gap-3 rounded-xl border px-3.5 py-3 text-left transition-colors',
                              on ? 'border-primary/25 bg-primary/5' : 'bg-background hover:bg-accent/50',
                            )}
                          >
                            <span
                              className={cn(
                                'mt-0.5 grid size-4 shrink-0 place-items-center rounded-[5px] border text-[10px]',
                                on ? 'border-primary bg-primary text-primary-foreground' : 'border-input bg-card',
                              )}
                            >
                              {on ? '✓' : ''}
                            </span>
                            <span>
                              <span className="block text-sm font-medium">{opt.label}</span>
                              <span className="mt-0.5 block text-xs text-muted-foreground">{opt.hint}</span>
                            </span>
                          </button>
                        </li>
                      )
                    })}
                  </ul>
                </div>
              </div>
            )}
          </Ledger>

          <Ledger
            id="models"
            index="02"
            kicker="Models"
            title="模型目录"
            description="填写接口地址和密钥后拉取模型列表，再选择要加入的模型。别名可空；停用后的条目会留在台账里，删除会从目录里去掉。至少保留一个可用模型。"
            delay={280}
            action={
              <Button size="sm" onClick={() => openComposer()} disabled={loading}>
                <Plus />
                新增模型
              </Button>
            }
          >
            {loading ? (
              <div className="flex items-center gap-2 py-10 text-sm text-muted-foreground">
                <Loader2 className="size-4 animate-spin" />
                加载模型…
              </div>
            ) : (
              <div className="space-y-4">
                <div className="overflow-hidden rounded-xl border">
                  <div className="hidden grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_auto] gap-3 border-b bg-muted/30 px-4 py-2 font-mono text-[10px] tracking-[0.16em] text-muted-foreground sm:grid">
                    <span>条目</span>
                    <span>接入</span>
                    <span className="text-right">操作</span>
                  </div>
                  {models.length === 0 ? (
                    <p className="px-4 py-8 text-center text-sm text-muted-foreground">目录还是空的，先新增一条模型。</p>
                  ) : (
                    <ul>
                      {models.map((item, index) => {
                        const disabled = !!item.disabled_at
                        return (
                          <li
                            key={item.id}
                            className={cn(
                              'grid gap-3 px-4 py-3.5 sm:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_auto] sm:items-center',
                              index > 0 && 'border-t',
                              disabled && 'bg-muted/20',
                              editingId === item.id && 'bg-primary/5',
                            )}
                          >
                            <div className="min-w-0">
                              <div className="flex flex-wrap items-center gap-2">
                                <p className="truncate text-sm font-medium">{item.label}</p>
                                {disabled && <Badge variant="outline">已停用</Badge>}
                              </div>
                              <p className="mt-1 font-mono text-[11px] text-muted-foreground">{item.alias}</p>
                              {item.description && (
                                <p className="mt-1 text-xs leading-relaxed text-muted-foreground">{item.description}</p>
                              )}
                            </div>
                            <div className="min-w-0 text-xs text-muted-foreground">
                              <p className="flex items-center gap-1.5 text-foreground/80">
                                <Cpu className="size-3.5" />
                                {item.provider_model || 'HTTP 网关'}
                              </p>
                              {item.has_api_key && <p className="mt-1">已保存密钥</p>}
                              {item.kind === 'http' && item.base_url && (
                                <p className="mt-1 truncate font-mono text-[11px]">{item.base_url}</p>
                              )}
                            </div>
                            <div className="flex flex-wrap justify-start gap-1.5 sm:justify-end">
                              <Button size="sm" variant="outline" onClick={() => openComposer(item)}>编辑</Button>
                              <Button size="sm" variant="outline" onClick={() => testModel(item.id)} disabled={modelBusy === item.id}>
                                {modelBusy === item.id ? <Loader2 className="animate-spin" /> : null}
                                测试
                              </Button>
                              {disabled ? (
                                <Button size="sm" variant="ghost" onClick={() => enableModel(item.id)} disabled={modelBusy === item.id}>启用</Button>
                              ) : (
                                <Button size="sm" variant="ghost" onClick={() => disableModel(item.id)} disabled={modelBusy === item.id}>停用</Button>
                              )}
                              <Button
                                size="sm"
                                variant="ghost"
                                className="text-destructive hover:text-destructive"
                                onClick={() => setDeleteTarget(item)}
                                disabled={modelBusy === item.id || (!disabled && enabledModels <= 1)}
                              >
                                删除
                              </Button>
                            </div>
                          </li>
                        )
                      })}
                    </ul>
                  )}
                </div>

                {composerOpen && (
                  <div ref={composerRef} className="rounded-xl border bg-[linear-gradient(180deg,oklch(0.97_0.012_285),oklch(0.992_0.004_285))] p-4 sm:p-5">
                    <div className="mb-4 flex items-center justify-between gap-3">
                      <div>
                        <p className="font-mono text-[10px] tracking-[0.18em] text-primary/70">{editingId ? 'EDIT' : 'NEW'}</p>
                        <p className="mt-1 font-display text-lg leading-none">{editingId ? '编辑模型' : '新增模型'}</p>
                      </div>
                      <Button size="sm" variant="ghost" onClick={closeComposer}>取消</Button>
                    </div>

                    <div className="grid gap-3 sm:grid-cols-2">
                      <div className="space-y-2 sm:col-span-2">
                        <Label htmlFor="model-base">接口地址</Label>
                        <Input
                          id="model-base"
                          className="bg-background font-mono text-[13px]"
                          value={modelForm.base_url}
                          onChange={(e) => {
                            setModelForm((cur) => ({ ...cur, base_url: e.target.value }))
                            resetDiscover()
                          }}
                          placeholder="https://api.openai.com/v1 或 http://127.0.0.1:11434/v1"
                        />
                      </div>
                      <div className="space-y-2 sm:col-span-2">
                        <Label htmlFor="model-key">API Key</Label>
                        <Input
                          id="model-key"
                          type="password"
                          className="bg-background"
                          value={modelForm.api_key}
                          onChange={(e) => {
                            setModelForm((cur) => ({ ...cur, api_key: e.target.value }))
                            resetDiscover()
                          }}
                          placeholder={editingId ? '未改动可留空；已保存显示为 ********' : '本地网关可留空'}
                          autoComplete="new-password"
                        />
                      </div>
                      <div className="flex flex-wrap items-center gap-2 sm:col-span-2">
                        <Button type="button" variant="outline" onClick={discoverModels} disabled={!!modelBusy}>
                          {modelBusy === 'discover' ? <Loader2 className="animate-spin" /> : <RefreshCw />}
                          {remoteModels.length ? '重新拉取模型' : '拉取模型列表'}
                        </Button>
                        {remoteModels.length > 0 && (
                          <p className="text-xs text-muted-foreground">
                            {editingId
                              ? '点选一个模型即可替换当前接入'
                              : `已选 ${selectedModels.length} 个`}
                          </p>
                        )}
                      </div>
                      {(remoteModels.length > 0 || (editingId && modelForm.provider_model)) && (
                        <div className="space-y-2 sm:col-span-2">
                          <div className="flex items-center justify-between gap-3">
                            <Label>供应商模型</Label>
                            {editingId && !remoteModels.length && (
                              <span className="font-mono text-[11px] text-muted-foreground">{modelForm.provider_model}</span>
                            )}
                          </div>
                          {remoteModels.length > 0 && (
                            <>
                              <div className="relative">
                                <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
                                <Input
                                  className="bg-background pl-8"
                                  value={modelQuery}
                                  onChange={(e) => setModelQuery(e.target.value)}
                                  placeholder="筛选模型名"
                                />
                              </div>
                              <div className="max-h-56 overflow-auto rounded-xl border bg-background">
                                {visibleRemoteModels.length === 0 ? (
                                  <p className="px-3 py-6 text-center text-xs text-muted-foreground">没有匹配的模型</p>
                                ) : (
                                  visibleRemoteModels.map((item, index) => {
                                    const added = !editingId && addedProviderKeys.has(item.id)
                                    const selected = selectedModels.includes(item.id)
                                    return (
                                      <button
                                        key={item.id}
                                        type="button"
                                        disabled={added}
                                        onClick={() => toggleRemoteModel(item.id)}
                                        className={cn(
                                          'flex w-full items-center justify-between gap-3 px-3 py-2.5 text-left',
                                          index > 0 && 'border-t',
                                          selected && 'bg-primary/5',
                                          added && 'cursor-not-allowed opacity-50',
                                        )}
                                      >
                                        <span className="min-w-0">
                                          <span className="block truncate font-mono text-[12px]">{item.id}</span>
                                          {item.owned_by && (
                                            <span className="mt-0.5 block text-[11px] text-muted-foreground">{item.owned_by}</span>
                                          )}
                                        </span>
                                        <span className="shrink-0 text-[11px] text-muted-foreground">
                                          {added ? '已在目录' : selected ? (editingId ? '当前' : '已选') : editingId ? '替换' : '选择'}
                                        </span>
                                      </button>
                                    )
                                  })
                                )}
                              </div>
                            </>
                          )}
                        </div>
                      )}
                      <div className="space-y-2">
                        <Label htmlFor="model-alias">别名（可空）</Label>
                        <Input
                          id="model-alias"
                          className="bg-background font-mono"
                          value={modelForm.alias}
                          onChange={(e) => setModelForm((cur) => ({ ...cur, alias: e.target.value }))}
                          placeholder={selectedModels.length > 1 && !editingId ? '多选时自动生成' : '留空则按模型名生成'}
                          disabled={selectedModels.length > 1 && !editingId}
                        />
                      </div>
                      <div className="space-y-2">
                        <Label htmlFor="model-label">显示名（可空）</Label>
                        <Input
                          id="model-label"
                          className="bg-background"
                          value={modelForm.label}
                          onChange={(e) => setModelForm((cur) => ({ ...cur, label: e.target.value }))}
                          placeholder={selectedModels.length > 1 && !editingId ? '多选时用模型名' : '留空则用模型名或别名'}
                          disabled={selectedModels.length > 1 && !editingId}
                        />
                      </div>
                      <div className="space-y-2 sm:col-span-2">
                        <Label htmlFor="model-desc">说明</Label>
                        <Input id="model-desc" className="bg-background" value={modelForm.description} onChange={(e) => setModelForm((cur) => ({ ...cur, description: e.target.value }))} placeholder="给 Agent 设置页看的说明，可空" />
                      </div>
                    </div>

                    <div className="mt-4 flex justify-end">
                      <Button onClick={saveModel} disabled={!!modelBusy}>
                        {modelBusy === 'save' ? <Loader2 className="animate-spin" /> : editingId ? <Save /> : <Plus />}
                        {editingId
                          ? '保存模型'
                          : selectedModels.length > 1
                            ? `加入 ${selectedModels.length} 个模型`
                            : '写入目录'}
                      </Button>
                    </div>
                  </div>
                )}
              </div>
            )}
          </Ledger>

          <Ledger
            id="version"
            index="03"
            kicker="Release"
            title="版本"
            description="当前运行版本，以及每次发布写下的更新说明。"
            delay={260}
          >
            <div className="space-y-4">
              <div>
                <p className="font-mono text-[11px] tracking-[0.18em] text-muted-foreground">当前版本</p>
                <p className="mt-1 font-display text-2xl tracking-tight">{appVersion ? `v${appVersion}` : '读取中…'}</p>
              </div>
              <pre className="max-h-[28rem] overflow-auto whitespace-pre-wrap rounded-xl border bg-muted/40 px-4 py-3 font-sans text-sm leading-relaxed text-muted-foreground">
                {changelog || '还没有版本更新说明。'}
              </pre>
            </div>
          </Ledger>
        </div>
      </div>

      <AlertDialog open={!!deleteTarget} onOpenChange={(open) => { if (!open) setDeleteTarget(null) }}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>删除「{deleteTarget?.label || deleteTarget?.alias}」？</AlertDialogTitle>
            <AlertDialogDescription>模型会从目录里去掉，工作室里也不能再选它。此操作无法撤销。</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>取消</AlertDialogCancel>
            <AlertDialogAction variant="destructive" onClick={() => { void deleteModel() }}>
              删除
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
