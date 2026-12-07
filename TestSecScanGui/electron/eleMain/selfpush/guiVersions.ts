/**
 * eleMain/selfpush/guiVersions.ts —— 多 GUI 版本优先级的协议镜像（2026-11-13）
 *
 * 权威实现在控制器：`TestSecController/dispatch/GuiVersionRegistry.go`。
 * 字段/命令名必须逐字一致（跨端字段打错不会报错，只会静默不生效）。
 *
 * 场景：多台 GUI 连同一个控制器且版本不一致时，**以版本最高的 GUI 为最高优先级**。
 * 低版本 GUI 若照旧分发，会把已经升到新版本的节点/控制器**降级**回旧包。
 *
 * 流程：GUI 每轮三端核对前先 ReportGuiVersion（带自身版本）→ 控制器回
 * GuiVersionListResult（含 MaxVersion）→ 本机版本 < MaxVersion 时只核对不推送。
 */

export const CMD_REPORT_GUI_VERSION = 'ReportGuiVersion'
export const CMD_GUI_VERSION_LIST_RESULT = 'GuiVersionListResult'

export interface GuiVersionEntry {
  UUID: string
  Version: string
  At: string
}

export interface GuiVersionListReply {
  Success: boolean
  /** 集群内最高 GUI 版本（空 = 没有登记，不做限制） */
  MaxVersion: string
  /** 最高版本对应的 GUI UUID（诊断用） */
  MaxUUID: string
  GUIs: GuiVersionEntry[]
  Error?: string
}
