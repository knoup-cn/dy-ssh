import { useEffect, useRef, useState } from 'react'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { timing, transport } from './config'
import { call } from './rpc'

type ReadResult = { data: string; exited: boolean; exitCode: number; error?: string }

function base64(bytes: Uint8Array) {
  let value = ''
  for (const byte of bytes) value += String.fromCharCode(byte)
  return btoa(value)
}

export function TerminalPane({ connectionId, active, focused = active }: { connectionId: string; active: boolean; focused?: boolean }) {
  const terminalRef = useRef<Terminal | null>(null)
  const copySelection = async () => {
    const text = terminalRef.current?.getSelection()
    if (!text) return
    try {
      await window.dockyard.ready
      await window.dockyard.clipboard.writeText(text)
    } catch (error) { setStatus(error instanceof Error ? error.message : String(error)) }
  }
  const focusedRef = useRef(focused)
  focusedRef.current = focused
  const container = useRef<HTMLDivElement>(null)
  const fitRef = useRef<() => void>(() => {})
  const [status, setStatus] = useState('正在连接…')
  useEffect(() => {
    const theme = getComputedStyle(container.current!)
    const term = new Terminal({
      cursorBlink: true,
      fontSize: parseFloat(theme.getPropertyValue('--terminal-font-size')),
      fontFamily: theme.getPropertyValue('--font-mono').trim(),
      scrollback: transport.scrollback,
      theme: { background: theme.getPropertyValue('--terminal-background').trim(), foreground: theme.getPropertyValue('--terminal-foreground').trim() },
      allowProposedApi: false,
    })
    terminalRef.current = term
    term.attachCustomKeyEventHandler((event) => {
      const copy = event.key.toLowerCase() === 'c' && ((event.ctrlKey && (event.shiftKey || term.hasSelection())) || event.metaKey)
      if (copy && term.hasSelection()) {
        if (event.type === 'keydown') void copySelection()
        event.preventDefault()
        return false
      }
      return true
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
    const fail = (error: unknown) => {
      if (disposed || failed) return
      failed = true
      setStatus(error instanceof Error ? error.message : String(error))
      term.options.disableStdin = true
      if (session) void call('ssh.session.close', { session }).catch(() => {})
    }
    const send = (bytes: Uint8Array) => {
      if (!session || disposed || term.options.disableStdin) return
      if (pendingInput + bytes.length > transport.inputBuffer) {
        fail(new Error('输入过快，会话已关闭'))
        return
      }
      pendingInput += bytes.length
      for (let offset = 0; offset < bytes.length; offset += transport.chunk) {
        const chunk = bytes.slice(offset, offset + transport.chunk)
        inputChain = inputChain.then(async () => {
          try {
            if (!disposed && !failed) await call('ssh.session.write', { session, data: base64(chunk) })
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
          void call('ssh.session.resize', { session, cols, rows }).catch(fail)
        }
      }, timing.resize)
    })
    const fitTerminal = () => {
      if (disposed || !container.current?.clientWidth || !container.current.clientHeight) return
      fit.fit()
    }
    fitRef.current = () => { fitTerminal(); if (focusedRef.current) term.focus() }
    const observer = new ResizeObserver(fitTerminal)
    observer.observe(container.current!)
    fitTerminal()
    term.options.disableStdin = true
    void (async () => {
      try {
        const opened = await call<{ session: string }>('ssh.session.start', {
          id: connectionId, cols: term.cols, rows: term.rows,
        })
        session = opened.session
        if (disposed) {
          await call('ssh.session.close', { session })
          return
        }
        setStatus('')
        term.options.disableStdin = false
        fitTerminal()
        if (focusedRef.current) term.focus()
        while (!disposed) {
          const result = await call<ReadResult>('ssh.session.read', { session })
          if (disposed) break
          if (result.data) {
            const bytes = Uint8Array.from(atob(result.data), (c) => c.charCodeAt(0))
            // Wait for rendering before reading again to apply backpressure.
            await new Promise<void>((resolve) => term.write(bytes, resolve))
          }
          if (result.exited) {
            term.options.disableStdin = true
            setStatus(result.error || `已结束 · ${result.exitCode}`)
            await call('ssh.session.close', { session })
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
      terminalRef.current = null
      term.dispose()
      if (session) void call('ssh.session.close', { session }).catch(() => {})
    }
  }, [connectionId])
  useEffect(() => { if (active) fitRef.current() }, [active, focused])
  return (
    <div className="terminal-pane" hidden={!active}>
      {status && <div className="terminal-status" role="status">{status}</div>}
      <div className="terminal-screen" ref={container} onContextMenu={(event) => {
        event.preventDefault()
        event.stopPropagation()
        if (terminalRef.current?.hasSelection()) void copySelection()
      }} />
    </div>
  )
}
