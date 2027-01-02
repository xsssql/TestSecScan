/** 宿主 SDK（tss-sdk.js）的类型与取用助手：只声明本插件用到的能力 */

export interface PluginCommandResult {
  ok: boolean
  requestId: string
  dispatched: number
  nodes: string[]
  results: Array<Record<string, any>>
  errors: string[]
  timedOut: boolean
  okCount: number
  failCount: number
}

export interface TssSdk {
  meta?: { pluginId?: string }
  tcp: {
    send(c1: string, c2: string, c3: string, c4: string, msg: string): Promise<unknown>
  }
  tcpRequest: {
    request<T = any>(command: string, data?: unknown, timeoutMs?: number): Promise<T>
  }
  plugin: {
    command(opts: {
      command: string
      pluginId?: string
      nodeUuid?: string
      payload?: unknown
      timeoutMs?: number
      onProgress?(result: Record<string, any>, info: unknown): void
    }): Promise<PluginCommandResult>
  }
  system: {
    getOnlineNodes(): Promise<any>
    getPluginState(): Promise<{ pluginId: string; enabled: boolean }>
    onPluginStateChange(cb: (s: { pluginId: string; enabled: boolean }) => void): () => void
  }
  pluginConfig: {
    get(key: string): Promise<string | null>
    set(key: string, value: unknown): Promise<void>
    getAll(): Promise<Record<string, unknown>>
  }
  mounts?: {
    register(mount: { mountPoint: string; title: string; open?: string }): Promise<unknown>
  }
  ui?: {
    notify(msg: string): Promise<void>
    alert(title: string, message: string): Promise<void>
  }
  theme?: {
    get(): Promise<{ mode?: string }>
    onChange(cb: (t: unknown) => void): () => void
  }
}

/** 取宿主 SDK 实例（index.html 已通过 <script src="/tss-sdk.js"> 加载） */
export function sdk(): TssSdk {
  const t = (window as any).tss as TssSdk | undefined
  if (!t) throw new Error('宿主 SDK 未加载（tss-sdk.js）')
  return t
}

/** 本插件在控制器侧的 uuid（与目录/包 uuid 一致） */
export const PLUGIN_UUID = 'plugin-headless-crawler-0001'
