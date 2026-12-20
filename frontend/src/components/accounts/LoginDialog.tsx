import { useEffect, useRef, useState, type KeyboardEvent, type MouseEvent, type ReactNode, type WheelEvent } from 'react'
import { toast } from 'sonner'
import { CircleAlert, CircleCheck, Loader2, MonitorUp, RotateCw } from 'lucide-react'
import { api, platformLabel, type Account, type LoginStatus } from '@/api/client'
import { PlatformMark } from '@/components/shared/PlatformBadge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

/** An account whose login window should be shown. `isNew` accounts exist only for this login. */
export type LoginTarget = { account: Account; isNew: boolean }

type Phase = LoginStatus['state'] | 'opening'
type View = Omit<LoginStatus, 'state'> & { state: Phase }

const isActive = (phase: Phase) => phase === 'waiting' || phase === 'resolving'

export function LoginDialog({
  target,
  onRecorded,
  onClosed,
}: {
  target: LoginTarget | null
  /** The login was saved; the account now carries its real name and ID. */
  onRecorded: () => void
  onClosed: () => void
}) {
  const [view, setView] = useState<View>({ state: 'opening' })
  const [hint, setHint] = useState('')
  const [confirming, setConfirming] = useState(false)
  const [closing, setClosing] = useState(false)
  // Keeps the last target on screen while the dialog animates out.
  const [shown, setShown] = useState<LoginTarget | null>(null)
  const startedFor = useRef<string | null>(null)
  const onRecordedRef = useRef(onRecorded)
  onRecordedRef.current = onRecorded

  const id = target?.account.id
  const active = isActive(view.state)

  const open = async (accountId: string) => {
    setView({ state: 'opening' })
    setConfirming(false)
    try {
      const { data } = await api.post<LoginStatus>(`/accounts/${accountId}/login/open`)
      setHint(data.hint ?? '')
      setView(data)
    } catch (e: any) {
      setView({ state: 'failed', message: e?.response?.data?.error || '打开登录窗口失败' })
    }
  }

  const recorded = (status: LoginStatus) => {
    setView(status)
    toast.success(status.name ? `已登录：${status.name}` : '登录成功')
    onRecordedRef.current()
  }

  useEffect(() => {
    if (!target) {
      startedFor.current = null
      return
    }
    // Opening a window is not idempotent, so do it once per target even
    // when React runs this effect twice.
    if (startedFor.current === target.account.id) return
    startedFor.current = target.account.id
    setShown(target)
    void open(target.account.id)
  }, [target])

  useEffect(() => {
    if (!id || !active) return
    let stopped = false
    let timer: ReturnType<typeof setTimeout>
    const poll = async () => {
      try {
        const { data } = await api.get<LoginStatus>(`/accounts/${id}/login/status`)
        if (stopped) return
        if (data.state === 'success') recorded(data)
        else if (data.state === 'idle') setView({ state: 'failed', message: '登录会话已中断，请重新打开登录页' })
        else setView(data)
      } catch {
        // A failed poll is retried on the next tick.
      }
      if (!stopped) timer = setTimeout(poll, 1200)
    }
    timer = setTimeout(poll, 1200)
    return () => {
      stopped = true
      clearTimeout(timer)
    }
  }, [id, active])

  const confirm = async () => {
    if (!id) return
    setConfirming(true)
    try {
      await api.post(`/accounts/${id}/login/confirm`)
    } catch (e: any) {
      setConfirming(false)
      toast.error(e?.response?.data?.error || '操作失败')
    }
  }

  const close = async () => {
    if (!target || view.state === 'opening' || closing) return
    const { account, isNew } = target
    setClosing(true)
    try {
      if (view.state !== 'success') {
        // The login may have been saved since the last poll; never discard that.
        const { data } = await api.get<LoginStatus>(`/accounts/${account.id}/login/status`)
        if (data.state === 'success') recorded(data)
        else if (isNew) await api.delete(`/accounts/${account.id}`)
        else if (isActive(data.state)) await api.post(`/accounts/${account.id}/login/cancel`)
      }
    } catch (e: any) {
      toast.error(e?.response?.data?.error || '关闭登录窗口失败')
    } finally {
      setClosing(false)
      onClosed()
    }
  }

  const account = shown?.account
  const isNew = shown?.isNew ?? false
  const label = account ? platformLabel[account.platform] ?? account.platform : ''
  const ended = view.state === 'failed' || view.state === 'cancelled' || view.state === 'timeout'

  return (
    <Dialog open={!!target} onOpenChange={(next) => { if (!next) void close() }}>
      <DialogContent
        showCloseButton={false}
        className={view.view === 'remote' ? 'flex max-h-[calc(100dvh-1.5rem)] flex-col overflow-hidden sm:max-w-5xl' : undefined}
        // Closing discards a new account, so it takes a deliberate action.
        onInteractOutside={(e) => e.preventDefault()}
      >
        <DialogHeader className="shrink-0">
          <DialogTitle className="flex items-center gap-2.5 font-display text-xl">
            <PlatformMark platform={account?.platform} />
            {isNew ? `登录${label}账号` : `重新登录 · ${account?.display_name ?? ''}`}
          </DialogTitle>
          <DialogDescription>
            {isNew
              ? '登录成功后，账号名称和 ID 会直接使用所登录账号的信息。'
              : '登录成功后会更新登录状态，并同步账号名称和 ID。'}
          </DialogDescription>
        </DialogHeader>

        <div className="min-h-0 flex-1 overflow-auto rounded-xl border bg-muted/40 p-5" aria-live="polite">
          {view.state === 'opening' && (
            <Line icon={<Loader2 className="animate-spin text-muted-foreground" />} title="正在打开登录窗口…" />
          )}
          {view.state === 'waiting' && (
            <div className="space-y-3">
              <Line
                icon={<MonitorUp className="animate-pulse text-primary" />}
                title={view.view === 'remote' ? '请在下方画面中完成登录' : '登录窗口已打开'}
                body={
                  <>
                    {hint && <p>{hint}</p>}
                    {view.view === 'remote' ? (
                      <p>点击画面即可操作。登录完成后这里会自动更新；如果没有自动识别，再点「我已完成登录」。</p>
                    ) : view.mode === 'natural' ? (
                      <p>该平台不支持远程调试浏览器。请在标准窗口中完成登录，然后点下方「我已完成登录」，或直接关闭窗口。</p>
                    ) : (
                      <p>登录完成后这里会自动更新，无需其他操作。</p>
                    )}
                  </>
                }
              />
              {view.view === 'remote' && id && <LoginViewport accountId={id} />}
            </div>
          )}
          {view.state === 'resolving' && view.view === 'remote' && id && <LoginViewport accountId={id} />}
          {view.state === 'resolving' && (
            <Line icon={<Loader2 className="animate-spin text-primary" />} title="已检测到登录，正在读取账号信息…" />
          )}
          {view.state === 'success' && (
            <div className="space-y-3">
              <div className="flex items-center gap-3">
                <PlatformMark platform={account?.platform} size="lg" />
                <div className="min-w-0 flex-1">
                  <div className="truncate font-medium">{view.name}</div>
                  <div className="truncate font-mono text-xs text-muted-foreground">
                    {view.platform_uid ? `ID ${view.platform_uid}` : '未获取到账号 ID'}
                  </div>
                </div>
                <span className="inline-flex shrink-0 items-center gap-1.5 text-sm font-medium text-success">
                  <CircleCheck className="size-4" />
                  已登录
                </span>
              </div>
              {!view.name_resolved && (
                <p className="text-xs leading-relaxed text-warning">
                  登录状态已保存，但没能读取到账号名称和 ID，暂时使用默认名称。
                </p>
              )}
              {view.duplicate_of && (
                <p className="text-xs leading-relaxed text-warning">
                  这个平台账号已经在「{view.duplicate_of}」中登录过，现在有两条记录指向同一个账号。
                </p>
              )}
            </div>
          )}
          {ended && (
            <Line
              icon={<CircleAlert className="text-destructive" />}
              title={view.message || '登录未完成'}
              body={<p>可以重新打开登录页再试一次。</p>}
            />
          )}
        </div>

        <DialogFooter className="shrink-0">
          {view.state === 'success' ? (
            <Button onClick={() => void close()}>完成</Button>
          ) : (
            <>
              <Button variant="ghost" disabled={view.state === 'opening' || closing} onClick={() => void close()}>
                {ended ? '关闭' : '取消'}
              </Button>
              {view.state === 'waiting' && (
                <Button variant="outline" disabled={confirming} onClick={confirm}>
                  {confirming && <Loader2 className="animate-spin" />}
                  我已完成登录
                </Button>
              )}
              {ended && id && (
                <Button disabled={closing} onClick={() => void open(id)}>
                  <RotateCw />
                  重新打开登录页
                </Button>
              )}
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function LoginViewport({ accountId }: { accountId: string }) {
  const [src, setSrc] = useState('')
  const boxRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    let stopped = false
    let timer: ReturnType<typeof setTimeout>
    let objectUrl = ''
    const tick = async () => {
      try {
        const { data } = await api.get<Blob>(`/accounts/${accountId}/login/frame`, { responseType: 'blob' })
        if (stopped) return
        const next = URL.createObjectURL(data)
        if (objectUrl) URL.revokeObjectURL(objectUrl)
        objectUrl = next
        setSrc(next)
      } catch {
        // The next poll retries while the login window is still open.
      }
      if (!stopped) timer = setTimeout(tick, 450)
    }
    void tick()
    boxRef.current?.focus()
    return () => {
      stopped = true
      clearTimeout(timer)
      if (objectUrl) URL.revokeObjectURL(objectUrl)
    }
  }, [accountId])

  const point = (e: MouseEvent<HTMLImageElement>) => {
    const img = e.currentTarget
    const rect = img.getBoundingClientRect()
    return {
      x: ((e.clientX - rect.left) / rect.width) * img.naturalWidth,
      y: ((e.clientY - rect.top) / rect.height) * img.naturalHeight,
    }
  }

  const send = (payload: Record<string, unknown>) => {
    void api.post(`/accounts/${accountId}/login/input`, payload).catch(() => undefined)
  }

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Shift' || e.key === 'Control' || e.key === 'Meta' || e.key === 'Alt') return
    e.preventDefault()
    if (e.key.length === 1) send({ type: 'text', text: e.key })
    else send({ type: 'key', key: e.key })
  }

  return (
    <div
      ref={boxRef}
      tabIndex={0}
      className="overflow-hidden rounded-lg border bg-black outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
      onKeyDown={onKeyDown}
    >
      {src ? (
        <img
          src={src}
          alt="登录窗口"
          draggable={false}
          className="mx-auto block h-auto max-h-[min(52dvh,520px)] w-auto max-w-full cursor-pointer select-none"
          onMouseDown={(e) => {
            boxRef.current?.focus()
            const { x, y } = point(e)
            const button = e.button === 2 ? 'right' : e.button === 1 ? 'middle' : 'left'
            send({ type: 'click', x, y, button })
          }}
          onWheel={(e: WheelEvent<HTMLImageElement>) => {
            const { x, y } = point(e)
            send({ type: 'wheel', x, y, delta_y: e.deltaY })
          }}
          onContextMenu={(e) => e.preventDefault()}
        />
      ) : (
        <div className="flex h-64 items-center justify-center text-sm text-muted-foreground">正在载入登录画面…</div>
      )}
    </div>
  )
}

function Line({ icon, title, body }: { icon: ReactNode; title: string; body?: ReactNode }) {
  return (
    <div className="flex gap-3">
      <span className="mt-0.5 shrink-0 [&_svg]:size-5">{icon}</span>
      <div className="min-w-0 space-y-1.5">
        <p className="font-medium">{title}</p>
        {body && <div className="space-y-1 text-sm leading-relaxed text-muted-foreground">{body}</div>}
      </div>
    </div>
  )
}
