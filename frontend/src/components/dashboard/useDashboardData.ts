import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type Account, type MetricsSnapshot, type Post, type PublishTask } from '@/api/client'

export type DashboardData = {
  accounts: Account[]
  posts: Post[]
  tasks: PublishTask[]
  metrics: MetricsSnapshot[]
}

export type DashboardState = 'loading' | 'online' | 'offline'

/** 定时刷新总览，请求失败时保留上一次的数据。 */
export function useDashboardData(intervalMs = 30_000) {
  const [data, setData] = useState<DashboardData | null>(null)
  const [state, setState] = useState<DashboardState>('loading')
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const alive = useRef(true)

  const refresh = useCallback(async () => {
    setRefreshing(true)
    try {
      const [accounts, posts, tasks, metrics] = await Promise.all([
        api.get<Account[]>('/accounts'),
        api.get<Post[]>('/posts'),
        api.get<PublishTask[]>('/publish-tasks'),
        api.get<MetricsSnapshot[]>('/metrics'),
      ])
      if (!alive.current) return
      setData({
        accounts: accounts.data ?? [],
        posts: posts.data ?? [],
        tasks: tasks.data ?? [],
        metrics: metrics.data ?? [],
      })
      setState('online')
      setUpdatedAt(new Date())
    } catch {
      if (alive.current) setState('offline')
    } finally {
      if (alive.current) setRefreshing(false)
    }
  }, [])

  useEffect(() => {
    alive.current = true
    refresh()
    const timer = window.setInterval(refresh, intervalMs)
    return () => {
      alive.current = false
      window.clearInterval(timer)
    }
  }, [refresh, intervalMs])

  return { data, state, updatedAt, refreshing, refresh }
}
