window.__ModuleLoader__.load({
  id: 'media-hub-dsh',
  factory(require) {
    const React = require('react')
    const h = React.createElement
    const { useEffect, useState } = React

    function Brand() {
      return h(
        'div',
        {
          'data-testid': 'media-hub-brand',
          style: {
            display: 'flex',
            alignItems: 'center',
            gap: '8px',
            padding: '6px 10px',
            fontSize: '12px',
            fontWeight: 600,
            letterSpacing: '0.01em',
            opacity: 0.86,
          },
        },
        '沫沫工作台 创作',
      )
    }

    function SidebarBrandMark() {
      return null
    }

    function SidebarBrandName() {
      return h(
        'span',
        {
          'data-testid': 'media-hub-sidebar-name',
          style: {
            display: 'inline-flex',
            alignItems: 'center',
            height: '24px',
            fontSize: '16px',
            fontWeight: 600,
            letterSpacing: '0.04em',
            lineHeight: '24px',
          },
        },
        '创作',
      )
    }

    function HeroBrandMark() {
      return null
    }

    function HeroFrame(props) {
      return props.children
    }

    const PHRASES = [
      ['选择一个工作区开始', '选择一个账号开始'],
      ['无法创建默认工作区，请通过“选择工作区”选择文件夹', '无法创建默认账号目录，请先在账号页添加账号'],
      ['请先选择工作区', '请先选择账号'],
      ['正在选择或添加工作区', '正在选择账号'],
      ['正在加载工作区…', '正在加载账号…'],
      ['未找到匹配的工作区', '未找到匹配的账号'],
      ['已存在名为“{name}”的工作区。', '已存在名为“{name}”的账号。'],
      ['将把“{name}”从工作区列表中移除。文件夹与会话记录会保留，其会话将显示在“未分组”下。', '将把“{name}”从账号列表中移除。文件夹与会话记录会保留，其会话将显示在“未分组”下。'],
      ['正在删除工作区…', '正在删除账号…'],
      ['添加工作区…', '添加账号…'],
      ['添加工作区', '添加账号'],
      ['选择工作区', '选择账号'],
      ['搜索工作区', '搜索账号'],
      ['按工作区树', '按账号树'],
      ['按工作区', '按账号'],
      ['重命名工作区', '重命名账号'],
      ['删除工作区', '删除账号'],
      ['工作区名称', '账号名称'],
      ['插件管理所需，不能停用或卸载', '创作内置插件，不能停用或卸载'],
      ['探索未至之境', '沫沫工作台'],
      ['Into the Unknown', '沫沫工作台'],
      ['Choose a workspace first.', 'Choose an account first.'],
      ['Unable to create default workspace. Use Choose workspace to select a folder.', 'Unable to create the default account folder. Add an account first.'],
      ['Selecting or adding a workspace', 'Selecting an account'],
      ['Add workspace', 'Add account'],
      ['Choose workspace', 'Choose account'],
      ['Search workspaces', 'Search accounts'],
      ['Workspace Tree', 'Account tree'],
      ['WorkSpace', 'Account'],
      ['Workspaces', 'Accounts'],
      ['Rename workspace', 'Rename account'],
      ['Delete workspace', 'Delete account'],
      ['Workspace name', 'Account name'],
    ]

    function rewriteLabel(value) {
      if (!value) return value
      if (value.includes('工作区内修改') || value.includes('工作区写入') || value.includes('workspace-write')) {
        return value
      }
      let next = value
      for (const [from, to] of PHRASES) next = next.split(from).join(to)
      next = next.replace(/工作区“/g, '账号“')
      next = next.replace(/Workspace "/g, 'Account "')
      if (next === '工作区') next = '账号'
      if (next === 'Workspace') next = 'Account'
      if (next === '预览版' || next === 'Preview') next = '默默工作'
      return next
    }

    function rewriteNode(node) {
      if (!node) return
      if (node.nodeType === Node.TEXT_NODE) {
        const next = rewriteLabel(node.nodeValue)
        if (next !== node.nodeValue) node.nodeValue = next
        return
      }
      if (node.nodeType !== Node.ELEMENT_NODE) return
      const el = node
      for (const attr of ['aria-label', 'title', 'placeholder']) {
        if (!el.hasAttribute || !el.hasAttribute(attr)) continue
        const current = el.getAttribute(attr)
        const next = rewriteLabel(current)
        if (next !== current) el.setAttribute(attr, next)
      }
      if (el.childNodes) {
        for (const child of el.childNodes) rewriteNode(child)
      }
    }

    function hideAddAccountControls(root) {
      const nodes = root.querySelectorAll('button, [role="menuitem"], [role="option"]')
      for (const node of nodes) {
        const label = `${node.getAttribute('aria-label') || ''} ${(node.innerText || '').trim()}`
        if (/(^|\s)(添加账号|添加工作区|Add account|Add workspace)/.test(label)) {
          node.style.display = 'none'
        }
      }
    }

    function lockBuiltinPlugin(root) {
      const reason = '创作内置插件，不能停用或卸载'
      const switches = root.querySelectorAll(
        '[aria-label="启用 media-hub-dsh"], [aria-label="Enable media-hub-dsh"], [aria-label="启用组件 media-hub-dsh"], [aria-label="Enable component media-hub-dsh"]',
      )
      for (const node of switches) {
        if (node.getAttribute('aria-disabled') !== 'true') node.setAttribute('aria-disabled', 'true')
        if (node.getAttribute('title') !== reason) node.setAttribute('title', reason)
        if ('disabled' in node && !node.disabled) node.disabled = true
        if (node.style.pointerEvents !== 'none') node.style.pointerEvents = 'none'
      }
      const uninstall = root.querySelectorAll('[aria-label="卸载 media-hub-dsh"], [aria-label="Uninstall media-hub-dsh"]')
      for (const node of uninstall) node.style.display = 'none'
      const card = root.querySelector('[data-plugin-package="media-hub-dsh"]')
      if (card && !card.querySelector('[data-media-hub-builtin]')) {
        const tag = document.createElement('span')
        tag.setAttribute('data-media-hub-builtin', '1')
        tag.textContent = '内置'
        tag.style.cssText = 'margin-left:6px;font-size:11px;opacity:.72;'
        const title = card.querySelector('h3, [class*="title"]') || card
        title.appendChild(tag)
      }
    }

    function hideAppearanceRow(root) {
      const nodes = root.querySelectorAll('div, span, p, h2, h3')
      for (const node of nodes) {
        const text = (node.textContent || '').trim()
        if (text !== '外观' && text !== 'Appearance') continue
        const group = node.parentElement
        if (group) group.style.display = 'none'
      }
    }

    function lockLightTheme(ctx) {
      const theme = ctx.theme || (typeof ctx.get === 'function' ? ctx.get('theme') : null)
      if (!theme || typeof theme.setTheme !== 'function' || typeof theme.getTheme !== 'function') return
      const enforce = () => {
        const snap = theme.getTheme()
        if (!snap) return
        if (snap.preference !== 'light' || (snap.active && snap.active.colorScheme !== 'light')) {
          theme.setTheme('light')
        }
      }
      enforce()
      if (typeof ctx.on === 'function') ctx.on('theme/change', enforce)
    }

    function installAccountChrome() {
      if (document.getElementById('media-hub-account-style')) return
      const style = document.createElement('style')
      style.id = 'media-hub-account-style'
      style.textContent = [
        'button[aria-label="添加工作区"],button[aria-label="添加账号"],button[aria-label="Add workspace"],button[aria-label="Add account"]{display:none!important;}',
        '[class*="fishHitbox"],canvas[data-home-whale]{display:none!important;}',
        'button[aria-label="卸载 media-hub-dsh"],button[aria-label="Uninstall media-hub-dsh"]{display:none!important;}',
        '[aria-label="启用 media-hub-dsh"],[aria-label="Enable media-hub-dsh"],[aria-label="启用组件 media-hub-dsh"],[aria-label="Enable component media-hub-dsh"]{pointer-events:none!important;opacity:.55;}',
        'html,body{color-scheme:light!important;}',
      ].join('')
      document.documentElement.appendChild(style)

      const apply = () => {
        rewriteNode(document.body)
        hideAddAccountControls(document)
        hideAppearanceRow(document)
        lockBuiltinPlugin(document)
      }
      apply()
      const observer = new MutationObserver(() => apply())
      observer.observe(document.body, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['aria-label', 'title', 'placeholder'] })
    }

    const STAFF_FALLBACK = [
      { id: 'staff-ceo', name: 'CEO', role: '经营决策', summary: '定优先级、看账号方向，把事情收成可执行的决定。', skills: [{ id: 'priority-brief', name: '优先级简报' }, { id: 'account-strategy', name: '账号策略' }] },
      { id: 'staff-layout', name: '排版编辑', role: '成稿排版', summary: '改标题、理结构，把草稿收成可发布的稿。', skills: [{ id: 'title-layout', name: '标题排版' }, { id: 'article-format', name: '正文排版' }] },
      { id: 'staff-topic', name: '选题策划', role: '选题排期', summary: '提出适合当前账号的选题，并排成可执行的日程。', skills: [{ id: 'topic-scan', name: '选题扫描' }, { id: 'calendar-plan', name: '内容排期' }] },
      { id: 'staff-analyst', name: '数据复盘', role: '数据判断', summary: '解读已有数据，复盘一周内容，给出下一步动作。', skills: [{ id: 'metric-read', name: '数据解读' }, { id: 'weekly-review', name: '周复盘' }] },
    ]

    const fieldStyle = {
      width: '100%',
      boxSizing: 'border-box',
      border: '1px solid var(--dsw-alias-border-l3)',
      borderRadius: 8,
      background: 'var(--dsw-alias-bg-layer-1)',
      color: 'inherit',
      padding: '8px 10px',
      fontSize: 13,
    }

    async function readAPI(url, options) {
      const res = await fetch(url, options)
      const data = await res.json().catch(() => ({}))
      if (!res.ok) throw new Error(data.error || '请求失败')
      return data
    }

    // Font Awesome Free 7.3.1 icons, CC BY 4.0. https://fontawesome.com/license/free
    const FA_USERS = {
      viewBox: '0 0 640 512',
      path: 'M320 16a104 104 0 1 1 0 208 104 104 0 1 1 0-208zM96 88a72 72 0 1 1 0 144 72 72 0 1 1 0-144zM0 416c0-70.7 57.3-128 128-128 12.8 0 25.2 1.9 36.9 5.4-32.9 36.8-52.9 85.4-52.9 138.6l0 16c0 11.4 2.4 22.2 6.7 32L32 480c-17.7 0-32-14.3-32-32l0-32zm521.3 64c4.3-9.8 6.7-20.6 6.7-32l0-16c0-53.2-20-101.8-52.9-138.6 11.7-3.5 24.1-5.4 36.9-5.4 70.7 0 128 57.3 128 128l0 32c0 17.7-14.3 32-32 32l-86.7 0zM472 160a72 72 0 1 1 144 0 72 72 0 1 1 -144 0zM160 432c0-88.4 71.6-160 160-160s160 71.6 160 160l0 16c0 17.7-14.3 32-32 32l-256 0c-17.7 0-32-14.3-32-32l0-16z',
    }
    const FA_PUZZLE = {
      viewBox: '0 0 512 512',
      path: 'M224 0c35.3 0 64 21.5 64 48 0 10.4-4.4 20-12 27.9-6.6 6.9-12 15.3-12 24.9 0 15 12.2 27.2 27.2 27.2l44.8 0c26.5 0 48 21.5 48 48l0 44.8c0 15 12.2 27.2 27.2 27.2 9.5 0 18-5.4 24.9-12 7.9-7.5 17.5-12 27.9-12 26.5 0 48 28.7 48 64s-21.5 64-48 64c-10.4 0-20.1-4.4-27.9-12-6.9-6.6-15.3-12-24.9-12-15 0-27.2 12.2-27.2 27.2L384 464c0 26.5-21.5 48-48 48l-56.8 0c-12.8 0-23.2-10.4-23.2-23.2 0-9.2 5.8-17.3 13.2-22.8 11.6-8.7 18.8-20.7 18.8-34 0-26.5-28.7-48-64-48s-64 21.5-64 48c0 13.3 7.2 25.3 18.8 34 7.4 5.5 13.2 13.5 13.2 22.8 0 12.8-10.4 23.2-23.2 23.2L48 512c-26.5 0-48-21.5-48-48L0 343.2c0-12.8 10.4-23.2 23.2-23.2 9.2 0 17.3 5.8 22.8 13.2 8.7 11.6 20.7 18.8 34 18.8 26.5 0 48-28.7 48-64s-21.5-64-48-64c-13.3 0-25.3 7.2-34 18.8-5.5 7.4-13.5 13.2-22.8 13.2-12.8 0-23.2-10.4-23.2-23.2L0 176c0-26.5 21.5-48 48-48l108.8 0c15 0 27.2-12.2 27.2-27.2 0-9.5-5.4-18-12-24.9-7.5-7.9-12-17.5-12-27.9 0-26.5 28.7-48 64-48z',
    }

    function FontAwesomeIcon(props) {
      const size = props && props.size ? props.size : 16
      const icon = props && props.icon ? props.icon : FA_USERS
      return h(
        'svg',
        {
          'aria-hidden': true,
          focusable: 'false',
          viewBox: icon.viewBox,
          width: size,
          height: size,
          'data-icon': props && props.name ? props.name : undefined,
          style: {
            display: 'block',
            width: size,
            height: size,
            fill: 'currentColor',
            flex: 'none',
          },
        },
        h('path', { d: icon.path }),
      )
    }

    function StaffMarketIcon(props) {
      const size = props && props.size ? props.size : 16
      return h(FontAwesomeIcon, { size, icon: FA_USERS, name: 'users' })
    }

    const staffCache = { templates: STAFF_FALLBACK, hires: [], accounts: [] }

    function useStaffMarket(onError) {
      const [templates, setTemplates] = useState(staffCache.templates)
      const [hires, setHires] = useState(staffCache.hires)
      const [accounts, setAccounts] = useState(staffCache.accounts)

      const load = () => readAPI('/api/studio/staff').then((data) => {
        const nextTemplates = Array.isArray(data.templates) ? data.templates : STAFF_FALLBACK
        const nextHires = Array.isArray(data.hires) ? data.hires : []
        const nextAccounts = Array.isArray(data.accounts) ? data.accounts : []
        staffCache.templates = nextTemplates
        staffCache.hires = nextHires
        staffCache.accounts = nextAccounts
        setTemplates(nextTemplates)
        setHires(nextHires)
        setAccounts(nextAccounts)
        return data
      })

      useEffect(() => {
        let alive = true
        const tick = () => {
          load().catch((err) => {
            if (!alive) return
            onError(err instanceof Error ? err.message : '员工数据暂时不可用')
          })
        }
        tick()
        const timer = window.setInterval(tick, 3000)
        return () => {
          alive = false
          window.clearInterval(timer)
        }
      }, [])

      return { templates, hires, accounts, load }
    }

    function workspaceIdFor(ctx, account) {
      const workspaces = ctx.get('workspaces')
      const items = workspaces && workspaces.list && typeof workspaces.list.getSnapshot === 'function'
        ? workspaces.list.getSnapshot().items || []
        : []
      const match = items.find((item) => item.path === account.path || String(item.path || '').endsWith('/' + account.id) || item.workspaceId === account.workspaceId)
      return match ? match.workspaceId : undefined
    }

    async function startHireSession(ctx, item, account) {
      const workspace = ctx.get('uiWorkspace')
      if (!workspace || typeof workspace.openWorkspace !== 'function') {
        throw new Error('当前账号还不能开始员工会话')
      }
      for (let i = 0; i < 12; i++) {
        const latest = await readAPI('/api/studio/staff')
        const ready = (latest.hires || []).find((row) => row.id === item.id)
        if (ready && ready.ready) {
          const workspaceId = workspaceIdFor(ctx, account || { id: ready.accountId, path: ready.accountPath })
          if (!workspaceId) throw new Error('还找不到这个账号的工作区')
          const layout = ctx.get('layout')
          if (layout && typeof layout.selectPanel === 'function') layout.selectPanel(null)
          await workspace.openWorkspace(workspaceId, undefined, { agentPreset: ready.presetId || ready.id })
          return
        }
        if (ready && ready.error) throw new Error(ready.error)
        await new Promise((resolve) => window.setTimeout(resolve, 500))
      }
      throw new Error('员工还在装配，请稍后开始工作')
    }

    function HireReadOnly({ hire, busy, hireName, onHireName, onRename, onStart, onDelete, marketSkills, marketSkillId, onMarketSkillId, onAddMarketSkill, onRemoveSkill }) {
      if (!hire) return null
      const owned = new Set((hire.skills || []).map((skill) => skill.id))
      const availableSkills = (marketSkills || []).filter((skill) => !owned.has(skill.id))
      const canEditSkills = typeof onAddMarketSkill === 'function'
      return h('section', {
        'data-testid': 'media-hub-hire-detail',
        style: { display: 'grid', gap: 16, padding: 16, border: '1px solid var(--dsw-alias-border-l2)', borderRadius: 14 },
      },
        h('div', { style: { display: 'flex', justifyContent: 'space-between', gap: 12, alignItems: 'center' } },
          h('div', { style: { flex: 1 } },
            h('strong', { style: { fontSize: 18 } }, hire.name),
            h('p', { style: { margin: '6px 0 0', fontSize: 12, opacity: 0.65 } }, `${hire.role} · ${hire.accountName}`),
          ),
          h('div', { style: { display: 'flex', gap: 8 } },
            onDelete ? h('button', {
              type: 'button',
              disabled: busy === 'delete',
              onClick: onDelete,
              style: { height: 34, border: '1px solid var(--dsw-alias-border-l4)', borderRadius: 8, background: 'transparent', color: 'inherit', padding: '0 14px', fontWeight: 600, cursor: 'pointer' },
            }, busy === 'delete' ? '正在删除…' : '删除员工') : null,
            h('button', {
              type: 'button',
              disabled: busy === 'start',
              onClick: onStart,
              style: { height: 34, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', padding: '0 14px', fontWeight: 600, cursor: 'pointer' },
            }, '开始工作'),
          ),
        ),
        onRename ? h('div', { style: { display: 'grid', gap: 8 } },
          h('h3', { style: { margin: 0, fontSize: 14 } }, '员工名字'),
          h('div', { style: { display: 'flex', gap: 8 } },
            h('input', {
              value: hireName,
              onChange: (event) => onHireName(event.target.value),
              style: fieldStyle,
            }),
            h('button', {
              type: 'button',
              disabled: busy === 'rename',
              onClick: onRename,
              style: { height: 34, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', padding: '0 14px', fontWeight: 600, cursor: 'pointer', whiteSpace: 'nowrap' },
            }, busy === 'rename' ? '正在保存…' : '保存名字'),
          ),
        ) : null,
        h('div', { 'data-testid': 'media-hub-hire-skills' },
          h('h3', { style: { margin: '0 0 8px', fontSize: 14 } }, '技能'),
          (hire.skills || []).length === 0
            ? h('p', { style: { margin: 0, fontSize: 12, opacity: 0.65 } }, '暂无技能')
            : h('div', { style: { display: 'flex', flexWrap: 'wrap', gap: 6 } },
              (hire.skills || []).map((skill) => h('span', {
                key: skill.id,
                style: { display: 'inline-flex', alignItems: 'center', gap: 6, padding: '3px 8px', borderRadius: 999, background: 'var(--dsw-alias-bg-layer-2)', fontSize: 12 },
              },
                skill.name || skill.id,
                typeof onRemoveSkill === 'function' ? h('button', {
                  type: 'button',
                  disabled: busy === 'skill',
                  'aria-label': `移除${skill.name || skill.id}`,
                  onClick: () => onRemoveSkill(skill),
                  style: { border: 0, background: 'transparent', color: 'inherit', padding: 0, fontSize: 12, lineHeight: 1, cursor: 'pointer', opacity: 0.7 },
                }, '×') : null,
              )),
            ),
          canEditSkills ? h('div', { style: { display: 'grid', gap: 8, marginTop: 10 } },
            h('p', { style: { margin: 0, fontSize: 12, opacity: 0.65 } }, '从技能市场选择技能，加到这名员工。'),
            availableSkills.length === 0
              ? h('p', { style: { margin: 0, fontSize: 12, opacity: 0.65 } }, (marketSkills || []).length === 0 ? '技能市场里还没有可添加的技能。' : '市场里的技能都已经加到这名员工。')
              : h('div', { style: { display: 'flex', gap: 8 } },
                h('select', {
                  value: marketSkillId || '',
                  disabled: busy === 'skill',
                  'aria-label': '从技能市场选择技能',
                  onChange: (event) => onMarketSkillId(event.target.value),
                  style: fieldStyle,
                },
                  h('option', { value: '' }, '选择技能市场里的技能'),
                  availableSkills.map((skill) => h('option', { key: skill.id, value: skill.id }, skill.name || skill.id)),
                ),
                h('button', {
                  type: 'button',
                  disabled: busy === 'skill' || !marketSkillId,
                  onClick: onAddMarketSkill,
                  style: { height: 34, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', padding: '0 14px', fontWeight: 600, cursor: 'pointer', whiteSpace: 'nowrap' },
                }, busy === 'skill' ? '正在添加…' : '添加技能'),
              ),
          ) : null,
        ),
        h('div', null,
          h('h3', { style: { margin: '0 0 8px', fontSize: 14 } }, '记忆'),
          h('p', { style: { margin: 0, fontSize: 12, lineHeight: 1.5, opacity: 0.7, whiteSpace: 'pre-wrap' } }, hire.memory || '暂无记忆'),
        ),
        h('div', null,
          h('h3', { style: { margin: '0 0 8px', fontSize: 14 } }, 'MCP'),
          (hire.mcp || []).length === 0
            ? h('p', { style: { margin: 0, fontSize: 12, opacity: 0.65 } }, '还没有连接 MCP。')
            : h('div', { style: { display: 'grid', gap: 6 } },
              (hire.mcp || []).map((server) => {
                const status = (hire.mcpStatus || []).find((item) => item.serverName === server.serverName)
                return h('p', { key: server.serverName, style: { margin: 0, fontSize: 12, opacity: 0.75 } }, `${server.serverName} · ${server.transport} · ${status ? status.state : '等待连接'}${status && status.error ? ' · ' + status.error : ''}`)
              }),
            ),
        ),
      )
    }

    function SkillMarketIcon(props) {
      const size = props && props.size ? props.size : 16
      return h(FontAwesomeIcon, { size, icon: FA_PUZZLE, name: 'puzzle-piece' })
    }

    const skillSourceLabel = {
      upload: '技能包',
      git: 'Git',
      account: '账号',
      studio: '工作室',
      agent: '助手',
    }

    const skillSourceFilters = [
      { id: 'all', label: '全部' },
      { id: 'upload', label: '技能包' },
      { id: 'git', label: 'Git' },
      { id: 'agent', label: '助手' },
      { id: 'studio', label: '工作室' },
      { id: 'account', label: '账号' },
    ]

    function skillMatchesQuery(skill, query) {
      const needle = String(query || '').trim().toLowerCase()
      if (!needle) return true
      const hay = [skill.id, skill.name, skill.description, skillSourceLabel[skill.source] || skill.source]
        .filter(Boolean)
        .join(' ')
        .toLowerCase()
      return hay.includes(needle)
    }

    async function askAgentToAddSkill(ctx, account, request) {
      const workspaceId = workspaceIdFor(ctx, account)
      if (!workspaceId) throw new Error('还找不到这个账号的工作区')
      const prompt = [
        '请为当前账号添加一个技能。',
        '把技能写到当前账号目录的 `.dsh/skills/<技能名>/SKILL.md`。写好后会进入公共技能市场，所有账号都能用。',
        '技能名必须是小写字母、数字和连字符。SKILL.md 必须以 YAML frontmatter 开头，包含 name 和 description。',
        '写完后告诉我技能名、什么时候使用，以及文件路径。',
        '',
        '用户需求：',
        request,
      ].join('\n')
      const layout = ctx.get('layout')
      if (layout && typeof layout.selectPanel === 'function') layout.selectPanel(null)
      const workspace = ctx.get('uiWorkspace')
      if (!workspace || typeof workspace.startSession !== 'function') {
        throw new Error('当前账号还不能开始技能会话')
      }
      workspace.startSession(workspaceId, { prompt, whenDraftExists: 'replace' })
      for (let i = 0; i < 20; i++) {
        await new Promise((resolve) => window.setTimeout(resolve, 250))
        const send = document.querySelector('button[aria-label="发送消息"], button[aria-label="Send message"]')
        const composerText = [...document.querySelectorAll('textarea, [contenteditable="true"]')]
          .map((el) => el.value || el.innerText || '')
          .join('\n')
        if (send && !send.disabled && composerText.includes('请为当前账号添加一个技能')) {
          send.click()
          return
        }
      }
    }

    function installSkillMarket(ctx) {
      const PANEL_ID = 'skill-market'

      function SkillMarketPanel() {
        const [accountId, setAccountId] = useState('')
        const [accounts, setAccounts] = useState([])
        const [skills, setSkills] = useState([])
        const [busy, setBusy] = useState('')
        const [error, setError] = useState('')
        const [query, setQuery] = useState('')
        const [sourceFilter, setSourceFilter] = useState('all')
        const [adding, setAdding] = useState(false)
        const [gitURL, setGitURL] = useState('')
        const [agentRequest, setAgentRequest] = useState('')
        const [editingId, setEditingId] = useState('')
        const [draftName, setDraftName] = useState('')
        const [hires, setHires] = useState([])
        const [injectingId, setInjectingId] = useState('')
        const [injectHireId, setInjectHireId] = useState('')
        const [notice, setNotice] = useState('')
        const fileRef = React.useRef(null)
        const pauseRef = React.useRef(false)
        pauseRef.current = Boolean(editingId || injectingId)

        const load = () => Promise.all([
          readAPI('/api/studio/skills'),
          readAPI('/api/studio/staff'),
        ]).then(([data, staff]) => {
          const nextAccounts = Array.isArray(data.accounts) ? data.accounts : []
          const nextSkills = Array.isArray(data.skills) ? data.skills : []
          const nextHires = Array.isArray(staff.hires) ? staff.hires : []
          setAccounts(nextAccounts)
          setSkills(nextSkills)
          setHires(nextHires)
          setAccountId((current) => current || (nextAccounts[0] && nextAccounts[0].id) || '')
          return data
        })

        useEffect(() => {
          let alive = true
          const tick = () => {
            if (pauseRef.current) return
            load().catch((err) => {
              if (!alive) return
              setError(err instanceof Error ? err.message : '技能数据暂时不可用')
            })
          }
          tick()
          const timer = window.setInterval(tick, 3000)
          return () => {
            alive = false
            window.clearInterval(timer)
          }
        }, [])

        const currentAccount = () => accounts.find((item) => item.id === accountId)
        const visibleSkills = skills.filter((skill) => {
          if (sourceFilter !== 'all' && skill.source !== sourceFilter) return false
          return skillMatchesQuery(skill, query)
        })
        const sourceCounts = skills.reduce((counts, skill) => {
          counts[skill.source] = (counts[skill.source] || 0) + 1
          return counts
        }, {})

        const uploadPack = async (file) => {
          if (!file) return
          setBusy('upload')
          setError('')
          try {
            const body = new FormData()
            body.append('file', file)
            const res = await fetch('/api/studio/skills/upload', { method: 'POST', body })
            const data = await res.json().catch(() => ({}))
            if (!res.ok) throw new Error(data.error || '上传失败')
            await load()
            setAdding(false)
          } catch (err) {
            setError(err instanceof Error ? err.message : '上传失败')
          } finally {
            setBusy('')
            if (fileRef.current) fileRef.current.value = ''
          }
        }

        const installGit = async () => {
          setBusy('git')
          setError('')
          try {
            await readAPI('/api/studio/skills/git', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ url: gitURL }),
            })
            setGitURL('')
            await load()
            setAdding(false)
          } catch (err) {
            setError(err instanceof Error ? err.message : '拉取失败')
          } finally {
            setBusy('')
          }
        }

        const addWithAgent = async () => {
          const account = currentAccount()
          if (!account) {
            setError('请先选择用来打开助手的账号')
            return
          }
          if (!agentRequest.trim()) {
            setError('请先写下要添加的技能')
            return
          }
          setBusy('agent')
          setError('')
          try {
            await askAgentToAddSkill(ctx, account, agentRequest.trim())
          } catch (err) {
            setError(err instanceof Error ? err.message : '还不能让助手添加技能')
          } finally {
            setBusy('')
          }
        }

        const removeSkill = async (skill) => {
          setBusy(skill.id)
          setError('')
          try {
            await readAPI(`/api/studio/skills/${encodeURIComponent(skill.id)}`, { method: 'DELETE' })
            await load()
          } catch (err) {
            setError(err instanceof Error ? err.message : '删除失败')
          } finally {
            setBusy('')
          }
        }

        const startRename = (skill) => {
          setEditingId(skill.id)
          setDraftName(skill.name || skill.id)
          setInjectingId('')
          setInjectHireId('')
          setError('')
          setNotice('')
        }

        const cancelRename = () => {
          setEditingId('')
          setDraftName('')
        }

        const saveRename = async (skill) => {
          const name = draftName.trim()
          if (!name) {
            setError('请填写技能名字')
            return
          }
          setBusy(skill.id)
          setError('')
          try {
            await readAPI(`/api/studio/skills/${encodeURIComponent(skill.id)}`, {
              method: 'PUT',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ name }),
            })
            setEditingId('')
            setDraftName('')
            await load()
          } catch (err) {
            setError(err instanceof Error ? err.message : '改名失败')
          } finally {
            setBusy('')
          }
        }

        const startInject = (skill) => {
          setInjectingId(skill.id)
          setInjectHireId(hires[0] ? hires[0].id : '')
          setEditingId('')
          setDraftName('')
          setError('')
          setNotice('')
        }

        const cancelInject = () => {
          setInjectingId('')
          setInjectHireId('')
        }

        const injectSkill = async (skill) => {
          if (!injectHireId) {
            setError('请先选择要注入的员工')
            return
          }
          const hire = hires.find((item) => item.id === injectHireId)
          setBusy(skill.id)
          setError('')
          setNotice('')
          try {
            await readAPI(`/api/studio/staff/hires/${encodeURIComponent(injectHireId)}/skills/market`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ skillId: skill.id }),
            })
            setInjectingId('')
            setInjectHireId('')
            setNotice(`已把「${skill.name || skill.id}」注入到${hire ? hire.name : '员工'}${hire && hire.accountName ? ' · ' + hire.accountName : ''}`)
            await load()
          } catch (err) {
            setError(err instanceof Error ? err.message : '注入失败')
          } finally {
            setBusy('')
          }
        }

        return h(
          'div',
          {
            'data-testid': 'media-hub-skill-market',
            style: { height: '100%', overflow: 'auto', padding: '28px 32px 40px', color: 'inherit' },
          },
          h('div', { style: { maxWidth: 1080 } },
            h('div', { style: { display: 'flex', justifyContent: 'space-between', gap: 16, alignItems: 'flex-start', marginBottom: 18 } },
              h('div', null,
                h('p', { style: { margin: 0, fontSize: 12, letterSpacing: '0.16em', opacity: 0.55 } }, 'SKILL'),
                h('h1', { style: { margin: '8px 0 6px', fontSize: 28, fontWeight: 650 } }, '技能市场'),
                h('p', { style: { margin: 0, fontSize: 14, lineHeight: 1.6, opacity: 0.72 } }, '这里是公共技能市场，添加后的技能所有账号都能用。可以把技能一键注入已雇员工，也可以搜索、按来源过滤，或继续添加。'),
              ),
              h('button', {
                type: 'button',
                onClick: () => setAdding((open) => !open),
                style: { height: 36, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', padding: '0 16px', fontWeight: 600, cursor: 'pointer', whiteSpace: 'nowrap' },
              }, adding ? '收起添加' : '添加技能'),
            ),
            h('div', {
              'data-testid': 'media-hub-skill-toolbar',
              style: { display: 'grid', gap: 12, marginBottom: 18 },
            },
              h('input', {
                value: query,
                placeholder: '搜索技能名、说明或来源',
                onChange: (event) => setQuery(event.target.value),
                style: fieldStyle,
              }),
              h('div', { style: { display: 'flex', flexWrap: 'wrap', gap: 8 } },
                skillSourceFilters.map((item) => {
                  const count = item.id === 'all' ? skills.length : (sourceCounts[item.id] || 0)
                  const active = sourceFilter === item.id
                  return h('button', {
                    key: item.id,
                    type: 'button',
                    onClick: () => setSourceFilter(item.id),
                    style: {
                      height: 30,
                      border: active ? 0 : '1px solid var(--dsw-alias-border-l3)',
                      borderRadius: 999,
                      background: active ? '#ece7dc' : 'transparent',
                      color: active ? '#1b1b1b' : 'inherit',
                      padding: '0 12px',
                      fontSize: 12,
                      fontWeight: 600,
                      cursor: 'pointer',
                    },
                  }, `${item.label} ${count}`)
                }),
              ),
            ),
            error ? h('p', { style: { margin: '0 0 16px', color: '#b42318', fontSize: 13 } }, error) : null,
            notice ? h('p', { 'data-testid': 'media-hub-skill-inject-notice', style: { margin: '0 0 16px', color: '#1f6b3a', fontSize: 13 } }, notice) : null,
            adding ? h('div', { style: { display: 'grid', gap: 14, marginBottom: 22 } },
              h('section', {
                'data-testid': 'media-hub-skill-upload',
                style: { display: 'grid', gap: 10, padding: 16, border: '1px solid var(--dsw-alias-border-l2)', borderRadius: 14 },
              },
                h('h2', { style: { margin: 0, fontSize: 16 } }, '上传技能包'),
                h('p', { style: { margin: 0, fontSize: 13, opacity: 0.7 } }, '支持 zip 技能包，或单独的 SKILL.md。包内需要有 name 和 description。'),
                h('input', {
                  ref: fileRef,
                  type: 'file',
                  accept: '.zip,.md,application/zip,text/markdown',
                  disabled: busy === 'upload',
                  onChange: (event) => uploadPack(event.target.files && event.target.files[0]),
                  style: fieldStyle,
                }),
              ),
              h('section', {
                'data-testid': 'media-hub-skill-git',
                style: { display: 'grid', gap: 10, padding: 16, border: '1px solid var(--dsw-alias-border-l2)', borderRadius: 14 },
              },
                h('h2', { style: { margin: 0, fontSize: 16 } }, '从 Git 添加'),
                h('p', { style: { margin: 0, fontSize: 13, opacity: 0.7 } }, '发送技能仓库地址。可以是整个仓库，也可以是 GitHub 上某个技能目录。'),
                h('input', { value: gitURL, placeholder: 'https://github.com/owner/repo 或技能目录地址', onChange: (e) => setGitURL(e.target.value), style: fieldStyle }),
                h('button', {
                  type: 'button',
                  disabled: busy === 'git',
                  onClick: installGit,
                  style: { justifySelf: 'start', height: 34, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', padding: '0 14px', fontWeight: 600, cursor: 'pointer' },
                }, busy === 'git' ? '正在拉取…' : '添加技能'),
              ),
              h('section', {
                'data-testid': 'media-hub-skill-agent',
                style: { display: 'grid', gap: 10, padding: 16, border: '1px solid var(--dsw-alias-border-l2)', borderRadius: 14 },
              },
                h('h2', { style: { margin: 0, fontSize: 16 } }, '让助手添加'),
                h('p', { style: { margin: 0, fontSize: 13, opacity: 0.7 } }, '写下你想要的技能。助手会先写进所选账号，再进入公共技能市场。'),
                h('select', {
                  value: accountId,
                  onChange: (event) => setAccountId(event.target.value),
                  style: fieldStyle,
                }, accounts.map((item) => h('option', { key: item.id, value: item.id }, item.title))),
                h('textarea', { value: agentRequest, placeholder: '例如：做一个小红书封面检查技能，先看标题和卖点是否一致', onChange: (e) => setAgentRequest(e.target.value), rows: 4, style: fieldStyle }),
                h('button', {
                  type: 'button',
                  disabled: busy === 'agent',
                  onClick: addWithAgent,
                  style: { justifySelf: 'start', height: 34, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', padding: '0 14px', fontWeight: 600, cursor: 'pointer' },
                }, busy === 'agent' ? '正在打开助手…' : '让助手添加'),
              ),
            ) : null,
            visibleSkills.length === 0
              ? h('p', { style: { margin: 0, fontSize: 13, opacity: 0.7 } }, skills.length === 0 ? '公共市场里还没有技能，点右上角添加。' : '没有符合当前搜索或过滤的技能。')
              : h(
                'div',
                {
                  'data-testid': 'media-hub-skill-cards',
                  style: { display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(240px, 1fr))', gap: 14, alignItems: 'stretch' },
                },
                visibleSkills.map((skill) => {
                  const title = skill.name || skill.id
                  const editing = editingId === skill.id
                  const injecting = injectingId === skill.id
                  const selectedHire = hires.find((item) => item.id === injectHireId)
                  const alreadyOwned = Boolean(selectedHire && (selectedHire.skills || []).some((item) => item.id === skill.id))
                  return h(
                    'article',
                    {
                      key: skill.id,
                      'data-testid': 'media-hub-skill-card',
                      style: {
                        display: 'flex',
                        flexDirection: 'column',
                        gap: 8,
                        minHeight: 148,
                        padding: '16px 16px 14px',
                        border: '1px solid var(--dsw-alias-border-l2)',
                        borderRadius: 14,
                        background: 'var(--dsw-alias-bg-layer-1)',
                      },
                    },
                    h('div', { style: { display: 'flex', alignItems: 'center', gap: 8, minWidth: 0 } },
                      editing
                        ? h('input', {
                          value: draftName,
                          maxLength: 40,
                          autoFocus: true,
                          'aria-label': '技能名字',
                          onChange: (event) => setDraftName(event.target.value),
                          onKeyDown: (event) => {
                            if (event.key === 'Enter') saveRename(skill)
                            if (event.key === 'Escape') cancelRename()
                          },
                          style: { ...fieldStyle, height: 32, padding: '0 8px', fontWeight: 650 },
                        })
                        : h('strong', {
                          title,
                          style: {
                            flex: 1,
                            minWidth: 0,
                            fontSize: 16,
                            fontWeight: 650,
                            lineHeight: '24px',
                            height: 24,
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                            whiteSpace: 'nowrap',
                          },
                        }, title),
                      h('span', {
                        style: {
                          flex: 'none',
                          fontSize: 11,
                          lineHeight: '20px',
                          padding: '0 8px',
                          borderRadius: 999,
                          background: '#ece7dc',
                          color: '#1b1b1b',
                          whiteSpace: 'nowrap',
                        },
                      }, skillSourceLabel[skill.source] || skill.source),
                    ),
                    h('p', {
                      title: skill.id,
                      style: { margin: 0, fontSize: 12, lineHeight: '18px', height: 18, opacity: 0.5, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' },
                    }, skill.id),
                    h('p', {
                      title: skill.description,
                      style: { margin: 0, fontSize: 13, lineHeight: '20px', height: 20, opacity: 0.72, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' },
                    }, skill.description),
                    editing
                      ? h('div', { style: { display: 'flex', gap: 8, marginTop: 'auto', paddingTop: 6 } },
                        h('button', {
                          type: 'button',
                          disabled: busy === skill.id,
                          onClick: () => saveRename(skill),
                          style: { flex: 1, height: 32, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', fontSize: 13, fontWeight: 600, cursor: 'pointer' },
                        }, busy === skill.id ? '正在保存…' : '保存'),
                        h('button', {
                          type: 'button',
                          disabled: busy === skill.id,
                          onClick: cancelRename,
                          style: { flex: 1, height: 32, border: '1px solid var(--dsw-alias-border-l4)', borderRadius: 8, background: 'transparent', color: 'inherit', fontSize: 13, fontWeight: 600, cursor: 'pointer' },
                        }, '取消'),
                      )
                      : injecting
                        ? h('div', { 'data-testid': 'media-hub-skill-inject', style: { display: 'grid', gap: 8, marginTop: 'auto', paddingTop: 6 } },
                          h('select', {
                            value: injectHireId,
                            disabled: busy === skill.id,
                            'aria-label': '选择要注入的员工',
                            onChange: (event) => setInjectHireId(event.target.value),
                            style: { ...fieldStyle, height: 32, padding: '0 8px' },
                          },
                            h('option', { value: '' }, hires.length ? '选择员工' : '还没有已雇员工'),
                            hires.map((hire) => h('option', { key: hire.id, value: hire.id }, `${hire.name} · ${hire.accountName}`)),
                          ),
                          alreadyOwned ? h('p', { style: { margin: 0, fontSize: 12, opacity: 0.65 } }, '这名员工已经有这个技能。') : null,
                          h('div', { style: { display: 'flex', gap: 8 } },
                            h('button', {
                              type: 'button',
                              disabled: busy === skill.id || !injectHireId || alreadyOwned,
                              onClick: () => injectSkill(skill),
                              style: { flex: 1, height: 32, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', fontSize: 13, fontWeight: 600, cursor: 'pointer' },
                            }, busy === skill.id ? '正在注入…' : '注入'),
                            h('button', {
                              type: 'button',
                              disabled: busy === skill.id,
                              onClick: cancelInject,
                              style: { flex: 1, height: 32, border: '1px solid var(--dsw-alias-border-l4)', borderRadius: 8, background: 'transparent', color: 'inherit', fontSize: 13, fontWeight: 600, cursor: 'pointer' },
                            }, '取消'),
                          ),
                        )
                        : h('div', { style: { display: 'grid', gap: 8, marginTop: 'auto', paddingTop: 6 } },
                          h('div', { style: { display: 'flex', gap: 8 } },
                            h('button', {
                              type: 'button',
                              disabled: busy === skill.id,
                              onClick: () => startRename(skill),
                              style: { flex: 1, height: 32, border: '1px solid var(--dsw-alias-border-l4)', borderRadius: 8, background: 'transparent', color: 'inherit', fontSize: 13, fontWeight: 600, cursor: 'pointer' },
                            }, '编辑名字'),
                            h('button', {
                              type: 'button',
                              disabled: busy === skill.id,
                              onClick: () => removeSkill(skill),
                              style: { flex: 1, height: 32, border: '1px solid var(--dsw-alias-border-l4)', borderRadius: 8, background: 'transparent', color: 'inherit', fontSize: 13, fontWeight: 600, cursor: 'pointer' },
                            }, busy === skill.id ? '正在删除…' : '删除'),
                          ),
                          h('button', {
                            type: 'button',
                            disabled: busy === skill.id,
                            onClick: () => startInject(skill),
                            style: { height: 32, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', fontSize: 13, fontWeight: 600, cursor: 'pointer' },
                          }, '注入员工'),
                        ),
                  )
                }),
              ),
          ),
        )
      }

      ctx.slots.inject('main', () =>
        ctx.slots.register(
          {
            name: 'main',
            key: PANEL_ID,
          },
          SkillMarketPanel,
        ),
      )
      ctx.slots.inject('sidebar.panellist', () =>
        ctx.slots.register(
          {
            name: 'sidebar.panellist',
            id: PANEL_ID,
            order: 2,
            label: '技能市场',
          },
          SkillMarketIcon,
        ),
      )
    }

    function installStaffMarket(ctx) {
      const PANEL_ID = 'staff-market'
      const ACCOUNT_PANEL_ID = 'account-hub'

      function currentAccountId() {
        return window.__mediaHubAccountId || ''
      }

      function selectAccount(accountId) {
        window.__mediaHubAccountId = accountId
        window.dispatchEvent(new CustomEvent('media-hub-account', { detail: accountId }))
      }

      function StaffMarketPanel() {
        const [accountId, setAccountId] = useState('')
        const [busy, setBusy] = useState('')
        const [error, setError] = useState('')
        const [customName, setCustomName] = useState('')
        const [customRole, setCustomRole] = useState('')
        const [customSummary, setCustomSummary] = useState('')
        const [customPersona, setCustomPersona] = useState('')
        const [customSkillId, setCustomSkillId] = useState('')
        const [customSkillName, setCustomSkillName] = useState('')
        const [customSkillDesc, setCustomSkillDesc] = useState('')
        const [customSkillBody, setCustomSkillBody] = useState('')
        const { templates, accounts, load } = useStaffMarket(setError)

        useEffect(() => {
          if (!accountId && accounts[0]) setAccountId(accounts[0].id)
        }, [accountId, accounts])

        const createTemplate = async () => {
          setBusy('template')
          setError('')
          try {
            await readAPI('/api/studio/staff/templates', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({
                name: customName,
                role: customRole,
                summary: customSummary,
                persona: customPersona,
                skillId: customSkillId,
                skillName: customSkillName,
                skillDesc: customSkillDesc,
                skillBody: customSkillBody,
              }),
            })
            setCustomName('')
            setCustomRole('')
            setCustomSummary('')
            setCustomPersona('')
            setCustomSkillId('')
            setCustomSkillName('')
            setCustomSkillDesc('')
            setCustomSkillBody('')
            await load()
          } catch (err) {
            setError(err instanceof Error ? err.message : '创建模板失败')
          } finally {
            setBusy('')
          }
        }

        const hireTemplate = async (template) => {
          if (!accountId) {
            setError('请先选择要雇佣到的账号')
            return
          }
          setBusy(template.id)
          setError('')
          try {
            const created = await readAPI('/api/studio/staff/hire', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ templateId: template.id, accountId }),
            })
            await load()
            const account = accounts.find((item) => item.id === accountId)
            await startHireSession(ctx, created, account)
          } catch (err) {
            setError(err instanceof Error ? err.message : '雇佣失败')
          } finally {
            setBusy('')
          }
        }

        return h(
          'div',
          {
            'data-testid': 'media-hub-staff-market',
            style: { height: '100%', overflow: 'auto', padding: '28px 32px 40px', color: 'inherit' },
          },
          h('div', { style: { maxWidth: 980 } },
            h('p', { style: { margin: 0, fontSize: 12, letterSpacing: '0.16em', opacity: 0.55 } }, 'STAFF'),
            h('h1', { style: { margin: '8px 0 6px', fontSize: 28, fontWeight: 650 } }, '员工市场'),
            h('p', { style: { margin: '0 0 18px', fontSize: 14, lineHeight: 1.6, opacity: 0.72 } }, '这里的员工是子 agent 模板。可以雇佣内置模板，也可以自己加自定义模板。雇佣后进入所选账号。'),
            h('label', { style: { display: 'flex', flexDirection: 'column', gap: 6, marginBottom: 18, maxWidth: 360, fontSize: 12, opacity: 0.8 } },
              '雇佣到账号',
              h('select', {
                value: accountId,
                onChange: (event) => setAccountId(event.target.value),
                style: fieldStyle,
              }, accounts.map((item) => h('option', { key: item.id, value: item.id }, item.title))),
            ),
            error ? h('p', { style: { margin: '0 0 16px', color: '#f0a0a0', fontSize: 13 } }, error) : null,
            h('h2', { style: { margin: '0 0 12px', fontSize: 16 } }, '可雇佣模板'),
            h(
              'div',
              { style: { display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(220px, 1fr))', gap: 14 } },
              templates.map((agent) => h(
                'article',
                {
                  key: agent.id,
                  style: { display: 'flex', flexDirection: 'column', gap: 10, minHeight: 200, padding: 16, border: '1px solid var(--dsw-alias-border-l2)', borderRadius: 14, background: 'var(--dsw-alias-bg-layer-1)' },
                },
                h('div', { style: { display: 'flex', justifyContent: 'space-between', gap: 8 } },
                  h('strong', { style: { fontSize: 18 } }, agent.name),
                  h('span', { style: { fontSize: 12, opacity: 0.6 } }, agent.custom ? `${agent.role} · 自定义` : agent.role),
                ),
                h('p', { style: { margin: 0, fontSize: 13, lineHeight: 1.55, opacity: 0.78 } }, agent.summary),
                h('div', { style: { display: 'flex', flexWrap: 'wrap', gap: 6 } },
                  (agent.skills || []).map((skill) => h('span', { key: skill.id || skill.name, style: { padding: '3px 8px', borderRadius: 999, background: 'var(--dsw-alias-bg-layer-2)', fontSize: 12 } }, skill.name || skill.id)),
                ),
                h('button', {
                  type: 'button',
                  disabled: busy === agent.id,
                  onClick: () => hireTemplate(agent),
                  style: { marginTop: 'auto', height: 34, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', fontSize: 13, fontWeight: 600, cursor: 'pointer' },
                  }, busy === agent.id ? '正在雇佣…' : '雇佣'),
              )),
            ),
            h('section', {
              'data-testid': 'media-hub-custom-template',
              style: { display: 'grid', gap: 10, marginTop: 28, padding: 16, border: '1px solid var(--dsw-alias-border-l2)', borderRadius: 14 },
            },
              h('h2', { style: { margin: 0, fontSize: 16 } }, '自定义模板'),
              h('p', { style: { margin: 0, fontSize: 13, opacity: 0.7 } }, '写好名字、角色和工作说明后，就可以像内置员工一样雇佣到账号。技能可以先不填。'),
              h('input', { value: customName, placeholder: '模板名字，例如 封面设计', onChange: (e) => setCustomName(e.target.value), style: fieldStyle }),
              h('input', { value: customRole, placeholder: '角色，例如 视觉设计', onChange: (e) => setCustomRole(e.target.value), style: fieldStyle }),
              h('input', { value: customSummary, placeholder: '一句话简介', onChange: (e) => setCustomSummary(e.target.value), style: fieldStyle }),
              h('textarea', { value: customPersona, placeholder: '工作说明，告诉这名员工负责什么、怎么说话', onChange: (e) => setCustomPersona(e.target.value), rows: 4, style: fieldStyle }),
              h('input', { value: customSkillId, placeholder: '可选技能名，例如 cover-brief', onChange: (e) => setCustomSkillId(e.target.value), style: fieldStyle }),
              h('input', { value: customSkillName, placeholder: '可选技能显示名', onChange: (e) => setCustomSkillName(e.target.value), style: fieldStyle }),
              h('input', { value: customSkillDesc, placeholder: '可选：什么时候使用这个技能', onChange: (e) => setCustomSkillDesc(e.target.value), style: fieldStyle }),
              h('textarea', { value: customSkillBody, placeholder: '可选：技能正文', onChange: (e) => setCustomSkillBody(e.target.value), rows: 3, style: fieldStyle }),
              h('button', {
                type: 'button',
                disabled: busy === 'template',
                onClick: createTemplate,
                style: { justifySelf: 'start', height: 34, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', padding: '0 14px', fontWeight: 600, cursor: 'pointer' },
              }, busy === 'template' ? '正在创建…' : '创建模板'),
            ),
          ),
        )
      }

      function AccountHubPanel() {
        const [accountId, setAccountId] = useState(currentAccountId)
        const [selectedHire, setSelectedHire] = useState('')
        const [positioning, setPositioning] = useState('')
        const [hireName, setHireName] = useState('')
        const [busy, setBusy] = useState('')
        const [error, setError] = useState('')
        const [marketSkills, setMarketSkills] = useState([])
        const [marketSkillId, setMarketSkillId] = useState('')
        const { hires, accounts, load } = useStaffMarket(setError)

        const loadMarketSkills = () => readAPI('/api/studio/skills').then((data) => {
          const nextSkills = Array.isArray(data.skills) ? data.skills : []
          setMarketSkills(nextSkills)
          return nextSkills
        })

        useEffect(() => {
          const sync = (event) => {
            setAccountId(event && event.detail ? String(event.detail) : currentAccountId())
            setSelectedHire('')
          }
          window.addEventListener('media-hub-account', sync)
          return () => window.removeEventListener('media-hub-account', sync)
        }, [])

        const account = accounts.find((item) => item.id === accountId) || null
        const accountHires = hires.filter((item) => item.accountId === accountId)
        const hire = accountHires.find((item) => item.id === selectedHire) || null

        useEffect(() => {
          setPositioning(account && account.positioning ? account.positioning : '')
        }, [account && account.id, account && account.positioning])

        useEffect(() => {
          setHireName(hire ? hire.name : '')
          setMarketSkillId('')
        }, [hire && hire.id])

        useEffect(() => {
          let alive = true
          const tick = () => {
            loadMarketSkills().catch((err) => {
              if (!alive) return
              setError(err instanceof Error ? err.message : '技能数据暂时不可用')
            })
          }
          tick()
          const timer = window.setInterval(tick, 3000)
          return () => {
            alive = false
            window.clearInterval(timer)
          }
        }, [])

        const savePositioning = async () => {
          if (!account) return
          setBusy('positioning')
          setError('')
          try {
            await readAPI(`/api/studio/staff/accounts/${account.id}/positioning`, {
              method: 'PUT',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ positioning }),
            })
            await load()
          } catch (err) {
            setError(err instanceof Error ? err.message : '创作定位保存失败')
          } finally {
            setBusy('')
          }
        }

        const runRename = async () => {
          if (!hire) return
          setBusy('rename')
          setError('')
          try {
            await readAPI(`/api/studio/staff/hires/${hire.id}`, {
              method: 'PUT',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ name: hireName }),
            })
            await load()
          } catch (err) {
            setError(err instanceof Error ? err.message : '员工名字保存失败')
          } finally {
            setBusy('')
          }
        }

        const runStart = async () => {
          if (!hire) return
          setBusy('start')
          setError('')
          try {
            await startHireSession(ctx, hire, account)
          } catch (err) {
            setError(err instanceof Error ? err.message : '还不能开始工作')
          } finally {
            setBusy('')
          }
        }

        const runAddMarketSkill = async () => {
          if (!hire || !marketSkillId) return
          setBusy('skill')
          setError('')
          try {
            await readAPI(`/api/studio/staff/hires/${hire.id}/skills/market`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ skillId: marketSkillId }),
            })
            setMarketSkillId('')
            await load()
          } catch (err) {
            setError(err instanceof Error ? err.message : '添加技能失败')
          } finally {
            setBusy('')
          }
        }

        const runRemoveSkill = async (skill) => {
          if (!hire || !skill) return
          if (!window.confirm(`从「${hire.name}」移除「${skill.name || skill.id}」？`)) return
          setBusy('skill')
          setError('')
          try {
            await readAPI(`/api/studio/staff/hires/${hire.id}/skills/${encodeURIComponent(skill.id)}`, { method: 'DELETE' })
            await load()
          } catch (err) {
            setError(err instanceof Error ? err.message : '移除技能失败')
          } finally {
            setBusy('')
          }
        }

        const runDelete = async () => {
          if (!hire) return
          if (!window.confirm(`确定删除「${hire.name}」？删除后这名员工不再属于该账号。`)) return
          setBusy('delete')
          setError('')
          try {
            await readAPI(`/api/studio/staff/hires/${hire.id}`, { method: 'DELETE' })
            setSelectedHire('')
            await load()
          } catch (err) {
            setError(err instanceof Error ? err.message : '删除员工失败')
          } finally {
            setBusy('')
          }
        }

        return h(
          'div',
          {
            'data-testid': 'media-hub-account-hub',
            style: { height: '100%', overflow: 'auto', padding: '28px 32px 40px', color: 'inherit' },
          },
          h('div', { style: { maxWidth: 980 } },
            h('p', { style: { margin: 0, fontSize: 12, letterSpacing: '0.16em', opacity: 0.55 } }, 'ACCOUNT'),
            h('h1', { style: { margin: '8px 0 6px', fontSize: 28, fontWeight: 650 } }, account ? account.title : '账号'),
            h('p', { style: { margin: '0 0 18px', fontSize: 14, lineHeight: 1.6, opacity: 0.72 } }, '这里展示这个账号雇佣的员工和创作定位。创作定位与员工名单会共享给账号内的所有子 agent。'),
            error ? h('p', { style: { margin: '0 0 16px', color: '#f0a0a0', fontSize: 13 } }, error) : null,
            !accountId
              ? h('p', { style: { margin: 0, fontSize: 13, opacity: 0.65 } }, '点击左侧账号，查看该账号的员工和创作定位。')
              : !account
                ? h('p', { style: { margin: 0, fontSize: 13, opacity: 0.65 } }, '正在读取这个账号…')
              : h(React.Fragment, null,
                h('section', { style: { display: 'grid', gap: 10, marginBottom: 24, padding: 16, border: '1px solid var(--dsw-alias-border-l2)', borderRadius: 14 } },
                  h('h2', { style: { margin: 0, fontSize: 16 } }, '创作定位'),
                  h('p', { 'data-testid': 'media-hub-account-positioning', style: { margin: 0, fontSize: 14, lineHeight: 1.6, whiteSpace: 'pre-wrap' } }, account.positioning || '还没有填写创作定位。'),
                  h('textarea', {
                    value: positioning,
                    rows: 4,
                    placeholder: '例如：养身日常，语气克制，面向想改善作息的人。',
                    onChange: (event) => setPositioning(event.target.value),
                    style: fieldStyle,
                  }),
                  h('button', {
                    type: 'button',
                    disabled: busy === 'positioning',
                    onClick: savePositioning,
                    style: { justifySelf: 'start', height: 34, border: 0, borderRadius: 8, background: '#ece7dc', color: '#1b1b1b', padding: '0 14px', fontWeight: 600, cursor: 'pointer' },
                  }, busy === 'positioning' ? '正在保存…' : '保存创作定位'),
                ),
                h('h2', { style: { margin: '0 0 12px', fontSize: 16 } }, '已雇员工'),
                accountHires.length === 0
                  ? h('p', { style: { margin: '0 0 18px', fontSize: 13, opacity: 0.65 } }, '这个账号还没有雇佣员工。')
                  : h('div', { style: { display: 'flex', flexWrap: 'wrap', gap: 8, marginBottom: 16 } },
                    accountHires.map((item) => h('button', {
                      key: item.id,
                      type: 'button',
                      onClick: () => setSelectedHire(item.id),
                      style: {
                        border: selectedHire === item.id ? '1px solid var(--dsw-alias-border-selected)' : '1px solid var(--dsw-alias-border-l3)',
                        borderRadius: 999,
                        background: 'transparent',
                        color: 'inherit',
                        padding: '6px 12px',
                        cursor: 'pointer',
                      },
                    }, `${item.name}${item.ready ? '' : ' · 装配中'}`)),
                  ),
                h(HireReadOnly, {
                  hire,
                  busy,
                  hireName,
                  onHireName: setHireName,
                  onRename: runRename,
                  onStart: runStart,
                  onDelete: runDelete,
                  marketSkills,
                  marketSkillId,
                  onMarketSkillId: setMarketSkillId,
                  onAddMarketSkill: runAddMarketSkill,
                  onRemoveSkill: runRemoveSkill,
                }),
              ),
          ),
        )
      }

      window.__mediaHubStudioCtx = ctx
      if (!window.__mediaHubAccountClick) {
        window.__mediaHubAccountClick = true
        document.addEventListener('click', (event) => {
          const live = window.__mediaHubStudioCtx
          const target = event.target
          if (!live || !(target instanceof Element)) return
          if (target.closest('button, [role="menuitem"], [data-row-key^="session:"]')) return
          const row = target.closest('[data-row-key^="workspace:"]')
          if (!row) return
          const key = row.getAttribute('data-row-key') || ''
          const workspaceId = key.slice('workspace:'.length)
          if (!workspaceId) return
          const workspaces = live.get('workspaces')
          const items = workspaces && workspaces.list && typeof workspaces.list.getSnapshot === 'function'
            ? workspaces.list.getSnapshot().items || []
            : []
          const workspace = items.find((item) => item.workspaceId === workspaceId)
          if (!workspace) return
          const accountId = String(workspace.path || '').split('/').filter(Boolean).pop()
          if (!accountId || accountId === 'accounts' || workspace.title === '历史会话') return
          selectAccount(accountId)
          const layout = live.get('layout')
          if (layout && typeof layout.selectPanel === 'function') layout.selectPanel(ACCOUNT_PANEL_ID)
        })
      }

      ctx.slots.inject('main', () =>
        ctx.slots.register(
          {
            name: 'main',
            key: PANEL_ID,
          },
          StaffMarketPanel,
        ),
      )
      ctx.slots.inject('main', () =>
        ctx.slots.register(
          {
            name: 'main',
            key: ACCOUNT_PANEL_ID,
          },
          AccountHubPanel,
        ),
      )
      ctx.slots.inject('sidebar.panellist', () =>
        ctx.slots.register(
          {
            name: 'sidebar.panellist',
            id: PANEL_ID,
            order: 1,
            label: '员工市场',
          },
          StaffMarketIcon,
        ),
      )
    }

    return {
      inject: ['slots', 'layout', 'uiWorkspace', 'workspaces', 'theme'],
      apply(ctx) {
        installAccountChrome()
        lockLightTheme(ctx)
        installStaffMarket(ctx)
        installSkillMarket(ctx)
        ctx.slots.inject('conversation.composer.dock', () =>
          ctx.slots.register(
            {
              name: 'conversation.composer.dock',
              id: 'media-hub-brand',
              order: 0,
            },
            Brand,
          ),
        )
        ctx.slots.inject('sidebar.brand.mark', () =>
          ctx.slots.register(
            {
              name: 'sidebar.brand.mark',
              priority: -1,
            },
            SidebarBrandMark,
          ),
        )
        ctx.slots.inject('sidebar.brand.name', () =>
          ctx.slots.register(
            {
              name: 'sidebar.brand.name',
              priority: -1,
            },
            SidebarBrandName,
          ),
        )
        ctx.slots.inject('conversation.hero.brand.mark', () =>
          ctx.slots.register(
            {
              name: 'conversation.hero.brand.mark',
              priority: -1,
            },
            HeroBrandMark,
          ),
        )
        ctx.slots.inject('conversation.hero.frame', () => {
          try {
            return ctx.slots.register(
              {
                name: 'conversation.hero.frame',
                id: 'pixel-whale',
              },
              HeroFrame,
            )
          } catch (err) {
            if (String(err && err.message || err).includes('already has an entry')) return () => {}
            throw err
          }
        })
      },
    }
  },
})
