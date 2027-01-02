/** Shared product limits and terminal transport settings. */
export const limits = {
  terminals: 8,
  panes: 4,
  nameLength: 128,
  port: { default: 22, min: 1, max: 65535 },
  split: { initial: 50, min: 20, max: 80, step: 5 },
} as const

export const timing = { notice: 4000, resize: 80 } as const
export const menu = { collisionPadding: 8 } as const
export const environments = [
  { name: 'WSL', kind: 'wsl' },
  { name: '本地', kind: 'powershell' },
] as const
export const transport = { inputBuffer: 256 * 1024, chunk: 8192, scrollback: 5000 } as const
export const iconSize = { tiny: 12, small: 13, action: 14, compact: 15, connection: 16, toolbar: 17, control: 18, brand: 22, empty: 32 } as const

export function clampSplit(ratio: number) {
  return Math.max(limits.split.min, Math.min(limits.split.max, ratio))
}

export function terminalCount(tabs: { panes: unknown[] }[]) {
  return tabs.reduce((sum, tab) => sum + tab.panes.length, 0)
}
