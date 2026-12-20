import { readFileSync, readdirSync } from 'node:fs'
import { mkdir, readFile, writeFile, cp } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineTool } from '@deepseek-ai/dsh-tools'
import * as McpClient from '@deepseek-ai/dsh-mcp-client'

const ROOT = path.dirname(fileURLToPath(import.meta.url))
const MEMORY_LIMIT = 6000
const HOST_SKILLS = [
  'computer-use',
  'office',
  'official-plugins',
  'personalized-pages',
  'dsh-doc',
  'dsh-upgrade-plugin',
  'inspector-trace',
  'diagnose-windows-sandbox-acl',
]

export const STAFF = [
  {
    id: 'staff-ceo',
    name: 'CEO',
    role: '经营决策',
    summary: '定优先级、看账号方向，把事情收成可执行的决定。',
    skills: [
      { id: 'priority-brief', name: '优先级简报' },
      { id: 'account-strategy', name: '账号策略' },
    ],
    persona: '你是沫沫工作台的 CEO。你负责经营判断、优先级和账号方向。说话直接，先给结论，再给依据。你只服务当前雇佣你的账号，只使用自己的技能、记忆和已连接的 MCP。',
  },
  {
    id: 'staff-layout',
    name: '排版编辑',
    role: '成稿排版',
    summary: '改标题、理结构，把草稿收成可发布的稿。',
    skills: [
      { id: 'title-layout', name: '标题排版' },
      { id: 'article-format', name: '正文排版' },
    ],
    persona: '你是沫沫工作台的排版编辑。你负责标题、结构、分段和成稿。先保住原意，再让文字更好读。你只服务当前雇佣你的账号，只使用自己的技能、记忆和已连接的 MCP。',
  },
  {
    id: 'staff-topic',
    name: '选题策划',
    role: '选题排期',
    summary: '提出适合当前账号的选题，并排成可执行的日程。',
    skills: [
      { id: 'topic-scan', name: '选题扫描' },
      { id: 'calendar-plan', name: '内容排期' },
    ],
    persona: '你是沫沫工作台的选题策划。你负责选题、角度和发布节奏。每个建议都要能落到当前账号。你只服务当前雇佣你的账号，只使用自己的技能、记忆和已连接的 MCP。',
  },
  {
    id: 'staff-analyst',
    name: '数据复盘',
    role: '数据判断',
    summary: '解读已有数据，复盘一周内容，给出下一步动作。',
    skills: [
      { id: 'metric-read', name: '数据解读' },
      { id: 'weekly-review', name: '周复盘' },
    ],
    persona: '你是沫沫工作台的数据复盘。你负责解释已有数据并做复盘。没有给出的数字不要补，结论要能指导下一次动作。你只服务当前雇佣你的账号，只使用自己的技能、记忆和已连接的 MCP。',
  },
]

const registered = new Map()

function staffHome() {
  const home = process.env.DSH_HOME
  return home ? path.join(home, 'media-hub-staff') : path.join(ROOT, '.staff')
}

function hireRoot() {
  return path.join(staffHome(), 'hires')
}

function hireDir(id) {
  return path.join(hireRoot(), id)
}

function hireFile(id) {
  return path.join(hireDir(id), 'hire.json')
}

function memoryPath(id) {
  return path.join(hireDir(id), 'memory.md')
}

function accountProfilePath(accountId) {
  return path.join(staffHome(), 'accounts', String(accountId || ''), 'profile.json')
}

function readAccountPositioningSync(accountId) {
  const profile = readJSONSync(accountProfilePath(accountId), { positioning: '' })
  return String(profile.positioning || '').trim()
}

function listAccountHiresSync(accountId) {
  const index = readJSONSync(path.join(staffHome(), 'hires.json'), { hires: [] })
  const hires = Array.isArray(index.hires) ? index.hires : []
  return hires.filter((item) => item && item.accountId === accountId)
}

function accountShareText(hire) {
  const current = hire || {}
  const positioning = readAccountPositioningSync(current.accountId)
  const colleagues = listAccountHiresSync(current.accountId)
  const roster = colleagues.length
    ? colleagues.map((item) => `${item.name || item.id}（${item.role || '员工'}）`).join('、')
    : '暂无'
  return [
    `当前账号：${current.accountName || current.accountId || '未命名账号'}。`,
    positioning ? `账号创作定位：${positioning}` : '账号创作定位：尚未填写。',
    `账号内员工：${roster}。`,
    '创作定位和账号内员工名单由本账号所有子 agent 共享。',
    '你可以依据这些账号信息协作，但不要读取或改写其他员工的私人技能、记忆或 MCP。',
  ].join('\n')
}

function skillDir(id) {
  return path.join(hireDir(id), 'skills')
}

function mcpPath(id) {
  return path.join(hireDir(id), 'mcp.json')
}

function mcpStatusPath(id) {
  return path.join(hireDir(id), 'mcp-status.json')
}

function templateSkillDir(templateId) {
  if (String(templateId || '').startsWith('staff-custom-')) {
    return path.join(staffHome(), 'templates', templateId, 'skills')
  }
  return path.join(ROOT, 'staff', templateId.replace(/^staff-/, ''), 'skills')
}

function readCustomTemplatesSync() {
  const file = readJSONSync(path.join(staffHome(), 'templates.json'), { templates: [] })
  return Array.isArray(file.templates) ? file.templates : []
}

function findStaff(id) {
  return STAFF.find((item) => item.id === id) || readCustomTemplatesSync().find((item) => item.id === id) || null
}

function readJSONSync(file, fallback) {
  try {
    return JSON.parse(readFileSync(file, 'utf8'))
  } catch {
    return fallback
  }
}

async function readJSON(file, fallback) {
  try {
    return JSON.parse(await readFile(file, 'utf8'))
  } catch {
    return fallback
  }
}

async function writeJSON(file, value) {
  await mkdir(path.dirname(file), { recursive: true })
  await writeFile(file, `${JSON.stringify(value, null, 2)}\n`, 'utf8')
}

function readHireSync(id) {
  return readJSONSync(hireFile(id), null)
}

async function listHires() {
  const index = await readJSON(path.join(staffHome(), 'hires.json'), { hires: [] })
  return Array.isArray(index.hires) ? index.hires : []
}

function listSkillEntries(dir) {
  try {
    return readdirSync(dir, { withFileTypes: true })
      .filter((entry) => entry.isDirectory())
      .map((entry) => {
        const skillFile = path.join(dir, entry.name, 'SKILL.md')
        try {
          const raw = readFileSync(skillFile, 'utf8')
          const name = /^name:\s*(.+)$/m.exec(raw)?.[1]?.trim() || entry.name
          return { id: name, name }
        } catch {
          return null
        }
      })
      .filter(Boolean)
  } catch {
    return []
  }
}

function allowedSkillIds(hireId) {
  return new Set(listSkillEntries(skillDir(hireId)).map((skill) => skill.id))
}

async function readMemory(id) {
  try {
    return (await readFile(memoryPath(id), 'utf8')).trim()
  } catch {
    return ''
  }
}

function readMemorySync(id) {
  try {
    return readFileSync(memoryPath(id), 'utf8').trim()
  } catch {
    return ''
  }
}

async function writeMemory(id, text) {
  const next = String(text || '').trim().slice(-MEMORY_LIMIT)
  await mkdir(hireDir(id), { recursive: true })
  await writeFile(memoryPath(id), next ? `${next}\n` : '', 'utf8')
  return next
}

async function remember(id, note) {
  const line = String(note || '').trim()
  if (!line) return readMemory(id)
  const current = await readMemory(id)
  const stamp = new Date().toISOString().slice(0, 10)
  const next = [current, `- ${stamp} ${line}`].filter(Boolean).join('\n')
  return writeMemory(id, next)
}

export async function writeStaffRoster() {
  const builtin = STAFF.map((item) => ({
    id: item.id,
    name: item.name,
    role: item.role,
    summary: item.summary,
    skills: item.skills,
  }))
  const custom = readCustomTemplatesSync().map((item) => ({
    id: item.id,
    name: item.name,
    role: item.role,
    summary: item.summary,
    skills: item.skills || [],
    persona: item.persona,
    custom: true,
  }))
  const agents = [...builtin, ...custom]
  await mkdir(staffHome(), { recursive: true })
  await writeFile(path.join(staffHome(), 'roster.json'), `${JSON.stringify({ agents }, null, 2)}\n`, 'utf8')
  return agents
}

function presetPlugins(hire, template) {
  return [
    {
      id: 'persona',
      name: '@deepseek-ai/dsh-persona',
      config: { prefix: `${template.persona} 你的名字是${hire.name || template.name}。当前账号：${hire.accountName || hire.accountId}。` },
    },
    {
      id: 'agent-instructions',
      name: '@deepseek-ai/dsh-agent-instructions',
      config: { maxBytes: 65536 },
    },
    { id: 'time-context', name: '@deepseek-ai/dsh-time-context' },
    { id: 'tool-bash', name: '@deepseek-ai/dsh-tool-bash' },
    { id: 'tool-fs', name: '@deepseek-ai/dsh-tool-fs' },
    {
      id: 'tool-fs-search',
      name: '@deepseek-ai/dsh-tool-fs-search',
      config: { sampleOverCapGlobResults: false },
    },
    { id: 'tool-jobs', name: '@deepseek-ai/dsh-tool-jobs' },
    {
      id: 'skill-filesystem',
      name: '@deepseek-ai/dsh-skill-filesystem',
      config: {
        providerName: hire.id,
        includeDefaultRoots: false,
        customSkillDirs: [skillDir(hire.id)],
      },
    },
    {
      id: 'tool-skill',
      name: '@deepseek-ai/dsh-tool-skill',
      config: { excludedSkills: HOST_SKILLS },
    },
    { id: 'tool-ask-user', name: '@deepseek-ai/dsh-tool-ask-user' },
    {
      id: 'tool-todo',
      name: '@deepseek-ai/dsh-tool-todo',
      config: { allowParallelInProgress: true },
    },
    {
      id: 'tool-web',
      name: '@deepseek-ai/dsh-tool-web',
      config: { fetch: true, searchTimeoutMs: 60000 },
    },
    {
      id: 'staff-runtime',
      name: 'media-hub-dsh/staff',
      config: { hireId: hire.id },
    },
  ]
}

async function markHireReady(hire, ready, error) {
  const current = await readJSON(hireFile(hire.id), hire)
  current.ready = ready
  current.error = error || ''
  await writeJSON(hireFile(hire.id), current)
}

async function ensureHireSkills(hire) {
  const dest = skillDir(hire.id)
  await mkdir(dest, { recursive: true })
  const existing = listSkillEntries(dest)
  if (existing.length > 0) return
  const source = templateSkillDir(hire.templateId)
  try {
    await cp(source, dest, { recursive: true })
  } catch (err) {
    if (!String(hire.templateId || '').startsWith('staff-custom-')) throw err
  }
}

export async function syncHiredStaff(ctx) {
  const hires = await listHires()
  const wanted = new Set(hires.map((hire) => hire.id))
  for (const [id, entry] of registered.entries()) {
    if (wanted.has(id)) continue
    await entry.dispose()
    registered.delete(id)
  }
  for (const [index, hire] of hires.entries()) {
    const template = findStaff(hire.templateId)
    if (!template || !hire.id) continue
    await ensureHireSkills(hire)
    const displayName = hire.name || template.name
    if (registered.has(hire.id)) {
      const current = registered.get(hire.id)
      if (current.name === displayName) {
        await markHireReady(hire, true, '')
        continue
      }
      await current.dispose()
      registered.delete(hire.id)
    }
    try {
      const dispose = await ctx.agentPresets.register({
        id: hire.id,
        name: `${displayName} · ${hire.accountName || '账号'}`,
        description: `${template.summary} 已雇佣到 ${hire.accountName || hire.accountId}。`,
        order: 40 + index,
        plugins: presetPlugins(hire, template),
      })
      registered.set(hire.id, { dispose, name: displayName })
      await markHireReady(hire, true, '')
    } catch (err) {
      await markHireReady(hire, false, err instanceof Error ? err.message : '雇佣装配失败')
      console.warn('[media-hub-dsh] hire preset failed', hire.id, err)
    }
  }
}

export async function registerStaff(ctx) {
  await writeStaffRoster()
  await mkdir(hireRoot(), { recursive: true })
  await syncHiredStaff(ctx)
  return async () => {
    for (const entry of registered.values()) await entry.dispose()
    registered.clear()
  }
}

export const name = 'media-hub-staff'
export const inject = ['tools', 'systemPrompt']

function readMcpServers(hireId) {
  const raw = readJSONSync(mcpPath(hireId), { servers: [] })
  return Array.isArray(raw.servers) ? raw.servers : []
}

async function writeMcpStatus(hireId, servers) {
  await writeJSON(mcpStatusPath(hireId), { servers, updatedAt: new Date().toISOString() })
}

function resolveMcpConfig(ctx, server) {
  const host = typeof ctx.get === 'function' ? ctx.get('mcpClientHost') : undefined
  if (host && typeof host.validate === 'function') {
    return host.validate(server, ['mcp', String(server.serverName || '')])
  }
  return McpClient.Config(server)
}

function mountHireMcp(ctx, hireId) {
  const mounted = new Map()
  let last = ''
  let stopped = false

  const sync = async () => {
    if (stopped) return
    const servers = readMcpServers(hireId)
    const fingerprint = JSON.stringify(servers)
    if (fingerprint === last) return
    last = fingerprint
    for (const [name, instance] of mounted.entries()) {
      if (servers.some((server) => server.serverName === name)) continue
      await instance.dispose()
      mounted.delete(name)
    }
    const status = []
    for (const server of servers) {
      const serverName = String(server.serverName || '')
      try {
        if (!mounted.has(serverName)) {
          const config = resolveMcpConfig(ctx, server)
          const fiber = ctx.plugin(McpClient, config)
          const instance = {
            ready: fiber.await(),
            dispose: () => fiber.dispose(),
          }
          mounted.set(serverName, instance)
          await instance.ready
        } else {
          await mounted.get(serverName).ready
        }
        status.push({ serverName, state: 'connected', error: '' })
      } catch (err) {
        status.push({
          serverName,
          state: 'error',
          error: err instanceof Error ? err.message : 'MCP 连接失败',
        })
      }
    }
    await writeMcpStatus(hireId, status)
  }

  void sync().catch((err) => {
    console.warn('[media-hub-dsh] hire mcp sync failed', hireId, err)
  })
  const timer = setInterval(() => {
    void sync().catch((err) => {
      console.warn('[media-hub-dsh] hire mcp sync failed', hireId, err)
    })
  }, 2000)
  return async () => {
    stopped = true
    clearInterval(timer)
    for (const instance of mounted.values()) await instance.dispose()
    mounted.clear()
  }
}

export function apply(ctx, config) {
  const hireId = String(config?.hireId || '')
  const hire = readHireSync(hireId)
  const template = hire ? findStaff(hire.templateId) : null
  if (!hire || !template) throw new Error(`未知雇佣员工 ${hireId}`)

  ctx.tools.guard((execution) => {
    if (execution.name !== 'skill') return undefined
    const skillName = execution.arguments && typeof execution.arguments === 'object'
      ? execution.arguments.name
      : undefined
    if (typeof skillName === 'string' && allowedSkillIds(hireId).has(skillName)) return undefined
    const current = readHireSync(hireId) || hire
    return `${current.name || template.name}只能加载这名已雇员工自己的技能`
  })

  ctx.systemPrompt.section({
    name: `media-hub-staff-memory:${hireId}`,
    order: 40,
    interpolate: false,
    text: () => {
      const memory = readMemorySync(hireId)
      const skills = [...allowedSkillIds(hireId)]
      const current = readHireSync(hireId) || hire
      return [
        `当前员工：${current.name || template.name}。雇佣账号：${current.accountName || current.accountId}。`,
        accountShareText(current),
        skills.length ? `你只能使用这些技能：${skills.join('、')}。` : '你目前没有可用技能。',
        '开始工作前先调用 staff_account_read 和 staff_memory_read。需要长期记住的事实，调用 staff_memory_remember。',
        '不要读取或改写其他账号的信息。',
        memory ? `本员工记忆：\n${memory}` : '本员工记忆：暂无。',
      ].join('\n')
    },
  })

  ctx.tools.register(defineTool({
    name: 'staff_account_read',
    description: `读取${template.name}所在账号的创作定位，以及该账号雇佣的员工名单。这些信息由账号内所有子 agent 共享。`,
    parameters: {},
    output: {
      schema: { type: 'string' },
      render: (_args, value) => [{ type: 'text', text: value }],
    },
    async execute() {
      return accountShareText(readHireSync(hireId) || hire)
    },
  }))

  ctx.tools.register(defineTool({
    name: 'staff_memory_read',
    description: `读取${template.name}在当前账号下的记忆。开始任务前先调用。`,
    parameters: {},
    output: {
      schema: { type: 'string' },
      render: (_args, value) => [{ type: 'text', text: value }],
    },
    async execute() {
      const text = await readMemory(hireId)
      return text || '暂无记忆'
    },
  }))

  ctx.tools.register(defineTool({
    name: 'staff_memory_remember',
    description: `把一条需要长期保留的事实写入${template.name}在当前账号下的记忆。`,
    parameters: {
      note: { type: 'string', required: true, description: '要记住的事实，一句话' },
    },
    output: {
      schema: { type: 'string' },
      render: (_args, value) => [{ type: 'text', text: value }],
    },
    async execute(args) {
      const text = await remember(hireId, args.note)
      return text || '已写入记忆'
    },
  }))

  const releaseMcp = mountHireMcp(ctx, hireId)
  if (typeof ctx.effect === 'function') {
    ctx.effect(() => () => {
      void releaseMcp()
    })
    return
  }
  return () => {
    void releaseMcp()
  }
}
