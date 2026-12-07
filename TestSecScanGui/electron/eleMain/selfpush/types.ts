/**
 * eleMain/selfpush/types.ts —— 自推送协议的 **TypeScript 镜像**（2026-09-25）
 *
 * 权威定义在 Go 侧：`TestSecTcpSec/selfpush/types.go`（三端共用那一份）。
 * 这里只做镜像，**字段名必须逐字一致**（跨端字段漏读编译通过、日志也不报错，
 * 只是功能静默失效 —— 本项目 3.289 的 ScanBatch 漏透传就是这么发生的）。
 * 护栏：`tests/selfPushWiring.test.ts` 逐字段核对两侧。
 */

/** 命令名（与 Go 侧 const 一一对应） */
export const CMD_GET_SELF_HASH = 'GetSelfFileHash'
export const CMD_PUSH_CHUNK = 'PushSelfPackage'
export const CMD_PUSH_RESULT = 'PushSelfPackageResult'
export const CMD_SELF_HASH_RESULT = 'GetSelfFileHashResult'
export const CMD_GET_SERVICE_URLS = 'GetServiceUrls'
export const CMD_SERVICE_URLS_RESULT = 'GetServiceUrlsResult'

/** 组件键（与升级服务 platform.go、Go 侧 selfpush 同口径） */
export type Component = 'controller' | 'scanner' | 'aiagent' | 'gui'

/** 组件 → 可执行文件基名（不含扩展名） */
export const EXE_BASE: Record<string, string> = {
  controller: 'TestSecController',
  scanner: 'TestSecScanClient',
  aiagent: 'TestSecScanAiAgent',
}

/** 被 GUI 核对/推送的三个组件（不含 GUI 自身：GUI 的升级走清单链路，见 update/） */
export const TARGET_COMPONENTS: Array<'controller' | 'scanner' | 'aiagent'> =
  ['controller', 'scanner', 'aiagent']

/**
 * 单片原始字节数 —— **必须与 Go 侧 selfpush.ChunkSize 相同**。
 *
 * 取 512KiB 的原因见 Go 侧注释：base64 后约 683KiB，刻意压在 tcpsec.BulkThreshold(1MiB) 之下，
 * 走普通控制帧而不是停泊下行流（后者需要节点预开流，失败路径更难诊断）。
 * 两侧不一致不会报错，但会让"压阈值"的意图失效（一侧 1MiB 另一侧 512KiB 时仍可能过界）。
 */
export const CHUNK_SIZE = 512 * 1024

/** HashReply（Go selfpush.HashReply 的镜像） */
export interface HashReply {
  Component: string
  Version: string
  /** 本端运行平台（Go runtime.GOOS / GOARCH）——推送前用它拒绝跨平台推送，见 scheduler.inspectOne */
  GOOS: string
  GOARCH: string
  ExePath: string
  ExeSize: number
  ExeSHA256: string
  PendingPath: string
  PendingSize: number
  PendingSHA256: string
  PendingVersion: string
  PendingAt: string
  AppliedAt: string
  Enabled: boolean
  Error: string
}

/** ChunkPush（Go selfpush.ChunkPush 的镜像） */
export interface ChunkPush {
  Component: string
  Version: string
  SHA256: string
  Size: number
  Offset: number
  Base64: string
  Last: boolean
}

/** ChunkResult（Go selfpush.ChunkResult 的镜像） */
export interface ChunkResult {
  Component: string
  Offset: number
  Written: number
  Total: number
  Done: boolean
  PendingPath: string
  PendingSHA256: string
  Error: string
}

/** ServiceUrlsReply（Go selfpush.ServiceUrlsReply 的镜像） */
export interface ServiceUrlsReply {
  VulnServiceUrl: string
  ControllerUuid: string
  ControllerVersion: string
}

/** 单个组件的一致性核对结果 */
export interface ComponentReport {
  component: string
  /** 目标端标识（controller 空串表示控制器自身；节点为其 UUID） */
  target: string
  targetName?: string
  /** 本地包 */
  localPath: string
  localSha256: string
  localSize: number
  /** 端上状态 */
  endExeSha256: string
  endVersion: string
  endEnabled: boolean
  pendingSha256: string
  pendingAt: string
  appliedAt: string
  /**
   * 结论：
   *   consistent     一致（无需处理）
   *   pending        端上已有待应用包，等它下次启动（**不是失败**，但也不能算"已生效"）
   *   pushed         本次推送成功并已复验一致
   *   local-missing  GUI 目录里找不到这一端的包（无法核对）
   *   unreachable    端没回话（离线/超时）
   *   disabled       该端关闭了自推送接收
   *   lower-version  版本优先级保护：本机 GUI 低于集群最高版本，或目标端版本已高于本机
   *                  （多 GUI 场景下"以最高版本为最高优先级"，低版本不得分发/降级）
   *   failed         其它失败（含校验不符）
   */
  status: 'consistent' | 'pending' | 'pushed' | 'local-missing' | 'unreachable' | 'disabled' | 'failed' | 'os-mismatch' | 'lower-version'
  message: string
  /** 本次推送的字节数（未推送为 0） */
  pushedBytes: number
}

/** 一轮核对报告 */
export interface CheckReport {
  at: string
  /** 是否由用户手动触发 */
  manual: boolean
  items: ComponentReport[]
  /** 本地包目录（报告里带上，便于用户核对"GUI 从哪里读的包"） */
  localDir: string
  localDirSource: string
}

/** 自推送配置（对应 GuiConfig/config.yaml 的 config.SelfPush 段） */
export interface SelfPushConfig {
  enable: boolean
  /** 启动后首次核对的延迟（分钟）——用户要求"启动 10 分钟之后" */
  firstDelayMinutes: number
  /** 启动后立即做一次核对（2026-11-05：安装版 GUI 安装后要马上校验三端 hash） */
  immediateOnStartup: boolean
  /** 之后每隔多久再核对（分钟，0=只核对一次） */
  intervalMinutes: number
  /** 发现不一致时是否自动推送（关掉=只报告不推） */
  autoPush: boolean
  /** 本地包目录（留空则按候选目录自动探测） */
  localPackageDir: string
  /** 单次请求超时（毫秒） */
  timeoutMs: number
  /** 单包推送的总超时（毫秒）——大文件需要更久 */
  pushTimeoutMs: number
}

export const DEFAULT_SELF_PUSH_CONFIG: SelfPushConfig = {
  enable: true,
  firstDelayMinutes: 10,
  immediateOnStartup: true,
  intervalMinutes: 0,
  autoPush: true,
  localPackageDir: '',
  timeoutMs: 15000,
  pushTimeoutMs: 300000,
}
