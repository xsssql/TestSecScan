/**
 * stressApi.ts —— 压力测试 GUI → 控制器指令封装（2026-10-30 新增）
 *
 * 全部指令由控制器托管（GUI 不直接发扫描节点）：
 *   StressTaskStart / Pause / Stop / List / Detail / Delete
 *   GetStressReport / ExportStressReport
 * 实时推送：ToGuiVueData/StressTaskPush（控制器 1 秒聚合一次）。
 *
 * 纪律（与 scanReportExport.ts 相同）：
 *   · 所有请求-响应订阅必须 tcpBus.on(..., false)，禁止回放历史缓存（否则会拿到上一任务的回包）；
 *   · 推送按 TaskIde 过滤，避免多窗口/上一轮任务串扰。
 */
import tcpBus from '../tcpBus.ts'
import type {
  StressExportResult,
  StressReportData,
  StressReportReq,
  StressTaskListReq,
  StressTaskListResult,
  StressTaskPush,
  StressRowsPageData,
  StressRowsPageReq,
  StressTaskRowsPush,
  StressTaskStartOK,
  StressTaskStartReq,
} from './stressTypes.ts'

const REQ_TIMEOUT_MS = 20000
const EXPORT_TIMEOUT_MS = 120000

function api(): any {
  return (window as any).api
}

function payload(command: string, data: unknown): string {
  return JSON.stringify({ CommandA: command, Data: data ?? {} })
}

async function send(command: string, data: unknown): Promise<boolean> {
  const a = api()
  if (!a?.TcpSend) return false
  return a.TcpSend('MainGui', command, '', '', payload(command, data))
}

/** 订阅一条指令回包（超时拒绝）。返回 cancel 供竞速输家立即撤订阅 + 清定时器 ——
 *  否则每次 startStress 都留一个 20s 定时器挂着（进程退不出，输家订阅空占 20 秒）。 */
function waitOne<T = any>(command: string, timeoutMs = REQ_TIMEOUT_MS): { p: Promise<T>; cancel: () => void } {
  let settled = false
  let timer: any = null
  let off: () => void = () => undefined
  const p = new Promise<T>((resolve, reject) => {
    off = tcpBus.on(
      command,
      (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
        if (c2 !== command) return
        if (settled) return
        settled = true
        clearTimeout(timer)
        try { off() } catch { /* 退订失败不影响结果 */ }
        resolve(decodePayload<T>(data))
      },
      false,
    )
    timer = setTimeout(() => {
      if (settled) return
      settled = true
      try { off() } catch { /* ignore */ }
      reject(Object.assign(new Error(`wait ${command} timeout`), { code: 'TIMEOUT' }))
    }, timeoutMs)
  })
  return {
    p,
    cancel: () => {
      if (settled) return
      settled = true
      try { off() } catch { /* ignore */ }
      if (timer) clearTimeout(timer)
    },
  }
}

/** 解析 tcpBus 回调的 data（TCP body 的 Buffer/字符串/对象）。
 *  ⚠ 2026-10-31 修复：SendTcpDataJson 的 body 是 **{CommandA, Data} 两层包裹**（与
 *  tcpBus.parseData + 各模块 `msg.Data` 的消费口径一致），此前这里不剥壳 —— StartErr 的
 *  Code/Msg、StartOK 的 TaskIde、List/Detail/Report/Push 的字段全部读到 undefined：
 *  启动失败只剩一句空文案「启动失败：」（真实原因被吞掉），启动"成功"后任务 ID 也是空的
 *  （暂停/停止/推送过滤全断）。剥壳后同类帧缺 Data 的旧形态原样返回兜底。 */
export function decodePayload<T>(data: any): T {
  let v: any = data
  if (typeof v === 'string') {
    try { v = JSON.parse(v) } catch { return v as unknown as T }
  } else if (v instanceof Uint8Array) {
    const text = new TextDecoder('utf-8').decode(v)
    try { v = JSON.parse(text) } catch { return text as unknown as T }
  }
  if (v && typeof v === 'object' && !Array.isArray(v) && typeof v.CommandA === 'string' && 'Data' in v) {
    return v.Data as T
  }
  return v as T
}

export interface StressStartOutcome {
  ok: boolean
  result?: StressTaskStartOK
  code?: string
  error?: string
}

/** 启动压测：同时等待 StartOK 与 StartErr，先到者生效。
 *  勾了「探测带宽」（2026-11-01）时控制器要在落库前逐节点串行探测（每节点约 2×3s + 余量），
 *  等待上限按节点数放宽，避免多节点任务在默认 20s 内被误判超时。 */
export async function startStress(req: StressTaskStartReq): Promise<StressStartOutcome> {
  const a = api()
  if (!a?.TcpSend) return { ok: false, code: 'no_tcp' }
  let timeoutMs = REQ_TIMEOUT_MS
  if (req.Conf?.ProbeBandwidth) {
    const nodes = req.Conf.NodeMode === 'manual'
      ? Math.max(1, (req.Conf.NodeUUIDs || []).length)
      : Math.max(1, req.Conf.MaxNodes || 4)
    timeoutMs = Math.min(300_000, REQ_TIMEOUT_MS + nodes * 9000)
  }
  const okW = waitOne<StressTaskStartOK>('StressTaskStartOK', timeoutMs)
  const errW = waitOne<{ Code: string; Msg: string }>('StressTaskStartErr', timeoutMs)
  // 两个 Promise 都要消费掉，避免竞速结束后产生 unhandled rejection
  okW.p.catch(() => undefined)
  errW.p.catch(() => undefined)
  try {
    await a.TcpSend('MainGui', 'StressTaskStart', '', '', payload('StressTaskStart', req))
  } catch (err: any) {
    okW.cancel()
    errW.cancel()
    return { ok: false, code: 'send_failed', error: String(err?.message || err) }
  }
  const first = await Promise.race([
    okW.p.then((v) => ({ kind: 'ok' as const, v })),
    errW.p.then((v) => ({ kind: 'err' as const, v })),
  ]).catch((err: any) => ({ kind: 'err' as const, v: { Code: err?.code || 'timeout', Msg: String(err?.message || err) } }))
  // 竞速已定：撤掉输家的订阅与 20s 定时器（赢家的在 settle 时已自撤）
  okW.cancel()
  errW.cancel()
  if (first.kind === 'ok') return { ok: true, result: first.v }
  return { ok: false, code: first.v.Code, error: first.v.Msg }
}

export async function pauseStress(taskIde: string, paused: boolean): Promise<void> {
  await send('StressTaskPause', { TaskIde: taskIde, Paused: paused })
}

export async function stopStress(taskIde: string): Promise<void> {
  await send('StressTaskStop', { TaskIde: taskIde })
}

export async function deleteStress(taskIde: string, all = false): Promise<void> {
  await send('StressTaskDelete', { TaskIde: taskIde, All: all })
}

export async function listStressTasks(req: StressTaskListReq): Promise<StressTaskListResult> {
  const { p, cancel } = waitOne<StressTaskListResult>('StressTaskList', REQ_TIMEOUT_MS)
  p.catch(() => undefined)
  const sent = await send('StressTaskList', req)
  if (!sent) {
    cancel()
    return { List: [], Total: 0 }
  }
  try {
    return await p
  } catch {
    return { List: [], Total: 0 }
  }
}

export async function getStressDetail(taskIde: string): Promise<{ Task: any; Nodes: any[] } | null> {
  const { p, cancel } = waitOne<any>('StressTaskDetail', REQ_TIMEOUT_MS)
  p.catch(() => undefined)
  const sent = await send('StressTaskDetail', { TaskIde: taskIde })
  if (!sent) {
    cancel()
    return null
  }
  try {
    return await p
  } catch {
    return null
  }
}

/** 分页拉取某任务的逐请求明细（2026-11-02，百万级全量明细）：运行中按 2s 增量、
 *  结束后补齐；行只存在控制器内存池（控制器重启即失，会话态）。 */
export async function getStressRowsPage(req: StressRowsPageReq): Promise<StressRowsPageData | null> {
  const { p, cancel } = waitOne<StressRowsPageData>('StressRowsPageData', REQ_TIMEOUT_MS)
  p.catch(() => undefined)
  const sent = await send('GetStressRowsPage', req)
  if (!sent) {
    cancel()
    return null
  }
  try {
    return await p
  } catch {
    return null
  }
}

/** 清空控制器侧某任务的行池（爆破列表点「清空」/同页重跑时同步释放内存，2026-11-02） */
export async function dropStressRows(taskIde: string): Promise<void> {
  if (!taskIde) return
  await send('DropStressRows', { TaskIde: taskIde })
}

export async function getStressReport(req: StressReportReq): Promise<StressReportData | null> {
  const { p, cancel } = waitOne<StressReportData>('StressReportData', REQ_TIMEOUT_MS)
  p.catch(() => undefined)
  const sent = await send('GetStressReport', req)
  if (!sent) {
    cancel()
    return null
  }
  try {
    return await p
  } catch {
    return null
  }
}

/** 订阅实时聚合推送（调用方按 TaskIde 再过滤一次）。 */
export function onStressPush(cb: (push: StressTaskPush) => void): () => void {
  return tcpBus.on('StressTaskPush', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'StressTaskPush') return
    const p = decodePayload<StressTaskPush>(data)
    if (p && p.TaskIde) cb(p)
  }, false)
}

/**
 * 订阅逐请求结果批（2026-10-31 用户需求：压测结果回填爆破列表）。
 * 控制器只转发不落库 —— 会话态，调用方按 TaskIde 过滤后灌结果表。
 */
export function onStressRows(cb: (push: StressTaskRowsPush) => void): () => void {
  return tcpBus.on('StressTaskRows', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'StressTaskRows') return
    const p = decodePayload<StressTaskRowsPush>(data)
    if (p && p.TaskIde && Array.isArray(p.Rows)) cb(p)
  }, false)
}

export type StressExportFormat = 'html' | 'md' | 'docx' | 'pdf' | 'csv'

export interface StressExportOutcome {
  ok: boolean
  filePath?: string
  canceled?: boolean
  errorCode?: string
  error?: string
}

function decodeBase64ToBytes(b64: string): Uint8Array {
  const bin = atob(String(b64 || ''))
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

/** 请求控制器渲染报告并落盘（PDF 由 Electron 主进程打印，与扫描报告同链路）。 */
export async function exportStressReport(taskIde: string, format: StressExportFormat, lang: string): Promise<StressExportOutcome> {
  const a = api()
  if (!a?.TcpSend) return { ok: false, errorCode: 'no_tcp' }
  const { p, cancel } = waitOne<StressExportResult>('StressReportExportResult', EXPORT_TIMEOUT_MS)
  p.catch(() => undefined)
  try {
    await a.TcpSend('MainGui', 'ExportStressReport', '', '', payload('ExportStressReport', { TaskIde: taskIde, Format: format, Lang: lang }))
  } catch (err: any) {
    cancel()
    return { ok: false, errorCode: 'send_failed', error: String(err?.message || err) }
  }
  let result: StressExportResult
  try {
    result = await p
  } catch {
    return { ok: false, errorCode: 'timeout' }
  }
  if (!result || result.ErrorCode) {
    return { ok: false, errorCode: result?.ErrorCode || 'render_failed', error: result?.Error }
  }
  let bytes: Uint8Array
  if (result.PrintToPDF) {
    if (typeof a.reportHtmlToPdf !== 'function') return { ok: false, errorCode: 'pdf_unsupported' }
    const html = result.Data ? new TextDecoder('utf-8').decode(decodeBase64ToBytes(result.Data)) : ''
    if (!html) return { ok: false, errorCode: 'pdf_unsupported' }
    const pdf: any = await a.reportHtmlToPdf(html)
    if (!pdf?.ok || !pdf.base64) return { ok: false, errorCode: 'pdf_failed', error: pdf?.error }
    bytes = decodeBase64ToBytes(pdf.base64)
  } else {
    if (!result.Data) return { ok: false, errorCode: 'empty' }
    bytes = decodeBase64ToBytes(result.Data)
  }
  if (!a.selectSaveFile) return { ok: false, errorCode: 'no_path_picker' }
  const picked: any = await a.selectSaveFile(result.FileName || `stress-report${result.Ext || ''}`)
  if (!picked || picked.canceled || !picked.filePath) return { ok: false, canceled: true }
  const wr: any = await a?.electronAPI?.fs?.writeFile(picked.filePath, bytes)
  if (wr && wr.success === false) return { ok: false, errorCode: 'write_failed', error: wr.error }
  return { ok: true, filePath: picked.filePath }
}
