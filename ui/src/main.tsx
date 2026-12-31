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
type Connection = {
  id: string
  name: string
  host: string
  port: number
  user: string
  identity: string
  group: string
  favorite: boolean
}
type Environment = {
  os: string
  wslVersion: number
  distribution: string
  distributions: { name: string; state: string; version: number; default: boolean }[]
  warning: string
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
    [env, setEnv] = useState<Environment>(),
    [query, setQuery] = useState(''),
    [filter, setFilter] = useState('全部连接'),
    [editing, setEditing] = useState<Connection | null>(null),
    [deleting, setDeleting] = useState<Connection | null>(null),
    [loading, setLoading] = useState(true),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(''),
    [notice, setNotice] = useState('')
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
      setEnv(await call<Environment>('ssh.environment'))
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
  const groups = [...new Set(connections.map((c) => c.group).filter(Boolean))]
  const visible = connections
    .filter(
      (c) =>
        (filter === '全部连接' || (filter === '收藏' && c.favorite) || c.group === filter) &&
        `${c.name} ${c.host} ${c.user} ${c.group}`.toLowerCase().includes(query.toLowerCase()),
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
            onClick={() => setFilter(g)}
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
        <div className="environment">
          <span className="dot" />
          {env?.wslVersion
            ? `WSL${env.wslVersion} · ${env.distribution || 'Linux'}`
            : env?.os || '检测环境中'}
          <p>系统 OpenSSH · 本地保存</p>
        </div>
      </aside>
      <main>
        <header>
          <div>
            <h1>{filter}</h1>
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
          <button aria-label="刷新连接和环境" disabled={busy} onClick={() => void refresh()}>
            <RefreshCw size={16} />
          </button>
        </div>
        {env?.warning && <p className="muted">{env.warning}</p>}
        {!!env?.distributions.some((d) => d.version === 2) && (
          <section className="wsl">
            <h2>本机 WSL2</h2>
            {env.distributions
              .filter((d) => d.version === 2)
              .map((d) => (
                <div key={d.name}>
                  <Terminal size={18} />
                  <strong>{d.name}</strong>
                  <span className="muted">
                    {d.default ? '默认 · ' : ''}
                    {d.state}
                  </span>
                  <button
                    disabled={busy}
                    onClick={() =>
                      void action(async () => {
                        await call('ssh.openWSL', { name: d.name })
                        setNotice('已请求打开 WSL2 终端')
                      })
                    }
                  >
                    打开终端
                    <ArrowUpRight size={14} />
                  </button>
                </div>
              ))}
          </section>
        )}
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
                <article key={c.id}>
                  <div className="connection">
                    <div className="server-icon">
                      <Server size={20} />
                    </div>
                    <div>
                      <strong>{c.name}</strong>
                      <p>
                        {c.user ? `${c.user}@` : ''}
                        {c.host}:{c.port}
                      </p>
                    </div>
                  </div>
                  <div className="metadata">
                    <span>{c.identity ? 'SSH 密钥' : 'OpenSSH / Agent'}</span>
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
                    <button
                      className="connect"
                      disabled={busy}
                      onClick={() =>
                        void action(async () => {
                          await call('ssh.open', { id: c.id })
                          setNotice('已请求打开系统终端，请在终端中完成认证')
                        })
                      }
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
          {connections.length} 个已保存的连接<span>密码和主机指纹确认在系统终端中完成</span>
        </footer>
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
