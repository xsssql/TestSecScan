/**
 * eleMain/components/index.ts —— 三端组件的 GUI 主进程接口（2026-10-03 新增）
 *
 * 组合 release.ts（释放/修复）与 supervisor.ts（守护），并暴露给 main.ts：
 *   - initComponents(root)：启动时调用一次（升级处理之后、窗口创建前后均可）；
 *   - IPC：components:get-status（拉取）/ components:restart（手动重启单个组件）；
 *   - 状态变化经 webContents.send('components:status', ...) 广播到渲染层。
 *
 * 渲染层展示与语言包键（Components.* 命名空间）随设置页状态面板一起落地（下一步）。
 */
import { app, ipcMain } from 'electron'
import path from 'path'
import { getYaml, getYamlRaw, setYaml } from '../configManager'
import { guiLogError, guiLogInfo } from '../guiLog'
import { registerEndPath } from '../pathRegistry'
import { sendToAllWindows } from '../windowSend'
import { BUNDLE_DIR_NAME } from './manifest'
import { ensureComponentsReleased, ReleaseResult } from './release'
import {
  CONTROLLER_IP_KEY,
  CONTROLLER_PORT_KEY,
  RUN_MODE_KEY,
  normalizeControllerIP,
  normalizeControllerPort,
  normalizeRunMode,
  readLocalRuntimeConfig,
  shouldAutoStartNodes,
} from './runMode'
import type { RunMode } from './runMode'
import { isValidEnrollToken } from './enrollToken'
// 部署模式（2026-10-19）：内网部署下主进程不再访问用户中心（升级检查/三端核对），
// 见 deployMode.ts 与 main.ts 的两个 schedule* 调用点
import { normalizeIntranetDeploy, INTRANET_DEPLOY_KEY } from './deployMode'
import { readLocalBootstrapToken, resolveControllerAddr } from './supervisor'
import type { ComponentName, ComponentStatus } from './supervisor'
import { ComponentSupervisor } from './supervisor'
import { alignLocalControllerConfig } from './localController'

let supervisor: ComponentSupervisor | null = null
let releaseSummary: ReleaseResult | null = null
/** 本释放根（stopAll 后的实例不可复用，切换运行模式要按它重建守护） */
let releaseRoot = ''
/** GUI 运行根（dirRoot，initComponents 落）：本地控制器自动适配的发现起点 */
let guiRoot = ''
/** 守护当前是否处在"已拉起/可拉起"状态（stopAll 之后为 false，实例作废） */
let supervisorRunning = false
/** 运行模式切换互斥：并发切换会把三端启停交错（拉起到一半又被停），必须串行 */
let switchingMode = false
/** GUI→控制器指令发送回调（main.ts 注入；未注入=开发态无法广播，走强杀兜底） */
let sendCommandRef: ((commandA: string, data: string) => boolean) | null = null
/** GUI 换证书回调（main.ts 注入：**只换证书、不碰连接**）。
 *  切换运行模式时"先换证书还是先启停三端"的顺序由本模块决定，故连接动作单独注入。 */
let reenrollControllerRef:
  ((opts: { ip: string; port: number; token: string }) => Promise<{ ok: boolean; message: string }>) | null = null
/** 断开并重连 TCP（main.ts 注入）：换证书/换目标地址后必须重连才会真正生效 */
let reconnectRef: (() => void) | null = null
/** 守护诊断日志出口（initComponents 注入 guiLog；重建守护实例时复用同一出口） */
let logSink: (msg: string) => void = (msg) => guiLogInfo('Components', msg)
/** 退出收尾链是否已启动（收尾期间任何再次触发的 before-quit 都被压住，统一由 app.exit 结束） */
let quitSequenceStarted = false
/** 收尾链是否**在飞**（仅单机模式；压住重复退出的判据。跳过拉起/分布式无收尾链，不得压） */
let exitChainActive = false
/** 是否已收到过退出请求（即使当时 supervisor 尚未就绪——释放尚未完成——也置位）。
 *  用途：`initComponents` 的异步续段（释放 await 之后）据此**不再拉起三端**，
 *  杜绝"退出期间刚把三端拉起来"的孤儿进程（2026-10-14）。 */
let appQuitRequested = false
/** 当前生效的运行模式（启动时读一次；渲染层保存设置时经 IPC 同步落盘） */
let runMode: 'single' | 'distributed' = 'single'
/** 当前生效的部署模式（启动时读一次；渲染层保存设置时经 IPC 同步落盘；
 *  true=内网部署 ⇒ 主进程不再发起升级检查与三端核对，见 deployMode.ts） */
let intranetDeploy = false
/** 跳过拉起三端（调试模式 `--debug` / 开发态 vite dev，2026-10-08 引入、2026-10-09 扩开发态）：
 *  只释放文件、**不拉起**三端进程。
 *  与 distributed 的区别：分布式是"三端跑在别的机器上"，跳过是"这次就不用三端"
 *  ——调界面时不需要先把控制器/扫描节点/AiAgent 跑起来（开发态三端二进制根本不存在，
 *  否则启动画面会一片"可执行文件缺失"）。渲染层据此快速收尾启动画面并给出提示。 */
let skipComponents = false

/** 捆绑目录：打包态 = process.resourcesPath/components；开发态可用 TSS_COMPONENTS_DIR 指向一次实包产物调试。 */
export function bundleDir(): string {
  const override = process.env.TSS_COMPONENTS_DIR
  if (override) return override
  try {
    if (process.resourcesPath) return path.join(process.resourcesPath, BUNDLE_DIR_NAME)
  } catch {
    // 未打包态可能无该属性
  }
  return path.join(path.dirname(app.getPath('exe')), BUNDLE_DIR_NAME)
}

/** 组件状态广播到所有窗口 + 落日志文件（2026-10-03 联机调试教训：守护状态原先只在内存， */
/** GUI 一崩排障就无从下手——状态迁移必须持久化到 gui-system 日志） */

/** 失败原因（枚举值见 supervisor.FailureReason）：这些必须以 ERROR 落盘，
 *  用户报障时第一手材料就是这条日志（"可执行文件缺失"就是其中之一）。 */
const FAILURE_REASONS: ReadonlySet<string> = new Set([
  'missing', 'crashed', 'start-timeout', 'port-occupied', 'spawn-error',
])

/** 上一次落盘的状态签名（键 = 组件名）：只在**该组件自身**发生了变化时写日志。
 *  没有它的话，任意一个组件状态迁移都会把另外两个（尤其失败的）重打一遍，日志噪声翻倍。 */
const lastLogged = new Map<string, string>()

function broadcast(statuses: ComponentStatus[]): void {
  for (const s of statuses) {
    const sig = `${s.state}|${s.attempts}|${s.lastError || ''}|${s.detail || ''}`
    if (lastLogged.get(s.name) === sig) continue
    lastLogged.set(s.name, sig)
    // idle 且无异常 = 尚无事件，不必留痕
    if (!s.detail && !s.lastError && s.state === 'idle') continue
    const line = `${s.name}: ${s.state} attempts=${s.attempts}` +
      ` lastError=${s.lastError || '-'} detail=${s.detail || '-'}`
    if (s.lastError && FAILURE_REASONS.has(s.lastError)) guiLogError('Components', line)
    else guiLogInfo('Components', line)
  }
  // ★ 必须走 windowSend 的安全通道（2026-10-14 用户报障）：
  //   这里此前是 `if (!w.isDestroyed()) w.webContents.send(...)`。`isDestroyed()` 只说明
  //   **窗口对象**还在，完全不管渲染帧死活 —— 渲染进程一崩，此后每次状态迁移（子进程退出、
  //   退避重试）都往已销毁的帧上发一次，Electron 内部自己 console.error 出一条
  //   "Error sending from webFrameMain: Render frame was disposed..."（外面 try/catch 拦不住），
  //   于是日志被刷爆、真根因被淹没。安全判定与去重日志都收在 windowSend.ts。
  sendToAllWindows('components:status', statuses)
}

// ─────────────────────────────────────────────────────────────────────────────
// 运行模式切换（2026-11-10）：本机配置 + **立即生效**
//
// 口径（用户要求，取代 2026-10-04「下次启动生效」）：单机/分布式是**GUI 本机**的运行方式，
// 只存本端 config.yaml，且**不再提交给控制器**（控制器存的值对 GUI 行为没有任何影响，
// 反而会在分布式下连不上控制器时把保存卡死）。切换必须立即生效：
//   分布式 → 单机：拉起本机三端 → 等本机控制器引导令牌 → 换成本机 CA 的证书 → 重连；
//   单机 → 分布式：先用口令向目标控制器换证书 → 停掉本机三端 → 重连。
// 顺序差异是刻意的：切分布式**先换证书**，证书拿不到就什么都不改（连接不受影响）；
// 切单机**先落盘**，即使后续步骤失败，下次启动仍按单机拉起，状态自洽。
// ─────────────────────────────────────────────────────────────────────────────

/** 运行模式切换结果（渲染层按 code 出提示；runMode 为**已落盘**的实际模式，用于校正界面） */
export interface RuntimeModeResult {
  ok: boolean
  /** ok / mode / address / token / busy / skip / quitting / not-ready / start-failed / no-token / failed */
  code: string
  message: string
  runMode: RunMode
}

/**
 * 重建守护实例。
 *
 * ★ stopAll() 会把实例置为 stopped 且**不可复位**（见 supervisor.ts），所以
 * "分布式 → 单机"必须换新实例，不能复用退出收尾/上一次切换用过的那一个
 * —— 否则 spawnOne 会被守卫直接跳过，表现为"切回单机了但三端一个都没起来"。
 */
function createSupervisor(): ComponentSupervisor {
  return new ComponentSupervisor(releaseRoot, {
    onStatus: broadcast,
    onLog: (msg: string) => logSink(msg),
  })
}

/** 本机三端是否处在"已拉起"状态 */
function localComponentsLive(): boolean {
  return !!supervisor && supervisorRunning
}

/**
 * 拉起本机三端（单机模式）：与启动期同一套顺序 —— 令牌自取 + 注册表补写 + 守护 start。
 * 幂等：已经在跑就直接返回成功（重连/重复点击不该把好的三端重启一遍）。
 */
async function startLocalComponents(): Promise<{ ok: boolean; message: string }> {
  if (skipComponents) return { ok: false, message: 'skip-components' }
  if (appQuitRequested) return { ok: false, message: 'quitting' }
  if (!releaseRoot) return { ok: false, message: 'release-not-ready' }
  if (localComponentsLive()) return { ok: true, message: '' }
  if (!supervisor) supervisor = createSupervisor()
  supervisorRunning = true
  // 令牌自取是长轮询（最多 60s），不能 await 阻塞切换流程；waitLocalBootstrapToken 另行取用
  void pullLocalBootstrapToken(releaseRoot)
  scheduleRegistryReRegister(releaseRoot)
  try {
    await supervisor.start()
  } catch (e: any) {
    // 没起来就不能记"已在跑"：否则下次切换会以为三端活着、直接返回成功
    supervisorRunning = false
    return { ok: false, message: e?.message || String(e) }
  }
  // 拉起是 await 的：等待期间用户可能已经退出（退出流程发现 supervisor 为空就正常退出了）。
  // 此时必须把刚拉起的三端收掉，否则它们会被孤儿化（退出链不会再清理）。
  if (appQuitRequested) {
    stopLocalComponents()
    return { ok: false, message: 'quitting' }
  }
  return { ok: true, message: '' }
}

/**
 * 停止本机三端（切到分布式）：优雅信号后作废守护实例。
 * 不 await 进程真正退出 —— 目标控制器接管后本端三端退出与否都不影响 GUI 连接；
 * 真需要"确保进程没了"的是退出流程（那里有 forceCleanup 兜底）。
 */
function stopLocalComponents(): void {
  if (!supervisor) {
    supervisorRunning = false
    return
  }
  try {
    supervisor.stopAll()
  } catch (e: any) {
    guiLogError('Components', `停止本机三端异常: ${e?.message || String(e)}`)
  }
  supervisor = null
  supervisorRunning = false
}

/** 等本机控制器写出引导令牌（控制器启动后才落盘）。返回空串 = 超时 */
async function waitLocalBootstrapToken(timeoutMs: number): Promise<string> {
  const controllerDir = path.join(releaseRoot, 'Controller')
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if (appQuitRequested) return ''
    const t = readLocalBootstrapToken(controllerDir)
    if (t) return t
    await new Promise((r) => setTimeout(r, 1000))
  }
  return ''
}

/**
 * 落盘并**立即应用**一份运行模式配置。
 *
 * 与旧的 components:set-run-mode 的区别：那个只写 config.yaml（下次启动才生效，
 * 用户切完单机发现"还是连不上"）；本函数负责整套切换动作，并把结果如实回报渲染层。
 */
async function applyRuntimeMode(rec: {
  mode?: unknown
  ip?: unknown
  port?: unknown
  token?: unknown
}): Promise<RuntimeModeResult> {
  const mode = normalizeRunMode(rec.mode)
  if (mode === null) return { ok: false, code: 'mode', message: '', runMode }
  if (switchingMode) return { ok: false, code: 'busy', message: '', runMode }
  if (skipComponents) return { ok: false, code: 'skip', message: '', runMode }
  if (appQuitRequested) return { ok: false, code: 'quitting', message: '', runMode }

  const ip = normalizeControllerIP(rec.ip)
  const port = normalizeControllerPort(rec.port)
  const token = typeof rec.token === 'string' ? rec.token.trim() : ''

  switchingMode = true
  try {
    if (mode === 'distributed') {
      if (!ip || port === null) return { ok: false, code: 'address', message: '', runMode }
      // 空口令 = 走控制器的「免注册口令注册」窗口（2026-11-10）：只要 IP+端口就能换证书。
      // 非空则必须是合法格式——写错的 `tss1_` 前缀不必真的发一次请求。
      if (token !== '' && !isValidEnrollToken(token)) return { ok: false, code: 'token', message: '', runMode }
      if (!reenrollControllerRef) return { ok: false, code: 'not-ready', message: '', runMode }
      // ① 先换证书：拿不到就中止，**一个字段都不改**（reenroll 内部已回滚旧证书）
      const r = await reenrollControllerRef({ ip, port, token })
      if (!r.ok) return { ok: false, code: 'failed', message: r.message, runMode }
      // ② 落盘（模式 / 地址 / 口令）。config.IPAdd/Port 一并跟上：诊断与旧代码读的是它
      setYaml(RUN_MODE_KEY, 'distributed')
      setYaml(CONTROLLER_IP_KEY, ip)
      setYaml(CONTROLLER_PORT_KEY, port)
      setYaml('config.TcpSec.EnrollToken', token)
      setYaml('config.IPAdd', ip)
      setYaml('config.Port', String(port))
      // ③ 停本机三端：分布式模式下它们由用户自行运行/结束
      stopLocalComponents()
      runMode = 'distributed'
      guiLogInfo('Components', `运行模式切换为 distributed（已落盘）：本机三端已停止，连接 ${ip}:${port}`)
      // ④ 重连：新证书 + 新目标地址，下一次连接才会用上
      reconnectRef?.()
      return { ok: true, code: 'ok', message: '', runMode }
    }

    // 单机：先落盘（后续任何一步失败/崩溃，下次启动都还能按单机拉起，不会卡在"分布式连不上"）
    setYaml(RUN_MODE_KEY, 'single')
    runMode = 'single'
    // 连接目标立刻指回本机：切换期间的自动重连不能还拿着分布式时的远程地址 +
    // 远程 CA 的证书去连（那是必然失败的组合，还会把日志刷成"连不上控制器"）；
    // 控制器起来后再按它**实际**监听地址精确修正（端口被占时会自动改配）。
    setYaml('config.IPAdd', '127.0.0.1')
    setYaml('config.Port', '8812')
    guiLogInfo('Components', '运行模式切换为 single（已落盘）：开始拉起本机三端')
    const started = await startLocalComponents()
    if (!started.ok) return { ok: false, code: 'start-failed', message: started.message, runMode }
    // 本机控制器启动后才会写出引导令牌；没有令牌就没法向它注册
    // （分布式时磁盘上是**别的**控制器 CA 签发的证书，直接连本机控制器必然 TLS 失败）
    const localToken = await waitLocalBootstrapToken(30000)
    if (!localToken) return { ok: false, code: 'no-token', message: '', runMode }
    setYaml('config.TcpSec.EnrollToken', localToken)
    // 连接目标取本机控制器**实际**监听地址（端口被占用时它会自动改配，8812 可能是旧值）
    const addr = resolveControllerAddr(path.join(releaseRoot, 'Controller'))
    const idx = addr.lastIndexOf(':')
    const host = idx > 0 ? addr.slice(0, idx) : addr
    const portNum = (idx > 0 ? Number(addr.slice(idx + 1)) : 0) || 8812
    // 单机模式的连接目标就是本机的控制器，直接覆盖 config.IPAdd/Port：
    // 切到分布式时它们被改成了远程地址，若等控制器补写循环来纠正，中间会先连一次远程
    setYaml('config.IPAdd', host)
    setYaml('config.Port', String(portNum))
    if (reenrollControllerRef) {
      const r = await reenrollControllerRef({ ip: host, port: portNum, token: localToken })
      if (!r.ok) return { ok: false, code: 'failed', message: r.message, runMode }
    }
    reconnectRef?.()
    return { ok: true, code: 'ok', message: '', runMode }
  } catch (e: any) {
    guiLogError('Components', `切换运行模式异常: ${e?.message || String(e)}`)
    return { ok: false, code: 'failed', message: e?.message || String(e), runMode }
  } finally {
    switchingMode = false
    // 退出期间发起的切换：绝不能留下刚拉起的三端 —— 退出链此时可能已经跑过，
    // 不会再回来清理它们（= 孤儿进程），这里兜住。
    if (appQuitRequested && supervisorRunning) stopLocalComponents()
  }
}

/**
 * 启动三端：释放（首装/修复/升级对齐共用通道）→ 守护拉起。
 * 释放失败不阻断 GUI 自身启动（组件会以 failed/missing 状态呈现，可手动重启）。
 *
 * 拉起与否由「设置 > 运行配置 > 运行模式配置」决定（2026-10-04）：
 *   single（单机部署，默认）→ GUI 负责拉起三端；distributed（分布式）→ 只释放不拉起，
 *   GUI 连远程控制器。释放始终执行——三端文件始终按布局契约在位（安装器/zip 已铺，
 *   这里兜底校验与修复），只有"进程"是按模式拉起的。
 * 模式变更**立即生效**（2026-11-10 起）：设置页改动时走 components:apply-run-mode，
 * 由 applyRuntimeMode 负责 落盘 + 启停三端 + 换证书 + 重连（见上方注释）。
 */
/** 
 * 本地控制器自动适配（2026-11-15）：把本机控制器的引导令牌与实际监听端口对齐进自身配置。
 * 供 TcpClient 的证书身份自愈（onCertMismatch）在重注册前调用——控制器重装/换 CA 后
 * 配置里的令牌可能已换新，对齐后再退役旧证书、下一轮重连即用新令牌注册成功。
 * 幂等且只写托管值（EnrollToken/连接键）；模式/回环门禁在 alignLocalControllerConfig
 * 内部判定（2026-11-22 放宽：单机照旧；分布式且目标回环也对齐镜像键；分布式+远程拒绝）。
 */
export function alignLocalControllerNow(): { applied: boolean; reason: string; changed: string[] } {
  try {
    const r = alignLocalControllerConfig({ dirRoot: guiRoot || process.cwd(), runMode, getYaml, setYaml })
    if (r.applied) {
      guiLogInfo('Components', `本地控制器自动适配完成：${r.changed.join('+')} 已更新` +
        (r.controller ? `（来源=${r.controller.source} 目录=${r.controller.controllerDir}）` : ''))
    }
    return r
  } catch (e: any) {
    guiLogError('Components', `本地控制器自动适配异常: ${e?.message || String(e)}`)
    return { applied: false, reason: 'error', changed: [] }
  }
}

/** 启动期分级重试调度（3s/10s/25s/45s）：控制器配置可能在 GUI 启动后才写出 */
function scheduleLocalControllerAlign(): void {
  for (const delay of [3000, 10000, 25000, 45000]) {
    setTimeout(() => {
      if (appQuitRequested) return
      // 模式/回环门禁由 alignLocalControllerConfig 内部判定（2026-11-22 放宽）：单机照旧；
      // 分布式且目标回环（开发态 GUI 连本机控制器）也对齐；分布式+远程在其内部快速拒绝
      // （not-loopback，纯内存判断无 IO），调度开销可忽略。
      alignLocalControllerNow()
    }, delay)
  }
}

export async function initComponents(
  root: string,
  opts?: { /** GUI→控制器指令发送回调（main.ts 注入 tcpClient.send 包装）；优雅退出广播用 */
    sendCommand?: (commandA: string, data: string) => boolean
    /** 跳过拉起三端（调试模式启动参数 / 开发态，见 skipComponents 字段注释） */
    skipComponents?: boolean
    /** 守护诊断日志（main.ts 注入 guiLog；kill/收尾动作必须落 gui-system 日志才可诊断） */
    onLog?: (msg: string) => void
    /** 换证书（设置页「注册到控制器」/ 切换运行模式）：**只换证书，不碰连接** */
    reenrollController?: (opts: { ip: string; port: number; token: string }) => Promise<{ ok: boolean; message: string }>
    /** 断开并重连 TCP：换证书/换目标地址后由本模块在合适时机调用 */
    reconnect?: () => void },
): Promise<void> {
  sendCommandRef = opts?.sendCommand ?? null
  reenrollControllerRef = opts?.reenrollController ?? null
  reconnectRef = opts?.reconnect ?? null
  if (opts?.onLog) logSink = opts.onLog
  skipComponents = !!opts?.skipComponents
  guiRoot = root
  // 运行模式（设置>运行配置>运行模式配置 的本地镜像，渲染层同步落盘；缺失=单机部署）
  runMode = readLocalRuntimeConfig(getYaml).runMode
  // 本地控制器自动适配（2026-11-15；2026-11-22 放宽到"回环目标"）：控制器重装/换 CA/
  // 自动改端口后，把本机控制器的引导令牌与实际监听端口对齐进自身配置——TLS 证书身份
  // 自愈（TcpClient）与重新注册都依赖它。开发态（skipComponents）同样调度：dev GUI 没有
  // supervised 拉起链路，这里是它拿到本地控制器令牌的唯一自动途径。分布式且目标回环
  // （开发态 GUI 连本机控制器）同样受益；分布式+远程在内部拒绝。分级重试：控制器配置
  // 可能在稍后才写出。
  scheduleLocalControllerAlign()
  // 部署模式（本端镜像，渲染层同步落盘；缺失=互联网部署）：主进程据此停掉升级检查与三端核对
  intranetDeploy = normalizeIntranetDeploy(getYaml('config.IntranetDeploy', false))

  // ── 运行模式/控制器地址镜像 IPC（2026-11-02）──────────────────────────────
  // **必须在释放 await 之前注册**：设置页在首装/升级后的释放期间就可能挂载并读取镜像，
  // 晚注册会让读取抛"No handler registered"，界面退回默认单机值（分布式模式下正好是
  // 用户要修的现象）。这三个 handler 不依赖 release/supervisor，提前注册无副作用。
  ipcMain.handle('components:get-runtime-config', () => {
    const local = readLocalRuntimeConfig(getYamlRaw)
    const token = getYamlRaw('config.TcpSec.EnrollToken')
    return {
      runMode,
      controllerIP: local.controllerIP,
      controllerPort: local.controllerPort,
      // 注册口令（2026-11-02）：设置页回显上次注册用的口令，便于重新注册/排查。
      // 只在主进程↔渲染层之间传递，不写日志。
      enrollToken: typeof token === 'string' ? token : '',
    }
  })
  // 运行模式切换（2026-11-10）：**本机配置 + 立即生效**。设置页改单选/点注册都走这里，
  // 由 applyRuntimeMode 完成 落盘 + 三端启停 + 换证书 + 重连，并按 code 回报结果。
  // 取代旧的 components:set-run-mode（只写盘、下次启动才生效 —— 正是"切了单机还是连不上"的根因）。
  ipcMain.handle('components:apply-run-mode', async (_e: unknown, v: unknown) => {
    const rec = (v && typeof v === 'object') ? v as Record<string, unknown> : {}
    return applyRuntimeMode(rec)
  })
  // 控制器连接地址落盘（地址单独改、不乱切模式）：分布式模式下这是启动/重连时唯一
  // 可用的地址来源；单机模式不动连接目标（由本机控制器引导写入的 config.IPAdd/Port 决定）。
  // 地址改动要真正连上新控制器还需要换证书 —— 那一步必须带口令，故这里只落盘并提示重新注册。
  ipcMain.handle('components:set-controller-conn', (_e: unknown, v: unknown) => {
    const rec = (v && typeof v === 'object') ? v as Record<string, unknown> : {}
    const ip = normalizeControllerIP(rec.ip ?? rec.ControllerConnectionIP)
    const port = normalizeControllerPort(rec.port ?? rec.ControllerConnectionPort)
    if (!ip || port === null) return false
    const cur = readLocalRuntimeConfig(getYamlRaw)
    if (cur.controllerIP !== ip || cur.controllerPort !== port) {
      setYaml(CONTROLLER_IP_KEY, ip)
      setYaml(CONTROLLER_PORT_KEY, port)
      guiLogInfo('Components', `控制器连接地址更新为 ${ip}:${port}（重新注册或重启 GUI 后生效）`)
    }
    return true
  })

  // GUI 手动注册（2026-11-02；2026-11-10 改为走统一切换路径）：
  // 「注册到控制器」本身就是"切到分布式 + 换证书 + 重连"，与运行模式切换完全同一套动作，
  // 因此直接复用 applyRuntimeMode，避免两条路径对三端启停口径不一致。
  ipcMain.handle('components:register-controller', async (_e: unknown, v: unknown) => {
    const rec = (v && typeof v === 'object') ? v as Record<string, unknown> : {}
    const r = await applyRuntimeMode({ ...rec, mode: 'distributed' })
    return { ok: r.ok, code: r.code, message: r.message || '' }
  })

  releaseSummary = await ensureComponentsReleased(root, bundleDir())
  guiLogInfo('Components', `释放: outcome=${releaseSummary.outcome}` +
    ` released=[${releaseSummary.released.join(',')}] upToDate=[${releaseSummary.upToDate.join(',')}]` +
    ` root=${releaseSummary.releaseRoot}${releaseSummary.message ? ' msg=' + releaseSummary.message : ''}` +
    `${releaseSummary.bundleVersion ? ' bundleVersion=' + releaseSummary.bundleVersion : ''}`)

  // 释放根先落模块变量：createSupervisor/切换运行模式都按它拼组件路径
  releaseRoot = releaseSummary.releaseRoot
  supervisor = createSupervisor()

  ipcMain.handle('components:get-status', () => ({
    release: releaseSummary,
    components: supervisor ? supervisor.statuses() : [],
    runMode,
    intranetDeploy,
    // 跳过拉起标记（调试模式/开发态）：渲染层据此快速收尾启动画面 + 在设置页提示"三端未启动"
    skipComponents,
  }))
  ipcMain.handle('components:restart', (_e: unknown, name: string) => {
    if (!supervisor) return false
    const valid: ComponentName[] = ['controller', 'scanner', 'aiagent']
    if (!valid.includes(name as ComponentName)) return false
    // 跳过拉起时拒绝手动拉起：用户显式要求"这次不跑三端"（或开发态本就没有三端），一次误点就破功
    if (skipComponents) {
      guiLogInfo('Components', `本次不拉起三端（调试模式/开发态）：忽略手动重启请求（${name}）`)
      return false
    }
    supervisor.restart(name as ComponentName)
    return true
  })
  // 渲染层（设置页）在收到控制器配置同步 / 保存设置时调用：把部署模式落到本端 config.yaml。
  // 主进程的升级检查与三端一致性核对在**下一次启动**按它决定是否注册（本端镜像的既有口径：
  // 与运行模式一样"下次 GUI 启动生效"；控制器侧的出网门控则是保存即热生效）。
  ipcMain.handle('components:set-intranet-deploy', (_e: unknown, v: unknown) => {
    const on = normalizeIntranetDeploy(v)
    setYaml(INTRANET_DEPLOY_KEY, on)
    if (on !== intranetDeploy) {
      intranetDeploy = on
      guiLogInfo('Components', `部署模式更新为 ${on ? '内网部署' : '互联网部署'}（下次 GUI 启动生效：${on ? '不再进行升级检查与三端核对' : '恢复'}）`)
    }
    return true
  })

  // ─────────────────────────────────────────────────────────────────────────
  // GUI 退出 → 停止全部三端（含进程树）。app.quit() 会触发；app.exit() 不会（升级流程用 quit ✓）
  //
  // 退出序列（2026-10-04 引入；2026-10-14 加固为「统一收尾链」）：
  //   单机部署：停调度 → 经 TCP 广播 ExitAllNodes（控制器转发 ctrlExitNode 给所有在线节点
  //   并自退）→ 宽限（已广播 2s / 未广播 0.6s）→ stopAll（优雅：SIGTERM / taskkill）→
  //   forceCleanup（复核存活升级强杀 + 「本释放根路径扫描」兜底，覆盖 pid 失准的自替换
  //   转生/接管残留）→ app.exit。
  //   分布式部署 / 跳过拉起：只 stopAll 清本端（未拉起即 no-op），不广播、不动远程。
  //
  // ★ 三条硬不变式（2026-10-14，每条都对应一类真实故障）：
  //   ① 收尾链在飞时**无条件 preventDefault** 压住后续任何 before-quit，直到 app.exit ——
  //      否则"收尾等待期内再次触发的退出"（如用户再点一次退出/关窗）会把收尾链整段吞掉；
  //      ⚠️ 压住的范围**仅限收尾链在飞**（exitChainActive）：跳过拉起/分布式模式没有收尾链，
  //      不能压（否则第二次退出被压住但无人收尾 ⇒ 卡在"退不下去"）；
  //   ② app.exit 必须有**硬时限兜底**（forceCleanup 挂住也必须能退出，不能卡在"退不下去"）；
  //   ③ forceCleanup 只跑**单机模式**：分布式模式下本根组件是用户手动运行的，不许误杀。
  //   另：窗口关闭路径原先在 closed 回调里立刻断开 TCP（见 main.ts），会让 before-quit
  //   拿到的是一条已断的连接 ⇒ 广播被跳过；断链时机已后移到 will-quit，两条退出路径
  //   （托盘/菜单退出 与 关闭窗口退出）都会完成优雅广播。
  app.on('before-quit', (event: Electron.Event) => {
    appQuitRequested = true
    if (exitChainActive) {
      event.preventDefault() // 收尾链进行中：压住重复退出，统一由收尾链末尾的 app.exit 结束
      return
    }
    if (quitSequenceStarted) return // 已处理过（跳过拉起/分布式等无收尾链的路径）：让退出自然继续
    if (!supervisor) return // 守护尚未就绪（释放还没跑完）：本次什么都没拉起，正常退出
    quitSequenceStarted = true
    supervisor.stopSupervision() // 先停调度：优雅退出的节点不能被 respawn/自愈拉活
    if (skipComponents || runMode !== 'single') {
      supervisor.stopAll()
      return
    }
    const sent = !!sendCommandRef?.('ExitAllNodes', '1')
    guiLogInfo('Components', sent
      ? '已广播节点退出指令，2 秒后收尾退出（stopAll → forceCleanup → app.exit）'
      : 'TCP 未连接或已断开，跳过广播；直接进入收尾（stopAll → forceCleanup → app.exit）')
    event.preventDefault() // 统一收尾：不论广播成败都走完整清理链再退
    exitChainActive = true
    const grace = sent ? 2000 : 600
    setTimeout(() => { void finalizeComponentsExit() }, grace)
    // 硬时限兜底：收尾链任何一环异常/挂住都不能把 GUI 卡在"退不下去"
    setTimeout(() => app.exit(0), grace + 6000)
  })

  if (skipComponents) {
    // 跳过拉起：到此为止——不进令牌自取（要轮询控制器 60s）、不补写注册表、不拉起任何进程。
    guiLogInfo('Components', `本次不拉起三端（调试模式/开发态）：三端仅释放到 ${releaseSummary.releaseRoot}，本端不拉起控制器/扫描节点/AiAgent`)
    return
  }
  if (appQuitRequested) {
    // 释放是 await 的：等待期间用户可能已经退出。此时**绝不能**再拉起三端，
    // 否则进程刚拉起就被孤儿化（退出流程不会再清理它们）。
    guiLogInfo('Components', '退出流程已开始：取消拉起三端（仅释放文件）')
    return
  }

  if (!shouldAutoStartNodes(runMode)) {
    guiLogInfo('Components', `运行模式=distributed（分布式）：三端已释放到 ${releaseSummary.releaseRoot}，本端不拉起，连接远程控制器`)
    return
  }
  // 单机部署：与"切换到单机"共用 startLocalComponents（令牌自取 + 注册表补写 + 守护 start），
  // 两条路径一旦分叉，就会出现"启动能起来、切换起不来"这类只在一半场景复现的问题
  void startLocalComponents().then((r) => {
    if (!r.ok) console.warn('[components] 守护启动异常:', r.message)
  })
}

/**
 * 退出收尾链（2026-10-14）：优雅杀 → 强杀复核/路径扫描 → 退出。
 * 任何一步异常都必须走到 `app.exit(0)`（收尾的最低职责是"退得掉"）。
 */
async function finalizeComponentsExit(): Promise<void> {
  try {
    supervisor?.stopAll()
  } catch (e: any) {
    guiLogError('Components', `退出收尾 stopAll 异常: ${e && e.message}`)
  }
  try {
    const rep = await supervisor?.forceCleanup()
    if (rep) {
      const parts: string[] = []
      if (rep.escalated.length) parts.push(`升级强杀=[${rep.escalated.map((x) => `${x.name}:${x.pid}`).join(',')}]`)
      if (rep.swept.length) parts.push(`路径扫描清除残留=[${rep.swept.map((x) => `pid=${x.pid}`).join(',')}]`)
      if (rep.scanError) parts.push(`scanError=${rep.scanError}`)
      guiLogInfo('Components', `退出收尾完成：${parts.length ? parts.join(' ') : '无需升级（进程均已退出）'}`)
    }
  } catch (e: any) {
    guiLogError('Components', `退出收尾 forceCleanup 异常: ${e && e.message}`)
  }
  app.exit(0)
}

/**
 * 本机令牌自取（B5 方案 A 的 GUI 侧可靠落地，2026-10-04）：
 * 轮询读本 Root 控制器的 `ctl.TcpSec.BootstrapToken`，对齐自身
 * `config.TcpSec.EnrollToken`。
 *
 * 以**本 Root 控制器为准**（而不是"自己已有令牌就不动"）：同机可能有多套部署的
 * 控制器都在跑补写循环，别的控制器可能抢先给本 GUI 写了**它的**令牌——拿着别人的
 * 令牌只会 403。单机部署下"本 Root 的控制器"就是 GUI 该连的那台；它的 BootstrapToken
 * 落盘后，补写循环会把新端口跟到本 GUI（凭令牌认领）。
 * 分布式模式不调用（无本地控制器，令牌走运维配置）。
 */
async function pullLocalBootstrapToken(root: string): Promise<void> {
  const controllerDir = path.join(root, 'Controller')
  const maxAttempts = 30
  const intervalMs = 2000
  for (let i = 0; i < maxAttempts; i++) {
    await new Promise((r) => setTimeout(r, intervalMs))
    try {
      const local = readLocalBootstrapToken(controllerDir)
      if (!local) continue // 本 Root 控制器还没生成令牌（首启早期），下一轮再看
      const own = String(getYaml('config.TcpSec.EnrollToken', '') || '').trim()
      if (own === local) return // 已对齐
      setYaml('config.TcpSec.EnrollToken', local)
      guiLogInfo('Components', `已将本 Root 控制器的引导令牌写入自身 EnrollToken` +
        `（覆盖=${own ? '其它控制器写入的旧令牌' : '空'}，第 ${i + 1} 轮）`)
      return
    } catch (e: any) {
      guiLogError('Components', `本地令牌自取第 ${i + 1} 轮异常: ${e && e.message}`)
    }
  }
  guiLogInfo('Components', '本地令牌自取窗口结束（控制器配置中始终没有 BootstrapToken——若控制器未启动请查组件状态/端口占用）')
}

/**
 * 注册表补写：GUI 自己的条目按 (end, uuid) 幂等写 paths.json。三端启动时各自也会
 * 读-改-写同一文件，存在跨进程竞态可能丢掉 GUI 条目（2026-10-04 实测）——拉起后
 * 再补写两次，保证控制器 provision loop（5 分钟窗口）能读到 GUI 的配置路径。
 */
function scheduleRegistryReRegister(root: string): void {
  const write = (): void => {
    try {
      registerEndPath('gui', root, path.join(root, 'GuiConfig', 'config.yaml'), String(getYaml('config.UUID', '') || ''), root)
    } catch {
      // registerEndPath 内部已兜错；双保险
    }
  }
  write()
  setTimeout(write, 3000)
  setTimeout(write, 10000)
}
