/**
 * eleMain/components/runMode.ts —— 运行模式 / 控制器连接地址口径（2026-10-04 新增，2026-11-02 扩展）
 *
 * 「设置 > 运行配置 > 运行模式配置」的单机/分布式选择，控制器侧落在
 * `GUI.UUIDConf.<guiUUID>.SingleModeConfig.*`（config/settingType.go 注释：
 * 单机模式启动时运行集群控制器，分布式模式只运行 GUI）；GUI 主进程需要在
 * **启动时**（控制器还没连上）就知道该不该拉起三端、该连哪台控制器，所以渲染层在
 * 配置同步与保存设置时把三个值镜像落盘到本端 config.yaml（键
 * `config.SingleModeConfig.{RunMode,ControllerConnectionIP,ControllerConnectionPort}`，
 * 与控制器同口径），主进程启动时读这个镜像：
 *   - RunMode=single（缺省）→ 拉起三端，连接 GUI 自己引导出来的本地控制器（沿用
 *     `config.IPAdd / config.Port`，由控制器引导流程写入真实监听地址）；
 *   - RunMode=distributed → 只释放不拉起，连接镜像里的 `ControllerConnectionIP/Port`。
 *
 * 2026-11-02 用户实测：只镜像 RunMode 不够 —— 分布式模式下 GUI 连不上远程控制器
 * （连接地址仍读 `config.IPAdd`=127.0.0.1），拿不到控制器配置，重启后界面又回到
 * 单机模式。故把控制器地址一并镜像，作为"连上控制器之前"的唯一真值。
 *
 * 本文件**不得 import electron**（单测在纯 Node 下跑，同 release.ts/supervisor.ts 约定）。
 */

export type RunMode = 'single' | 'distributed'

/** 本端镜像使用的配置键（configManager 的 getYaml/setYaml 口径） */
export const RUN_MODE_KEY = 'config.SingleModeConfig.RunMode'
export const CONTROLLER_IP_KEY = 'config.SingleModeConfig.ControllerConnectionIP'
export const CONTROLLER_PORT_KEY = 'config.SingleModeConfig.ControllerConnectionPort'

/** 合法值集合之外的输入（含 undefined/空串/历史脏值）一律归 null，由调用方决定兜底 */
export function normalizeRunMode(v: unknown): RunMode | null {
  if (v === 'single' || v === 'distributed') return v
  return null
}

/**
 * 控制器地址归一化：只保留主机部分。
 * 用户可能把 `http://10.0.0.5/` 之类整段 URL 填进"控制器 IP"输入框，直接拿去
 * `net.connect` 会报 ENOTFOUND；这里剥掉协议/路径（IPv6 的方括号保留，交给 net 处理）。
 */
export function normalizeControllerIP(v: unknown): string {
  if (typeof v !== 'string') return ''
  let s = v.trim()
  if (!s) return ''
  s = s.replace(/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//, '')
  s = s.replace(/[/?#].*$/, '')
  return s.trim()
}

/** 控制器端口归一化：1..65535 的整数，其余（空串/0/非法）归 null 由调用方兜底 */
export function normalizeControllerPort(v: unknown): number | null {
  const n = typeof v === 'number'
    ? v
    : typeof v === 'string' && v.trim() !== '' ? Number(v) : NaN
  if (!Number.isInteger(n) || n < 1 || n > 65535) return null
  return n
}

/** 本端镜像的运行模式/控制器地址（缺失字段保持空值，由调用方决定默认值） */
export interface LocalRuntimeConfig {
  runMode: RunMode
  /** 空串 = 配置里没有该键（调用方回落到 config.IPAdd） */
  controllerIP: string
  /** 0 = 配置里没有该键/非法（调用方回落到 config.Port） */
  controllerPort: number
}

/** 从配置读取本端镜像（get 形如 configManager.getYaml；读失败一律按"未配置"处理） */
export function readLocalRuntimeConfig(
  get: (key: string, def: unknown) => unknown,
): LocalRuntimeConfig {
  try {
    return {
      runMode: normalizeRunMode(get(RUN_MODE_KEY, 'single')) ?? 'single',
      controllerIP: normalizeControllerIP(get(CONTROLLER_IP_KEY, '')),
      controllerPort: normalizeControllerPort(get(CONTROLLER_PORT_KEY, 0)) ?? 0,
    }
  } catch {
    return { runMode: 'single', controllerIP: '', controllerPort: 0 }
  }
}

/**
 * 解析 TCP 连接目标（host:port 字符串口径，与 TcpClient.getServerAddr 一致）。
 *
 * - 单机部署：连接本地控制器，地址由控制器引导流程写进 `config.IPAdd / config.Port`
 *   （本地端口被占用时控制器会自动换端口并回写，镜像里的 8812 反而可能是旧值）；
 * - 分布式部署：连接用户配置的远程控制器，地址只存在于本端镜像里 —— 这正是
 *   "连上控制器之前"唯一可用的地址来源。
 * - 分布式但镜像缺失（老版本升级/手工编辑过配置）：回落到 `config.IPAdd / config.Port`，
 *   与改动前行为一致，不把用户手工写好的地址冲掉。
 */
export function resolveControllerTarget(
  local: LocalRuntimeConfig,
  fallback: { ip: unknown; port: unknown },
): { ip: string; port: string } {
  const fbIP = String(fallback.ip ?? '').trim() || '127.0.0.1'
  const fbPort = String(fallback.port ?? '').trim() || '8812'
  if (local.runMode !== 'distributed') return { ip: fbIP, port: fbPort }
  // IP 是分布式模式的必要信息：没有就整体回落（不把手工写好的 config.IPAdd 冲掉）。
  // 端口缺失时按控制器默认 8812 补齐——镜像正常写盘时两者总是成对出现，这里只兜手工编辑。
  if (!local.controllerIP) return { ip: fbIP, port: fbPort }
  return { ip: local.controllerIP, port: String(local.controllerPort || 8812) }
}

/**
 * 是否由 GUI 拉起三端：仅分布式模式不拉起（连远程控制器）；
 * 其余一切取值（single / 缺失 / 历史脏值）都按单机部署处理——与控制器侧
 * RunMode 默认值 "single" 一致，全新安装零配置即可用。
 */
export function shouldAutoStartNodes(mode: RunMode): boolean {
  return mode !== 'distributed'
}
