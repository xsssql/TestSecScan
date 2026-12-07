/**
 * realtimeSensitive.ts —— 实时敏感信息泄露的**临时**结果容器（2026-10-09 新增）
 *
 * 需求（用户）：任务开启「实时匹配敏感信息」后，扫描节点在被动流量（HTTP 响应 / WebSocket 帧 /
 * SSE 事件）里按 vuln-000007 规则命中即推送；GUI 只在「系统总览 > 扫描结果」**临时展示**，
 * **不入库** —— GUI 关闭重启后自然清空（因此这里刻意不落盘、不写 localStorage）。
 *
 * 为什么不做成"第二套结果界面"：节点推来的载荷就是 conf.VulnerabilityDetail（字段与常规扫描结果
 * 同构），所以这里只存原始明细，渲染完全复用 ScanResult.vue 既有的树/统计/详情，零新 UI。
 *
 * 数据来源：扫描节点 → 控制器 → 本 GUI，通道 `ProcessedTraffic` / 二级指令 `proxySensitiveLeak`
 * （与被动流量同一条路由，见 TestSecScanClient/scanFun/passiveSensitiveHook.go）。
 */
import { reactive, ref, readonly } from 'vue'
import tcpBus from './tcpBus'

/** 单个任务的临时结果（结构 = VulnerabilityDetail，附加 _Realtime 标记便于界面区分） */
export interface RealtimeSensitiveItem {
  /** 归属任务（按任务展示，与常规结果同键） */
  TaskIde: string
  /** 触发来源：http / websocket / sse */
  Kind: string
  /** 规则描述（如"密码信息"） */
  Describe: string
  /** 完整漏洞明细（与常规扫描结果同构，直接复用渲染） */
  Detail: Record<string, any>
}

/** 任务 → 临时结果列表（reactive：ScanResult 合并进树后能自动重建） */
const store = reactive<Record<string, RealtimeSensitiveItem[]>>({})
/** 版本号：订阅方（如 ScanResult）据此触发一次结果树重建 */
const version = ref(0)
/** 单任务最多保留条数（纯内存，必须有界） */
const MAX_PER_TASK = 500

const listeners = new Set<(items: RealtimeSensitiveItem[]) => void>()
/** 通知节流：节点命中可能成串到达，避免每次命中都触发一次全量重拉 */
let notifyTimer: ReturnType<typeof setTimeout> | null = null
let pendingTask: string | null = null

function notify(items: RealtimeSensitiveItem[]): void {
  for (const cb of listeners) {
    try {
      cb(items)
    } catch {
      // 订阅方异常不影响数据入容器（与仓库既有"回调异常不阻断主流程"一致）
    }
  }
}

function scheduleNotify(taskIde: string): void {
  pendingTask = taskIde
  if (notifyTimer) return
  notifyTimer = setTimeout(() => {
    notifyTimer = null
    const task = pendingTask || ''
    pendingTask = null
    version.value++
    notify(listOf(task))
  }, 400)
}

/** 入容器（按 TaskIde + VulnHash/URL 去重） */
export function pushRealtimeSensitive(item: RealtimeSensitiveItem): void {
  if (!item || !item.TaskIde) return
  const key = String(item.Detail?.VulnHash || '') + '|' + String(item.Detail?.URL || item.Detail?.DomainName || '')
  const arr = store[item.TaskIde] || (store[item.TaskIde] = [])
  const dup = arr.find((x) => String(x.Detail?.VulnHash || '') + '|' + String(x.Detail?.URL || x.Detail?.DomainName || '') === key)
  if (dup) {
    dup.Describe = item.Describe || dup.Describe
    dup.Kind = item.Kind || dup.Kind
    return
  }
  arr.push(item)
  if (arr.length > MAX_PER_TASK) arr.splice(0, arr.length - MAX_PER_TASK) // 有界：丢最旧的
  scheduleNotify(item.TaskIde)
}

/** 取某任务的临时结果（ScanResult 合并进树用） */
export function realtimeSensitiveOf(taskIde: string): any[] {
  const arr = store[taskIde]
  if (!arr || !arr.length) return []
  return arr.map((x) => ({
    ...x.Detail,
    // 界面区分用：树上打「实时」标记（不改动既有字段语义，只多一个可选字段）
    _Realtime: true,
    _RealtimeKind: x.Kind,
    _RealtimeDescribe: x.Describe,
  }))
}

/** 临时结果版本号（订阅方 watch 它即可感知变化） */
export const realtimeSensitiveVersion = readonly(version)

/** 订阅容器变化（返回取消订阅函数） */
export function onRealtimeSensitive(cb: (items: RealtimeSensitiveItem[]) => void): () => void {
  listeners.add(cb)
  return () => listeners.delete(cb)
}

/** 清空（任务删除 / 手动清理用；正常情况下不需要 —— 进程退出即清） */
export function clearRealtimeSensitive(taskIde?: string): void {
  if (taskIde) delete store[taskIde]
  else Object.keys(store).forEach((k) => delete store[k])
  version.value++
}

/** 列表快照（内部用） */
function listOf(taskIde: string): RealtimeSensitiveItem[] {
  return (store[taskIde] || []).slice()
}

/**
 * 解析一帧 proxySensitiveLeak（导出以便单测）。
 * tcpBus 是全局 fan-out：“收到不是我的帧”是常态 ⇒ 必须按 CommandA 做准入、解析失败静默返回。
 */
export function parseSensitiveLeakFrame(data: any): RealtimeSensitiveItem | null {
  try {
    const m: any = (tcpBus as any).parseData ? (tcpBus as any).parseData(data) : JSON.parse(String(data || ''))
    if (!m || m.CommandA !== 'proxySensitiveLeak') return null
    const notice: any = typeof m.Data === 'string' ? JSON.parse(m.Data) : m.Data
    if (!notice || !notice.TaskIde) return null
    return {
      TaskIde: String(notice.TaskIde),
      Kind: String(notice.Kind || 'http'),
      Describe: String(notice.Describe || ''),
      Detail: notice.Detail && typeof notice.Detail === 'object' ? notice.Detail : {},
    }
  } catch {
    return null
  }
}

/** 模块级订阅（只在首次导入时注册一次；进程退出即消失，天然满足"重启清空"） */
let unsubscribeFrame: (() => void) | null = null
export function startRealtimeSensitiveReceiver(): void {
  if (unsubscribeFrame) return
  unsubscribeFrame = tcpBus.on('ProcessedTraffic', (_c1: any, _c2: any, _c3: any, _c4: any, _src: any, data: any) => {
    const item = parseSensitiveLeakFrame(data)
    if (item) pushRealtimeSensitive(item)
  }) || null
}
