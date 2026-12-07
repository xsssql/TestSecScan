/**
 * eleMain/components/supervisor.ts —— 三端守护（2026-10-03 新增；2026-10-14 退出收尾加固）
 *
 * 需求（md/打包与分发需求设计.md B3/B4）：GUI 启动时按 控制器 → 扫描节点 → AiAgent
 * 顺序拉起三端；就绪探测；崩溃按退避拉活（上限后进入 failed，保留手动重启）；
 * GUI 退出时按进程树停止；失败按五类分类（枚举稳定，UI 文案走语言包）。
 *
 * 与 3.440 的教训对齐：**子进程 stdio 一律 'ignore'**——绝不接管子进程 stdout/stderr 管道，
 * 杜绝"管道写满阻塞子进程"这类事故；失败诊断改为读三端自己的日志文件尾部。
 *
 * 一致性关键：spawn 时显式传 `TSS_ROOT=<释放根>`，三端（tcpsec.ResolveRoot 第一优先级）
 * 必然解析到 GUI 释放的目录，与 release.ts 的落点强一致。
 *
 * 退出收尾加固（2026-10-14，用户实测"Linux 上退出 GUI 后三端仍在进程列表"）四个薄弱点：
 *   ① `spawnOne` 原先没有 `stopped` 守卫：`start()` 是按序 `await waitReady()` 的循环，
 *      而 `waitReady` 一见到 `stopped` 就立刻返回 ⇒ 「退出」反而**加速**循环推进到下一端
 *      并把它拉起来（退出后残留一套组件）。现改为：收尾开始后不再拉起任何组件。
 *   ② 强杀只有单段：unix 只发 SIGTERM（无宽限复核、无 SIGKILL 升级），Windows 的
 *      taskkill 结果也不复核。现改为 `forceCleanup()` 两段式：宽限后复核存活 → 升级强杀。
 *   ③ pid 会失准：自替换（selfswap）的时序是「改名 → 拉起新进程（setsid 独立会话）→
 *      旧进程退出」，按旧 pid 杀**根本杀不到**新进程；上一轮残留（被 `external` 接管的
 *      控制器）同理。现增加「按释放根路径扫描」兜底：凡可执行文件落于本根三个组件目录内
 *      的进程一律清除（单机模式下本根组件都归本 GUI 管，退出即应全清）。
 *   ④ kill 全静默（catch 后什么都不记）：失败不可诊断。所有 kill 动作与结果现经 `onLog`
 *      落 gui-system 日志。
 *
 * 本文件**不得 import electron**（单测在纯 Node 下跑）。
 */
import { spawn, ChildProcess, execFile } from 'child_process'
import fs from 'fs'
import net from 'net'
import path from 'path'
import YAML from 'yaml'
import { ensureExecutable } from '../execPermissions'

/** 组件名（服务端口径，与 manifest 一致） */
export type ComponentName = 'controller' | 'scanner' | 'aiagent'

/** 拉起顺序：控制器最先（扫描节点/AiAgent 要连它，且它负责引导令牌补写） */
export const COMPONENT_ORDER: ComponentName[] = ['controller', 'scanner', 'aiagent']

/** 可执行文件固定基名（升级链路契约：更新器按名停进程，这里必须同名，A5-4） */
export const COMPONENT_EXE_BASE: Record<ComponentName, string> = {
  controller: 'TestSecController',
  scanner: 'TestSecScanClient',
  aiagent: 'TestSecScanAiAgent',
}

/** 组件状态（枚举值稳定；展示文案由渲染层按语言包映射） */
export type ComponentState =
  | 'idle'      // 未启动
  | 'starting'  // 已 spawn，就绪探测中
  | 'running'   // 就绪（控制器=端口可连；其余=存活过观察窗）
  | 'backoff'   // 已退出，退避等待重启
  | 'external'  // 探测到已有实例在跑，本 GUI 不重复拉起
  | 'failed'    // 退避次数耗尽，等待手动重启
  | 'stopped'   // 随 GUI 退出被停止

export interface ComponentStatus {
  name: ComponentName
  state: ComponentState
  pid?: number
  /** 本轮 GUI 生命周期内的拉起次数 */
  attempts: number
  /** 最近一次失败的分类（failure reason 枚举） */
  lastError?: FailureReason
  /** 诊断摘录（如日志尾部一两行） */
  detail?: string
}

/** 失败分类（需求 B4；枚举稳定，文案走语言包） */
export type FailureReason =
  | 'missing'        // 释放后仍无可执行文件
  | 'crashed'        // 秒退 / 运行中退出
  | 'start-timeout'  // 存活但就绪探测超时
  | 'port-occupied'  // 控制器端口被外部进程占用
  | 'spawn-error'    // spawn 系统调用失败（权限/杀软拦截等）

/** 退避序列（毫秒）；全部失败后进入 failed */
export const BACKOFF_MS = [1000, 2000, 4000, 8000, 16000]

/** 自愈重试间隔（2026-10-04 用户需求"启动失败的情况要实现能自愈"）：退避序列耗尽后
 * **不永久卡死**——每 60s 自动再试一轮（重置退避计数）。间隔足够慢，绝不构成 fork 炸弹；
 * 用户修好外部因素（结束占用端口的进程/修配置/腾出资源）后最多 60s 自动恢复。 */
export const SELF_HEAL_RETRY_MS = 60000

/** 观察窗：spawn 后多少毫秒内退出算"秒退" */
export const ALIVE_WINDOW_MS = 3000
/** 控制器就绪探测总超时。
 *
 *  2026-10-14 由 15s 放宽到 60s：控制器首次启动可能包含一次性库物化（当时是内置 POC 库自举，
 *  逐文件落盘 3600+ 小文件，实测慢机可达十几秒）；15s 会在"进程活着但还没监听到端口"时被
 *  判 start-timeout 杀掉重试。
 *  2026-10-20 起自举已下线（改为发行包随包带 poc/yaml、部署时拷贝，见 CLAUDE.md 3.695）：
 *  首启不再有那一段批量落盘，但首次启动仍要建库/种入配置，保留 60s 作为余量（此值只在
 *  "进程活着但不监听"这条路径上有感：进程真崩会走退出事件立刻退避，日常二次启动数秒内就绪）。
 */
export const CONTROLLER_READY_TIMEOUT_MS = 60000
/** 探测间隔 */
const PROBE_INTERVAL_MS = 300

/** 强杀复核宽限（2026-10-14）：stopAll 发出优雅信号后等这么久，再复核存活并升级强杀 */
export const FORCE_GRACE_MS = 400
/** 进程枚举（Windows PowerShell / POSIX ps）的超时与输出上限 */
const PROC_SCAN_TIMEOUT_MS = 5000
const PROC_SCAN_MAX_BUFFER = 8 * 1024 * 1024

/** TCP 端口连通探测（true=有人监听） */
export function probePort(host: string, port: number, timeoutMs: number): Promise<boolean> {
  return new Promise((resolve) => {
    const s = net.connect({ host, port })
    const done = (ok: boolean) => {
      s.destroy()
      resolve(ok)
    }
    s.setTimeout(timeoutMs, () => done(false))
    s.once('connect', () => done(true))
    s.once('error', () => done(false))
  })
}

/** 控制器实例指纹文件内容（控制器启动时写在 <Root>/Controller/CtlConfig/instance.json，
 * Go 侧 WriteInstanceMarker；TS 侧镜像读取，字段一一对应） */
export interface ControllerInstance {
  root: string
  pid: number
  startedAt: string
}

/**
 * 读本 Root 的控制器实例指纹。null = 无指纹（控制器从未在本 Root 启动过）。
 * 用途：端口被占时区分「本 Root 的残留实例（可接管）」与「别的控制器占端口（明确报
 * port-occupied）」——占端口方不会给本 Root 的节点写引导令牌，盲目接管只会永远连不上
 * （2026-10-04 用户实测：dev 控制器占 8812，GUI 卡死在"无证书且无令牌"）。
 */
export function readControllerInstance(root: string): ControllerInstance | null {
  try {
    const file = path.join(root, 'Controller', 'CtlConfig', 'instance.json')
    const doc = JSON.parse(fs.readFileSync(file, 'utf-8'))
    if (typeof doc?.root === 'string' && typeof doc?.pid === 'number') {
      return { root: doc.root, pid: doc.pid, startedAt: String(doc.startedAt || '') }
    }
    return null
  } catch {
    return null
  }
}

/**
 * 从本 Root 控制器配置读取引导令牌（ctl.TcpSec.BootstrapToken）。
 * 单机部署下 GUI 用它自取令牌写入自身 EnrollToken（不依赖机器级注册表——
 * 注册表只覆盖"本 Root 之下"的端，跨 Root 场景被控制器安全校验拒绝）。
 */
export function readLocalBootstrapToken(controllerDir: string): string {
  try {
    const raw = fs.readFileSync(path.join(controllerDir, 'CtlConfig', 'CtlConfig.yaml'), 'utf-8')
    const doc = YAML.parseDocument(raw)
    const got: unknown = doc.getIn(['ctl', 'TcpSec', 'BootstrapToken'], true)
    const v =
      got == null
        ? ''
        : typeof got === 'object' && 'value' in (got as Record<string, unknown>)
          ? String((got as { value: unknown }).value)
          : String(got)
    return v.trim()
  } catch {
    return ''
  }
}

/** 从控制器的 CtlConfig.yaml 解析监听地址（键 ctl.TcpSec.ListenPort，默认 0.0.0.0:8812） */
export function resolveControllerAddr(controllerDir: string): string {  let addr = '127.0.0.1:8812'
  try {
    const raw = fs.readFileSync(path.join(controllerDir, 'CtlConfig', 'CtlConfig.yaml'), 'utf-8')
    const doc = YAML.parseDocument(raw)
    // keepScalar=true：标量以 Scalar 节点返回（带 .value）；否则直接返回裸值，无法统一取值
    const got: unknown = doc.getIn(['ctl', 'TcpSec', 'ListenPort'], true)
    const v =
      got == null
        ? ''
        : typeof got === 'object' && 'value' in (got as Record<string, unknown>)
          ? String((got as { value: unknown }).value)
          : String(got)
    if (v) addr = v
  } catch {
    // 配置还没生成（首次启动）/读取失败 → 用默认端口
  }
  const idx = addr.lastIndexOf(':')
  const host = idx > 0 ? addr.slice(0, idx) : addr
  const port = idx > 0 ? addr.slice(idx + 1) : '8812'
  const loopback = host === '0.0.0.0' || host === '::' || host === '[::]' || host === '' ? '127.0.0.1' : host
  return `${loopback}:${port}`
}

/** 读组件日志目录里最新文件的尾部（诊断摘录；尽力而为） */
export function readLogTail(componentDir: string, maxLines = 5): string {
  try {
    const logDir = path.join(componentDir, 'log')
    const files = fs
      .readdirSync(logDir)
      .filter((f) => f.toLowerCase().endsWith('.log'))
      .map((f) => ({ f, m: fs.statSync(path.join(logDir, f)).mtimeMs }))
      .sort((a, b) => b.m - a.m)
    if (!files.length) return ''
    const content = fs.readFileSync(path.join(logDir, files[0].f), 'utf-8')
    const lines = content.trimEnd().split(/\r?\n/)
    return lines.slice(-maxLines).join(' | ').slice(0, 500)
  } catch {
    return ''
  }
}

export interface SupervisorOptions {
  /** 状态变化回调（index.ts 负责经 webContents 推给渲染层） */
  onStatus?: (statuses: ComponentStatus[]) => void
  /** 覆盖控制器地址（默认从 <root>/Controller/CtlConfig/CtlConfig.yaml 解析） */
  controllerAddr?: string
  /** 诊断日志回调（index.ts 注入 guiLog；kill/收尾动作必须可见——此前全静默无从排查） */
  onLog?: (msg: string) => void
}

/** 进程条目（路径扫描的结果） */
export interface ProcEntry {
  pid: number
  /** 可执行文件路径（unix /proc 的 readlink 或 ps；Windows CIM 的 ExecutablePath） */
  exe: string
}

/** forceCleanup 报告（供日志/测试；纯数据） */
export interface ForceCleanupReport {
  /** 句柄内组件：宽限后仍存活 → 已升级强杀 */
  escalated: Array<{ name: ComponentName; pid: number }>
  /** 路径扫描命中并强杀（pid 失准的残留：自替换转生 / external 接管 / 崩溃遗留） */
  swept: Array<{ pid: number; exe: string }>
  /** 进程枚举失败原因（尽力而为：枚举不了就跳过扫描并记录，不阻断收尾） */
  scanError?: string
}

export class ComponentSupervisor {
  private root: string
  private opts: SupervisorOptions
  private statusMap = new Map<ComponentName, ComponentStatus>()
  private procs = new Map<ComponentName, ChildProcess>()
  private timers = new Map<ComponentName, NodeJS.Timeout>()
  private stopped = false

  // strip-only 模式不支持参数属性（constructor(private root)），必须显式赋值
  constructor(root: string, opts: SupervisorOptions = {}) {
    this.root = root
    this.opts = opts
    for (const name of COMPONENT_ORDER) {
      this.statusMap.set(name, { name, state: 'idle', attempts: 0 })
    }
  }

  statuses(): ComponentStatus[] {
    return COMPONENT_ORDER.map((n) => ({ ...(this.statusMap.get(n) as ComponentStatus) }))
  }

  /** 诊断日志（失败静默是历史上最难排查的一类问题：kill 动作与结果必须留痕） */
  private log(msg: string): void {
    if (!this.opts.onLog) return
    try {
      this.opts.onLog(msg)
    } catch {
      // 日志异常不影响守护
    }
  }

  private emit(name: ComponentName, patch: Partial<ComponentStatus>): void {
    const cur = this.statusMap.get(name) as ComponentStatus
    this.statusMap.set(name, { ...cur, ...patch })
    if (this.opts.onStatus) {
      try {
        // ★ 回调要的是**数组**：必须走 statuses()（复制一份，调用方拿不到内部 Map）。
        // 2026-10-08 修复：此前误写成 `this.statusMap()` —— 那是对一个 Map 的**函数调用**，
        // 抛 TypeError 后被下面的 catch 静默吞掉，于是 onStatus **一次都没触发过**：
        //   · 渲染层收不到 components:status 广播（启动画面只能靠一次快照、设置页状态不刷新）；
        //   · 组件失败（尤其"可执行文件缺失"）也**没进 gui-system 日志**——用户报障时
        //     界面上闪一下、日志里查无此事。
        // 失败被 catch 吞掉是刻意的（回调异常不该影响守护），代价就是这类错误完全无声，
        // 所以此处保持"传数组"并由 tests/componentSupervisor.test.ts 正面钉住。
        this.opts.onStatus(this.statuses())
      } catch {
        // 回调异常不影响守护
      }
    }
  }

  exePath(name: ComponentName): string {
    const base = COMPONENT_EXE_BASE[name]
    return path.join(this.root, dirOf(name), base + (process.platform === 'win32' ? '.exe' : ''))
  }

  componentDir(name: ComponentName): string {
    return path.join(this.root, dirOf(name))
  }

  /** 顺序拉起全部组件（互不阻塞：每个组件独立状态机） */
  async start(): Promise<void> {
    const addr = this.opts.controllerAddr || resolveControllerAddr(this.componentDir('controller'))
    for (const name of COMPONENT_ORDER) {
      if (this.stopped) return // 收尾已开始：不再拉起（见 spawnOne 守卫的说明）
      if (name === 'controller') {
        const [host, portStr] = addr.split(':')
        const port = Number(portStr) || 8812
        // 端口已有监听 → 验指纹再定性（2026-10-04）：
        //   有本 Root 实例指纹 = 上次 GUI 异常退出后的残留实例 → 接管（external，B3 既有语义）；
        //   无指纹 = 别的进程占了默认端口 → **照常拉起**：单机部署控制器带 TSS_PORT_RESELECT=1，
        //   会自动挑空闲端口、回写配置，补写循环把新地址跟到各节点与 GUI（用户无感，
        //   2026-10-04 用户需求"端口被占用→自动换端口写配置→更新各节点连接端口"）。
        if (await probePort(host, port, 800)) {
          const inst = readControllerInstance(this.root)
          // external 接管判据（2026-11-15 加固）：指纹里的 pid **必须还活着**才算"本 Root 的
          // 残留实例"。指纹文件只在控制器启动时写、退出时不删——若不核 pid，上一轮崩溃
          // 残留的指纹会把"端口被**别的**进程占用"误判成"自己的残留还在跑"，本 GUI 从此
          // 不再拉起控制器、对着别人占的端口死连（同机多套部署时正好是另一套的控制器）。
          if (inst && isPidAlive(inst.pid)) {
            this.emit('controller', { state: 'external', detail: `${addr} (pid=${inst.pid})` })
            continue
          }
          if (inst) {
            console.log(`[supervisor] 本 Root 指纹 pid=${inst.pid} 已退出（残留指纹），照常拉起控制器`)
          }
          console.log(`[supervisor] 默认端口 ${addr} 被其它进程占用，控制器将自动改用空闲端口`)        }
      }
      this.spawnOne(name)
      // 等当前组件就绪再拉下一个（控制器尤其要等，后续两端才有连接目标）
      await this.waitReady(name, addr)
    }
  }

  /** 拉起单个组件并进入就绪探测 */
  private spawnOne(name: ComponentName): void {
    // ★ 收尾守卫（2026-10-14 修复）：退出收尾已开始（stopSupervision/stopAll 置位 stopped）时
    // **绝不再拉起**。历史上这里没有守卫，而 start() 是按序 await waitReady 的循环、waitReady
    // 见到 stopped 就立刻返回 ⇒ 「GUI 退出」反而把循环**加速**推进到下一端并把它拉起来，
    // 直接造成"退出后还剩一套组件"（尤其"启动后很快就退出"的场景）。
    if (this.stopped) {
      this.log(`spawnOne(${name}) 被跳过：退出收尾已开始（stopped=true），不再拉起`)
      return
    }
    const exe = this.exePath(name)
    const dir = this.componentDir(name)
    if (!fs.existsSync(exe)) {
      this.emit(name, { state: 'failed', lastError: 'missing', detail: exe })
      return
    }
    // 最后一道保险（2026-10-09）：Linux/macOS 上缺 +x 时 spawn 直接 EACCES，报出来却是
    // "可执行文件缺失"（用户以为是文件丢了）。释放流程与启动期自愈都补过，这里再幂等补一次：
    // 代价一次 stat，收益是这类事故不再复发。
    ensureExecutable(exe)
    const cur = this.statusMap.get(name) as ComponentStatus
    this.emit(name, { state: 'starting', attempts: cur.attempts + 1, lastError: undefined, detail: undefined })
    let child: ChildProcess
    try {
      child = spawn(exe, [], {
        cwd: dir,
        env: {
          ...process.env,
          TSS_ROOT: this.root,
          // 单机部署专用（2026-10-04 用户需求）：监听端口被占时控制器自动挑空闲端口、
          // 回写配置；补写循环随后把新地址跟到各节点与 GUI，用户无感。
          // 手动运行的控制器（分布式）不带该变量，端口被占保持致命退出。
          TSS_PORT_RESELECT: '1',
        },
        stdio: 'ignore',
        windowsHide: true,
        // unix 下让子进程独立成进程组，stopAll 时 kill(-pid) 可带走它的子进程
        detached: process.platform !== 'win32',
      })
    } catch (e: any) {
      // spawn 失败不进终态：新解包的 exe 首次执行常被杀软瞬时扫描/锁定（spawn UNKNOWN），
      // 与"秒退"同走退避重试；次数耗尽才 failed
      this.emit(name, {
        state: 'backoff',
        lastError: 'spawn-error',
        detail: String(e && e.message),
      })
      this.scheduleBackoff(name)
      return
    }
    this.procs.set(name, child)
    this.emit(name, { pid: child.pid })

    const spawnedAt = Date.now()
    child.once('exit', (code) => {
      this.procs.delete(name)
      if (this.stopped) return
      const alive = Date.now() - spawnedAt >= ALIVE_WINDOW_MS
      const wasRunning = (this.statusMap.get(name) as ComponentStatus).state === 'running'
      this.emit(name, {
        state: 'backoff',
        lastError: 'crashed',
        detail: `exit=${code}${alive ? '' : ' (fast-exit)'}${wasRunning ? ' (after-running)' : ''}`,
      })
      this.scheduleBackoff(name)
    })
  }

  /** 就绪探测：控制器=端口可连；其余=活过观察窗。
   * 控制器**每轮探测重读配置里的监听地址**（2026-10-04）：端口被占自动改配后，
   * 配置里的端口会变——探测必须跟着配置走，否则对着旧端口探到超时、误杀好端端
   * 的控制器。 */
  private async waitReady(name: ComponentName, controllerAddr: string): Promise<void> {
    const isController = name === 'controller'
    const deadline = Date.now() + (isController ? CONTROLLER_READY_TIMEOUT_MS : ALIVE_WINDOW_MS)
    while (Date.now() < deadline) {
      if (this.stopped) return
      const st = this.statusMap.get(name) as ComponentStatus
      if (st.state === 'external' || st.state === 'failed' || st.state === 'backoff') return
      if (isController) {
        // 每轮重读：控制器可能在启动早期自动改配了端口
        const [host, portStr] = resolveControllerAddr(this.componentDir('controller')).split(':')
        if (await probePort(host, Number(portStr) || 8812, 500)) {
          this.emit(name, { state: 'running' })
          return
        }
      } else if (!this.procs.has(name)) {
        return // 已退出，退避状态机接手
      }
      await sleep(PROBE_INTERVAL_MS)
    }
    const st = this.statusMap.get(name) as ComponentStatus
    if (st.state !== 'starting') return
    if (isController) {
      // 探测超时：进程还活着但端口一直不通
      this.emit(name, { state: 'backoff', lastError: 'start-timeout', detail: readLogTail(this.componentDir(name)) })
      this.killOne(name)
      this.scheduleBackoff(name)
    } else {
      this.emit(name, { state: 'running' }) // 存活过观察窗即视为就绪（TCP 客户端无可探测端口）
    }
  }

  /** 退避重启调度。退避耗尽 → failed（面板可见）+ 挂 60s 慢速自愈重试，不永久卡死 */
  private scheduleBackoff(name: ComponentName): void {
    if (this.stopped) return
    const st = this.statusMap.get(name) as ComponentStatus
    if (st.attempts > BACKOFF_MS.length) {
      this.emit(name, { state: 'failed' })
      const t = setTimeout(() => {
        this.timers.delete(name)
        if (this.stopped) return
        const cur = this.statusMap.get(name) as ComponentStatus
        if (cur.state !== 'failed') return // 期间被手动重启过，让位给手动操作
        this.statusMap.set(name, { ...cur, attempts: 0, state: 'idle' })
        this.spawnOne(name)
        void this.waitReady(name, this.opts.controllerAddr || resolveControllerAddr(this.componentDir('controller')))
      }, SELF_HEAL_RETRY_MS)
      this.timers.set(name, t)
      return
    }
    const delay = BACKOFF_MS[Math.min(st.attempts, BACKOFF_MS.length) - 1] || BACKOFF_MS[BACKOFF_MS.length - 1]
    const t = setTimeout(() => {
      this.timers.delete(name)
      if (this.stopped) return
      this.spawnOne(name)
      void this.waitReady(name, this.opts.controllerAddr || resolveControllerAddr(this.componentDir('controller')))
    }, delay)
    this.timers.set(name, t)
  }

  /** 手动重启（UI 的重启按钮；重置退避计数） */
  restart(name: ComponentName): void {
    const t = this.timers.get(name)
    if (t) clearTimeout(t)
    this.timers.delete(name)
    this.killOne(name)
    const cur = this.statusMap.get(name) as ComponentStatus
    this.statusMap.set(name, { ...cur, attempts: 0, state: 'idle' })
    this.spawnOne(name)
    void this.waitReady(name, this.opts.controllerAddr || resolveControllerAddr(this.componentDir('controller')))
  }

  /** 杀单个组件（Windows 用 taskkill 带进程树；unix 杀进程组）。
   *  force=false：优雅信号（unix SIGTERM）；force=true：强杀（unix SIGKILL；Windows 的
   *  taskkill 本就是 /F 强杀，两段同形）。
   *  **只按 `procs` 里的活动句柄杀**（退出即从 procs 移除）——绝不用 statusMap 里可能已
   *  过期/被系统回收改配的 pid，否则会误杀无关进程。
   *  返回是否发出了杀进程的动作（失败/无句柄记日志返回 false，不再静默）。 */
  private killOne(name: ComponentName, force = false): boolean {
    const child = this.procs.get(name)
    const pid = child?.pid
    if (!pid) {
      this.log(`kill(${name}) 跳过：当前无进程句柄（未拉起或已退出）`)
      return false
    }
    if (process.platform === 'win32') {
      try {
        execFile('taskkill', ['/PID', String(pid), '/T', '/F'], () => {})
        this.log(`kill(${name}) pid=${pid} → taskkill /T /F 已发出${force ? '（强杀复核段）' : ''}`)
        return true
      } catch (e: any) {
        this.log(`kill(${name}) pid=${pid} taskkill 失败: ${e && e.message}`)
        return false
      }
    }
    const sig = force ? 'SIGKILL' : 'SIGTERM'
    try {
      process.kill(-pid, sig) // 进程组（spawn 时 detached ⇒ 子进程自成组长）
      this.log(`kill(${name}) pid=${pid} → kill(-${pid}, ${sig}) 已发出（进程组）`)
      return true
    } catch (e1: any) {
      try {
        process.kill(pid, sig)
        this.log(`kill(${name}) pid=${pid} → kill(${pid}, ${sig}) 已发出（单进程，组不存在）`)
        return true
      } catch (e2: any) {
        this.log(`kill(${name}) pid=${pid} ${sig} 发送失败: 组=${e1 && e1.message} 单进程=${e2 && e2.message}（进程可能已退出）`)
        return false
      }
    }
  }

  /** GUI 退出：停止全部组件并停止调度 */
  stopAll(): void {
    this.stopped = true
    for (const t of this.timers.values()) clearTimeout(t)
    this.timers.clear()
    for (const name of COMPONENT_ORDER) {
      const st = this.statusMap.get(name) as ComponentStatus
      // ★ 不再按状态过滤（2026-10-14）：状态与「进程是否存活」本就是两回事——只要手上还有
      // 进程句柄就尝试杀（killOne 内部按 pid 有无判断并记日志）。
      this.killOne(name)
      if (st.state === 'running' || st.state === 'starting' || st.state === 'backoff') {
        this.emit(name, { state: 'stopped' })
      }
    }
  }

  /**
   * GUI 退出收尾的「强杀兜底」（2026-10-14 新增，配合 index.ts 的退出链调用）。
   *
   * 两段式：
   *   ① 句柄内组件：`stopAll` 已发过优雅信号（SIGTERM / taskkill），宽限 `FORCE_GRACE_MS`
   *      后复核**仍存活**的，升级为强杀（unix SIGKILL；Windows taskkill /F 复核段）；
   *   ② 路径扫描兜底：枚举本机进程，凡可执行文件落于**本释放根**三个组件目录内的，一律
   *      强杀 —— 这是对「pid 已失准」场景的根治：自替换（selfswap）是「改名 → 拉起新进程
   *      （setsid 独立会话）→ 旧进程退出」，按旧 pid 杀根本杀不到新进程；被 `external`
   *      接管的上一轮残留同理。单机模式下本根组件都归本 GUI 管，退出即应全清。
   *
   * **仅单机模式调用**（调用方 gate）：分布式模式下本根进程是用户手动运行的，不许误杀。
   * 失败不抛（收尾必须走到 app.exit）：枚举不了就跳过第②段并记日志。
   */
  async forceCleanup(): Promise<ForceCleanupReport> {
    const report: ForceCleanupReport = { escalated: [], swept: [] }
    await sleep(FORCE_GRACE_MS)
    // ① 句柄内组件：复核存活 → 升级强杀（只认活动句柄；句柄已移除=进程已退，交给第②段扫描兜底）
    for (const name of COMPONENT_ORDER) {
      const pid = this.procs.get(name)?.pid
      if (!pid || !isPidAlive(pid)) continue
      const ok = this.killOne(name, true)
      report.escalated.push({ name, pid })
      this.log(`[forceCleanup] ${name} pid=${pid} 优雅信号未生效，升级强杀（已发出=${ok}）`)
    }
    // ② 路径扫描兜底（pid 失准 / 接管残留 / 崩溃遗留）
    const { procs, error } = await listProcesses()
    if (error) {
      report.scanError = error
      this.log(`[forceCleanup] 进程枚举失败，跳过路径扫描: ${error}`)
    }
    const targets = sweepCandidates(procs, this.root, process.pid)
    for (const t of targets) {
      killPidForce(t.pid)
      report.swept.push({ pid: t.pid, exe: t.exe })
      this.log(`[forceCleanup] 路径扫描命中残留 ${t.name} pid=${t.pid}（exe=${t.exe}），已强杀`)
    }
    return report
  }

  /** 仅停守护（2026-10-04，优雅退出用）：不再 respawn/自愈，但**不杀进程**——
   * 单机部署退出时先广播退出指令让节点自己优雅退出，强杀只作为兜底；
   * 否则"节点刚收到退出指令还在收尾，守护的 exit 回调立刻把它 respawn 出来"。 */
  stopSupervision(): void {
    this.stopped = true
    for (const t of this.timers.values()) clearTimeout(t)
    this.timers.clear()
  }
}

function dirOf(name: ComponentName): string {
  return name === 'controller' ? 'Controller' : name === 'scanner' ? 'ScanNode' : 'AiAgent'
}

function sleep(ms: number): Promise<void> {
  return new Promise((r) => setTimeout(r, ms))
}

// ───────────────────────── 退出收尾：进程复核 / 路径扫描（2026-10-14） ─────────────────────────

/** 进程是否存活（signal 0 探测；EPERM=存在但无权限，视为存活） */
export function isPidAlive(pid: number): boolean {
  try {
    process.kill(pid, 0)
    return true
  } catch (e: any) {
    return e?.code === 'EPERM'
  }
}

/** 强杀单个 pid：先按进程组（自替换转生的新进程是 setsid 组长，组杀能带走它的子进程），
 *  组不存在再退化为单进程。失败静默忽略（调用方负责记日志）。 */
export function killPidForce(pid: number): void {
  try {
    process.kill(-pid, 'SIGKILL')
    return
  } catch {
    // 不是组长 / 组不存在 → 单进程
  }
  try {
    process.kill(pid, 'SIGKILL')
  } catch {
    // 已退出
  }
}

/**
 * 归一化可执行文件路径用于比对：
 *   - 剥掉 Linux 上"可执行文件被替换/删除后"readlink 追加的 " (deleted)" 后缀；
 *   - Windows 反斜杠统一为斜杠并折叠大小写（路径比较大小写不敏感）。
 */
export function normalizeExePath(p: string, platform: string = process.platform): string {
  let s = String(p || '').replace(/\s+\(deleted\)$/, '')
  if (platform === 'win32') s = s.replace(/\\/g, '/').toLowerCase()
  return s.replace(/\/{2,}/g, '/') // 折叠重复分隔符（防御：Windows CIM/手工拼接都可能出现）
}

/**
 * 判定「某进程的可执行文件是否就是本释放根下某个组件的二进制」。
 *
 * 匹配形态（三端 × 平台；`.trash.*` 是本版自替换改名残留，`.old*` 是旧版遗留）：
 *   <root>/Controller/TestSecController[.exe][.trash.<时间戳>]
 *   <root>/ScanNode/TestSecScanClient[.exe][.trash.* | .old*]
 *   <root>/AiAgent/TestSecScanAiAgent[.exe][.trash.* | .old*]
 *
 * **只认"精确目录 + 精确基名"**：既不误伤同机其它部署（不同 root），也不误伤 GUI /
 * 更新器 / POC 子进程（它们不在三个组件目录里，或基名不符）。
 */
export function matchRootComponentExe(
  exePath: string,
  root: string,
  platform: string = process.platform,
): ComponentName | null {
  const exe = normalizeExePath(exePath, platform)
  const baseRoot = normalizeExePath(root, platform).replace(/\/+$/, '')
  if (!exe || !baseRoot) return null
  for (const name of COMPONENT_ORDER) {
    // ★ win32 下 root 已折小写 ⇒ 组件目录名也必须同步折（否则 startsWith 全失配，
    //   "Windows 侧扫描永远扫不到"——探针实测踩到）
    const dirName = componentDirName(name)
    const dir = `${baseRoot}/${platform === 'win32' ? dirName.toLowerCase() : dirName}`
    if (!exe.startsWith(dir + '/')) continue
    const tail = exe.slice(dir.length + 1)
    if (!tail || tail.includes('/')) continue // 只认组件目录下的直接文件
    const flags = platform === 'win32' ? 'i' : ''
    // 2026-11-10：自替换的临时名由 .old 改为 .trash.<时间戳>；旧版 .old 仍要认，
    // 否则升级过渡期残留的旧进程会被当成"非本组件"而漏清理。
    const re = new RegExp(`^${COMPONENT_EXE_BASE[name]}(?:\\.exe)?(?:\\.old[^/]*|\\.trash\\.[^/]*)?$`, flags)
    if (re.test(tail)) return name
  }
  return null
}

/** 组件目录名（与 dirOf 同一布局契约的公开版本） */
export function componentDirName(name: ComponentName): string {
  return dirOf(name)
}

/** 从「pid + exe 列表」中筛出应清理的组件进程（排除自身）。纯函数，便于单测。 */
export function sweepCandidates(
  procs: ProcEntry[],
  root: string,
  selfPid: number,
  platform: string = process.platform,
): Array<ProcEntry & { name: ComponentName }> {
  const out: Array<ProcEntry & { name: ComponentName }> = []
  for (const p of procs || []) {
    if (!p || typeof p.pid !== 'number' || p.pid <= 0 || p.pid === selfPid) continue
    const name = matchRootComponentExe(p.exe, root, platform)
    if (name) out.push({ pid: p.pid, exe: p.exe, name })
  }
  return out
}

/**
 * 枚举本机进程（pid + 可执行文件路径）。尽力而为：平台不支持 / 工具缺失返回 `[]` + 原因。
 *   - linux：读 /proc/<pid>/exe（精确、零外部依赖、毫秒级）；
 *   - win32：PowerShell CIM（wmic 在 Win11 24H2+ 已移除，不能依赖）；
 *   - 其它 unix：ps（comm 为可执行路径；含空格路径可能不精确，仅作兼容兜底）。
 */
export async function listProcesses(
  platform: string = process.platform,
): Promise<{ procs: ProcEntry[]; error?: string }> {
  if (platform === 'linux') {
    const procs: ProcEntry[] = []
    try {
      for (const d of fs.readdirSync('/proc')) {
        if (!/^\d+$/.test(d)) continue
        try {
          const exe = fs.readlinkSync(path.join('/proc', d, 'exe'))
          procs.push({ pid: Number(d), exe })
        } catch {
          // 内核线程无 exe 链接 / 权限不足：跳过
        }
      }
      return { procs }
    } catch (e: any) {
      return { procs: [], error: `读取 /proc 失败: ${e && e.message}` }
    }
  }
  if (platform === 'win32') {
    return await new Promise((resolve) => {
      try {
        execFile(
          'powershell',
          ['-NoProfile', '-NonInteractive', '-Command',
            'Get-CimInstance Win32_Process | Select-Object ProcessId,ExecutablePath | ConvertTo-Json -Compress'],
          { timeout: PROC_SCAN_TIMEOUT_MS, windowsHide: true, maxBuffer: PROC_SCAN_MAX_BUFFER },
          (err: any, stdout: any) => {
            if (err) {
              resolve({ procs: [], error: `进程枚举失败: ${err.message}` })
              return
            }
            try {
              const raw = JSON.parse(String(stdout || '[]'))
              const arr = Array.isArray(raw) ? raw : [raw]
              const procs = arr
                .map((o: any) => ({ pid: Number(o?.ProcessId) || 0, exe: String(o?.ExecutablePath || '') }))
                .filter((p: ProcEntry) => p.pid > 0 && p.exe)
              resolve({ procs })
            } catch (e: any) {
              resolve({ procs: [], error: `解析进程列表失败: ${e && e.message}` })
            }
          },
        )
      } catch (e: any) {
        resolve({ procs: [], error: `无法启动进程枚举: ${e && e.message}` })
      }
    })
  }
  return await new Promise((resolve) => {
    try {
      execFile('ps', ['-axo', 'pid=,comm='], { timeout: PROC_SCAN_TIMEOUT_MS, maxBuffer: PROC_SCAN_MAX_BUFFER }, (err: any, stdout: any) => {
        if (err) {
          resolve({ procs: [], error: `进程枚举失败: ${err.message}` })
          return
        }
        const procs = String(stdout || '')
          .split('\n')
          .map((line) => {
            const m = line.trim().match(/^(\d+)\s+(.+)$/)
            return m ? { pid: Number(m[1]), exe: m[2].trim() } : null
          })
          .filter((x): x is ProcEntry => !!x)
        resolve({ procs })
      })
    } catch (e: any) {
      resolve({ procs: [], error: `无法启动进程枚举: ${e && e.message}` })
    }
  })
}
