/** 宿主 SDK（tss-sdk.js）的类型与取用助手：只声明本插件用到的能力 */

export interface TssSdk {
  meta?: { pluginId?: string }
  theme: {
    get(): Promise<Record<string, string>>
    onChange(cb: (payload: { cssVars: Record<string, string>; mode?: 'light' | 'dark' }) => void): () => void
    setMode(mode: 'light' | 'dark'): Promise<{ mode: 'light' | 'dark' }>
    /** 真实明暗模式（base=dark 的插件主题返回 'dark'；2026-09-27 语义修正） */
    getMode(): Promise<{ mode: 'light' | 'dark' }>
    /** 当前主题名（'light'|'dark'|插件主题名，本插件高亮"使用中"卡片用） */
    getCurrent(): Promise<{ name: string }>
    /** 注册自定义主题：css 以 html[data-theme='<name>'] 为根（第三方主题插件核心接口） */
    register(t: { name: string; label: string; base: 'light' | 'dark'; css: string }): Promise<{ ok: true }>
    /** 激活主题（内置 light/dark 或已注册插件主题名） */
    activate(name: string): Promise<{ name: string }>
    /** 列出全部可选主题（含其它插件注册的） */
    list(): Promise<Array<{ name: string; label: string; base: string; builtin: boolean; pluginId?: string }>>
  }
}

/** 取宿主 SDK 实例（index.html 已通过 <script src="/tss-sdk.js"> 加载） */
export function sdk(): TssSdk {
  const t = (window as any).tss as TssSdk | undefined
  if (!t) throw new Error('宿主 SDK 未加载（tss-sdk.js）')
  return t
}
