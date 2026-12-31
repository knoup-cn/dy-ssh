import React, { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  Terminal,
  Plus,
  Search,
  Star,
  Pencil,
  Trash2,
  Copy,
  ArrowUpRight,
  RefreshCw,
  Server,
  X,
} from 'lucide-react'
import * as Dialog from '@radix-ui/react-dialog'
import './style.css'
import { TerminalPane } from './TerminalPane'
type Connection = {
  kind?: 'ssh' | 'wsl'
  distribution?: string
  id: string
  name: string
  host: string
  port: number
  user: string
  identity: string
  group: string
  favorite: boolean
}
declare global {
  interface Window {
    dockyard: {
      ready: Promise<unknown>
      call<T>(method: string, params?: unknown): Promise<T>
      clipboard: { writeText(text: string): Promise<void> }
      chooseFile(options: unknown): Promise<string | null>
    }
  }
}
const empty: Connection = {
  id: '',
  name: '',
  host: '',
  port: 22,
  user: '',
  identity: '',
  group: '',
  favorite: false,
}
async function call<T>(method: string, params?: unknown) {
  await window.dockyard.ready
  return window.dockyard.call<T>(method, params)
}
function App() {
  const [connections, setConnections] = useState<Connection[]>([]),
    [query, setQuery] = useState(''),
    [filter, setFilter] = useState('全部连接'),
    [editing, setEditing] = useState<Connection | null>(null),
    [deleting, setDeleting] = useState<Connection | null>(null),
    [loading, setLoading] = useState(true),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(''),
    [notice, setNotice] = useState(''),
    [tabs, setTabs] = useState<Connection[]>([]),
    [activeTab, setActiveTab] = useState('')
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
      const t = setTimeout(() => setNotice(''), 4000)
      return () => clearTimeout(t)
    }
  }, [notice])
  function connect(c: Connection) {
    if (busy || loading) return
    if (!tabs.some((tab) => tab.id === c.id)) {
      if (tabs.length >= 8) { setError('最多打开 8 个终端'); return }
      setTabs((current) => [...current, c])
    }
    setActiveTab(c.id)
  }
  function closeTab(id: string) {
    const remaining = tabs.filter((tab) => tab.id !== id)
    setTabs(remaining)
    if (activeTab === id) setActiveTab(remaining.at(-1)?.id || '')
  }
  const groups = [...new Set(connections.map((c) => c.group).filter(Boolean))]
  const visible = connections
    .filter(
      (c) =>
        (filter === '全部连接' || (filter === '收藏' && c.favorite) || c.group === filter) &&
        `${c.name} ${c.host} ${c.user} ${c.group} ${c.distribution || ''}`.toLowerCase().includes(query.toLowerCase()),
    )
    .sort((a, b) => Number(b.favorite) - Number(a.favorite) || a.name.localeCompare(b.name))
  return (
    <div className="app">
      <aside>
        <div className="brand">
          <Terminal size={22} />
          <strong>SSH 连接</strong>
        </div>
        <p className="caption">工作空间</p>
        {['全部连接', '收藏', ...groups].map((g) => (
          <button
            className={'nav ' + (filter === g ? 'selected' : '')}
            key={g}
            onClick={() => { setFilter(g); setActiveTab('') }}
          >
            {g === '收藏' ? <Star size={16} /> : <Server size={16} />}
            <span>{g}</span>
            <small>
              {
                connections.filter(
                  (c) => g === '全部连接' || (g === '收藏' && c.favorite) || c.group === g,
                ).length
              }
            </small>
          </button>
        ))}
      </aside>
      <main>
        <header>
          <div>
            <h1>{tabs.find((tab) => tab.id === activeTab)?.name || filter}</h1>
            <p>保存常用服务器，随时从终端连接。</p>
          </div>
          <button
            className="primary"
            disabled={loading || busy}
            onClick={() => setEditing({ ...empty })}
          >
            <Plus size={16} />
            新建连接
          </button>
        </header>
        {error && (
          <div role="alert" className="error">
            {error}
          </div>
        )}
        {notice && (
          <div role="status" className="notice">
            {notice}
          </div>
        )}
        <div hidden={!!activeTab}>
        <div className="toolbar">
          <label className="search">
            <Search size={17} />
            <input
              aria-label="搜索连接"
              placeholder="搜索名称、主机或用户名…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </label>
          <button aria-label="刷新连接" disabled={busy} onClick={() => void refresh()}>
            <RefreshCw size={16} />
          </button>
        </div>
        <section className="list" aria-label="保存的 SSH 连接">
          {loading ? (
            <div className="empty">正在读取已保存的连接…</div>
          ) : visible.length === 0 ? (
            <div className="empty">
              <Server size={36} />
              <h2>{connections.length ? '没有匹配的连接' : '添加你的第一个 SSH 连接'}</h2>
              <p>
                {connections.length
                  ? '试试其他关键词或分组。'
                  : '连接保存在本机，下次打开即可继续使用。'}
              </p>
              {!connections.length && (
                <button className="primary" onClick={() => setEditing({ ...empty })}>
                  <Plus size={16} />
                  新建连接
                </button>
              )}
            </div>
          ) : (
            <>
              <div className="list-heading">
                <span>连接 / 地址</span>
                <span>认证与分组</span>
                <span>操作</span>
              </div>
              {visible.map((c) => (
                <article
                  key={c.id}
                  tabIndex={0}
                  aria-label={`${c.name}，双击或按回车连接`}
                  onDoubleClick={(e) => {
                    if (!(e.target as HTMLElement).closest('button')) connect(c)
                  }}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && e.target === e.currentTarget) connect(c)
                  }}
                >
                  <div className="connection">
                    <div className="server-icon">
                      {c.kind === 'wsl' ? <Terminal size={20} /> : <Server size={20} />}
                    </div>
                    <div>
                      <strong>{c.name}</strong>
                      {c.kind !== 'wsl' && (
                        <p>{`${c.user ? `${c.user}@` : ''}${c.host}:${c.port}`}</p>
                      )}
                    </div>
                  </div>
                  <div className="metadata">
                    {c.kind !== 'wsl' && (
                      <span>{c.identity ? 'SSH 密钥' : 'OpenSSH / Agent'}</span>
                    )}
                    {c.group && <small>{c.group}</small>}
                  </div>
                  <div className="actions">
                    <button
                      aria-label={`${c.favorite ? '取消收藏' : '收藏'} ${c.name}`}
                      className={c.favorite ? 'favorite' : ''}
                      disabled={busy}
                      onClick={() =>
                        void action(async () => {
                          await call('ssh.save', { ...c, favorite: !c.favorite })
                          setConnections(await call<Connection[]>('ssh.list'))
                        })
                      }
                    >
                      <Star size={16} fill={c.favorite ? 'currentColor' : 'none'} />
                    </button>
                    <button
                      aria-label={`复制 ${c.name} 的连接命令`}
                      disabled={busy}
                      onClick={() =>
                        void action(async () => {
                          const r = await call<{ command: string }>('ssh.command', { id: c.id })
                          await window.dockyard.clipboard.writeText(r.command)
                          setNotice('已复制连接命令')
                        })
                      }
                    >
                      <Copy size={16} />
                    </button>
                    {c.kind !== 'wsl' && (
                      <>
                        <button
                          aria-label={`编辑 ${c.name}`}
                          disabled={busy}
                          onClick={() => setEditing({ ...c })}
                        >
                          <Pencil size={16} />
                        </button>
                        <button
                          aria-label={`删除 ${c.name}`}
                          disabled={busy}
                          onClick={() => setDeleting(c)}
                        >
                          <Trash2 size={16} />
                        </button>
                      </>
                    )}
                    <button
                      className="connect"
                      disabled={busy}
                      onClick={() => connect(c)}
                    >
                      连接
                      <ArrowUpRight size={14} />
                    </button>
                  </div>
                </article>
              ))}
            </>
          )}
        </section>
        <footer>
          {connections.length} 个已保存的连接
        </footer>
        </div>
        {tabs.length > 0 && (
          <section className="terminal-workspace" hidden={!activeTab} aria-label="终端">
            <div className="terminal-tabs">
              <button onClick={() => setActiveTab('')}>连接列表</button>
              {tabs.map((tab) => (
                <div className={'terminal-tab ' + (activeTab === tab.id ? 'selected' : '')} key={tab.id}>
                  <button onClick={() => setActiveTab(tab.id)}>{tab.name}</button>
                  <button aria-label={`关闭 ${tab.name} 的终端`} onClick={() => closeTab(tab.id)}><X size={14} /></button>
                </div>
              ))}
              <button className="external-terminal" onClick={() => void action(async () => {
                await call('ssh.open', { id: activeTab })
              })} disabled={busy || !activeTab}>系统终端<ArrowUpRight size={14} /></button>
            </div>
            {tabs.map((tab) => <TerminalPane key={tab.id} connectionId={tab.id} active={activeTab === tab.id} />)}
          </section>
        )}
        {!activeTab && tabs.length > 0 && (
          <div className="open-terminals">
            {tabs.map((tab) => <button key={tab.id} onClick={() => setActiveTab(tab.id)}><Terminal size={14} />{tab.name}</button>)}
          </div>
        )}
        <Dialog.Root
          open={!!editing}
          onOpenChange={(open) => {
            if (!open && !busy) setEditing(null)
          }}
        >
          <Dialog.Portal>
            <Dialog.Overlay className="overlay" />
            <Dialog.Content className="dialog">
              <Dialog.Title>{editing?.id ? '编辑连接' : '新建 SSH 连接'}</Dialog.Title>
              <Dialog.Description>
                使用系统 OpenSSH 的配置、Agent 或指定密钥进行认证。
              </Dialog.Description>
              <Dialog.Close className="close" aria-label="关闭" disabled={busy}>
                <X size={18} />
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
                      maxLength={128}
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
                        min={1}
                        max={65535}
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
                      value={editing.group}
                      onChange={(e) => setEditing({ ...editing, group: e.target.value })}
                      placeholder="例如：工作"
                    />
                  </label>
                  <label className="checkbox">
                    <input
                      type="checkbox"
                      checked={editing.favorite}
                      onChange={(e) => setEditing({ ...editing, favorite: e.target.checked })}
                    />
                    收藏连接
                  </label>
                  {error && (
                    <p role="alert" className="error">
                      {error}
                    </p>
                  )}
                  <div className="dialog-actions">
                    <button type="button" disabled={busy} onClick={() => setEditing(null)}>
                      取消
                    </button>
                    <button className="primary" disabled={busy} type="submit">
                      {busy ? '保存中…' : '保存连接'}
                    </button>
                  </div>
                </form>
              )}
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
        <Dialog.Root
          open={!!deleting}
          onOpenChange={(open) => {
            if (!open && !busy) setDeleting(null)
          }}
        >
          <Dialog.Portal>
            <Dialog.Overlay className="overlay" />
            <Dialog.Content className="dialog">
              <Dialog.Title>删除连接</Dialog.Title>
              <Dialog.Description>删除“{deleting?.name}”的本地连接记录？</Dialog.Description>
              {error && (
                <p role="alert" className="error">
                  {error}
                </p>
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
                      setFilter('全部连接')
                    })
                  }
                >
                  删除
                </button>
              </div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
      </main>
    </div>
  )
}
createRoot(document.getElementById('root')!).render(<App />)
