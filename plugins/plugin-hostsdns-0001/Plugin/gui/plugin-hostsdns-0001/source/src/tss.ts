/** 宿主 SDK（tss-sdk.js ≥1.3.0）的类型与取用助手：只声明本插件用到的能力 */

/** 单网卡 DNS（与控制器 linuxMacWin.DNSAdapter / GUI 宿主同款形状；Index 仅 Windows 有意义） */
export interface DnsAdapter {
  Name: string
  Index?: number
  Dns: string[]
}

/** hostsdns.get 的返回（宿主已把本机/远端两种形状归一化成驼峰） */
export interface HostsDnsData {
  ok: boolean
  hosts?: string
  /** 各网卡 DNS 聚合去重的扁平列表（向后兼容） */
  dns?: string[]
  /** 按网卡明细（多网卡各自当前 DNS；后端不支持时缺省） */
  dnsAdapters?: DnsAdapter[]
  error?: string
}

/** 在线节点条目（tss.system.getOnlineNodes 返回；uuid 即 HostsDnsOp 的目标参数） */
export interface OnlineNode {
  uuid: string
  name: string
  hostname: string
  ip: string
}

/** tss.system.getOnlineNodes 的返回（控制器在线连接表快照） */
export interface OnlineNodesData {
  ok: boolean
  scanNodes: OnlineNode[]
  aiAgents: OnlineNode[]
}

export interface TssSdk {
  meta?: { pluginId?: string; sdkVersion?: string }
  /**
   * 跨节点 Hosts/DNS 能力（SDK ≥1.3.0；需 manifest 声明 hostsdns.*）。
   * target：'gui'（本机）/ 'controller' / 'scan:<uuid>' / 'aiagent:<uuid>'。
   * 与 tss.fs 的分工：hostsdns 是"宿主替你操作某个**目标节点**"（远端经控制器转发），
   * tss.fs 是"插件自己读写**本机**某个路径"。本插件：本机目标走 tss.fs，远端目标走 tss.hostsdns。
   * 两者授权都走「插件目录沙箱」，按来源端（Host）分条登记/放行。
   */
  hostsdns?: {
    /** 读取目标当前 hosts 全文与 DNS（远端经控制器 HostsDnsOp 转发） */
    get(target: string): Promise<HostsDnsData>
    /** 写入目标：hosts 整文覆盖 + DNS（全局 dns 或按网卡 dnsAdapters） */
    set(target: string, data: {
      hosts?: string
      dns?: string | string[]
      dnsAdapters?: DnsAdapter[]
    }): Promise<{ ok: boolean; error?: string }>
  }
  /** 插件目录沙箱 + 系统文件能力（SDK ≥1.7.0；本插件**本机**目标用它） */
  fs?: {
    /** 登记一条外部路径（登记 ≠ 放行） */
    register(entry: { name?: string; kind?: 'file' | 'dir' | 'capability'; path: string; platforms?: string[]; perms?: string[]; reason?: string }): Promise<{ success: boolean; id?: string; error?: string }>
    /** 读本机文件（path 可为逻辑键：system.hosts 等，跨平台由宿主解析） */
    readFile(path: string): Promise<{ ok: boolean; data: string; path: string }>
    /** 写本机文件（整文覆盖） */
    writeFile(path: string, data: string): Promise<{ ok: boolean; path: string }>
    /** 读本机 DNS（语义化能力；Windows 注册表 / macOS scutil，非文件） */
    dnsGet(): Promise<{ ok: boolean; dnsAdapters: DnsAdapter[] }>
    /** 设置本机 DNS（按网卡定向；空 Dns = 还原自动获取） */
    dnsSet(dnsAdapters: DnsAdapter[]): Promise<{ ok: boolean }>
  }
  tcp?: {
    /** fire-and-forget 触发宿主推送 */
    send(commStr1: string, commStr2: string, commStr3: string, commStr4: string, msg: any): Promise<unknown>
    /** 按通道订阅（GetSetConfig 推送用作节点清单增量兜底） */
    subscribe(channel: string, cb: (...args: any[]) => void): Promise<() => void>
  }
  mounts?: {
    register(mount: { mountPoint: string; title: string; open?: string }): Promise<unknown>
  }
  system?: {
    getTcpStatus(): Promise<{ connected: boolean }>
    onTcpStatusChange(cb: (status: any) => () => void): () => void
    /** 在线节点清单（控制器在线连接表快照；HostsDnsOp 的合法目标即其中） */
    getOnlineNodes?(): Promise<OnlineNodesData>
    /**
     * **本插件自身**的启用状态（SDK ≥1.9.0）：与「插件商店」卡片的 已启用/已停用 同源，
     * 由宿主管理。插件页头部的状态芯片据此显示「已启用/已停用」，不显示控制器连接状态。
     */
    getPluginState?(): Promise<{ pluginId: string; enabled: boolean }>
    /** 订阅本插件启用状态变化（SDK ≥1.9.0） */
    onPluginStateChange?(cb: (state: { pluginId: string; enabled: boolean }) => void): () => void
  }
  theme?: {
    onChange?(cb: (payload: { mode?: string }) => void): () => void
  }
  ui?: {
    notify(msg: string, level?: string): Promise<unknown>
  }
}

/** 取宿主 SDK 实例（index.html 已通过 <script src="/tss-sdk.js"> 加载） */
export function sdk(): TssSdk {
  const t = (window as any).tss as TssSdk | undefined
  if (!t) throw new Error('宿主 SDK 未加载（tss-sdk.js，需 ≥1.3.0）')
  return t
}
