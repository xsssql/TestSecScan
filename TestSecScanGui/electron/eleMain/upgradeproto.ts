/**
 * eleMain/upgradeproto.ts —— 控制器中介式升级协议的 **Go 侧 TS 镜像**
 *
 * 权威定义：TestSecTcpSec/upgradeproto/types.go。
 * 两份文件必须逐字一致（命令名/字段名/状态枚举），tests/upgradeProtoMirror.test.ts 兜底。
 *
 * 为什么升级要走控制器（2026-11-05 用户需求）：
 *   GUI 常部署在内网，无法直连 TestSecVulnService；控制器可能通过 wasm.ProxyUrl 出网。
 *   因此控制器统一拉清单/缓存包，GUI 只通过 TCP 向控制器要分片。
 */

// 命令名
export const CMD_GET_UPGRADE_CAPABILITY = 'GetUpgradeCapability'
export const CMD_GET_UPGRADE_CAPABILITY_RESULT = 'GetUpgradeCapabilityResult'
export const CMD_GET_UPGRADE_INFO = 'GetUpgradeInfo'
export const CMD_GET_UPGRADE_INFO_RESULT = 'GetUpgradeInfoResult'
export const CMD_START_UPGRADE_BATCH = 'StartUpgradeBatch'
export const CMD_START_UPGRADE_BATCH_RESULT = 'StartUpgradeBatchResult'
export const CMD_GET_UPGRADE_BATCH_STATUS = 'GetUpgradeBatchStatus'
export const CMD_GET_UPGRADE_BATCH_STATUS_RESULT = 'GetUpgradeBatchStatusResult'
export const CMD_GET_UPGRADE_PACKAGE_CHUNK = 'GetUpgradePackageChunk'
export const CMD_GET_UPGRADE_PACKAGE_CHUNK_RESULT = 'GetUpgradePackageChunkResult'

export const CMD_UPGRADE_APPLY_GUI = 'UpgradeApplyGui'
export const CMD_UPGRADE_CONTROLLER_RESTART = 'UpgradeControllerRestart'
/** 控制器 → GUI：批次失败（2026-11-10）；GUI 立即结束等待并展示失败节点 */
export const CMD_UPGRADE_BATCH_FAILED = 'UpgradeBatchFailed'
export const CMD_UPGRADE_GUI_SELF_PUSH_DONE = 'UpgradeGuiSelfPushDone'

// 组件 / 形态 / 模式
export const COMPONENT_GUI = 'gui'
export const COMPONENT_CONTROLLER = 'controller'
export const COMPONENT_SCANNER = 'scanner'
export const COMPONENT_AIAGENT = 'aiagent'

export const FORM_INSTALLER = 'installer'
export const FORM_PORTABLE = 'portable'
export const FORM_BINARY = 'binary'

export const MODE_PORTABLE = 'portable'
export const MODE_INSTALLER = 'installer'

// 批次状态
export const BATCH_PREPARING = 'preparing'
export const BATCH_DOWNLOADING = 'downloading'
export const BATCH_PUSHING = 'pushing'
export const BATCH_RESTARTING_NODES = 'restarting-nodes'
export const BATCH_WAITING_GUI = 'waiting-gui'
export const BATCH_RESTARTING_CONTROLLER = 'restarting-controller'
export const BATCH_DONE = 'done'
export const BATCH_FAILED = 'failed'

// 目标状态
export const TARGET_PENDING = 'pending'
export const TARGET_DOWNLOADING = 'downloading'
export const TARGET_DOWNLOADED = 'downloaded'
export const TARGET_PUSHING = 'pushing'
export const TARGET_PUSHED = 'pushed'
export const TARGET_RESTARTING = 'restarting'
export const TARGET_VERIFYING = 'verifying'
export const TARGET_DONE = 'done'
export const TARGET_SKIPPED_OFFLINE = 'skipped-offline'
export const TARGET_FAILED = 'failed'

export interface UpgradeSelfInfo {
  Component: string
  Version: string
  OS: string
  Arch: string
  Form: string
}

export interface UpgradePackage {
  id: number
  component: string
  os: string
  arch: string
  form: string
  version: string
  channel: string
  fileName: string
  size: number
  sha256: string
  url: string
  urls?: string[]
  mandatory: boolean
  minFromVersion?: string
  releasedAt: string
  notes?: string
  notesUrl?: string
}

export interface UpgradeComponentInfo {
  Component: string
  CurrentVersion: string
  /** 严格跟随四元组精确匹配：匹配不到时保持为空（不得用其它形态的版本回填） */
  LatestVersion: string
  /** 独立诊断字段（2026-11-14）：精确匹配失败时，同组件+系统+架构「其它形态」的最高版本/形态。
   *  仅用于展示「云端有新版但形态标错」，绝不能当升级包使用（见 Go 侧 types.go） */
  NearMissVersion?: string
  NearMissForm?: string
  Mandatory: boolean
  Package?: UpgradePackage | null
  Cached: boolean
  CacheSize: number
}

export interface UpgradeTarget {
  Kind: string
  UUID?: string
  Name?: string
  Component: string
  CurrentVersion: string
  TargetVersion: string
  OS: string
  Arch: string
  Form: string
  State: string
  Error?: string
  Progress: number
  UpdatedAt?: string
}

export interface UpgradeBatchSnapshot {
  ID: string
  Mode: string
  Channel: string
  State: string
  Error?: string
  StartedAt?: string
  UpdatedAt?: string
  Targets: UpgradeTarget[]
}

export interface UpgradeCapabilityReply {
  Success: boolean
  Supported: boolean
  Version?: string
  Error?: string
}

export interface GetUpgradeInfoRequest {
  Channel: string
  Self: UpgradeSelfInfo
  AutoDownload: boolean
}

export interface GetUpgradeInfoReply {
  Success: boolean
  Error?: string
  ServerUrl?: string
  ProxyUsed?: boolean
  CheckedAt?: string
  GUI?: UpgradeComponentInfo
  Components?: UpgradeComponentInfo[]
  Batch?: UpgradeBatchSnapshot | null
}

export interface StartUpgradeBatchRequest {
  Channel: string
  Self: UpgradeSelfInfo
}

export interface StartUpgradeBatchReply {
  Success: boolean
  Error?: string
  Batch?: UpgradeBatchSnapshot | null
}

export interface GetUpgradeBatchStatusRequest {
  BatchID?: string
}

export interface GetUpgradeBatchStatusReply {
  Success: boolean
  Error?: string
  Batch?: UpgradeBatchSnapshot | null
}

export interface GetUpgradePackageChunkRequest {
  Component: string
  Version: string
  OS: string
  Arch: string
  Form: string
  SHA256: string
  Offset: number
  Size?: number
}

export interface GetUpgradePackageChunkReply {
  Success: boolean
  Error?: string
  Component: string
  Version: string
  OS: string
  Arch: string
  Form: string
  SHA256: string
  Offset: number
  Total: number
  Base64?: string
  Last: boolean
}

export interface UpgradeApplyGuiPayload {
  BatchID: string
  Mode: string
}

export interface UpgradeControllerRestartPayload {
  BatchID: string
}

/** 控制器 → GUI：批次失败（2026-11-10）。Batch 带失败目标的 State/Error，供面板列出。 */
export interface UpgradeBatchFailedPayload {
  BatchID: string
  Error?: string
  Batch?: UpgradeBatchSnapshot | null
}

export interface UpgradeGuiSelfPushDonePayload {
  BatchID: string
  Version: string
  Error?: string
}
