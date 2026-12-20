import { mkdir, readFile, realpath } from 'node:fs/promises'
import path from 'node:path'
import { registerStaff, syncHiredStaff, writeStaffRoster } from './staff.js'

export const name = 'media-hub-dsh'
export const inject = ['workspaceRegistry', 'pluginManager', 'agentPresets']

const BUILTIN = 'media-hub-dsh'
const BUILTIN_REASON = 'management-required'

function refuseBuiltinChange() {
  const err = new Error('media-hub-dsh 是工作室内置插件，不能停用或卸载')
  err.code = BUILTIN_REASON
  throw err
}

function lockBundle(bundle) {
  if (!bundle || bundle.name !== BUILTIN) return bundle
  return { ...bundle, removable: false, readOnlyReason: BUILTIN_REASON }
}

function lockPlugin(entry) {
  const moduleName = entry?.moduleName || entry?.name
  if (moduleName !== BUILTIN && entry?.id !== BUILTIN && entry?.rowId !== BUILTIN) return entry
  const next = { ...entry, readOnlyReason: BUILTIN_REASON }
  delete next.patchId
  return next
}

function protectPluginManager(ctx) {
  const manager = ctx.pluginManager
  if (!manager || manager.__mediaHubBuiltin) return () => {}
  const orig = {
    listBundles: manager.listBundles.bind(manager),
    listPlugins: manager.listPlugins.bind(manager),
    setBundleEnabled: manager.setBundleEnabled.bind(manager),
    setPluginEnabled: manager.setPluginEnabled.bind(manager),
    removeBundle: manager.removeBundle.bind(manager),
  }
  manager.listBundles = async (options) => (await orig.listBundles(options)).map(lockBundle)
  manager.listPlugins = async () => (await orig.listPlugins()).map(lockPlugin)
  manager.setBundleEnabled = async (name, enabled) => {
    if (name === BUILTIN && enabled === false) refuseBuiltinChange()
    return orig.setBundleEnabled(name, enabled)
  }
  manager.setPluginEnabled = async (id, enabled) => {
    if (enabled === false) {
      const rows = await orig.listPlugins()
      const row = rows.find((item) => item.entryId === id)
      if (row && ((row.moduleName || row.name) === BUILTIN || row.id === BUILTIN)) refuseBuiltinChange()
    }
    return orig.setPluginEnabled(id, enabled)
  }
  manager.removeBundle = async (name) => {
    if (name === BUILTIN) refuseBuiltinChange()
    return orig.removeBundle(name)
  }
  manager.__mediaHubBuiltin = true
  return () => {
    Object.assign(manager, orig)
    delete manager.__mediaHubBuiltin
  }
}

async function keepBuiltinEnabled(ctx) {
  const manager = ctx.pluginManager
  if (!manager) return
  const bundles = await manager.listBundles({ names: [BUILTIN] })
  const bundle = Array.isArray(bundles) ? bundles.find((item) => item.name === BUILTIN) : undefined
  if (bundle?.installed && bundle.enabled === false) {
    await manager.setBundleEnabled(BUILTIN, true)
  }
  const plugins = await manager.listPlugins()
  for (const row of plugins) {
    if ((row.moduleName || row.name) !== BUILTIN && row.id !== BUILTIN) continue
    if (row.enabled === false && row.entryId) await manager.setPluginEnabled(row.entryId, true)
  }
}

const PLATFORM_LABEL = {
  xhs: '小红书',
  wechat_mp: '公众号',
  baijiahao: '百家号',
  toutiao: '头条',
  x: 'X',
}

function mediaHubAPI() {
  return (process.env.MEDIA_HUB_API || '').replace(/\/$/, '')
}

function workspaceRoot() {
  return process.env.DSH_WORKSPACE || process.cwd()
}

function catalogPath() {
  const home = process.env.DSH_HOME
  return home ? path.join(home, 'media-hub-accounts.json') : ''
}

function titlesFor(accounts) {
  const counts = new Map()
  for (const acc of accounts) {
    const name = String(acc.display_name || acc.title || '').trim() || '未命名账号'
    counts.set(name, (counts.get(name) || 0) + 1)
  }
  return accounts.map((acc) => {
    const name = String(acc.display_name || acc.title || '').trim() || '未命名账号'
    const platform = String(acc.platform || '')
    const title = counts.get(name) > 1 ? `${name} · ${PLATFORM_LABEL[platform] || platform}` : name
    const id = String(acc.id || '')
    return {
      id,
      title: acc.title && acc.path ? String(acc.title) : title,
      path: acc.path || path.join(workspaceRoot(), 'accounts', id),
    }
  }).filter((item) => item.id && item.path)
}

async function readCatalog() {
  const api = mediaHubAPI()
  if (api) {
    try {
      const res = await fetch(`${api}/api/accounts`)
      if (res.ok) {
        const list = await res.json()
        if (Array.isArray(list)) return titlesFor(list)
      }
    } catch {
      // API may still be starting; fall through to the catalog file.
    }
  }
  const file = catalogPath()
  if (!file) return []
  try {
    const raw = JSON.parse(await readFile(file, 'utf8'))
    return titlesFor(Array.isArray(raw.accounts) ? raw.accounts : [])
  } catch {
    return []
  }
}

async function canonical(p) {
  try {
    return await realpath(p)
  } catch {
    return path.resolve(p)
  }
}

async function syncAccountWorkspaces(ctx) {
  const accounts = await readCatalog()
  const wanted = new Map()
  for (const acc of accounts) {
    await mkdir(acc.path, { recursive: true })
    const key = await canonical(acc.path)
    wanted.set(key, acc)
    const existing = await ctx.workspaceRegistry.resolveByPath(acc.path)
    if (!existing) {
      const created = await ctx.workspaceRegistry.create(acc.path, acc.title)
      if (created.title !== acc.title) await created.setTitle(acc.title)
      continue
    }
    if (existing.title !== acc.title) await existing.setTitle(acc.title)
  }

  const accountsRoot = await canonical(path.join(workspaceRoot(), 'accounts'))
  for (const workspace of ctx.workspaceRegistry.list()) {
    const current = await canonical(workspace.path)
    if (workspace.title === 'default-workspace' || path.basename(workspace.path) === 'default-workspace') {
      if (workspace.title !== '历史会话') await workspace.setTitle('历史会话')
      continue
    }
    if (current === accountsRoot || current.startsWith(accountsRoot + path.sep)) {
      if (!wanted.has(current)) await ctx.workspaceRegistry.delete(workspace.id)
    }
  }
}

export async function apply(ctx) {
  console.log('[media-hub-dsh] plugin loaded')
  const releaseManager = protectPluginManager(ctx)
  let releaseStaff = async () => {}
  try {
    releaseStaff = await registerStaff(ctx)
    console.log('[media-hub-dsh] staff market ready')
  } catch (err) {
    console.warn('[media-hub-dsh] staff market failed', err)
  }
  const run = () => {
    void syncAccountWorkspaces(ctx).catch((err) => {
      console.warn('[media-hub-dsh] account workspace sync failed', err)
    })
    void keepBuiltinEnabled(ctx).catch((err) => {
      console.warn('[media-hub-dsh] builtin plugin restore failed', err)
    })
    void writeStaffRoster().catch((err) => {
      console.warn('[media-hub-dsh] staff roster sync failed', err)
    })
    void syncHiredStaff(ctx).catch((err) => {
      console.warn('[media-hub-dsh] hired staff sync failed', err)
    })
  }
  run()
  const timer = setInterval(run, 2000)
  return () => {
    clearInterval(timer)
    releaseManager()
    void releaseStaff()
  }
}
