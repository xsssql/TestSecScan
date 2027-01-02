/**
 * aiTrafficBus.ts —— 「流量监控」tab 的数据总线（2027-01-02 新增，AI-ARTEX 融合第五轮 T 的 GUI 部分）
 *
 * 为什么需要总线：请求流水是 AiAgent 以 Type=traffic 的过程事件**批量**推上来的（最多 20 条 / 400ms 一批），
 * 接收点是 AiAgentPanel 的 handleProgress（它按 commStr2='AiAgentProgress' 订阅），而展示点是「流量监控」tab——
 * tab 可能根本没打开（v-else-if 未渲染），事件却不能丢；多个 GUI 面板 / 会话也在同时推。
 * 故与 aiReasoningBus / aiConfigBus 同一做法：模块级响应式单例，谁渲染谁读。
 *
 * 流水**不落盘**（控制器对 traffic 事件只转发不写 events.jsonl：页面级请求一次导航几十条，会把历史文件刷爆），
 * 所以这里只有实时数据：GUI 重启后列表为空，直到有新的流量。
 *
 * 合行规则：代理侧"待审批 → 已批准 / 已拒绝"是就地回填（同一条流水 Seq 不变、Verdict 变），
 * 这里按 (sessionId, seq) upsert，列表里一个请求始终只有一行。
 */
import { reactive, ref } from 'vue'

/** 单个会话最多保留的流水条数（超出丢最早的） */
export const TRAFFIC_ROWS_MAX = 2000

/** 判定值（与 AiAgent traffic_guard.go 的 traffic* 常量一致） */
export type TrafficVerdict =
  | 'passed' | 'allowed' | 'approved' | 'rejected' | 'blocked' | 'denied' | 'asked' | 'failed' | 'pending'

export interface TrafficRow {
  key: string          // `${sessionId}#${seq}`
  sessionId: string
  taskIde: string
  seq: number
  time: string
  source: 'tool' | 'browser' | string
  tool: string
  method: string
  url: string
  status: string
  bytes: number
  verdict: TrafficVerdict
  rule: string
  comment: string
  /** 首次收到该行的本地时间戳（ms），用于"最近更新"与排序 */
  at: number
}

export interface TrafficSessionInfo {
  sessionId: string
  taskIde: string
  /** 按时间顺序（旧 → 新） */
  rows: TrafficRow[]
  /** 累计收到的请求数（含被环形挤掉的） */
  total: number
  lastAt: number
}

/** 审计开关的 GUI 侧状态（与 hardening.trafficAudit 同步，仅用于空态提示与开关显示） */
export const trafficAuditOn = ref(false)

/** 最近一次收到流水的时间戳（ms）；0 = 本次会议没收到过 */
export const trafficLastAt = ref(0)

/** 会话 → 流水。Vue 3 的 reactive(Map) 对 set/delete 均有响应 */
export const trafficSessions = reactive(new Map<string, TrafficSessionInfo>())

/** 把代理推来的一批条目并入总线。返回本次新增的行数（就地回填不算新增） */
export function pushTraffic(sessionId: string, taskIde: string, entries: any[]): number {
  const sid = String(sessionId || '')
  if (!sid || !Array.isArray(entries) || !entries.length) return 0
  let s = trafficSessions.get(sid)
  if (!s) {
    s = { sessionId: sid, taskIde: String(taskIde || ''), rows: [], total: 0, lastAt: 0 }
    trafficSessions.set(sid, s)
  }
  if (taskIde && !s.taskIde) s.taskIde = String(taskIde)
  const index = new Map<number, number>()
  for (let i = 0; i < s.rows.length; i++) index.set(s.rows[i].seq, i)
  let added = 0
  const now = Date.now()
  for (const e of entries) {
    if (!e || typeof e !== 'object') continue
    const seq = Number(e.seq) || 0
    const row: TrafficRow = {
      key: `${sid}#${seq}`,
      sessionId: sid,
      taskIde: String(taskIde || s.taskIde || ''),
      seq,
      time: String(e.time || ''),
      source: String(e.source || ''),
      tool: String(e.tool || ''),
      method: String(e.method || ''),
      url: String(e.url || ''),
      status: String(e.status || ''),
      bytes: Number(e.bytes) || 0,
      verdict: (String(e.verdict || 'passed') as TrafficVerdict),
      rule: String(e.rule || ''),
      comment: String(e.comment || ''),
      at: now,
    }
    const hit = index.get(seq)
    if (hit !== undefined) {
      row.at = s.rows[hit].at // 回填：保留首次出现时间，只更新判定
      s.rows[hit] = row
      continue
    }
    s.rows.push(row)
    index.set(seq, s.rows.length - 1)
    added++
    s.total++
  }
  if (s.rows.length > TRAFFIC_ROWS_MAX) {
    s.rows.splice(0, s.rows.length - TRAFFIC_ROWS_MAX)
    index.clear()
  }
  s.lastAt = now
  trafficLastAt.value = now
  return added
}

/** 清空：带 sessionId 只清该会话，不带清全部 */
export function clearTraffic(sessionId?: string): void {
  if (sessionId) trafficSessions.delete(sessionId)
  else trafficSessions.clear()
}

/** 会话列表（最近有流水的在前） */
export function trafficSessionList(): TrafficSessionInfo[] {
  return Array.from(trafficSessions.values()).sort((a, b) => b.lastAt - a.lastAt)
}

/** 按判定值聚合（用于统计卡片） */
export function trafficVerdictCounts(rows: TrafficRow[]): Record<string, number> {
  const m: Record<string, number> = {}
  for (const r of rows) m[r.verdict] = (m[r.verdict] || 0) + 1
  return m
}
