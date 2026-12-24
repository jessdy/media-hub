import { useEffect, useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { BarChart3, Bot, CalendarClock, LayoutDashboard, Settings, Users } from 'lucide-react'
import { api, type AppVersion } from '@/api/client'
import { cn } from '@/lib/utils'

const nav = [
  { to: '/', label: '总览', hint: 'Overview', icon: LayoutDashboard, end: true },
  { to: '/accounts', label: '账号', hint: 'Accounts', icon: Users },
  { to: '/studio', label: '创作', hint: 'Create', icon: Bot },
  { to: '/schedule', label: '调度', hint: 'Schedule', icon: CalendarClock },
  { to: '/analytics', label: '数据', hint: 'Analytics', icon: BarChart3 },
  { to: '/settings', label: '设置', hint: 'Settings', icon: Settings },
]

type Health = 'checking' | 'online' | 'offline'

function useApiHealth(): { health: Health; version: string } {
  const [health, setHealth] = useState<Health>('checking')
  const [version, setVersion] = useState('')

  useEffect(() => {
    let alive = true
    const check = () => {
      api.get<AppVersion & { ok?: boolean }>('/health', { timeout: 5000 })
        .then((res) => {
          if (!alive) return
          setHealth('online')
          if (res.data.version) setVersion(res.data.version)
        })
        .catch(() => alive && setHealth('offline'))
    }
    check()
    const timer = window.setInterval(check, 30_000)
    return () => {
      alive = false
      window.clearInterval(timer)
    }
  }, [])

  return { health, version }
}

const healthMeta: Record<Health, { label: string; dot: string }> = {
  checking: { label: '连接中…', dot: 'bg-sidebar-foreground/40' },
  online: { label: '服务在线', dot: 'bg-emerald-400 shadow-[0_0_0_3px_rgb(52_211_153/0.2)]' },
  offline: { label: '服务离线', dot: 'bg-red-400 shadow-[0_0_0_3px_rgb(248_113_113/0.2)]' },
}

export function AppShell() {
  const { health, version } = useApiHealth()
  const studio = useLocation().pathname === '/studio'

  return (
    <div className={cn(studio ? 'flex h-dvh flex-col overflow-hidden lg:grid lg:grid-cols-[232px_minmax(0,1fr)]' : 'min-h-screen lg:grid lg:grid-cols-[232px_minmax(0,1fr)]')}>
      <aside className="relative z-20 flex flex-col overflow-hidden bg-sidebar text-sidebar-foreground lg:sticky lg:top-0 lg:h-screen">
        <div
          aria-hidden
          className="pointer-events-none absolute -top-24 -left-20 size-64 rounded-full bg-sidebar-primary/15 blur-3xl"
        />

        <div className="relative flex items-center gap-3 px-5 pt-5 pb-3 lg:pt-7 lg:pb-6">
          <span className="grid size-9 shrink-0 place-items-center rounded-[10px] bg-sidebar-primary font-display text-xl font-bold text-sidebar-primary-foreground shadow-[inset_0_-2px_0_rgb(0_0_0/0.15)]">
            沫
          </span>
          <div className="min-w-0">
            <div className="font-display text-[19px] font-semibold leading-tight tracking-tight text-sidebar-accent-foreground">
              沫沫工作台
            </div>
            <p className="truncate text-[11px] text-sidebar-foreground/65">多平台账号 · 指纹隔离</p>
            {version ? (
              <NavLink to="/settings#version" className="mt-0.5 inline-block font-mono text-[10px] text-sidebar-foreground/50 hover:text-sidebar-accent-foreground">
                v{version}
              </NavLink>
            ) : null}
          </div>
        </div>

        <p className="relative hidden px-5 pt-2 pb-2 font-mono text-[10px] uppercase tracking-[0.2em] text-sidebar-foreground/45 lg:block">
          工作台
        </p>
        <nav className="relative flex gap-1 overflow-x-auto px-3 pb-3 lg:flex-col lg:pb-0">
          {nav.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              className={({ isActive }) =>
                cn(
                  'group relative inline-flex shrink-0 items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium whitespace-nowrap transition-colors',
                  'outline-none focus-visible:ring-2 focus-visible:ring-sidebar-ring',
                  isActive
                    ? 'bg-sidebar-accent text-sidebar-accent-foreground shadow-[inset_0_1px_0_rgb(255_255_255/0.06)]'
                    : 'text-sidebar-foreground/80 hover:bg-sidebar-accent/50 hover:text-sidebar-accent-foreground',
                )
              }
            >
              {({ isActive }) => (
                <>
                  <span
                    aria-hidden
                    className={cn(
                      'absolute top-1/2 left-0 hidden h-4 w-[3px] -translate-y-1/2 rounded-r-full bg-sidebar-primary transition-opacity lg:block',
                      isActive ? 'opacity-100' : 'opacity-0',
                    )}
                  />
                  <item.icon className={cn('size-4', isActive ? 'text-sidebar-primary' : 'opacity-70')} />
                  {item.label}
                  <span className="ml-auto hidden font-mono text-[10px] tracking-wide text-sidebar-foreground/40 lg:inline">
                    {item.hint}
                  </span>
                </>
              )}
            </NavLink>
          ))}
        </nav>

        <div className="relative mt-auto hidden border-t border-sidebar-border px-5 py-4 lg:block">
          <div className="flex items-center gap-2.5 text-xs text-sidebar-foreground/85" role="status">
            <span className={cn('size-2 rounded-full', healthMeta[health].dot)} />
            {healthMeta[health].label}
          </div>
          <p className="mt-1.5 text-[11px] leading-relaxed text-sidebar-foreground/50">
            小红书 · 公众号 · 百家号 · 头条 · X
          </p>
          {version ? (
            <NavLink to="/settings#version" className="mt-1.5 inline-block font-mono text-[10px] text-sidebar-foreground/45 hover:text-sidebar-accent-foreground">
              版本 v{version}
            </NavLink>
          ) : null}
        </div>
      </aside>

      <main className={cn('min-w-0', studio ? 'min-h-0 flex-1 overflow-hidden lg:h-screen' : 'px-5 py-7 sm:px-8 lg:px-10 lg:py-10')}>
        <div className={studio ? 'h-full min-h-0' : 'mx-auto max-w-6xl'}>
          <Outlet />
        </div>
      </main>
    </div>
  )
}
