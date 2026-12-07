// ============================================================================
// hostPortsExport.ts —— 任务「导出端口扫描结果」渲染层流程（2026-10-28 新增）
// ============================================================================
// 需求：Web 任务勾选主机扫描（或纯主机任务）时，把该任务扫描到的全部
// 「IP/域名 + 端口」导出为 txt（每行 host:port），方便导入 nmap/httpx 等外部工具。
//
// 分工：
//   控制器     查 host_scan_result（Port>0）→ 生成纯文本 → base64 回包
//              （指令 ExportHostScanPorts，见 dispatch/HostScanPortsExport.go）；
//   本模块     发请求 / 收应答 / 弹保存对话框 / 落盘 / 报错提示。
//
// ⚠ 文案：本文件是 .ts 工具，取文案必须走 `tt()` 且**在函数内调用**（模块顶层固化会导致
// 切语言后不重译），原因见 src/components/js/utils/i18nText.ts 顶注。

import { tt } from './i18nText.ts'
import tcpBus from './tcpBus.ts'
import { decodeBase64ToBytes } from './scanReportExport.ts'

/** 控制器回包（与 config.HostScanPortsExportResult 逐字对齐） */
export interface HostScanPortsExportResult {
  TaskIde: string
  FileName: string
  Hosts: number
  Ports: number
  /** base64 文本内容（每行 host:port） */
  Data: string
  /** bad-request / query-failed / empty */
  ErrorCode?: string
  Error?: string
}

/** 导出结果（供调用方提示用户） */
export interface HostPortsExportOutcome {
  ok: boolean
  canceled?: boolean
  filePath?: string
  hosts?: number
  ports?: number
  error?: string
}

/** 请求超时（大任务几千条端口，给 60 秒足够） */
export const HOST_PORTS_REQUEST_TIMEOUT_MS = 60_000

/** 错误码 → 当前语言文案（未识别回落到控制器原始错误详情） */
export function hostPortsExportErrorMessage(code?: string, detail?: string): string {
  switch (String(code || '')) {
    case 'empty':
      return tt('TaskList.Page.Alert.ExportPortsErrEmpty')
    case 'query-failed':
      return tt('TaskList.Page.Alert.ExportPortsErrQuery')
    case 'bad-request':
      return tt('TaskList.Page.Alert.ExportPortsErrBadRequest')
    default:
      return detail || tt('TaskList.Page.Alert.ExportPortsErrUnknown')
  }
}

/** 解析回包（只接受同任务，防多窗口串包） */
export function parseHostPortsResponse(raw: any, taskIde: string): HostScanPortsExportResult | null {
  const msg: any = tcpBus.parseData(raw)
  if (!msg) return null
  const data: any = msg.Data || msg.data || null
  if (!data) return null
  const gotTask: string = String(data.TaskIde || msg.TaskIde || '')
  if (gotTask && gotTask !== taskIde) return null
  return data as HostScanPortsExportResult
}

/** 请求控制器生成端口结果（不落盘） */
export async function requestHostPorts(
  taskIde: string,
  timeoutMs = HOST_PORTS_REQUEST_TIMEOUT_MS,
): Promise<{ ok: true; result: HostScanPortsExportResult } | { ok: false; error: string }> {
  const api: any = (window as any).api
  if (!api?.TcpSend) return { ok: false, error: tt('TaskList.Page.Alert.ExportPortsErrNoTcp') }

  const payload = JSON.stringify({ CommandA: 'ExportHostScanPorts', Data: { TaskIde: taskIde } })
  return new Promise((resolve) => {
    let settled = false
    let timer: any = null
    let off: (() => void) | null = null
    const finish = (v: { ok: true; result: HostScanPortsExportResult } | { ok: false; error: string }): void => {
      if (settled) return
      settled = true
      if (timer) clearTimeout(timer)
      try { off?.() } catch { /* 退订失败不影响结果 */ }
      resolve(v)
    }
    // replayHistory=false：历史缓存里可能有上一次的导出回包，回放会直接"成功"并保存旧内容
    off = tcpBus.on('ExportHostScanPorts', (_c1: string, commStr2: string, _c3: string, _c4: string, _src: string, data: any) => {
      if (commStr2 !== 'ExportHostScanPorts') return
      const parsed = parseHostPortsResponse(data, taskIde)
      if (!parsed) return
      if (parsed.ErrorCode) {
        finish({ ok: false, error: hostPortsExportErrorMessage(parsed.ErrorCode, parsed.Error) })
        return
      }
      finish({ ok: true, result: parsed })
    }, false)
    timer = setTimeout(() => finish({ ok: false, error: tt('TaskList.Page.Alert.ExportPortsErrTimeout') }), timeoutMs)
    Promise.resolve(api.TcpSend('MainGui', 'ExportHostScanPorts', '', '', payload)).catch((err: any) => {
      finish({ ok: false, error: String(err?.message || err) })
    })
  })
}

/** 落盘：弹保存对话框 → 写 txt */
export async function saveHostPorts(result: HostScanPortsExportResult): Promise<HostPortsExportOutcome> {
  const api: any = (window as any).api
  if (!api?.selectSaveFile) return { ok: false, error: tt('TaskList.Page.Alert.ExportPortsErrNoPathPicker') }
  const bytes = decodeBase64ToBytes(result.Data)
  const picked: any = await api.selectSaveFile(result.FileName || 'ports.txt')
  if (!picked || picked.canceled || !picked.filePath) return { ok: false, canceled: true }
  const wr: any = await api?.electronAPI?.fs?.writeFile(picked.filePath, bytes)
  if (wr && wr.success === false) {
    return { ok: false, error: wr.error || tt('TaskList.Page.Alert.ExportPortsErrWriteFailed') }
  }
  return { ok: true, filePath: picked.filePath, hosts: result.Hosts, ports: result.Ports }
}

/** 完整流程：请求 → 保存（任务列表右键直接调用） */
export async function exportHostScanPorts(taskIde: string): Promise<HostPortsExportOutcome> {
  if (!taskIde) return { ok: false, error: tt('TaskList.Page.Alert.ExportPortsErrBadRequest') }
  const got = await requestHostPorts(taskIde)
  if (!got.ok) return { ok: false, error: got.error }
  try {
    return await saveHostPorts(got.result)
  } catch (err: any) {
    return { ok: false, error: String(err?.message || err) }
  }
}
