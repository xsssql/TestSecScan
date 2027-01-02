/** 宿主 SDK（tss-sdk.js）的类型与取用助手：只声明本插件用到的能力（二版 2026-09-27） */

export interface TssSdk {
  meta?: { pluginId?: string }
  tcpRequest: {
    /** 发送 {CommandA, Data} 并等待同名回包，resolve 整个解码后的 JSON（含 CommandA/Data） */
    request<T = any>(command: string, data?: unknown, timeoutMs?: number): Promise<T>
  }
  webTask: {
    /** 把 URL 列表发送到「新建Web任务」扫描URL列表（宿主切页签 + 保存后自动导入） */
    sendUrls(urls: string[] | string): Promise<{ sent: number }>
  }
  mounts?: {
    register(mount: { mountPoint: string; title: string; open?: string }): Promise<unknown>
  }
  theme?: {
    /** 订阅宿主主题变化（payload.mode: 'light'|'dark'；SDK 同步写 <html> data-tss-mode） */
    onChange?(cb: (payload: { mode?: string }) => void): void
  }
}

/** 取宿主 SDK 实例（index.html 已通过 <script src="/tss-sdk.js"> 加载） */
export function sdk(): TssSdk {
  const t = (window as any).tss as TssSdk | undefined
  if (!t) throw new Error('宿主 SDK 未加载（tss-sdk.js）')
  return t
}
