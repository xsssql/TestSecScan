/**
 * eleMain/components/localController.ts —— 单机模式"本地控制器自动适配"
 * （2026-11-15 新增，用户需求："GUI 或者控制器去当前目录寻找自动适配"）
 *
 * ============================================================================
 * 解决什么问题
 * ============================================================================
 * 单机部署下 GUI 应连"本套部署的控制器"，但两条链路都可能断：
 *   · 控制器重装 / 换 CA（certs/tcpsec 重新生成）→ GUI 手里的证书是旧 CA 签的，
 *     配置里的注册令牌也是旧的——控制器补写循环只给"令牌为空"的端
 *     写令牌，GUI 的旧令牌永远不会被刷新 ⇒ 死锁，用户唯一的出路是手工删证书目录。
 *   · 控制器端口被占自动改配（TSS_PORT_RESELECT / ctl.TcpSec.PortReselect）→ 配置里的
 *     端口变了，GUI 若没跟上补写循环就会连到旧端口。
 *
 * 本模块把"找到本机这套部署的控制器 → 把它的引导令牌与实际监听地址对齐进自身配置"
 * 做成一条可独立调用的链路（启动时调度一次 + 连接发生证书身份失败时再对齐一次，
 * 见 TcpClient._maybeRecoverIdentity）。
 *
 * 2026-11-22 扩展（对齐链路补缺，配合控制器侧 followGuiMirrorAddr）：
 *   · 模式门禁放宽：**回环目标即本机控制器语义**——单机模式照旧；分布式模式且目标为
 *     回环也执行对齐（开发态 GUI 用分布式模式连本机控制器、控制器端口漂移后无人帮它追，
 *     正是本链路要救的场景）。分布式 + 远程目标仍是运维意志，一律不碰。
 *   · 对齐键补全：分布式模式下 GUI 实际连接键是运行模式镜像
 *     `config.SingleModeConfig.ControllerConnectionIP/Port`（设置页保存），对齐时一并写；
 *     单机模式维持 `config.IPAdd / config.Port`。
 *   · 消歧增强：多控制器候选按「令牌归属（BootstrapToken == GUI 当前 EnrollToken）
 *     > 部署根相同 > 端口精确匹配」排序；仍歧义打诊断日志后放弃（不再静默）。
 *
 * ============================================================================
 * 发现顺序（三级，全部只读不改对方文件）
 * ============================================================================
 *   ① 标准布局：`<dirRoot>/Controller|TestSecController/CtlConfig/CtlConfig.yaml`，
 *      以及自 dirRoot 向上最多 parentLevels 级父目录的同规则（开发态 GUI 在仓库子目录、
 *      控制器在仓库根的布局）；
 *   ② 机器级注册表（paths.json）的 controller 条目兜底：GUI 不在任何标准布局里
 *      （如 Electron 开发态回退到 userData）时，注册表是唯一知道"本机控制器配置在哪"
 *      的线索——按 ListenPort 与当前连接目标端口**唯一命中**才采纳（同机多套部署
 *      各占一个端口，端口是天然配对键；多个控制器命中即放弃，绝不误认别套部署）。
 *   ③ 都没有 → 返回 null，保持现状（与改动前行为一致）。
 *
 * 安全边界：目标是**回环地址**（单机部署语义）才做对齐；分布式模式（远程控制器）
 * 的地址与令牌是运维意志，一律不碰。读取的 BootstrapToken 本来就躺在同一台机器的
 * 控制器配置里，不引入新的攻击面。
 *
 * 本文件**不得 import electron**（单测在纯 Node 下跑，同 runMode.ts/supervisor.ts 约定）。
 */
import fs from 'fs'
import path from 'path'
import YAML from 'yaml'
import { registryPath } from '../pathRegistry'
import { readLocalRuntimeConfig, resolveControllerTarget } from './runMode'

/** 标准布局下控制器目录的候选名（与 tcpsec/root.go 的 endDirCandidates 同口径） */
const CONTROLLER_DIR_NAMES = ['Controller', 'TestSecController'] as const

/** 自 dirRoot 向上查找标准布局的层数（0 = 只看 dirRoot 自身） */
const PARENT_LEVELS = 2

/** 本机控制器的解析结果 */
export interface LocalControllerInfo {
    /** 控制器运行目录（含 CtlConfig/ 的那层） */
    controllerDir: string
    /** 配置文件绝对路径 */
    configPath: string
    /** 实际监听端口（配置缺省时 8812） */
    port: number
    /** 引导令牌（配置里没有为空串） */
    token: string
    /** 发现来源（诊断用） */
    source: 'layout' | 'registry'
}

/** 对齐结果（applied=false 时 reason 说明原因，供日志与单测断言） */
export interface AlignResult {
    applied: boolean
    reason: '' | 'mode' | 'not-loopback' | 'not-found' | 'up-to-date'
    changed: string[]
    controller?: LocalControllerInfo
}

/**
 * 判断主机是否指向本机回环（单机部署语义）。
 * 与控制器侧 followNodeAddr 的 isLoopbackAddr 同口径：空/localhost/127.0.0.1/::1/0.0.0.0 都算。
 */
export function isLoopbackHost(v: unknown): boolean {
    let s = String(v ?? '').trim()
    s = s.replace(/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//, '')
    if (s.includes(':') && !/^\[?[0-9a-fA-F:]+\]?$/.test(s)) {
        s = s.slice(0, s.lastIndexOf(':')) // host:port 拆出 host（IPv6 字面量不拆）
    }
    s = s.replace(/^\[|\]$/g, '')
    return s === '' || s === '127.0.0.1' || s === 'localhost' || s === '::1' || s === '0.0.0.0'
}

/** 向上找仓库标记的最大层数（与 Go tcpsec/root.go findRepoRoot 的 8 层同口径） */
const REPO_ROOT_MAX_LEVELS = 8

/**
 * 解析"部署根"用于注册表上报（2026-11-22，与 Go 端 ResolveRoot 口径对齐）。
 *
 * 开发态 GUI 的 dirRoot 是 `pnpm dev` 的执行目录（仓库子目录，如 `<repo>/TestSecScanGui`），
 * 而 Go 端四端上报的 root 是**部署根**（开发态 = 由 CWD 向上找到 go.work 的那层仓库根）。
 * 旧实现把 dirRoot 原样当 root 上报 → 控制器补写循环的 sameDeployRoot 比对把开发态 GUI
 * 当成"别的部署"跳过（日志 Ctl.TcpSec-118），控制器换端口/换令牌永远追不到 GUI。
 *
 * 规则：从 dirRoot 向上最多 8 层找 `go.work`（Go workspace 仓库标记），找到则返回该层；
 * 找不到（打包态 exe 在部署根、或独立目录运行）→ 原样返回 dirRoot，行为与旧版一致。
 * dirRoot 本身（GuiConfig/日志/证书根）不受影响，只改**注册表上报值**。
 */
export function resolveDeployRoot(dirRoot: string): string {
    try {
        let base = path.resolve(dirRoot)
        for (let level = 0; level < REPO_ROOT_MAX_LEVELS; level++) {
            if (fs.existsSync(path.join(base, 'go.work'))) return base
            const parent = path.dirname(base)
            if (parent === base) break
            base = parent
        }
    } catch { /* 文件系统异常时按"没找到"处理 */ }
    return dirRoot
}

/** 从控制器配置文本里解析 {port, token}（容错：文件缺失/解析失败返回 null） */
export function parseControllerConfig(raw: string): { port: number; token: string } | null {
    try {
        const doc = YAML.parseDocument(raw)
        // parseDocument 对语法错误**不抛异常**（错误收集在 doc.errors）：不检查就会把
        // "坏配置"误判成"没有 TcpSec 键"的默认值配置（8812/空令牌），对齐出错误结果。
        if (doc.errors.length) return null
        // keepScalar=true：标量以 Scalar 节点返回（带 .value）；否则对象/裸值口径不一
        const lp: unknown = doc.getIn(['ctl', 'TcpSec', 'ListenPort'], true)
        const bt: unknown = doc.getIn(['ctl', 'TcpSec', 'BootstrapToken'], true)
        const pick = (v: unknown): string =>
            v == null
                ? ''
                : typeof v === 'object' && 'value' in (v as Record<string, unknown>)
                    ? String((v as { value: unknown }).value)
                    : String(v)
        const portRaw = pick(lp)
        let port = 8812
        if (portRaw) {
            const p = Number(String(portRaw).split(':').pop())
            if (Number.isInteger(p) && p >= 1 && p <= 65535) port = p
        }
        return { port, token: pick(bt).trim() }
    } catch {
        return null
    }
}

function readControllerConfig(configPath: string): LocalControllerInfo | null {
    try {
        const parsed = parseControllerConfig(fs.readFileSync(configPath, 'utf-8'))
        if (!parsed) return null
        return {
            controllerDir: path.dirname(path.dirname(configPath)),
            configPath,
            port: parsed.port,
            token: parsed.token,
            source: 'layout',
        }
    } catch {
        return null
    }
}

/** 标准布局发现：dirRoot 及其最多 PARENT_LEVELS 级父目录下的 Controller|TestSecController */
export function findLayoutControllers(dirRoot: string): LocalControllerInfo[] {
    const out: LocalControllerInfo[] = []
    const seen = new Set<string>()
    let base = path.resolve(dirRoot)
    for (let level = 0; level <= PARENT_LEVELS; level++) {
        for (const name of CONTROLLER_DIR_NAMES) {
            const cfg = path.join(base, name, 'CtlConfig', 'CtlConfig.yaml')
            const key = cfg.toLowerCase()
            if (seen.has(key)) continue
            seen.add(key)
            const info = readControllerConfig(cfg)
            if (info) out.push(info)
        }
        const parent = path.dirname(base)
        if (parent === base) break
        base = parent
    }
    return out
}

/** 注册表条目（与 Go tcpsec.EndEntry / pathRegistry.ts 同一契约的字段子集） */
interface RegistryEntry {
    end?: string
    endDir?: string
    configPath?: string
    root?: string
    uuid?: string
}

/** 读机器级注册表的 controller 条目（只读；文件缺失/损坏返回 []） */
export function readRegistryControllers(registryFile: string = registryPath()): RegistryEntry[] {
    try {
        const doc = JSON.parse(fs.readFileSync(registryFile, 'utf-8'))
        const entries: RegistryEntry[] = Array.isArray(doc?.entries) ? doc.entries : []
        return entries.filter((e) => e && e.end === 'controller' && e.configPath)
    } catch {
        return []
    }
}

/** 注册表兜底发现：每个条目的 CtlConfig.yaml 真实存在且可解析才算候选 */
export function findRegistryControllers(registryFile: string = registryPath()): LocalControllerInfo[] {
    const out: LocalControllerInfo[] = []
    const seen = new Set<string>()
    for (const e of readRegistryControllers(registryFile)) {
        const cfg = String(e.configPath)
        const key = cfg.toLowerCase()
        if (seen.has(key)) continue
        seen.add(key)
        let parsed: { port: number; token: string } | null = null
        try {
            parsed = parseControllerConfig(fs.readFileSync(cfg, 'utf-8'))
        } catch {
            parsed = null
        }
        if (!parsed) continue
        out.push({
            controllerDir: path.dirname(path.dirname(cfg)),
            configPath: cfg,
            port: parsed.port,
            token: parsed.token,
            source: 'registry',
        })
    }
    return out
}

/**
 * 解析"本机这套部署的控制器"（发现顺序见文件头）。
 *
 * @param dirRoot      GUI 运行根（dirRoot）
 * @param targetPort   当前连接目标的端口（端口是同机多套部署的天然配对键）
 * @param deps         注入依赖便于单测（缺省走真实文件系统）；
 *                     `ownToken`/`ownRoot` 用于多候选消歧（令牌归属 > 部署根 > 端口）
 */
export function resolveLocalController(
    dirRoot: string,
    targetPort: number,
    deps: { layout?: LocalControllerInfo[]; registry?: LocalControllerInfo[]; ownToken?: string; ownRoot?: string } = {},
): LocalControllerInfo | null {
    const layout = deps.layout ?? findLayoutControllers(dirRoot)
    const registry = deps.registry ?? findRegistryControllers()

    // 消歧排序（2026-11-22）：多候选时按归属证据强度排序——
    //   ① 令牌归属：候选控制器的 BootstrapToken == GUI 当前 EnrollToken（令牌即归属的最强证据）；
    //   ② 部署根相同：候选控制器目录的父目录 == GUI 上报的部署根（同一套部署的邻居）；
    //   ③ 端口精确匹配：候选监听端口 == 当前连接目标端口（控制器自动改配前的旧值兜底）。
    // 排序作用于 layout 与 registry 各自的候选组（布局组优先于注册表组），组内第一名
    // 与第二名同级 = 消歧证据分不出胜负：放弃并打诊断日志（不再静默，绝不误认别套部署）。
    const rank = (c: LocalControllerInfo): number => {
        if (deps.ownToken && c.token && c.token === deps.ownToken) return 0
        if (deps.ownRoot && path.dirname(c.controllerDir) === path.resolve(deps.ownRoot)) return 1
        if (c.port === targetPort) return 2
        return 3
    }
    if (layout.length > 1) layout.sort((a, b) => rank(a) - rank(b))
    if (registry.length > 1) registry.sort((a, b) => rank(a) - rank(b))

    // ① 标准布局优先：本 Root 的控制器就在文件系统邻居里，可靠性最高。
    if (layout.length === 1) return layout[0]
    if (layout.length > 1) {
        if (rank(layout[0]) === rank(layout[1])) {
            console.warn(`[localController] 发现 ${layout.length} 份控制器配置且无法唯一消歧` +
                `（令牌归属/部署根/端口 ${targetPort} 均不能唯一定位），放弃对齐。候选：` +
                layout.map((c) => `${c.configPath}(port=${c.port})`).join(', '))
            return null
        }
        return layout[0]
    }

    // ② 注册表兜底：同样按消歧排序，唯一第一名才采纳（旧的"端口唯一命中"契约是其特例：
    //    无令牌/部署根证据时退化为端口匹配）。
    if (registry.length === 1) return registry[0]
    if (registry.length > 1) {
        if (rank(registry[0]) === rank(registry[1])) {
            console.warn(`[localController] 注册表中有 ${registry.length} 个控制器条目且无法唯一消歧` +
                `（端口 ${targetPort} 命中 ${registry.filter((c) => c.port === targetPort).length} 个），放弃对齐。候选：` +
                registry.map((c) => `${c.configPath}(port=${c.port})`).join(', '))
            return null
        }
        return registry[0]
    }
    return null
}

export interface AlignDeps {
    dirRoot: string
    /** 当前生效的运行模式（单机才会对齐；分布式是运维意志） */
    runMode: string
    /** configManager 的 getYaml / setYaml 口径 */
    getYaml: (key: string, def?: unknown) => unknown
    setYaml: (key: string, value: unknown) => void
    /** 注入发现结果便于单测（缺省走真实发现链路） */
    resolve?: () => LocalControllerInfo | null
}

/**
 * 把本机控制器的引导令牌与实际监听端口对齐进自身 config.yaml。
 *
 * 模式门禁（2026-11-22 放宽）：**回环目标即本机控制器语义**——单机模式照旧；分布式模式
 * 且目标为回环也执行（对齐"运行模式镜像"键，见下）。分布式 + 远程目标（连远程控制器）
 * 是运维意志，`not-loopback` 拒绝。
 *
 * 幂等：令牌/端口都已一致时不写盘（reason='up-to-date'）。只动托管值——
 * `config.TcpSec.EnrollToken` 与连接键；`config.IPAdd` 保持回环语义不重写。
 * 连接键按模式分治（2026-11-22）：单机模式写 `config.IPAdd / config.Port`（与旧行为一致）；
 * 分布式模式写运行模式镜像 `config.SingleModeConfig.ControllerConnectionIP/Port`
 * （这才是 GUI 分布式模式的实际连接键），`config.Port` 仍一并跟随（保持单机键不落后，
 * 切回单机模式时直接可用）。
 */
export function alignLocalControllerConfig(deps: AlignDeps): AlignResult {
    const local = readLocalRuntimeConfig(deps.getYaml as (k: string, d: unknown) => unknown)
    const target = resolveControllerTarget(local, {
        ip: deps.getYaml('config.IPAdd', '127.0.0.1'),
        port: deps.getYaml('config.Port', '8812'),
    })
    // 分布式 + 远程目标 = 运维意志，绝不碰（回环目标才进对齐，模式不再单独设门）。
    if (!isLoopbackHost(target.ip)) {
        return { applied: false, reason: 'not-loopback', changed: [] }
    }
    const targetPort = Number(target.port) || 8812
    const ctl = deps.resolve
        ? deps.resolve()
        : resolveLocalController(deps.dirRoot, targetPort, {
              ownToken: String(deps.getYaml('config.TcpSec.EnrollToken', '') ?? '').trim(),
              ownRoot: resolveDeployRoot(deps.dirRoot),
          })
    if (!ctl) return { applied: false, reason: 'not-found', changed: [] }

    const changed: string[] = []
    const curToken = String(deps.getYaml('config.TcpSec.EnrollToken', '') ?? '').trim()
    if (ctl.token && curToken !== ctl.token) {
        deps.setYaml('config.TcpSec.EnrollToken', ctl.token)
        changed.push('token')
    }
    const curPort = String(deps.getYaml('config.Port', '') ?? '').trim()
    if (String(ctl.port) !== curPort) {
        deps.setYaml('config.Port', String(ctl.port))
        changed.push('port')
    }
    // 分布式模式：运行模式镜像是实际连接键，必须一并对齐（否则控制器换端口后
    // GUI 下一轮重连仍拨镜像里的旧端口）。IP 统一规范化为 127.0.0.1（回环等价）。
    if (local.runMode === 'distributed') {
        if (String(local.controllerIP || '') !== '127.0.0.1') {
            deps.setYaml('config.SingleModeConfig.ControllerConnectionIP', '127.0.0.1')
            changed.push('mirror-ip')
        }
        if (Number(local.controllerPort || 0) !== ctl.port) {
            deps.setYaml('config.SingleModeConfig.ControllerConnectionPort', ctl.port)
            changed.push('mirror-port')
        }
    }
    if (!changed.length) return { applied: false, reason: 'up-to-date', changed: [], controller: ctl }
    return { applied: true, reason: '', changed, controller: ctl }
}
