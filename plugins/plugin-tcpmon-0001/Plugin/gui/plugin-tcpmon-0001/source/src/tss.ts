/** 宿主 SDK（tss-sdk.js ≥1.2.0）的类型与取用助手：只声明本插件用到的能力 */

/** tcp.monitor 推来的全量帧（main 进程在收/发两个必经点挂钩子后下发） */
export interface TcpMonFrame {
  dir: 'send' | 'recv'
  cmd1: string
  cmd2: string
  cmd3: string
  cmd4: string
  source: string
  ts: number
  size: number
  /** utf8 文本；二进制帧为 null（只报元信息） */
  body: string | null
  /** body 可 JSON.parse 时为对象，否则 undefined */
  json?: any
  truncated?: boolean
}

export interface TssSdk {
  meta?: { pluginId?: string; sdkVersion?: string }
  tcp: {
    /** 发送 TCP 消息到控制器（参数与宿主 window.api.TcpSend 完全一致） */
    send(commStr1: string, commStr2: string, commStr3: string, commStr4: string, msg: any): Promise<unknown>
    /** 按回包通道订阅（tcpBus 同款回调签名） */
    subscribe(channel: string, cb: (...args: any[]) => void): Promise<() => void>
    unsubscribe(channel: string, cb?: (...args: any[]) => void): void
    onStatusChange(cb: (status: { connected: boolean; reason?: string; error?: string }) => void): () => void
    /**
     * 订阅与控制器的全部收发帧（SDK 1.2.0+，tcp.monitor）。
     * 需要 manifest 声明 tcp.* 权限；返回取消函数（自动 monitorStop）。
     */
    monitor(cb: (frame: TcpMonFrame) => void): Promise<() => void>
  }
  mounts?: {
    register(mount: { mountPoint: string; title: string; open?: string }): Promise<unknown>
  }
  system?: {
    getTcpStatus(): Promise<{ connected: boolean; reason?: string; error?: string }>
    onTcpStatusChange(cb: (status: any) => void): () => void
    /**
     * **本插件自身**的启用状态（SDK ≥1.9.0）：与「插件商店」卡片的 已启用/已停用 同源，
     * 由宿主管理。插件页头部的状态芯片据此显示「已启用/已停用」，不显示控制器连接状态。
     */
    getPluginState?(): Promise<{ pluginId: string; enabled: boolean }>
    /** 订阅本插件启用状态变化（SDK ≥1.9.0） */
    onPluginStateChange?(cb: (state: { pluginId: string; enabled: boolean }) => void): () => void
  }
  theme?: {
    onChange?(cb: (payload: { mode?: string; cssVars?: Record<string, string> }) => void): () => void
    getMode?(): Promise<{ mode: string }>
  }
  ui?: {
    notify(msg: string, level?: string): Promise<unknown>
    alert(title: string, message: string): Promise<unknown>
  }
}

/** 取宿主 SDK 实例（index.html 已通过 <script src="/tss-sdk.js"> 加载） */
export function sdk(): TssSdk {
  const t = (window as any).tss as TssSdk | undefined
  if (!t) throw new Error('宿主 SDK 未加载（tss-sdk.js，需 ≥1.2.0）')
  return t
}
