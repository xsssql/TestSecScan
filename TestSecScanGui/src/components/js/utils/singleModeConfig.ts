/**
 * singleModeConfig.ts —— 运行模式 / 控制器连接地址的口径（2026-11-02 新增，2026-11-10 改口径）
 *
 * 背景（用户实测）：「设置 > 运行配置 > 运行模式配置」曾是**控制器侧**配置
 * （`GUI.UUIDConf.<uuid>.SingleModeConfig.*`），带来两个真实故障：
 *   ① 分布式模式下 GUI 启动时控制器还没连上（连接地址也在同一份配置里，鸡生蛋问题），
 *      拿不到配置就只会回落单机模式 —— 用户选完分布式、重启又变回单机；
 *   ② 用户从分布式切回单机时控制器往往已经结束（上一轮分布式就是它没跑），
 *      保存动作必然超时，界面报"控制器响应超时"，而用户要的只是"本机改成本机模式"。
 *
 * 现口径（2026-11-10 用户要求）：**运行模式/控制器地址是 GUI 本机配置**，
 *   · 只存本端 config.yaml（主进程 eleMain/components/runMode.ts 同名键）；
 *   · 改动即由主进程落盘并**立即生效**（components:apply-run-mode：启停三端 + 换证书 + 重连）；
 *   · **不再提交给控制器**，控制器下发也不再覆盖它（见 ScanSetting.vue 的 applyRemoteConfig）。
 *
 * 本文件只保留"值归一化"这一件事（两侧同口径）；"以谁为准"的问题已经不存在了 ——
 * 只有本机一份真值。纯函数（无 Vue/Electron 依赖），单测见 tests/singleModeConfig.test.ts。
 */

export type RunMode = 'single' | 'distributed'

export interface SingleModeConfig {
  RunMode: RunMode
  ControllerConnectionIP: string
  ControllerConnectionPort: number
}

/** 与控制器侧 GetGuiConfigUUIDInfo 的兜底值同口径 */
export const DEFAULT_SINGLE_MODE_CONFIG: Readonly<SingleModeConfig> = Object.freeze({
  RunMode: 'single',
  ControllerConnectionIP: '127.0.0.1',
  ControllerConnectionPort: 8812,
})

/** 合法值集合之外的输入（含 undefined/空串/历史脏值）一律归 null，由调用方兜底 */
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

/**
 * 归一化一份 SingleModeConfig（兼容控制器 PascalCase 与主进程 IPC 的 lowerCamelCase）。
 * 缺失/非法字段按出厂默认值兜底：与控制器侧读取口径一致，界面不会出现空端口/空地址。
 */
export function normalizeSingleModeConfig(v: unknown): SingleModeConfig {
  const src = (v && typeof v === 'object') ? v as Record<string, unknown> : {}
  return {
    RunMode: normalizeRunMode(src.RunMode ?? src.runMode) ?? DEFAULT_SINGLE_MODE_CONFIG.RunMode,
    ControllerConnectionIP:
      normalizeControllerIP(src.ControllerConnectionIP ?? src.controllerIP) ||
      DEFAULT_SINGLE_MODE_CONFIG.ControllerConnectionIP,
    ControllerConnectionPort:
      normalizeControllerPort(src.ControllerConnectionPort ?? src.controllerPort) ??
      DEFAULT_SINGLE_MODE_CONFIG.ControllerConnectionPort,
  }
}
