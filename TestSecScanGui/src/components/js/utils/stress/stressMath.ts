/**
 * stressMath.ts —— 压力测试纯逻辑工具（2026-10-30 新增）
 *
 * 只放不依赖 Vue/Electron 的纯函数，便于 node --experimental-strip-types 单测：
 * 数字/时长/字节格式化、报文解析、节点权重拆分预览、阶段与状态文案键。
 */

import type { StressConf, StressNodePlan } from './stressTypes.ts'
import { parseRequestTarget, toLf } from '../bruteForce/bruteTemplate.ts'

// ───────────────────────── 格式化 ─────────────────────────

export function fmtNum(v: number, digits = 2): string {
  if (!Number.isFinite(v)) return '0'
  if (Math.abs(v - Math.round(v)) < 0.005) return String(Math.round(v))
  return v.toFixed(digits)
}

export function fmtPct(v: number, digits = 2): string {
  if (!Number.isFinite(v)) return '0%'
  return `${v.toFixed(digits)}%`
}

export function fmtDur(sec: number): string {
  const s = Math.max(0, Math.floor(Number(sec) || 0))
  if (s < 60) return `${s}s`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m}m${String(s % 60).padStart(2, '0')}s`
  return `${Math.floor(m / 60)}h${String(m % 60).padStart(2, '0')}m`
}

export function fmtBytes(n: number): string {
  const v = Number(n) || 0
  if (v < 1024) return `${v} B`
  const units = ['KB', 'MB', 'GB', 'TB', 'PB']
  let x = v / 1024
  let i = 0
  while (x >= 1024 && i < units.length - 1) {
    x /= 1024
    i++
  }
  return `${x.toFixed(2)} ${units[i]}`
}

/** 速率格式化（2026-11-01 用户需求）：字节/秒 自适应 B/s ~ GB/s（与 fmtBytes 同 1024 进制，1 位小数） */
export function fmtRate(bytesPerSec: number): string {
  const v = Number(bytesPerSec) || 0
  if (v < 1024) return `${v.toFixed(0)} B/s`
  const units = ['KB/s', 'MB/s', 'GB/s', 'TB/s']
  let x = v / 1024
  let i = 0
  while (x >= 1024 && i < units.length - 1) {
    x /= 1024
    i++
  }
  return `${x.toFixed(1)} ${units[i]}`
}

// ───────────────────────── 速率曲线统计（2026-11-01 用户需求） ─────────────────────────

/** RPS/QPS/TPS 的峰值与最低值（取自报告时间序列） */
export interface StressRateStats {
  rpsPeak: number
  rpsMin: number
  qpsPeak: number
  qpsMin: number
  tpsPeak: number
  tpsMin: number
}

/**
 * 从时间序列提取 RPS/QPS/TPS 的峰值与最低值。
 * 口径与控制器 buildStressSeries 一致：RPS=桶内发出请求数÷桶时长、QPS=(成功+失败)÷桶时长、
 * TPS=成功数÷桶时长。最低值**排除 rest/paused 阶段的采样点** —— 间歇模式的休息期本就不发包，
 * 计入 0 会让"最低值"永远是 0 而失去参考意义。序列为空（老记录/未带曲线）返回 null，
 * 调用方回落到摘要字段（Summary.PeakRPS 等）。
 */
export function seriesRateStats(
  series: { Phase?: string; RPS: number; QPS: number; TPS: number }[] | undefined,
): StressRateStats | null {
  if (!series || !series.length) return null
  const out: StressRateStats = {
    rpsPeak: 0, rpsMin: Infinity,
    qpsPeak: 0, qpsMin: Infinity,
    tpsPeak: 0, tpsMin: Infinity,
  }
  let seen = false
  for (const p of series) {
    if (p.Phase === 'rest' || p.Phase === 'paused') continue
    seen = true
    out.rpsPeak = Math.max(out.rpsPeak, Number(p.RPS) || 0)
    out.rpsMin = Math.min(out.rpsMin, Number(p.RPS) || 0)
    out.qpsPeak = Math.max(out.qpsPeak, Number(p.QPS) || 0)
    out.qpsMin = Math.min(out.qpsMin, Number(p.QPS) || 0)
    out.tpsPeak = Math.max(out.tpsPeak, Number(p.TPS) || 0)
    out.tpsMin = Math.min(out.tpsMin, Number(p.TPS) || 0)
  }
  return seen ? out : null
}

// ───────────────────── 坐标轴刻度（2026-11-01 用户需求：曲线图放大/单位/可交互） ─────────────────────

/**
 * 纵轴"好看"刻度（Heckbert 法，候选步长 1/2/2.5/5/10 ×10^k）：
 * 返回 0 到 ≥maxValue 的等距刻度（4~6 个点），顶部向最近刻度进位。
 * 与手算 max/4 相比避免出现 1234.5 这类难读标签；maxValue<=0 时回落 [0,1] 区间。
 */
export function axisTicks(maxValue: number, count = 4): number[] {
  const max = Number(maxValue) > 0 ? Number(maxValue) : 1
  const rawStep = max / Math.max(1, count)
  const mag = Math.pow(10, Math.floor(Math.log10(rawStep)))
  const norm = rawStep / mag
  const m = norm < 1.5 ? 1 : norm < 2.5 ? 2 : norm < 3.5 ? 2.5 : norm < 7 ? 5 : 10
  const step = m * mag
  const top = Math.ceil(max / step - 1e-9) * step
  const out: number[] = []
  for (let v = 0; v <= top + step * 1e-9; v += step) out.push(Number(v.toFixed(10)))
  return out
}

/** 纵轴标签格式化：千位以下整数/两位小数，≥1000 用 k，≥1e6 用 M（压测速率数量级常用）。 */
export function fmtAxisLabel(v: number): string {
  const n = Number(v) || 0
  if (Math.abs(n) >= 1e6) return `${(n / 1e6).toFixed(n % 1e6 === 0 ? 0 : 1)}M`
  if (Math.abs(n) >= 1000) return `${(n / 1000).toFixed(n % 1000 === 0 ? 0 : 1)}k`
  if (Number.isInteger(n)) return String(n)
  return n.toFixed(Math.abs(n) < 1 ? 2 : 1)
}

// ───────────────────────── 报文解析 ─────────────────────────

export interface StressPacketParts {
  targets: string[]
  method: string
  headers: string
  body: string
  /** 解析失败时的原因（空=成功） */
  error?: string
}

/**
 * 把爆破列表的原始 HTTP 报文转成压测请求模板：
 *   - 请求行绝对 URL 优先；否则用 Host + 请求行路径拼完整 URL；
 *   - 去掉 Content-Length（节点会按实际 body 重新计算）；
 *   - Host 头保留（节点会写到 req.Host）。
 */
export function parsePacketForStress(requestText: string, defaultHttps = false): StressPacketParts {
  const text = toLf(requestText || '')
  if (!text.trim()) return { targets: [], method: 'GET', headers: '', body: '', error: 'empty' }

  const sep = text.indexOf('\n\n')
  const headPart = sep >= 0 ? text.slice(0, sep) : text
  const bodyPart = sep >= 0 ? text.slice(sep + 2) : ''
  const lines = headPart.split('\n')
  const target = parseRequestTarget(text, defaultHttps)
  if (!target.host) return { targets: [], method: target.method, headers: '', body: '', error: 'no-host' }

  const scheme = target.isHttps ? 'https' : 'http'
  const hostPort = target.explicitPort ? `${target.host}:${target.port}` : target.host
  let reqTarget = target.target || '/'
  let url = ''
  if (/^[a-zA-Z][\w+.-]*:\/\//.test(reqTarget)) {
    url = reqTarget
  } else {
    if (!reqTarget.startsWith('/')) reqTarget = '/' + reqTarget
    url = `${scheme}://${hostPort}${reqTarget}`
  }

  const headers = lines
    .slice(1)
    .filter((line) => line.trim() !== '')
    .filter((line) => !/^content-length\s*:/i.test(line))
    .join('\n')

  return { targets: [url], method: target.method, headers, body: bodyPart, error: '' }
}

// ───────────────────────── 分配预览 ─────────────────────────

export interface StressAllocNode {
  NodeUUID: string
  NodeName?: string
  StressCapable?: boolean
  StressMaxVU?: number
  StressMaxRPS?: number
  available?: boolean
  weight: number
}

export interface StressAllocPreview {
  NodeUUID: string
  weight: number
  VUs: number
  RPS: number
  Quota: number
}

/** 最大余数法拆分（与控制器 allocateStressInt 同口径）。 */
export function allocate(total: number, weights: number[]): number[] {
  const out = new Array(weights.length).fill(0)
  if (!weights.length || total <= 0) return out
  let sum = weights.reduce((a, b) => a + Math.max(0, b), 0)
  if (sum <= 0) sum = weights.length
  let used = 0
  const rems: Array<{ i: number; r: number }> = []
  weights.forEach((w, i) => {
    const ww = Math.max(0, w)
    const base = Math.floor((total * ww) / sum)
    out[i] = base
    used += base
    rems.push({ i, r: total * ww - base * sum })
  })
  let left = total - used
  rems.sort((a, b) => b.r - a.r)
  let k = 0
  while (left > 0 && rems.length) {
    out[rems[k % rems.length].i]++
    left--
    k++
  }
  return out
}

/**
 * 按权重拆分并遵守每节点上限（caps[i]<=0 = 不限制）；超出部分按剩余容量回补。
 * 与控制器 allocateStressCapped 同口径，保证 UI 预估与实际分配一致。
 */
export function allocateCapped(total: number, weights: number[], caps: number[]): number[] {
  const out = allocate(total, weights)
  if (total <= 0) return out
  let pool = 0
  for (let i = 0; i < out.length; i++) {
    if (caps[i] > 0 && out[i] > caps[i]) {
      pool += out[i] - caps[i]
      out[i] = caps[i]
    }
  }
  while (pool > 0) {
    const idx: number[] = []
    const rooms: number[] = []
    const roomWeights: number[] = []
    for (let i = 0; i < out.length; i++) {
      let room: number
      let w: number
      if (caps[i] > 0) {
        room = caps[i] - out[i]
        w = room
      } else {
        room = total
        w = Math.max(1, weights[i] || 1)
      }
      if (room > 0) {
        idx.push(i)
        rooms.push(room)
        roomWeights.push(w)
      }
    }
    if (!idx.length) break
    const add = allocate(pool, roomWeights)
    let moved = 0
    idx.forEach((i, k) => {
      const v = Math.min(add[k], rooms[k])
      out[i] += v
      moved += v
    })
    if (moved <= 0) break
    pool -= moved
  }
  return out
}

/**
 * 预估节点分配（仅用于 UI 展示；最终以控制器 StartOK.Plans 为准）。
 * auto：权重 = 节点自报 MaxVU；manual：用户权重。两者都按节点 MaxVU/MaxRPS 上限钳制。
 */
export function previewAllocation(conf: StressConf, nodes: StressAllocNode[]): StressAllocPreview[] {
  let pool = nodes.filter((n) => n.available !== false)
  if (conf.NodeMode === 'manual') {
    const set = new Set(conf.NodeUUIDs)
    pool = pool.filter((n) => set.has(n.NodeUUID))
  } else {
    const capable = pool.filter((n) => n.StressCapable)
    if (capable.length) pool = capable
    pool = pool.slice(0, Math.max(1, conf.MaxNodes))
  }
  if (!pool.length) return []
  const weights = pool.map((n) =>
    conf.NodeMode === 'manual' ? Math.max(1, conf.NodeWeights?.[n.NodeUUID] || 1) : Math.max(1, n.StressMaxVU || 200),
  )
  const vuCaps = pool.map((n) => Math.max(1, n.StressMaxVU || 200))
  const rpsCaps = pool.map((n) => Math.max(0, n.StressMaxRPS || 0))
  const vus = allocateCapped(conf.VUs, weights, vuCaps)
  const rps = allocateCapped(conf.TargetRPS, weights, rpsCaps)
  const quota = allocate(conf.TotalRequests, weights)
  return pool.map((n, i) => ({
    NodeUUID: n.NodeUUID,
    weight: weights[i],
    VUs: Math.max(1, vus[i]),
    RPS: rps[i],
    Quota: quota[i],
  }))
}

// ───────────────────────── 文案键 ─────────────────────────

export function statusKey(status: number): string {
  switch (status) {
    case 0: return 'Brute.Stress.Status.Pending'
    case 1: return 'Brute.Stress.Status.Running'
    case 2: return 'Brute.Stress.Status.Paused'
    case 3: return 'Brute.Stress.Status.Done'
    case 4: return 'Brute.Stress.Status.Failed'
    case 5: return 'Brute.Stress.Status.Stopped'
    case 6: return 'Brute.Stress.Status.Partial'
  }
  return 'Brute.Stress.Status.Unknown'
}

export function loadModeKey(mode: string): string {
  switch (mode) {
    case 'rps': return 'Brute.Stress.LoadMode.RPS'
    case 'total': return 'Brute.Stress.LoadMode.Total'
    // 2026-10-30：LoadMode='brute' = 爆破测试记录（BruteRecordSave 落库），报告/列表同列展示
    case 'brute': return 'Brute.Stress.LoadMode.Brute'
  }
  return 'Brute.Stress.LoadMode.VU'
}

export function phaseKey(phase: string): string {
  switch (phase) {
    case 'ramp': return 'Brute.Stress.Phase.Ramp'
    case 'rest': return 'Brute.Stress.Phase.Rest'
    case 'paused': return 'Brute.Stress.Phase.Paused'
    case 'stopping': return 'Brute.Stress.Phase.Stopping'
  }
  return 'Brute.Stress.Phase.Work'
}

export function goalNameKey(name: string): string {
  switch (name) {
    case 'rps': return 'Brute.Stress.Goal.RPS'
    case 'total': return 'Brute.Stress.Goal.Total'
    case 'vus': return 'Brute.Stress.Goal.VUs'
    case 'error_rate': return 'Brute.Stress.Goal.ErrorRate'
  }
  return name
}

export function goalLabelKey(met: number): string {
  if (met === 1) return 'Brute.Stress.Goal.Met'
  if (met === 2) return 'Brute.Stress.Goal.Unmet'
  return 'Brute.Stress.Goal.Running'
}

// ───────────────────────── 其他 ─────────────────────────

/** 校验配置，返回 i18n 错误键（空=通过）。 */
export function validateStressConf(conf: StressConf): string {
  if (!conf.Targets.length) return 'Brute.Stress.Err.EmptyTargets'
  if (conf.DurationSec <= 0) return 'Brute.Stress.Err.BadDuration'
  if (conf.VUs <= 0) return 'Brute.Stress.Err.BadVUs'
  // 2026-10-31 面板重做：施压模式已删，总发包数 >0 = 配额驱动（发完即停），=0 = 时长驱动。
  // TotalRequests 为负数是面板脏状态；正数合法性由控制器 normalize 兜底。
  if (conf.TotalRequests < 0) return 'Brute.Stress.Err.BadTotal'
  if (conf.NodeMode === 'manual' && !conf.NodeUUIDs.length) return 'Brute.Stress.Err.NoNode'
  if (conf.IntervalMode && (conf.WorkSec <= 0 || conf.RestSec <= 0)) return 'Brute.Stress.Err.BadInterval'
  return ''
}

/** 从启动回包计划里汇总实际分配。 */
export function summarizePlans(plans: StressNodePlan[]): { vus: number; rps: number; nodes: number } {
  let vus = 0
  let rps = 0
  for (const p of plans || []) {
    vus += Number(p.VUs) || 0
    rps += Number(p.TargetRPS) || 0
  }
  return { vus, rps, nodes: (plans || []).length }
}
