/**
 * eleMain/selfpush/scheduler.ts —— 「三端文件一致性核对 + 主动推送」（2026-09-25）
 *
 * ============================================================================
 * 用户需求
 * ============================================================================
 *   三端启动 10 分钟后，GUI 比对各端**自身可执行文件的 sha256** 与 GUI 目录里那份是否一致；
 *   不一致就**主动推送给该端**；推完**再复验一次**；端在**下次启动**时用推送的包替换自身。
 *
 * ============================================================================
 * 为什么整个过程都在**主进程**（而不是渲染层）
 * ============================================================================
 *   - 一个 40MB 的包 = 80 帧 × 683KiB。让渲染层逐帧 invoke 会有 80 次 IPC 往返，
 *     而且"窗口一关就中断"；主进程持有 TCP 连接，天然可后台推进。
 *   - 与升级模块同一边界：渲染层只触发与展示，不做 IO。
 *
 * ============================================================================
 * 目标端怎么来的
 * ============================================================================
 *   控制器目标 = 空 Command3（协议既有语义："填写空则只发给控制器"）。
 *   扫描节点 / AiAgent 目标 = 节点 UUID，取自控制器下发的配置里的
 *   `GuiConfig.ScanNodeArr` / `GuiConfig.AiAgentArr`（GUI 本来就会收到这份配置，
 *   **不需要新增"取节点列表"的协议**；缺失时主动发一次 GetGuiConfig 兜底）。
 *
 * ============================================================================
 * 请求/回执如何配对（刻意不做 RequestId）
 * ============================================================================
 *   回执帧里没有请求 ID（协议结构体是跨越四端的镜像，为一个功能给它们加字段不划算），
 *   所以这里**按 `命令+组件` 配对，并且严格串行**：一次只允许一个未完成请求。
 *   串行本来也是必需的 —— 80 帧一次性灌出去会挤爆控制通道，逐帧等回执同时起到流控作用。
 *   副作用：无法区分"同类型的多个节点谁回的话"，故对每个节点**逐个推送并逐个记录**。
 */

import { BrowserWindow, ipcMain, shell } from 'electron'
import fs from 'fs'
import path from 'path'
import {
  CHUNK_SIZE, CMD_GET_SELF_HASH, CMD_GET_SERVICE_URLS, CMD_PUSH_CHUNK, CMD_PUSH_RESULT,
  CMD_SELF_HASH_RESULT, CMD_SERVICE_URLS_RESULT, DEFAULT_SELF_PUSH_CONFIG, TARGET_COMPONENTS,
  type CheckReport, type ChunkPush, type ChunkResult, type ComponentReport,
  type HashReply, type SelfPushConfig, type ServiceUrlsReply,
} from './types'
import { describeSearchDirs, resolveLocalPackage, detectExecPlatform, type LocalPackage } from './localPackages'
// 主进程→渲染层统一安全通道（2026-10-14）：定时核对在后台跑，渲染帧失效时裸 send
// 会被 Electron 内部刷满 'Error sending from webFrameMain'（外面 try/catch 拦不住）
import { sendToWindow } from '../windowSend'
import { notifySelfPushDone } from './hooks'
// 「安装完成待核对」标记（2026-11-13）：有标记时本轮核对由 postInstall 驱动，这里不抢跑
import { readPostInstall } from '../update/postInstall'
// 多 GUI 版本优先级（2026-11-13）：以集群最高版本 GUI 为最高优先级，低版本只核对不推送
import {
  CMD_GUI_VERSION_LIST_RESULT, CMD_REPORT_GUI_VERSION, type GuiVersionListReply,
} from './guiVersions'
import { compareVersions } from '../update/semver'
// 部署模式（2026-10-19）：内网部署下停用三端一致性核对（它要拉用户中心的清单），
// 见 components/deployMode.ts
import { readIntranetDeploy } from '../components/deployMode'

/** 依赖注入（main.ts 接线；不直接 require electron，便于将来单测） */
export interface SelfPushDeps {
  /** 安装根目录（GUI 的 dirRoot） */
  root: string
  /** 发一帧（主进程的 tcpClient.send）；返回 false 表示连接不可用 */
  send: (c1: string, c2: string, c3: string, c4: string, data: string) => boolean
  /** 配置读写（接 configManager 的 getYaml/setYaml） */
  config: { get: (key: string, def: any) => any; set: (key: string, value: any) => void }
  log: (msg: string, ...args: any[]) => void
  getMainWindow: () => BrowserWindow | null
  /**
   * 本机 GUI 版本（2026-11-13）。用于两处判定：
   *   ① 多 GUI 版本优先级：低于集群最高版本的 GUI 只核对不推送；
   *   ② 防止降级：目标端版本已经比自己高时不推送（否则会把新版本推回旧版本）。
   * 未注入时按"未知版本"处理（不参与上述判定，保持旧行为）。
   */
  selfVersion?: () => string
  /**
   * 拿到控制器下发的服务地址时回调（2026-09-25）。
   * 升级模块用它把反连平台根地址自动落盘到 config.Update.ServerUrl（用户没手改过才写）。
   */
  onServiceUrls?: (url: string) => void
}

let deps: SelfPushDeps | null = null

/** 未完成请求（key = 命令|组件）。**同一 key 只允许一个**，见文件头说明。 */
interface Waiter {
  resolve: (v: any) => void
  reject: (e: Error) => void
  timer: NodeJS.Timeout
  /** 供并发调用方复用的 Promise（2026-11-05：预热与检查同时索取地址时不要直接报错） */
  forward?: Promise<any>
}
const waiters = new Map<string, Waiter>()

/** 控制器下发的节点清单（从任意配置帧里捞到就缓存） */
const nodeLists: { scanner: any[]; aiagent: any[] } = { scanner: [], aiagent: [] }

/** 服务地址缓存（由 GetServiceUrls 得到；升级模块的 resolveServerUrl 会读它） */
let serviceUrls: ServiceUrlsReply | null = null

/** 最近一轮核对报告 */
let lastReport: CheckReport | null = null

/** 是否有核对在进行中（防止定时器与手动触发并发） */
let running = false

// ────────────────────────────── 初始化 ──────────────────────────────

export function initSelfPush(d: SelfPushDeps): void {
  deps = d
}

function need(): SelfPushDeps {
  if (!deps) throw new Error('selfpush 模块尚未初始化（请先调用 initSelfPush）')
  return deps
}

function log(msg: string, ...args: any[]): void {
  if (deps?.log) deps.log(msg, ...args)
  else console.log('[selfpush]', msg, ...args)
}

/** 广播事件到渲染层（窗口不在/渲染帧已失效时静默丢弃，由 windowSend 统一判定与留痕） */
function emit(e: any): void {
  sendToWindow(deps?.getMainWindow(), 'selfpush:event', e)
}

// ────────────────────────────── 配置 ──────────────────────────────

const CONFIG_PREFIX = 'config.SelfPush'

/** 读取配置（缺键回落默认值；数值做下限保护，避免 0 或负数导致"永不检查"） */
export function readSelfPushConfig(): SelfPushConfig {
  const d = need()
  const g = <K extends keyof SelfPushConfig>(key: K, def: SelfPushConfig[K]): SelfPushConfig[K] => {
    try {
      const v = d.config.get(`${CONFIG_PREFIX}.${capitalize(key)}`, def)
      return (v === undefined || v === null ? def : v) as SelfPushConfig[K]
    } catch {
      return def
    }
  }
  const num = (v: any, def: number): number => {
    const n = Number(v)
    return Number.isFinite(n) && n >= 0 ? n : def
  }
  return {
    enable: g('enable', DEFAULT_SELF_PUSH_CONFIG.enable) !== false,
    firstDelayMinutes: num(g('firstDelayMinutes', DEFAULT_SELF_PUSH_CONFIG.firstDelayMinutes),
      DEFAULT_SELF_PUSH_CONFIG.firstDelayMinutes),
    immediateOnStartup: g('immediateOnStartup', DEFAULT_SELF_PUSH_CONFIG.immediateOnStartup) !== false,
    intervalMinutes: num(g('intervalMinutes', DEFAULT_SELF_PUSH_CONFIG.intervalMinutes),
      DEFAULT_SELF_PUSH_CONFIG.intervalMinutes),
    autoPush: g('autoPush', DEFAULT_SELF_PUSH_CONFIG.autoPush) !== false,
    localPackageDir: String(g('localPackageDir', DEFAULT_SELF_PUSH_CONFIG.localPackageDir) || ''),
    timeoutMs: num(g('timeoutMs', DEFAULT_SELF_PUSH_CONFIG.timeoutMs), DEFAULT_SELF_PUSH_CONFIG.timeoutMs) || 15000,
    pushTimeoutMs: num(g('pushTimeoutMs', DEFAULT_SELF_PUSH_CONFIG.pushTimeoutMs),
      DEFAULT_SELF_PUSH_CONFIG.pushTimeoutMs) || 300000,
  }
}

function capitalize(s: string): string {
  return s.charAt(0).toUpperCase() + s.slice(1)
}

// ────────────────────── 帧路由（由 main.ts 的 onData 调用） ──────────────────────

/**
 * 处理自推送回执帧。返回 true 表示已消费（调用方不要再转给渲染层）。
 *
 * 注意：只有回执类命令才返回 true；`GetGuiConfig` 之类的配置帧继续走原路径（渲染层也在用）。
 */
export function handleSelfPushFrame(cmd2: string, rawData: any): boolean {
  if (cmd2 !== CMD_SELF_HASH_RESULT && cmd2 !== CMD_PUSH_RESULT && cmd2 !== CMD_SERVICE_URLS_RESULT &&
      cmd2 !== CMD_GUI_VERSION_LIST_RESULT) {
    return false
  }
  const payload = unwrap(rawData)
  if (cmd2 === CMD_GUI_VERSION_LIST_RESULT) {
    // 多 GUI 版本清单回执（2026-11-13）：让 awaitGuiVersionList 拿到结果
    settle(CMD_REPORT_GUI_VERSION, '', payload)
    return true
  }
  if (cmd2 === CMD_SERVICE_URLS_RESULT) {
    if (payload && typeof payload === 'object') {
      serviceUrls = payload as ServiceUrlsReply
      log('已获取服务地址：', serviceUrls.VulnServiceUrl || '(空)')
      // 通知外部（main.ts 会把地址自动落盘到升级配置；2026-09-25）
      try { deps?.onServiceUrls?.(String(serviceUrls.VulnServiceUrl || '')) } catch { /* 回调失败不影响本帧 */ }
    }
    settle(CMD_GET_SERVICE_URLS, '', payload || {})
    return true
  }
  const component = String(payload?.Component || '')
  const cmd = cmd2 === CMD_SELF_HASH_RESULT ? CMD_GET_SELF_HASH : CMD_PUSH_CHUNK
  settle(cmd, component, payload)
  return true
}

/** 从**任意**帧里尝试捞节点清单并缓存（GUI 每次收到配置都会刷新） */
export function noteNodeListFrame(rawData: any): void {
  const root = unwrap(rawData)
  if (!root || typeof root !== 'object') return
  const scanner = findArray(root, 'ScanNodeArr')
  const aiagent = findArray(root, 'AiAgentArr')
  if (scanner) nodeLists.scanner = scanner
  if (aiagent) nodeLists.aiagent = aiagent
}

/**
 * 解析帧里的业务负载。
 * 形如 `{CommandA, Data}` 时取 Data；否则原样返回（对不同封装的容错）。
 */
function unwrap(raw: any): any {
  if (raw === undefined || raw === null) return null
  let s: any = raw
  if (Buffer.isBuffer(raw) || raw instanceof Uint8Array) s = Buffer.from(raw as any).toString('utf8')
  if (typeof s === 'string') {
    try {
      s = JSON.parse(s)
    } catch {
      return null
    }
  }
  if (s && typeof s === 'object' && 'Data' in s && 'CommandA' in s) return (s as any).Data
  return s
}

/**
 * 在对象里**有界深搜**某个数组字段。
 *
 * 为什么不写死路径（如 `root.GuiConfig.ScanNodeArr`）：配置帧的封装层次在历史上变过
 * （`conf.GuiConfig` / `conf.Data.GuiConfig` 都出现过），写死一层就会在另一种封装下静默取不到，
 * 而表现只是"节点列表为空 → 报告说没有节点"，很难往封装层次上想。
 * 深搜有深度与去环保护，不会失控。
 */
function findArray(root: any, key: string): any[] | null {
  const seen = new Set<any>()
  const walk = (o: any, depth: number): any[] | null => {
    if (!o || typeof o !== 'object' || depth > 4 || seen.has(o)) return null
    seen.add(o)
    if (Array.isArray((o as any)[key])) return (o as any)[key]
    for (const v of Object.values(o)) {
      const r = walk(v, depth + 1)
      if (r) return r
    }
    return null
  }
  return walk(root, 0)
}

// ────────────────────── 请求 / 回执 ──────────────────────

/** 发一帧并等回执（key = 命令|组件，严格串行） */
function request<T>(cmd: string, component: string, target: string, payload: any, timeoutMs: number): Promise<T> {
  const d = need()
  const key = requestKey(cmd, component)
  const pending = waiters.get(key)
  if (pending) {
    // 同一请求已在途：复用它的结果（并发索取服务地址是正常场景，不该让后来者直接失败）
    if (pending.forward) return pending.forward as Promise<T>
    return Promise.reject(new Error(`已有未完成的 ${cmd}（组件 ${component}），请等待前一次结束`))
  }
  // 用"外层 promise + 登记 forward"的方式，让并发调用方共享同一个结果。
  let resolveOuter!: (v: any) => void
  let rejectOuter!: (e: any) => void
  const outer = new Promise<T>((resolve, reject) => {
    resolveOuter = resolve
    rejectOuter = reject
  })
  const timer = setTimeout(() => {
    waiters.delete(key)
    rejectOuter(new Error(`等待回执超时（${timeoutMs}ms）：${cmd}`))
  }, timeoutMs)
  waiters.set(key, {
    resolve: (v) => resolveOuter(v),
    reject: (e) => rejectOuter(e),
    timer,
    forward: outer,
  })

  // c3 = 目标（空 = 控制器自身；节点 UUID），c4 留空 → tcpClient 自动填本 GUI 的 UUID，
  // 控制器回复时正是按 Command4 找到发起方的（见控制器 dispatch/SelfPush.go 的 replyToGui）
  let ok = false
  try {
    ok = d.send('MainGui', cmd, target, '', JSON.stringify({ CommandA: cmd, Data: payload }))
  } catch (e: any) {
    ok = false
    log('发送失败：', e?.message || e)
  }
  if (!ok) {
    clearTimeout(timer)
    waiters.delete(key)
    rejectOuter(new Error('TCP 未连接，无法发送自推送请求'))
  }
  return outer
}

function settle(cmd: string, component: string, payload: any): void {
  const key = requestKey(cmd, component)
  const w = waiters.get(key)
  if (!w) {
    // 迟到的回执（超时后才到）—— 记录但不报错：超时已经让调用方走了降级路径
    log(`收到没有等待者的回执（已忽略）：${key}`)
    return
  }
  clearTimeout(w.timer)
  waiters.delete(key)
  w.resolve(payload)
}

function requestKey(cmd: string, component: string): string {
  return `${cmd}|${component}`
}

// ────────────────────── 目标端解析 ──────────────────────

interface Target {
  component: string
  /** 空串 = 控制器自身 */
  target: string
  name: string
}

/**
 * 解析某组件的推送目标。
 *
 * 控制器只有一个（空 target）；扫描节点 / AiAgent 可能多个 → 逐个推送。
 * 刻意只推**在线**的节点：离线节点的回执必然超时，白等一轮超时（节点重连后会再被核对到）。
 */
export function resolveTargets(component: string): Target[] {
  if (component === 'controller') return [{ component, target: '', name: 'controller' }]
  const list = component === 'aiagent' ? nodeLists.aiagent : nodeLists.scanner
  return list
    .filter((n) => String(n?.NodeStatus || '').toLowerCase() !== 'offline')
    .map((n) => ({
      component,
      target: String(n?.NodeUUID || ''),
      name: String(n?.NodeName || n?.Hostname || n?.NodeUUID || ''),
    }))
    .filter((t) => t.target !== '')
}

/** 主动拉一次配置以补齐节点清单（GUI 平时也会收到，这里只做兜底） */
async function ensureNodeList(cfg: SelfPushConfig): Promise<void> {
  if (nodeLists.scanner.length || nodeLists.aiagent.length) return
  const d = need()
  try {
    d.send('MainGui', 'GetGuiConfig', '', '', JSON.stringify({ CommandA: 'GetGuiConfig', Data: {} }))
  } catch { /* 连接不可用，后面按"无节点"如实上报 */ }
  const deadline = Date.now() + Math.min(cfg.timeoutMs, 5000)
  while (Date.now() < deadline) {
    if (nodeLists.scanner.length || nodeLists.aiagent.length) return
    await sleep(200)
  }
}

function sleep(ms: number): Promise<void> {
  return new Promise((r) => setTimeout(r, ms))
}

// ────────────────────── 核对 + 推送 ──────────────────────

/**
 * 上报本机 GUI 版本并取集群版本清单（2026-11-13）。
 *
 * 失败（老控制器不认这个指令 / TCP 抖动）一律返回 null 并继续核对 ——
 * 版本优先级是"防降级"的增强，不该因为它拿不到就让整个核对停摆。
 */
async function reportGuiVersion(cfg: SelfPushConfig, selfVer: string): Promise<GuiVersionListReply | null> {
  try {
    const r = await request<GuiVersionListReply>(CMD_REPORT_GUI_VERSION, '', '',
      { Version: selfVer }, cfg.timeoutMs)
    if (!r || typeof r !== 'object') return null
    log(`集群 GUI 版本：最高 ${r.MaxVersion || '(未登记)'}${r.MaxUUID ? `（${r.MaxUUID}）` : ''}` +
      `，本机 ${selfVer || '(未知)'}`)
    return r
  } catch (e: any) {
    log('上报/查询 GUI 版本失败（不影响本轮核对）：', e?.message || e)
    return null
  }
}

/**
 * 本机是否低于集群最高版本 —— 非空返回值即"本轮不分发"的原因文案。
 *
 * 任何一侧版本号不可解析时不做限制（保持旧行为），避免因为版本号格式问题
 * 让整个集群永远不再分发。
 */
function lowerVersionReason(selfVer: string, cluster: GuiVersionListReply | null): string {
  const max = String(cluster?.MaxVersion || '')
  if (!selfVer || !max) return ''
  const c = compareVersions(selfVer, max)
  if (c === null || c >= 0) return ''
  const who = cluster?.MaxUUID ? `（${cluster.MaxUUID}）` : ''
  return `本机 GUI 版本 ${selfVer} 低于集群最高 ${max}${who}，本轮只核对不分发`
}

/**
 * 跑一轮核对（手动触发时 manual=true，会忽略 enable/autoPush 开关）。
 */
export async function runSelfPushCheck(opts: { manual?: boolean } = {}): Promise<CheckReport> {
  const d = need()
  const cfg = readSelfPushConfig()
  const manual = !!opts.manual

  if (running) {
    log('已有核对在进行中，本次跳过')
    return lastReport || emptyReport(cfg, manual)
  }
  running = true
  const startedAt = Date.now()
  emit({ type: 'start', manual })
  log(`开始核对三端文件一致性（manual=${manual}）`)

  try {
    await ensureNodeList(cfg)
    const items: ComponentReport[] = []

    // 多 GUI 版本优先级（2026-11-13）：先上报本机版本、拿集群最高版本。
    // 本机不是最高版本 ⇒ 本轮只核对、不推送（否则会把新版本节点降级回旧包）。
    const selfVer = String(d.selfVersion ? d.selfVersion() : '')
    const cluster = await reportGuiVersion(cfg, selfVer)
    const blocked = lowerVersionReason(selfVer, cluster)
    if (blocked) log(`本轮不分发：${blocked}`)

    for (const component of TARGET_COMPONENTS) {
      const targets = resolveTargets(component)
      if (targets.length === 0) {
        items.push(baseReport(component, '', '', {
          status: 'unreachable',
          message: component === 'controller' ? '控制器目标解析失败' : '没有在线的该类型节点（或尚未取到节点清单）',
        }))
        emit({ type: 'component', item: items[items.length - 1] })
        continue
      }

      const local = await resolveLocalPackage(component, d.root, cfg.localPackageDir)
      if (!local) {
        for (const t of targets) {
          items.push(baseReport(component, t.target, t.name, {
            status: 'local-missing',
            message: 'GUI 目录里没有这一端的包，无法核对：' + describeSearchDirs(d.root, cfg.localPackageDir, component),
          }))
          emit({ type: 'component', item: items[items.length - 1] })
        }
        continue
      }

      for (const t of targets) {
        const item = await inspectOne(component, t, local, cfg, manual, selfVer, blocked)
        items.push(item)
        emit({ type: 'component', item })
      }
    }

    lastReport = {
      at: new Date().toISOString(),
      manual,
      items,
      localDir: cfg.localPackageDir || path.join(d.root, 'go_backend'),
      localDirSource: cfg.localPackageDir ? 'config' : 'go_backend/resources/root 自动探测',
    }
    const summary = summarize(items)
    log(`核对完成（${Date.now() - startedAt}ms）：${summary}`)
    emit({ type: 'done', report: lastReport })
    notifySelfPushDone(lastReport)
    return lastReport
  } catch (e: any) {
    log('核对异常：', e?.message || e)
    emit({ type: 'error', message: e?.message || String(e) })
    return lastReport || emptyReport(cfg, manual)
  } finally {
    running = false
  }
}

/** 单个目标端：取哈希 → 比对 →（必要时）推送 → 复验 */
async function inspectOne(
  component: string,
  t: Target,
  local: LocalPackage,
  cfg: SelfPushConfig,
  manual: boolean,
  selfVer: string,
  blocked: string,
): Promise<ComponentReport> {
  let end: HashReply
  try {
    end = await request<HashReply>(CMD_GET_SELF_HASH, component, t.target,
      { Component: component }, cfg.timeoutMs)
  } catch (e: any) {
    return baseReport(component, t.target, t.name, {
      localPath: local.path,
      localSha256: local.sha256,
      localSize: local.size,
      status: 'unreachable',
      message: '取不到该端自身哈希：' + (e?.message || e),
    })
  }

  const common = {
    localPath: local.path,
    localSha256: local.sha256,
    localSize: local.size,
    endExeSha256: String(end?.ExeSHA256 || ''),
    endVersion: String(end?.Version || ''),
    endEnabled: end?.Enabled !== false,
    pendingSha256: String(end?.PendingSHA256 || ''),
    pendingAt: String(end?.PendingAt || ''),
    appliedAt: String(end?.AppliedAt || ''),
  }

  if (end?.Enabled === false) {
    return baseReport(component, t.target, t.name, {
      ...common, status: 'disabled', message: '该端已关闭自推送接收（selfpush.enabled=false）',
    })
  }
  if (end?.Error) {
    // 端上有历史失败（例如上次替换回滚）——必须显示出来，否则用户只看到"推送了却没生效"
    log(`端 ${t.name} 上报错误：${end.Error}`)
  }

  const same = !!common.endExeSha256 &&
    common.endExeSha256.toLowerCase() === local.sha256.toLowerCase()
  if (same) {
    return baseReport(component, t.target, t.name, {
      ...common, status: 'consistent', message: end?.Error ? '一致（端上有历史告警：' + end.Error + '）' : '一致',
    })
  }

  // 多 GUI 版本优先级（2026-11-13）：本机 GUI 不是集群最高版本 ⇒ 只核对、不推送。
  // 这是"以最高版本 GUI 为最高优先级"的落点：低版本 GUI 无权改别人的二进制。
  if (blocked) {
    return baseReport(component, t.target, t.name, {
      ...common, status: 'lower-version', message: blocked,
    })
  }

  // 目标端已经比本机版本新（另一台更高版本的 GUI 刚推过）⇒ 绝不推自己的旧包，
  // 否则多 GUI 场景下会来回拉锯：A 推新版 → B 推回旧版 → A 再推…（每轮几百 MB）
  if (selfVer && common.endVersion) {
    const c = compareVersions(common.endVersion, selfVer)
    if (c !== null && c > 0) {
      return baseReport(component, t.target, t.name, {
        ...common,
        status: 'lower-version',
        message: `目标端版本 ${common.endVersion} 高于本机 ${selfVer}，跳过分发（以避免降级）`,
      })
    }
  }

  // 端上已放着同一份包、只等下次启动 → 这不是失败，也不能算"已生效"
  // ── 跨平台闸门（2026-10-05 真机实测新增）────────────────────────────────
  // 自推送按**组件名**匹配，而本地包是**本机平台**的二进制（Windows GUI 找的是 *.exe），
  // 目标端可能在别的系统上。实测：Windows GUI 把 28MB 的 Windows 版扫描节点推给了 Linux 节点，
  // 推送"成功"（服务端只校验 size+sha256）→ 节点下次启动换包 spawn 失败、隔离回滚（不会变砖），
  // 但 GUI 报了假成功，且下一轮看不到 pending → **每轮重推 28MB**。有平台字段后在这里直接拦掉。
  // 目标端是老版本（没上报 GOOS）时不拦：那是"把旧节点升到新版本"的正常路径。
  const localPlatform = detectExecPlatform(local.path)
  const endPlatform = String(end?.GOOS ?? '').toLowerCase()
  if (localPlatform && endPlatform && localPlatform !== endPlatform) {
    return baseReport(component, t.target, t.name, {
      ...common,
      status: 'os-mismatch',
      message: `本地包是 ${localPlatform} 平台的程序，目标端是 ${endPlatform}` +
        (end?.GOARCH ? `（${endPlatform}/${end.GOARCH}）` : '') + '，已跳过推送：请把目标端平台的包放进本地包目录',
    })
  }

  if (common.pendingSha256 && common.pendingSha256.toLowerCase() === local.sha256.toLowerCase()) {
    return baseReport(component, t.target, t.name, {
      ...common, status: 'pending', message: '待应用包已就位，将在该端下次启动时替换生效',
    })
  }

  if (!cfg.autoPush && !manual) {
    return baseReport(component, t.target, t.name, {
      ...common, status: 'failed', message: '发现不一致，但未开启自动推送（可在升级设置里打开）',
    })
  }

  // 推送
  let pushed = 0
  try {
    pushed = await pushPackage(component, t.target, local, cfg)
  } catch (e: any) {
    return baseReport(component, t.target, t.name, {
      ...common, status: 'failed', message: '推送失败：' + (e?.message || e),
    })
  }

  // 复验（用户明确要求"推送完成之后再确认各端Hash值"）
  try {
    const after = await request<HashReply>(CMD_GET_SELF_HASH, component, t.target,
      { Component: component }, cfg.timeoutMs)
    const ok = String(after?.PendingSHA256 || '').toLowerCase() === local.sha256.toLowerCase()
    return baseReport(component, t.target, t.name, {
      ...common,
      endExeSha256: String(after?.ExeSHA256 || ''),
      pendingSha256: String(after?.PendingSHA256 || ''),
      pendingAt: String(after?.PendingAt || ''),
      pushedBytes: pushed,
      status: ok ? 'pushed' : 'failed',
      message: ok
        ? `已推送 ${formatBytes(pushed)} 并复验一致，等该端下次启动生效`
        : '推送后复验不一致（端上待应用包哈希与本地包不符）',
    })
  } catch (e: any) {
    return baseReport(component, t.target, t.name, {
      ...common, pushedBytes: pushed, status: 'failed', message: '推送后复验失败：' + (e?.message || e),
    })
  }
}

/**
 * 分片推送整包，返回推送字节数。
 *
 * 逐片等回执（天然流控）：80 帧一次性灌出去会挤爆控制通道，也会让"推到哪一片失败"无从定位。
 */
async function pushPackage(
  component: string,
  target: string,
  local: LocalPackage,
  cfg: SelfPushConfig,
): Promise<number> {
  const fh = await fs.promises.open(local.path, 'r')
  const deadline = Date.now() + cfg.pushTimeoutMs
  let offset = 0
  try {
    while (offset < local.size) {
      if (Date.now() > deadline) throw new Error(`推送超时（已推 ${offset}/${local.size} 字节）`)
      const len = Math.min(CHUNK_SIZE, local.size - offset)
      const buf = Buffer.alloc(len)
      const { bytesRead } = await fh.read(buf, 0, len, offset)
      if (bytesRead !== len) throw new Error(`读取本地包失败（期望 ${len} 实际 ${bytesRead} 字节）`)
      const last = offset + len >= local.size
      const payload: ChunkPush = {
        Component: component,
        // 版本：Go 二进制不携带可读版本号，这里刻意留空。
        // "这个包是哪个版本"的权威记录在升级服务的清单里（sha256 → 版本），不在传输层瞎猜。
        Version: '',
        SHA256: local.sha256,
        Size: local.size,
        Offset: offset,
        Base64: buf.toString('base64'),
        Last: last,
      }
      const res = await request<ChunkResult>(CMD_PUSH_CHUNK, component, target, payload, cfg.timeoutMs)
      if (res?.Error) throw new Error(res.Error)
      const expectWritten = offset + len
      if (Number(res?.Written || 0) !== expectWritten) {
        throw new Error(`端上累计写入不符：${res?.Written} != ${expectWritten}`)
      }
      if (last && !res?.Done) throw new Error('最后一片未被接受为待应用包')
      offset = expectWritten
      emit({ type: 'progress', component, target, sent: offset, total: local.size })
      log(`推送 ${component}：${offset}/${local.size} 字节`)
    }
    return offset
  } finally {
    await fh.close()
  }
}

// ────────────────────── 服务地址（第二项需求） ──────────────────────

/**
 * 向控制器索取升级服务地址（WasmServiceUrl）。
 *
 * 由来：GUI 的自动升级要直连 TestSecVulnService，而这个地址只有控制器知道
 * （TestSecController/config/TSCType.go 的 WasmServiceUrl）。此前 GUI 没有任何通道拿它，
 * 只能让用户手填；本函数把该地址下发给 GUI，实现零配置。
 *
 * @returns 拿不到返回 null（调用方回落到用户配置，并如实告知"未配置"）
 */
export async function requestServiceUrls(timeoutMs?: number): Promise<ServiceUrlsReply | null> {
  const cfg = readSelfPushConfig()
  try {
    const reply = await request<ServiceUrlsReply>(CMD_GET_SERVICE_URLS, '', '',
      {}, timeoutMs || cfg.timeoutMs)
    return reply && typeof reply === 'object' ? reply : null
  } catch (e: any) {
    log('索取服务地址失败：', e?.message || e)
    return null
  }
}

/** 供 upgrade 模块的 resolveServerUrl 读取（无缓存时返回空串） */
export function getVulnServiceUrl(): string {
  return String(serviceUrls?.VulnServiceUrl || '').replace(/\/+$/, '')
}

/** 启动后补一次索取（拿不到不影响任何功能，只是升级地址需要手填） */
export function warmUpServiceUrls(): void {
  void requestServiceUrls().catch(() => { /* 已内部处理 */ })
}

// ────────────────────── 定时核对 ──────────────────────

/**
 * 注册定时核对（main.ts 在窗口就绪后调用一次）。
 *
 * 默认「启动后 10 分钟首次核对」（用户明确要求），之后按 intervalMinutes 周期核对（0 = 只一次）。
 * 为什么首次要等 10 分钟：三端可能还在启动/重连；且核对会占用控制通道，
 * 不该和 GUI 自己的启动握手抢带宽。
 *
 * @returns 取消函数（退出前必须调用，否则定时器挂住事件循环）
 */
export function scheduleSelfPushChecks(): () => void {
  const cfg = readSelfPushConfig()
  const timers: NodeJS.Timeout[] = []
  // 内网部署（2026-10-19）：核对要拉用户中心的服务地址与文件清单，内网里必然失败并反复告警
  // —— 比 Enable=false 更早判定，整块不注册（含首次 10 分钟那次）。
  if (readIntranetDeploy(need().config.get)) {
    log('内网部署模式：已停用三端一致性核对（不再连接用户中心）')
    return () => { /* 内网部署：不注册 */ }
  }
  if (!cfg.enable) {
    log('自推送核对已停用（config.SelfPush.Enable=false）')
    return () => { /* 未注册 */ }
  }
  const run = (manual: boolean): void => {
    void runSelfPushCheck({ manual }).catch((e) => log('核对异常：', e?.message || e))
  }
  // 启动后立即核对一次（2026-11-05）：安装版 GUI 安装完要马上校验三端 hash，
  // 不一致立即 selfpush；不再让用户干等 10 分钟定时任务。
  //
  // ★ 2026-11-13：存在「安装完成待核对」标记时**不排这一次** —— 那一轮由
  //   update/postInstall.ts 主动驱动（它要拿到报告去重启节点、再通知控制器）。
  //   两处同时跑的话，runSelfPushCheck 的 running 守卫会让后来者立刻拿到**空报告**
  //   （lastReport 还是 null），postInstall 会以为"已一致"提前收工。
  if (cfg.immediateOnStartup && !readPostInstall(need().root)) {
    timers.push(setTimeout(() => {
      warmUpServiceUrls()
      run(false)
    }, 5000))
  }
  timers.push(setTimeout(() => {
    // 首次顺带索取服务地址：此时 TCP 必定已连上（10 分钟 > 握手时间）
    warmUpServiceUrls()
    run(false)
  }, cfg.firstDelayMinutes * 60 * 1000))
  if (cfg.intervalMinutes > 0) {
    timers.push(setInterval(() => run(false), cfg.intervalMinutes * 60 * 1000))
  }
  log(`已注册自推送核对：首次 ${cfg.firstDelayMinutes} 分钟后，周期 ${cfg.intervalMinutes} 分钟`)
  return () => {
    for (const t of timers) {
      clearTimeout(t)
      clearInterval(t)
    }
  }
}

// ────────────────────── IPC ──────────────────────

const SAVE_KEYS = [
  'enable', 'firstDelayMinutes', 'intervalMinutes', 'autoPush', 'localPackageDir',
  'timeoutMs', 'pushTimeoutMs',
]

export function registerSelfPushIpc(): void {
  ipcMain.handle('selfpush:state', () => {
    const cfg = readSelfPushConfig()
    const d = need()
    return {
      config: cfg,
      report: lastReport,
      serviceUrls,
      vulnServiceUrl: getVulnServiceUrl(),
      root: d.root,
      localDir: cfg.localPackageDir || path.join(d.root, 'go_backend'),
      searchDirs: describeSearchDirs(d.root, cfg.localPackageDir, 'controller'),
      nodeCounts: { scanner: nodeLists.scanner.length, aiagent: nodeLists.aiagent.length },
      running,
    }
  })

  ipcMain.handle('selfpush:config-save', (_e, patch: Record<string, any>) => {
    const d = need()
    const clean: Record<string, any> = {}
    for (const k of SAVE_KEYS) {
      if (patch && Object.prototype.hasOwnProperty.call(patch, k)) clean[k] = patch[k]
    }
    for (const [k, v] of Object.entries(clean)) d.config.set(`${CONFIG_PREFIX}.${capitalize(k)}`, v)
    return readSelfPushConfig()
  })

  ipcMain.handle('selfpush:check', async () => await runSelfPushCheck({ manual: true }))

  /** 索取服务地址（用户在界面上点"从控制器获取"时用） */
  ipcMain.handle('selfpush:service-urls', async () => await requestServiceUrls())

  /** 打开本地包目录（排障/放包用） */
  ipcMain.handle('selfpush:open-local-dir', async () => {
    const d = need()
    const cfg = readSelfPushConfig()
    const dir = cfg.localPackageDir || path.join(d.root, 'go_backend')
    try {
      fs.mkdirSync(dir, { recursive: true })
    } catch { /* 已存在或不可写 */ }
    await shell.openPath(dir)
    return dir
  })
}

// ────────────────────── 小工具 ──────────────────────

function baseReport(
  component: string,
  target: string,
  name: string,
  patch: Partial<ComponentReport>,
): ComponentReport {
  return {
    component, target, targetName: name,
    localPath: '', localSha256: '', localSize: 0,
    endExeSha256: '', endVersion: '', endEnabled: true,
    pendingSha256: '', pendingAt: '', appliedAt: '',
    status: 'failed', message: '', pushedBytes: 0,
    ...patch,
  }
}

function emptyReport(cfg: SelfPushConfig, manual: boolean): CheckReport {
  const d = need()
  return {
    at: new Date().toISOString(),
    manual,
    items: [],
    localDir: cfg.localPackageDir || path.join(d.root, 'go_backend'),
    localDirSource: cfg.localPackageDir ? 'config' : 'auto',
  }
}

function summarize(items: ComponentReport[]): string {
  const by: Record<string, number> = {}
  for (const i of items) by[i.status] = (by[i.status] || 0) + 1
  return Object.entries(by).map(([k, v]) => `${k}=${v}`).join(' ')
}

export function formatBytes(n: number): string {
  const v = Number(n) || 0
  if (v <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let i = 0
  let x = v
  while (x >= 1024 && i < units.length - 1) {
    x /= 1024
    i++
  }
  return (i === 0 ? String(x) : x.toFixed(x >= 100 ? 0 : 1)) + ' ' + units[i]
}

/** 供测试与排障：重置模块级状态 */
export function __resetSelfPushState(): void {
  for (const [, w] of waiters) clearTimeout(w.timer)
  waiters.clear()
  nodeLists.scanner = []
  nodeLists.aiagent = []
  serviceUrls = null
  lastReport = null
  running = false
}
