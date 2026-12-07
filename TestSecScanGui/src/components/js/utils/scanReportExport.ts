// ============================================================================
// scanReportExport.ts —— 扫描结果「导出报告」渲染层流程（2026-09-24 新增）
// ============================================================================
// 分工（谁在哪一层做什么，改动前先读这段）：
//   控制器（Go, CGO_ENABLED=0）  拉全量漏洞明细 → 渲染 html / md / docx 成品字节；
//                                pdf 则产出**同一份 HTML 源**（见 report/render.go）；
//   Electron 主进程              把 HTML 交给 Chromium `printToPDF()` 生成 PDF
//                                （见 electron/eleMain/reportExport.ts）；
//   本模块（渲染层）             发请求 / 收应答 / 弹保存对话框 / 落盘 / 报错提示。
//
// 报告名称与文件名都由控制器统一生成（`<任务名称>漏洞扫描报告.<ext>`），本模块不拼名字——
// 避免中英文与非法字符处理出现第二份实现。
//
// ⚠ 文案：本文件是 .ts 工具，取文案必须走 `tt()` 且**在函数内调用**（模块顶层固化会导致
// 切语言后不重译），原因见 src/components/js/utils/i18nText.ts 顶注。

import { tt } from './i18nText.ts'
import tcpBus from './tcpBus.ts'

/** 报告格式（与控制器 report.Format 对齐） */
export type ScanReportFormat = 'html' | 'md' | 'docx' | 'pdf'

/** 导出结果回调：TaskIde 用于过滤多窗口/多结果页的串包 */
export interface ScanReportExportResult {
  TaskIde: string
  TaskName: string
  Format: string
  FileName: string
  Ext: string
  Size: number
  VulnCount: number
  VulnOmit: number
  Truncated: boolean
  /** true = Data 是 HTML 源，需主进程 Chromium 打印成 PDF */
  PrintToPDF: boolean
  /** base64 内容 */
  Data: string
  /** 语言无关错误码：bad-request / query-failed / render-failed */
  ErrorCode?: string
  Error?: string
}

/** 导出结果（供调用方提示用户） */
export interface ScanReportExportOutcome {
  ok: boolean
  canceled?: boolean
  filePath?: string
  error?: string
}

/** 请求超时（大报告 + 数据包 + PDF 打印，给足 3 分钟） */
export const SCAN_REPORT_REQUEST_TIMEOUT_MS = 180_000

/** 各格式的候选扩展名（与控制器 report.Result.Ext 对应；仅用于兜底命名与调试） */
const FORMAT_EXT: Record<ScanReportFormat, string> = {
  html: '.html',
  md: '.md',
  docx: '.docx',
  pdf: '.pdf',
}

/** 取格式扩展名（未知回落 .html，与控制器一致） */
export function scanReportExt(format: ScanReportFormat): string {
  return FORMAT_EXT[format] || '.html'
}

/**
 * 把界面语言标识归一成控制器期望的 `cn` / `en`。
 * GUI 的语言标识可能是 `cn` / `en` / `zh-CN` / `en-US` —— 与控制器 report.NormalizeLang 同口径。
 */
export function normalizeReportLang(locale?: string): 'cn' | 'en' {
  return String(locale || '').trim().toLowerCase().startsWith('en') ? 'en' : 'cn'
}

/** base64 → 字节数组（返回值用于 electronAPI.fs.writeFile 落盘） */
export function decodeBase64ToBytes(b64: string): Uint8Array {
  const bin = atob(b64 || '')
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

/**
 * 导出失败提示文案：控制器只回**语言无关的错误码**，文案由本端按当前语言取，
 * 这样英文用户不会看到中文错误、中文用户也不会看到 Go 的英文错误串。
 * 未识别的错误码回落到控制器的原始错误详情（比“导出失败”更有排查价值）。
 */
export function reportExportErrorMessage(code?: string, detail?: string): string {
  switch (String(code || '')) {
    case 'bad-request':
      return tt('ScanResult.Export.ErrBadRequest')
    case 'query-failed':
      return tt('ScanResult.Export.ErrQueryFailed')
    case 'render-failed':
      return tt('ScanResult.Export.ErrRenderFailed')
    case 'pdf-failed':
      return tt('ScanResult.Export.ErrPdfFailed')
    default:
      return detail || tt('ScanResult.Export.ErrUnknown')
  }
}

/**
 * 解析控制器回包（纯函数，便于单测）。
 *
 * 入参 raw 是 tcpBus 广播的第 6 个参数（可能是 Uint8Array / 字符串 / 已解析对象）。
 * 只接受**同任务**的回包：多个扫描结果页可能同时导出不同任务，串包会导致
 * “导出 A 任务却保存了 B 任务的报告”。
 */
export function parseScanReportResponse(raw: any, taskIde: string): ScanReportExportResult | null {
  const msg: any = tcpBus.parseData(raw)
  if (!msg) return null
  const data: any = msg.Data || msg.data || null
  if (!data) return null
  const gotTask: string = String(data.TaskIde || msg.TaskIde || '')
  if (gotTask && gotTask !== taskIde) return null
  return data as ScanReportExportResult
}

/**
 * 请求控制器生成报告并等待回包（只发请求 + 收数据，不落盘）。
 *
 * 返回 { ok: true, result } 或 { ok: false, error }（error 已按当前语言翻译）。
 */
export async function requestScanReport(
  taskIde: string,
  format: ScanReportFormat,
  options?: { lang?: string; maxVulns?: number; timeoutMs?: number },
): Promise<{ ok: true; result: ScanReportExportResult } | { ok: false; error: string }> {
  const api: any = (window as any).api
  if (!api?.TcpSend) return { ok: false, error: tt('ScanResult.Export.ErrNoTcp') }

  const timeoutMs = options?.timeoutMs ?? SCAN_REPORT_REQUEST_TIMEOUT_MS
  const payload = JSON.stringify({
    CommandA: 'ExportScanReport',
    Data: {
      TaskIde: taskIde,
      Format: format,
      Lang: normalizeReportLang(options?.lang),
      MaxVulns: options?.maxVulns ?? 0,
    },
  })

  return new Promise((resolve) => {
    let settled = false
    let timer: any = null
    let off: (() => void) | null = null

    const finish = (v: { ok: true; result: ScanReportExportResult } | { ok: false; error: string }): void => {
      if (settled) return
      settled = true
      if (timer) clearTimeout(timer)
      try { off?.() } catch { /* 退订失败不影响结果 */ }
      resolve(v)
    }

    // replayHistory=false 必须显式传：
    // tcpBus.on 默认会**回放历史缓存**，而历史里可能留着上一次导出的回包 —— 会立刻"成功"，
    // 保存出上一份内容（真机上表现为“导出的报告不是刚点的那个格式/任务”）。
    off = tcpBus.on('ExportScanReport', (_c1: string, commStr2: string, _c3: string, _c4: string, _src: string, data: any) => {
      if (commStr2 !== 'ExportScanReport') return
      const parsed = parseScanReportResponse(data, taskIde)
      if (!parsed) return
      if (parsed.ErrorCode) {
        finish({ ok: false, error: reportExportErrorMessage(parsed.ErrorCode, parsed.Error) })
        return
      }
      finish({ ok: true, result: parsed })
    }, false)

    timer = setTimeout(() => finish({ ok: false, error: tt('ScanResult.Export.ErrTimeout') }), timeoutMs)

    Promise.resolve(api.TcpSend('MainGui', 'ExportScanReport', '', '', payload)).catch((err: any) => {
      finish({ ok: false, error: String(err?.message || err) })
    })
  })
}

/**
 * 把控制器回包落盘：PDF 先经主进程 Chromium 打印，再弹保存对话框写入。
 *
 * 注意写盘入口是 `window.api?.electronAPI.fs.writeFile`（**不是** `window.api?.fs`，
 * 同 ScanLog.vue 的教训 —— 写错路径只会得到 undefined is not a function）。
 */
export async function saveScanReport(result: ScanReportExportResult): Promise<ScanReportExportOutcome> {
  const api: any = (window as any).api
  if (!api?.selectSaveFile) return { ok: false, error: tt('ScanResult.Export.ErrNoPathPicker') }

  let bytes: Uint8Array
  if (result.PrintToPDF) {
    if (typeof api.reportHtmlToPdf !== 'function') {
      return { ok: false, error: tt('ScanResult.Export.ErrPdfUnsupported') }
    }
    const html = result.Data ? new TextDecoder('utf-8').decode(decodeBase64ToBytes(result.Data)) : ''
    if (!html) return { ok: false, error: tt('ScanResult.Export.ErrPdfUnsupported') }
    const pdf: any = await api.reportHtmlToPdf(html)
    if (!pdf?.ok || !pdf.base64) {
      return { ok: false, error: reportExportErrorMessage('pdf-failed', pdf?.error) }
    }
    bytes = decodeBase64ToBytes(pdf.base64)
  } else {
    bytes = decodeBase64ToBytes(result.Data)
  }

  const picked: any = await api.selectSaveFile(result.FileName || `report${result.Ext || ''}`)
  if (!picked || picked.canceled || !picked.filePath) return { ok: false, canceled: true }

  const wr: any = await api?.electronAPI?.fs?.writeFile(picked.filePath, bytes)
  if (wr && wr.success === false) {
    return { ok: false, error: wr.error || tt('ScanResult.Export.ErrWriteFailed') }
  }
  return { ok: true, filePath: picked.filePath }
}

/**
 * 完整导出流程（右键菜单直接调用）：请求控制器 → （PDF 时）主进程打印 → 保存。
 */
export async function exportScanReport(
  taskIde: string,
  format: ScanReportFormat,
  options?: { lang?: string; maxVulns?: number },
): Promise<ScanReportExportOutcome> {
  if (!taskIde) return { ok: false, error: tt('ScanResult.Export.ErrNoTask') }
  const got = await requestScanReport(taskIde, format, options)
  if (!got.ok) return { ok: false, error: got.error }
  try {
    return await saveScanReport(got.result)
  } catch (err: any) {
    return { ok: false, error: String(err?.message || err) }
  }
}
