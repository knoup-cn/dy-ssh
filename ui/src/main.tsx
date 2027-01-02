import React, { useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  Terminal,
  Plus,
  Search,
  Pencil,
  Trash2,
  ArrowUpRight,
  RefreshCw,
  ChevronDown,
  ChevronRight,
  Folder,
  FolderOpen,
  X,
  PanelLeftClose,
  PanelLeftOpen,
} from 'lucide-react'
import * as Dialog from '@radix-ui/react-dialog'
import * as ContextMenu from '@radix-ui/react-context-menu'
import './style.css'
import { TerminalPane } from './TerminalPane'
import { DialogFrame, MenuContent, Message, ConnectionIcon, SplitActions } from './components'
import { call } from './rpc'
import type { Connection, TerminalTab } from './types'
import design from '../design.json'
import { limits, environments, timing, iconSize, clampSplit, terminalCount } from './config'
const empty: Connection = {
  id: '',
  name: '',
  host: '',
  port: limits.port.default,
  user: '',
  identity: '',
  group: '',
  favorite: false,
}
function App() {
  const [connections, setConnections] = useState<Connection[]>([]),
    [query, setQuery] = useState(''),
    [collapsedGroups, setCollapsedGroups] = useState<Set<string>>(new Set()),
    [editing, setEditing] = useState<Connection | null>(null),
    [deletingGroup, setDeletingGroup] = useState<string | null>(null),
    [deleteGroupConnections, setDeleteGroupConnections] = useState(false),
    [deleting, setDeleting] = useState<Connection | null>(null),
    [loading, setLoading] = useState(true),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(''),
    [notice, setNotice] = useState(''),
    [testing, setTesting] = useState(false),
    [testResult, setTestResult] = useState<{ success: boolean; message: string } | null>(null),
    [tabs, setTabs] = useState<TerminalTab[]>([]),
    [activeTab, setActiveTab] = useState(''),
    [renamingTab, setRenamingTab] = useState(''),
    [tabTitle, setTabTitle] = useState(''),
    [sidebarCollapsed, setSidebarCollapsed] = useState(() => window.matchMedia(`(max-width: ${design.screens.mobile})`).matches)
  const editingRef = useRef(editing)
  editingRef.current = editing
  const nextTab = useRef(0)
  const draggedTab = useRef('')
  async function action(fn: () => Promise<void>) {
    setBusy(true)
    setError('')
    try {
      await fn()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }
  async function refresh() {
    await action(async () => {
      setConnections(await call<Connection[]>('ssh.list'))
    })
    setLoading(false)
  }
  useEffect(() => {
    void refresh()
  }, [])
  useEffect(() => {
    if (notice) {
      const t = setTimeout(() => setNotice(''), timing.notice)
      return () => clearTimeout(t)
    }
  }, [notice])
  useEffect(() => { setTestResult(null) }, [editing])
  async function testConnection() {
    if (!editing) return
    const draft = editing
    setTesting(true)
    setTestResult(null)
    try {
      const result = await call<{ success: boolean; message: string }>('ssh.test', draft)
      if (editingRef.current === draft) setTestResult(result)
    } catch (error) {
      if (editingRef.current === draft) setTestResult({ success: false, message: error instanceof Error ? error.message : String(error) })
    } finally { setTesting(false) }
  }
  function addTab(c: Connection, after?: string) {
    if (terminalCount(tabs) >= limits.terminals) { setError(`最多打开 ${limits.terminals} 个终端`); return }
    const titles = new Set(tabs.map((tab) => tab.title))
    let count = 1
    while (titles.has(count === 1 ? c.name : `${c.name} (${count})`)) count++
    const paneId = `pane-${++nextTab.current}`
    const tab: TerminalTab = {
      ...c,
      tabId: `terminal-${++nextTab.current}`,
      title: count === 1 ? c.name : `${c.name} (${count})`,
      panes: [{ paneId, connection: c }], activePane: paneId, direction: 'right', ratio: limits.split.initial,
    }
    setTabs((current) => {
      const index = after ? current.findIndex((item) => item.tabId === after) : -1
      if (index < 0) return [...current, tab]
      return [...current.slice(0, index + 1), tab, ...current.slice(index + 1)]
    })
    setError('')
    setActiveTab(tab.tabId)
  }
  function connect(c: Connection) {
    if (busy || loading) return
    const existing = tabs.find((tab) => tab.panes.some((pane) => pane.connection.id === c.id))
    if (existing) { setActiveTab(existing.tabId); focusPane(existing.tabId, existing.panes.find((pane) => pane.connection.id === c.id)!.paneId) }
    else addTab(c)
  }
  function closeTab(id: string) {
    const remaining = tabs.filter((tab) => tab.tabId !== id)
    setTabs(remaining)
    if (activeTab === id) setActiveTab(remaining.at(-1)?.tabId || '')
  }
  function closeOtherTabs(id: string) {
    setTabs((current) => current.filter((tab) => tab.tabId === id))
    setActiveTab(id)
  }
  function closeAllTabs() {
    setTabs([])
    setActiveTab('')
  }
  function splitWorkspace(id: string, direction: 'right' | 'down', paneId?: string) {
    const tab = tabs.find((item) => item.tabId === id)
    if (!tab) return
    if (tab.panes.length >= limits.panes || terminalCount(tabs) >= limits.terminals) {
      setError(`每个工作区最多 ${limits.panes} 个窗格，总共最多 ${limits.terminals} 个终端`); return
    }
    const source = tab.panes.find((pane) => pane.paneId === (paneId || tab.activePane))!
    const pane = { paneId: `pane-${++nextTab.current}`, connection: source.connection }
    setTabs((current) => current.map((item) => item.tabId === id ? {
      ...item, direction, panes: [...item.panes, pane], activePane: pane.paneId,
    } : item))
    setActiveTab(id)
  }
  function closePane(id: string, paneId: string) {
    const tab = tabs.find((item) => item.tabId === id)
    if (!tab) return
    if (tab.panes.length === 1) { closeTab(id); return }
    setTabs((current) => current.map((item) => {
      if (item.tabId !== id) return item
      const panes = item.panes.filter((pane) => pane.paneId !== paneId)
      return { ...item, panes, activePane: item.activePane === paneId ? panes[0].paneId : item.activePane }
    }))
  }
  function focusPane(id: string, paneId: string) {
    setTabs((current) => current.map((tab) => tab.tabId === id && tab.activePane !== paneId ? { ...tab, activePane: paneId } : tab))
  }
  const visible = connections
    .filter((c) => `${c.name} ${c.host} ${c.user} ${c.group} ${c.distribution || ''}`.toLowerCase().includes(query.toLowerCase()))
    .sort((a, b) => a.name.localeCompare(b.name))
  const isSSH = (c: Connection) => c.kind !== 'wsl' && c.kind !== 'powershell'
  const groupNames = [...new Set(connections.filter(isSSH).map((c) => c.group).filter(Boolean))]
    .sort((a, b) => a.localeCompare(b))
  const groups = [...new Set(visible.filter(isSSH).map((c) => c.group))]
    .sort((a, b) => a === b ? 0 : !a ? 1 : !b ? -1 : a.localeCompare(b))
  function toggleGroup(group: string) {
    setCollapsedGroups((current) => {
      const next = new Set(current)
      if (next.has(group)) next.delete(group)
      else next.add(group)
      return next
    })
  }
  const selectedWorkspace = tabs.find((tab) => tab.tabId === activeTab)
  const activeConnection = selectedWorkspace?.panes.find((pane) => pane.paneId === selectedWorkspace.activePane)?.connection.id
  function renderGroups(items: string[], isWSL: boolean) {
    return items.map((group, index) => {
            const groupKey = JSON.stringify([isWSL ? 'local' : 'ssh', group])
            const members = visible.filter((c) => isWSL ? c.kind === environments.find((environment) => environment.name === group)?.kind : isSSH(c) && c.group === group)
            const collapsed = !isWSL && !query && collapsedGroups.has(groupKey)
            return (
              <section className={'connection-group' + (!group ? ' ungrouped' : '')} key={group}>
                {isWSL ? <div className="environment-heading">{group}</div> : group && <div className="group-heading"><button className="group-toggle" aria-expanded={!collapsed} aria-controls={`connection-group-${isWSL ? `local-${group}` : "ssh"}-${index}`} title={group} onClick={() => {
                  if (sidebarCollapsed) setSidebarCollapsed(false)
                  else toggleGroup(groupKey)
                }}>
                  {collapsed ? <ChevronRight size={iconSize.tiny} /> : <ChevronDown size={iconSize.tiny} />}
                  {collapsed ? <Folder size={iconSize.compact} /> : <FolderOpen size={iconSize.compact} />}
                  <span className="group-name">{group}</span><span className="group-count">{members.length}</span>
                </button>
                {!isWSL && <button className="group-delete" aria-label={`删除分组 ${group}`} title="删除分组" disabled={busy || loading} onClick={() => { setError(''); setDeleteGroupConnections(false); setDeletingGroup(group) }}><Trash2 size={iconSize.small} /></button>}
                </div>}
                <div id={`connection-group-${isWSL ? `local-${group}` : "ssh"}-${index}`} hidden={!!group && collapsed && !sidebarCollapsed}>
                  {members.map((c) => (
                    <ContextMenu.Root key={c.id}>
                      <ContextMenu.Trigger asChild>
                        <button className={'tree-connection ' + (activeConnection === c.id ? 'selected' : '')}
                          aria-label={c.name} aria-current={activeConnection === c.id ? 'page' : undefined}
                          title={c.kind === 'wsl' || c.kind === 'powershell' ? c.name : `${c.name} · ${c.user ? `${c.user}@` : ''}${c.host}:${c.port}`}
                          disabled={busy || loading} onDoubleClick={() => connect(c)}
                          onKeyDown={(event) => { if (event.key === 'Enter') { event.preventDefault(); connect(c) } }}>
                          <ConnectionIcon kind={c.kind} /><span>{c.name}</span>
                        </button>
                      </ContextMenu.Trigger>
                      <MenuContent>
                          <ContextMenu.Item disabled={busy || terminalCount(tabs) >= limits.terminals} onSelect={() => addTab(c)}><Plus size={iconSize.action} />打开新会话</ContextMenu.Item>
                          <ContextMenu.Item disabled={busy} onSelect={() => void action(async () => { await call('ssh.open', { id: c.id }) })}><ArrowUpRight size={iconSize.action} />在系统终端打开</ContextMenu.Item>
                          {c.kind !== 'wsl' && c.kind !== 'powershell' && (<>
                            <ContextMenu.Separator />
                            <ContextMenu.Item disabled={busy} onSelect={() => setEditing({ ...c })}><Pencil size={iconSize.action} />编辑连接</ContextMenu.Item>
                            <ContextMenu.Item className="menu-danger" disabled={busy} onSelect={() => setDeleting(c)}><Trash2 size={iconSize.action} />删除连接</ContextMenu.Item>
                          </>)}
                        </MenuContent>
                    </ContextMenu.Root>
                  ))}
                </div>
              </section>
            )
    })
  }
  return (
    <div className="app">
      <aside className={sidebarCollapsed ? 'sidebar-collapsed' : ''}>
        <div className="sidebar-heading">
          <div className="brand">
            <Terminal size={iconSize.brand} />
            <strong>SSH 连接</strong>
          </div>
          <button
            className="sidebar-toggle"
            aria-label={sidebarCollapsed ? '展开工作空间' : '收起工作空间'}
            title={sidebarCollapsed ? '展开工作空间' : '收起工作空间'}
            aria-expanded={!sidebarCollapsed}
            aria-controls="workspace-navigation"
            onClick={() => setSidebarCollapsed((collapsed) => !collapsed)}
          >
            {sidebarCollapsed ? <PanelLeftOpen size={iconSize.control} /> : <PanelLeftClose size={iconSize.control} />}
          </button>
        </div>
        <div className="sidebar-tools">
          <label className="search">
            <Search size={iconSize.compact} />
            <input aria-label="搜索连接" placeholder="搜索连接…" value={query} onChange={(e) => setQuery(e.target.value)} />
          </label>
          <button className="icon-button" aria-label="新建连接" title="新建连接" disabled={loading || busy} onClick={() => setEditing({ ...empty })}><Plus size={iconSize.toolbar} /></button>
          <button className="icon-button" aria-label="刷新连接" title="刷新连接" disabled={busy} onClick={() => void refresh()}><RefreshCw size={iconSize.compact} /></button>
        </div>
        <nav id="workspace-navigation" aria-label="连接">
          {renderGroups(groups, false)}
          {loading && <p className="sidebar-message">正在加载…</p>}
          {!loading && !visible.length && <p className="sidebar-message">{query ? '没有匹配的连接' : '暂无连接'}</p>}
        </nav>
        {visible.some((c) => c.kind === 'wsl' || c.kind === 'powershell') && (
          <div className="wsl-bottom" role="region" aria-label="环境快捷区">
            {renderGroups(environments.filter((environment) => visible.some((c) => c.kind === environment.kind)).map((environment) => environment.name), true)}
          </div>
        )}
      </aside>
      <main className="session-main">
        {error && <Message>{error}</Message>}
        {notice && <Message success>{notice}</Message>}
        {!tabs.length && <div className="session-empty"><Terminal size={iconSize.empty} /><p>选择连接，打开终端</p></div>}
        {tabs.length > 0 && (
          <section className="terminal-workspace" aria-label="终端">
            <div className="terminal-tabs">
              {tabs.map((tab) => (
                <ContextMenu.Root key={tab.tabId}>
                  <ContextMenu.Trigger asChild>
                    <div className={'terminal-tab ' + (activeTab === tab.tabId ? 'selected' : '')}
                      draggable
                      onDragStart={(event) => {
                        draggedTab.current = tab.tabId
                        event.dataTransfer.effectAllowed = 'move'
                        event.dataTransfer.setData('text/plain', tab.tabId)
                      }}
                      onDragEnd={() => { draggedTab.current = '' }}
                      onDragOver={(event) => {
                        if (draggedTab.current) { event.preventDefault(); event.dataTransfer.dropEffect = 'move' }
                      }}
                      onDrop={(event) => {
                        event.preventDefault()
                        const id = draggedTab.current
                        if (!id || id === tab.tabId) return
                        const bounds = event.currentTarget.getBoundingClientRect()
                        const after = event.clientX > bounds.left + bounds.width / 2
                        setTabs((current) => {
                          const source = current.find((item) => item.tabId === id)
                          if (!source) return current
                          const next = current.filter((item) => item.tabId !== id)
                          const index = next.findIndex((item) => item.tabId === tab.tabId)
                          next.splice(index + (after ? 1 : 0), 0, source)
                          return next
                        })
                        draggedTab.current = ''
                      }}>

                      <button onClick={() => setActiveTab(tab.tabId)}>{tab.title}</button>
                      <button aria-label={`关闭 ${tab.title} 的终端`} onClick={() => closeTab(tab.tabId)}><X size={iconSize.action} /></button>
                    </div>
                  </ContextMenu.Trigger>
                  <MenuContent>
                      <ContextMenu.Item disabled={busy || terminalCount(tabs) >= limits.terminals} onSelect={() => addTab(tab, tab.tabId)}>
                        <Plus size={iconSize.action} />复制工作区
                      </ContextMenu.Item>
                      <SplitActions disabled={tab.panes.length >= limits.panes || terminalCount(tabs) >= limits.terminals} onSplit={(direction) => splitWorkspace(tab.tabId, direction)} />
                      <ContextMenu.Item onSelect={() => { setRenamingTab(tab.tabId); setTabTitle(tab.title) }}><Pencil size={iconSize.action} />重命名</ContextMenu.Item>
                      <ContextMenu.Item disabled={busy} onSelect={() => void action(async () => { await call('ssh.open', { id: tab.id }) })}><ArrowUpRight size={iconSize.action} />在系统终端打开</ContextMenu.Item>
                      <ContextMenu.Separator />
                      <ContextMenu.Item onSelect={() => closeTab(tab.tabId)}>关闭工作区</ContextMenu.Item>
                      <ContextMenu.Item disabled={tabs.length < 2} onSelect={() => closeOtherTabs(tab.tabId)}>关闭其他工作区</ContextMenu.Item>
                      <ContextMenu.Item onSelect={closeAllTabs}>关闭全部工作区</ContextMenu.Item>
                    </MenuContent>
                </ContextMenu.Root>
              ))}
            </div>
            {tabs.map((tab) => (
              <div key={tab.tabId} hidden={activeTab !== tab.tabId}
                className={'workspace-panes ' + tab.direction + (tab.panes.length > 2 ? ' quad' : '')}
                style={{ '--split-ratio': `${tab.ratio}%` } as React.CSSProperties}>
                {tab.panes.map((pane) => (
                  <div key={pane.paneId} className={'workspace-pane ' + (tab.activePane === pane.paneId ? 'focused' : '')}
                    onPointerDownCapture={() => focusPane(tab.tabId, pane.paneId)} onFocusCapture={() => focusPane(tab.tabId, pane.paneId)}>
                    <ContextMenu.Root>
                      <ContextMenu.Trigger asChild>
                        <div className="pane-heading">
                          <span>{pane.connection.name}</span>
                          <button aria-label={`关闭 ${pane.connection.name} 窗格`} onClick={() => closePane(tab.tabId, pane.paneId)}><X size={iconSize.action} /></button>
                        </div>
                      </ContextMenu.Trigger>
                      <MenuContent>
                          <SplitActions disabled={tab.panes.length >= limits.panes || terminalCount(tabs) >= limits.terminals} onSplit={(direction) => splitWorkspace(tab.tabId, direction, pane.paneId)} />
                          <ContextMenu.Separator />
                          <ContextMenu.Item onSelect={() => closePane(tab.tabId, pane.paneId)}>关闭窗格</ContextMenu.Item>
                        </MenuContent>
                    </ContextMenu.Root>
                    <TerminalPane connectionId={pane.connection.id} active={activeTab === tab.tabId} focused={activeTab === tab.tabId && tab.activePane === pane.paneId} />
                  </div>
                ))}
                {tab.panes.length === 2 && <div className="pane-divider" role="separator" aria-label="调整窗格大小"
                  aria-orientation={tab.direction === 'right' ? 'vertical' : 'horizontal'} tabIndex={0}
                  onKeyDown={(event) => {
                    if (!['ArrowLeft','ArrowRight','ArrowUp','ArrowDown'].includes(event.key)) return
                    event.preventDefault()
                    const delta = event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -limits.split.step : limits.split.step
                    setTabs((current) => current.map((item) => item.tabId === tab.tabId ? { ...item, ratio: clampSplit(item.ratio + delta) } : item))
                  }}
                  onPointerDown={(event) => { event.currentTarget.setPointerCapture(event.pointerId) }}
                  onPointerMove={(event) => {
                    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return
                    const bounds = event.currentTarget.parentElement!.getBoundingClientRect()
                    const ratio = tab.direction === 'right' ? (event.clientX - bounds.left) / bounds.width * 100 : (event.clientY - bounds.top) / bounds.height * 100
                    setTabs((current) => current.map((item) => item.tabId === tab.tabId ? { ...item, ratio: clampSplit(ratio) } : item))
                  }}
                  onPointerUp={(event) => event.currentTarget.releasePointerCapture(event.pointerId)} />}
              </div>
            ))}
          </section>
        )}
        <Dialog.Root open={!!renamingTab} onOpenChange={(open) => { if (!open) setRenamingTab('') }}>
          <DialogFrame>
              <Dialog.Title>重命名工作区</Dialog.Title>
              <Dialog.Description>设置当前标签的名称。</Dialog.Description>
              <form onSubmit={(event) => {
                event.preventDefault()
                const title = tabTitle.trim()
                if (!title) return
                setTabs((current) => current.map((tab) => tab.tabId === renamingTab ? { ...tab, title } : tab))
                setRenamingTab('')
              }}>
                <label>工作区名称<input autoFocus required maxLength={limits.nameLength} value={tabTitle} onChange={(event) => setTabTitle(event.target.value)} /></label>
                <div className="dialog-actions">
                  <button type="button" onClick={() => setRenamingTab('')}>取消</button>
                  <button type="submit" className="primary" disabled={!tabTitle.trim()}>保存</button>
                </div>
              </form>
            </DialogFrame>
        </Dialog.Root>
        <Dialog.Root
          open={!!editing}
          onOpenChange={(open) => {
            if (!open && !busy) setEditing(null)
          }}
        >
          <DialogFrame>
              <Dialog.Title>{editing?.id ? '编辑连接' : '新建 SSH 连接'}</Dialog.Title>
              <Dialog.Description>
                支持密码或密钥登录，认证在终端中完成。
              </Dialog.Description>
              <Dialog.Close className="close" aria-label="关闭" disabled={busy}>
                <X size={iconSize.control} />
              </Dialog.Close>
              {editing && (
                <form
                  onSubmit={(e) => {
                    e.preventDefault()
                    void action(async () => {
                      await call('ssh.save', editing)
                      setConnections(await call<Connection[]>('ssh.list'))
                      setEditing(null)
                      setNotice('连接已保存')
                    })
                  }}
                >
                  <label>
                    连接名称
                    <input
                      autoFocus
                      required
                      maxLength={limits.nameLength}
                      value={editing.name}
                      onChange={(e) => setEditing({ ...editing, name: e.target.value })}
                      placeholder="例如：生产服务器"
                    />
                  </label>
                  <div className="form-row">
                    <label>
                      主机 / IP
                      <input
                        required
                        value={editing.host}
                        onChange={(e) => setEditing({ ...editing, host: e.target.value })}
                        placeholder="server.example.com"
                      />
                    </label>
                    <label className="port">
                      端口
                      <input
                        type="number"
                        required
                        min={limits.port.min}
                        max={limits.port.max}
                        value={editing.port}
                        onChange={(e) => setEditing({ ...editing, port: Number(e.target.value) })}
                      />
                    </label>
                  </div>
                  <label>
                    用户名
                    <input
                      value={editing.user}
                      onChange={(e) => setEditing({ ...editing, user: e.target.value })}
                      placeholder="留空使用 SSH 配置"
                    />
                  </label>
                  <label>
                    私钥路径（可选）
                    <div className="key-field">
                      <input
                        value={editing.identity}
                        onChange={(e) => setEditing({ ...editing, identity: e.target.value })}
                        placeholder="留空使用默认密钥 / Agent"
                      />
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() =>
                          void action(async () => {
                            const p = await window.dockyard.chooseFile({ title: '选择 SSH 私钥' })
                            if (p) setEditing({ ...editing, identity: p })
                          })
                        }
                      >
                        选择
                      </button>
                    </div>
                  </label>
                  <label>
                    分组（可选）
                    <input
                      list="ssh-group-names"
                      value={editing.group}
                      onChange={(e) => setEditing({ ...editing, group: e.target.value })}
                      placeholder="选择已有分组或输入新组名"
                    />
                  </label>
                  <datalist id="ssh-group-names">
                    {groupNames.map((group) => <option key={group} value={group} />)}
                  </datalist>
                  {error && (
                    <Message>{error}</Message>
                  )}
                  {testResult && <Message success={testResult.success}>{testResult.message}</Message>}
                  <div className="dialog-actions">
                    <button type="button" className="test-connection" disabled={busy || testing} onClick={() => void testConnection()}>{testing ? '测试中…' : '测试连接'}</button>
                    <button type="button" disabled={busy} onClick={() => setEditing(null)}>
                      取消
                    </button>
                    <button className="primary" disabled={busy} type="submit">
                      {busy ? '保存中…' : '保存连接'}
                    </button>
                  </div>
                </form>
              )}
            </DialogFrame>
        </Dialog.Root>
        <Dialog.Root open={deletingGroup !== null} onOpenChange={(open) => { if (!open && !busy) setDeletingGroup(null) }}>
          <DialogFrame>
              <Dialog.Title>删除分组</Dialog.Title>
              <Dialog.Description>
                删除“{deletingGroup}”分组，包含 {connections.filter((c) => isSSH(c) && c.group === deletingGroup).length} 个连接。
                {deleteGroupConnections ? '组内连接将一并删除，无法撤销。' : '组内连接将保留并移到未分组。'}
              </Dialog.Description>
              <label className="checkbox group-delete-option">
                <input type="checkbox" checked={deleteGroupConnections} disabled={busy} onChange={(e) => setDeleteGroupConnections(e.target.checked)} />
                同时删除组内连接
              </label>
              {error && <Message>{error}</Message>}
              <div className="dialog-actions">
                <button disabled={busy} onClick={() => setDeletingGroup(null)}>取消</button>
                <button className="danger" disabled={busy} onClick={() => void action(async () => {
                  await call('ssh.group.delete', { group: deletingGroup, deleteConnections: deleteGroupConnections })
                  setConnections(await call<Connection[]>('ssh.list'))
                  setCollapsedGroups((current) => { const next = new Set(current); next.delete(JSON.stringify(['ssh', deletingGroup])); return next })
                  setDeletingGroup(null)
                  setNotice(deleteGroupConnections ? '分组及组内连接已删除' : '分组已删除，连接已移到未分组')
                })}>{busy ? '删除中…' : deleteGroupConnections ? '删除分组及连接' : '删除分组'}</button>
              </div>
            </DialogFrame>
        </Dialog.Root>
        <Dialog.Root
          open={!!deleting}
          onOpenChange={(open) => {
            if (!open && !busy) setDeleting(null)
          }}
        >
          <DialogFrame>
              <Dialog.Title>删除连接</Dialog.Title>
              <Dialog.Description>删除“{deleting?.name}”的本地连接记录？</Dialog.Description>
              {error && (
                <Message>{error}</Message>
              )}
              <div className="dialog-actions">
                <button disabled={busy} onClick={() => setDeleting(null)}>
                  取消
                </button>
                <button
                  className="danger"
                  disabled={busy}
                  onClick={() =>
                    void action(async () => {
                      await call('ssh.delete', { id: deleting!.id })
                      setConnections(await call<Connection[]>('ssh.list'))
                      setDeleting(null)
                    })
                  }
                >
                  删除
                </button>
              </div>
            </DialogFrame>
        </Dialog.Root>
      </main>
    </div>
  )
}
createRoot(document.getElementById('root')!).render(<App />)
