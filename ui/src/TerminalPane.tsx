import { useEffect, useRef, useState } from 'react'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'

type ReadResult = { data: string; exited: boolean; exitCode: number; error?: string }

function base64(bytes: Uint8Array) {
  let value = ''
  for (const byte of bytes) value += String.fromCharCode(byte)
  return btoa(value)
}

export function TerminalPane({ connectionId, active }: { connectionId: string; active: boolean }) {
  const container = useRef<HTMLDivElement>(null)
  const fitRef = useRef<() => void>(() => {})
  const [status, setStatus] = useState('正在连接…')
  useEffect(() => {
    const term = new Terminal({
      cursorBlink: true,
      fontSize: 13,
      fontFamily: 'ui-monospace, SFMono-Regular, Consolas, monospace',
      scrollback: 5000,
      theme: { background: '#171a21', foreground: '#e7eaf0' },
      allowProposedApi: false,
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.open(container.current!)
    let disposed = false
    let session = ''
    let failed = false
    let inputChain = Promise.resolve()
    let pendingInput = 0
    let resizeTimer: ReturnType<typeof setTimeout> | undefined
    const rpc = async <T,>(method: string, params: unknown) => {
      await window.dockyard.ready
      return window.dockyard.call<T>(method, params)
    }
    const fail = (error: unknown) => {
      if (disposed || failed) return
      failed = true
      setStatus(error instanceof Error ? error.message : String(error))
      term.options.disableStdin = true
      if (session) void rpc('ssh.session.close', { session }).catch(() => {})
    }
    const send = (bytes: Uint8Array) => {
      if (!session || disposed || term.options.disableStdin) return
      if (pendingInput + bytes.length > 256 * 1024) {
        fail(new Error('输入过快，会话已关闭'))
        return
      }
      pendingInput += bytes.length
      for (let offset = 0; offset < bytes.length; offset += 8192) {
        const chunk = bytes.slice(offset, offset + 8192)
        inputChain = inputChain.then(async () => {
          try {
            if (!disposed && !failed) await rpc('ssh.session.write', { session, data: base64(chunk) })
          } finally { pendingInput -= chunk.length }
        }).catch(fail)
      }
    }
    const input = term.onData((data) => send(new TextEncoder().encode(data)))
    const binary = term.onBinary((data) => send(Uint8Array.from(data, (c) => c.charCodeAt(0))))
    const resize = term.onResize(({ cols, rows }) => {
      clearTimeout(resizeTimer)
      resizeTimer = setTimeout(() => {
        if (session && !disposed && !term.options.disableStdin) {
          void rpc('ssh.session.resize', { session, cols, rows }).catch(fail)
        }
      }, 80)
    })
    const fitTerminal = () => {
      if (disposed || !container.current?.clientWidth || !container.current.clientHeight) return
      fit.fit()
    }
    fitRef.current = () => { fitTerminal(); term.focus() }
    const observer = new ResizeObserver(fitTerminal)
    observer.observe(container.current!)
    fitTerminal()
    term.options.disableStdin = true
    void (async () => {
      try {
        const opened = await rpc<{ session: string }>('ssh.session.start', {
          id: connectionId, cols: term.cols, rows: term.rows,
        })
        session = opened.session
        if (disposed) {
          await rpc('ssh.session.close', { session })
          return
        }
        setStatus('')
        term.options.disableStdin = false
        fitTerminal()
        term.focus()
        while (!disposed) {
          const result = await rpc<ReadResult>('ssh.session.read', { session })
          if (disposed) break
          if (result.data) {
            const bytes = Uint8Array.from(atob(result.data), (c) => c.charCodeAt(0))
            // Wait for rendering before reading again to apply backpressure.
            await new Promise<void>((resolve) => term.write(bytes, resolve))
          }
          if (result.exited) {
            term.options.disableStdin = true
            setStatus(result.error || `已结束 · ${result.exitCode}`)
            await rpc('ssh.session.close', { session })
            break
          }
        }
      } catch (error) { fail(error) }
    })()
    return () => {
      disposed = true
      clearTimeout(resizeTimer)
      observer.disconnect()
      input.dispose()
      binary.dispose()
      resize.dispose()
      term.dispose()
      if (session) void rpc('ssh.session.close', { session }).catch(() => {})
    }
  }, [connectionId])
  useEffect(() => { if (active) fitRef.current() }, [active])
  return (
    <div className="terminal-pane" hidden={!active}>
      {status && <div className="terminal-status" role="status">{status}</div>}
      <div className="terminal-screen" ref={container} />
    </div>
  )
}
