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

/** All plugin calls wait for the host bridge to be ready. */
export async function call<T>(method: string, params?: unknown) {
  await window.dockyard.ready
  return window.dockyard.call<T>(method, params)
}
