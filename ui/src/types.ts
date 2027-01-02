export type Connection = {
  kind?: 'ssh' | 'wsl' | 'powershell'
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
export type WorkspacePane = { paneId: string; connection: Connection }
export type TerminalTab = Connection & { tabId: string; title: string; panes: WorkspacePane[]; activePane: string; direction: 'right' | 'down'; ratio: number }

