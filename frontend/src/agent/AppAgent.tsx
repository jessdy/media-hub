import { useMemo } from 'react'
import { useNavigate } from 'react-router-dom'
import { HeroUIAgent, createToolHelper, type GetAuthToken } from '@heroui/agent'
import { z } from '@heroui/agent/zod'
import { api, platformLabel, type Platform } from '@/api/client'

type AgentContext = {
  navigate: (path: string) => void
  page: () => { route: string; title: string }
}

const tool = createToolHelper<AgentContext>()

const getAuthToken: GetAuthToken = async (context) => {
  const response = await fetch('/api/heroui-agent/auth-token', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(context),
  })
  if (!response.ok) {
    const body = await response.text()
    throw new Error(body || 'Agent authentication failed')
  }
  return response.json()
}

const routeTitle: Record<string, string> = {
  '/': '运营总览',
  '/accounts': '账号中台',
  '/schedule': '发布调度',
  '/analytics': '数据看板',
  '/settings': '设置',
  '/studio': '创作',
}

export function AppAgent() {
  const navigate = useNavigate()
  const agentId = import.meta.env.VITE_HEROUI_AGENT_ID as string | undefined

  const context = useMemo<AgentContext>(() => ({
    navigate,
    page: () => ({
      route: window.location.pathname,
      title: routeTitle[window.location.pathname] || '沫沫工作台',
    }),
  }), [navigate])

  const tools = useMemo(() => [
    tool({
      name: 'navigate_console',
      displayName: '跳转控制台页面',
      description: 'Navigate 沫沫工作台 to the dashboard overview, accounts, studio, schedule, analytics, or settings pages.',
      icon: 'navigate',
      parameters: z.object({
        page: z.enum(['dashboard', 'accounts', 'studio', 'schedule', 'analytics', 'settings']),
      }),
      execute: ({ page }, ctx) => {
        const path = page === 'dashboard' ? '/' : `/${page}`
        ctx.navigate(path)
        return { opened: true, path, title: routeTitle[path] }
      },
    }),
    tool({
      name: 'list_accounts',
      displayName: '列出账号',
      description: 'List connected media accounts with platform and login status. Optional platform filter.',
      icon: 'database',
      parameters: z.object({
        platform: z.enum(['xhs', 'wechat_mp', 'baijiahao', 'toutiao', 'x']).optional(),
      }),
      execute: async ({ platform }) => {
        const { data } = await api.get('/accounts', {
          params: platform ? { platform } : undefined,
        })
        return {
          count: data.length,
          accounts: data.map((a: { id: string; display_name: string; platform: Platform; status: string }) => ({
            id: a.id,
            name: a.display_name,
            platform: platformLabel[a.platform] || a.platform,
            status: a.status,
          })),
        }
      },
    }),
    tool({
      name: 'list_publish_tasks',
      displayName: '列出发布任务',
      description: 'List recent publish tasks with status and remote URL or error.',
      icon: 'view',
      parameters: z.object({
        limit: z.number().int().min(1).max(50).optional(),
      }),
      execute: async ({ limit }) => {
        const { data } = await api.get('/publish-tasks')
        const items = (Array.isArray(data) ? data : []).slice(0, limit ?? 20)
        return {
          count: items.length,
          tasks: items.map((t: {
            id: string
            post_title?: string
            account_name?: string
            account_platform?: Platform
            status: string
            remote_url?: string
            error?: string
            scheduled_at: string
          }) => ({
            id: t.id,
            post: t.post_title,
            account: t.account_name,
            platform: t.account_platform ? platformLabel[t.account_platform] : undefined,
            status: t.status,
            result: t.remote_url || t.error || null,
            scheduledAt: t.scheduled_at,
          })),
        }
      },
    }),
    tool({
      name: 'collect_metrics',
      displayName: '触发采数',
      description: 'Enqueue a metrics collection job for all accounts or one account_id.',
      icon: 'sparkles',
      needsApproval: true,
      parameters: z.object({
        account_id: z.string().uuid().optional(),
      }),
      execute: async ({ account_id }) => {
        const { data } = await api.post('/metrics/collect', account_id ? { account_id } : {})
        return { queued: true, job_id: data.job_id }
      },
    }),
  ], [])

  if (!agentId) {
    return null
  }

  return (
    <HeroUIAgent
      agentId={agentId}
      getAuthToken={getAuthToken}
      context={context}
      tools={tools}
      appearance={{
        launcher: { position: 'bottom-right', offset: { x: 20, y: 20 } },
        theme: {
          colorScheme: 'light',
          colors: { accent: '#1f6b4a' },
        },
      }}
      startScreen={{
        greeting: '沫沫工作台助手',
        subtitle: '查询账号、跳转页面、查看发布任务或触发采数。',
        prompts: [
          '列出当前所有账号状态',
          '跳转到发布调度页',
          '最近有哪些发布任务失败了？',
          '帮我触发一次全账号采数',
        ],
      }}
      showBetaBadge
    />
  )
}
