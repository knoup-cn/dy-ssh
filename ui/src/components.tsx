import type { ReactNode } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import * as ContextMenu from '@radix-ui/react-context-menu'
import { Server, Terminal } from 'lucide-react'
import linuxLogo from './assets/linux.svg'
import { iconSize, menu } from './config'

export function DialogFrame({ children }: { children: ReactNode }) {
  return <Dialog.Portal>
    <Dialog.Overlay className="overlay" />
    <Dialog.Content className="dialog">{children}</Dialog.Content>
  </Dialog.Portal>
}

export function MenuContent({ children }: { children: ReactNode }) {
  return <ContextMenu.Portal>
    <ContextMenu.Content className="tab-context-menu" collisionPadding={menu.collisionPadding}>
      {children}
    </ContextMenu.Content>
  </ContextMenu.Portal>
}

export function Message({ children, success = false }: { children: ReactNode; success?: boolean }) {
  return <div role={success ? 'status' : 'alert'} className={success ? 'notice' : 'error'}>{children}</div>
}

export function ConnectionIcon({ kind }: { kind?: string }) {
  if (kind === 'wsl') return <img className="linux-logo" src={linuxLogo} alt="" />
  const Icon = kind === 'powershell' ? Terminal : Server
  return <Icon size={iconSize.connection} />
}

export function SplitActions({ disabled, onSplit }: { disabled: boolean; onSplit: (direction: 'right' | 'down') => void }) {
  return <>
    <ContextMenu.Item disabled={disabled} onSelect={() => onSplit('right')}>向右拆分</ContextMenu.Item>
    <ContextMenu.Item disabled={disabled} onSelect={() => onSplit('down')}>向下拆分</ContextMenu.Item>
  </>
}
