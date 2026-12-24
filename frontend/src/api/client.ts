import axios from 'axios'

export const api = axios.create({
  baseURL: '/api',
  timeout: 60000,
})

export type Platform = 'xhs' | 'wechat_mp' | 'baijiahao' | 'toutiao' | 'x'

export type AccountStats = {
  followers: number
  following: number
  posts: number
  fetched_at?: string
}

export type Account = {
  id: string
  platform: Platform
  display_name: string
  status: 'login_ok' | 'expired' | 'disabled' | 'pending'
  obscura_identity: string
  fingerprint_seed: number
  storage_path: string
  proxy_url?: string
  timezone: string
  /** Filled in from the platform when somebody logs in. */
  meta?: {
    platform_uid?: string
    platform_name?: string
    avatar_url?: string
    stats?: AccountStats
  }
  cdp_endpoint?: string
  last_login_at?: string
  created_at: string
}

export type LoginStatus = {
  state: 'idle' | 'waiting' | 'resolving' | 'success' | 'cancelled' | 'timeout' | 'failed'
  message?: string
  login_url?: string
  hint?: string
  name?: string
  platform_uid?: string
  name_resolved?: boolean
  duplicate_of?: string
  mode?: 'natural' | string
  view?: 'remote' | string
  view_width?: number
  view_height?: number
}

export type Post = {
  id: string
  title: string
  body: string
  cover_path?: string
  media_paths: string[]
  platform_fields: Record<string, unknown>
  status: 'draft' | 'ready' | 'archived'
  created_at: string
  updated_at: string
}

export type PublishTask = {
  id: string
  post_id: string
  account_id: string
  scheduled_at: string
  finished_at?: string
  status: 'pending' | 'running' | 'success' | 'failed' | 'cancelled'
  remote_url?: string
  error?: string
  post_title?: string
  account_name?: string
  account_platform?: Platform
}

export type StudioScheduleRun = {
  scheduled_at?: string
  finished_at?: string
  status: string
  summary?: string
}

export type StudioSchedule = {
  id: string
  title: string
  kind: string
  status: string
  source?: 'dsh' | 'host' | string
  account_id?: string
  account_name?: string
  platform?: Platform
  scheduled_at?: string
  rrule?: string
  last_run_at?: string
  last_result?: string
  last_summary?: string
  runs?: StudioScheduleRun[]
}

export type StudioHire = {
  id: string
  accountId: string
  name: string
  role: string
  ready: boolean
  skills: { id: string; name: string }[] | null
  mcp: { serverName: string }[] | null
}

export type StudioStaff = {
  accounts: { id: string; positioning: string }[]
  hires: StudioHire[]
}

export type MetricsSnapshot = {
  id: string
  account_id: string
  post_id?: string
  metric_date: string
  followers: number
  following: number
  posts: number
  posts_new: number
  views: number
  likes: number
  comments: number
  shares: number
}

export type AppVersion = {
  version: string
  changelog?: string
}

export const platformLabel: Record<Platform, string> = {
  xhs: '小红书',
  wechat_mp: '公众号',
  baijiahao: '百家号',
  toutiao: '头条',
  x: 'X',
}
