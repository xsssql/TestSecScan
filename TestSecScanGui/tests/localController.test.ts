/**
 * tests/localController.test.ts —— 单机模式"本地控制器自动适配"护栏（2026-11-15 新增）
 *
 * 钉住三条契约（用户需求："GUI 或者控制器去当前目录寻找自动适配"）：
 *  1. **发现三级**：标准布局（dirRoot 及其父目录）→ 机器级注册表兜底 → 都没有保持现状；
 *  2. **多套部署不误认**：注册表兜底按"目标端口唯一命中"配对——同机多套部署各占一个
 *     端口，多个命中/零命中一律放弃，绝不把别套部署的令牌拿过来；
 *  3. **对齐只写托管值**：回环目标才动托管键；**回环即本机控制器语义**（2026-11-22 放宽）：
 *     单机模式写 `config.IPAdd / config.Port`；分布式模式写运行模式镜像
 *     `config.SingleModeConfig.ControllerConnectionIP/Port`（实际连接键）；
 *     分布式 + 远程目标（连远程控制器 = 运维意志）入口即拒绝。
 *  4. **多候选消歧排序**（2026-11-22）：令牌归属 > 部署根相同 > 端口精确匹配；
 *     仍歧义打诊断日志后放弃（不再静默 null）。
 *  5. **部署根口径**（2026-11-22）：resolveDeployRoot 向上找 go.work（与 Go findRepoRoot
 *     同口径），注册表上报 root 与 Go 端一致，控制器补写循环不再把开发态 GUI 当"别的部署"。
 *
 * 另钉 TcpClient 证书身份自愈（2026-11-15，对齐 Go identity_recover.go）：证书身份类
 * 失败 → onCertMismatch（对齐令牌）→ 退役证书 → 下一轮重连重注册；限次 3、间隔 3 分钟、
 * 成功清零；网络类失败不触发。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, writeFileSync, mkdirSync, mkdtempSync, existsSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { createRequire } from 'node:module'

const require_ = createRequire(import.meta.url)
const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')

/**
 * 转译工作目录放在 node_modules/.tss-test-* 下（测试收尾删除）：
 * localController 依赖 npm 包 `yaml`，从 os.tmpdir() 下 require 解析不到仓库的 node_modules；
 * 放进仓库 node_modules 层级里，向上查链必然命中（与 tcpSecE2E 的纯内建依赖场景不同）。
 */
const repoNm = path.join(p('../'), 'node_modules')
function newWorkDir(): string {
    return mkdtempSync(path.join(repoNm, '.tss-test-'))
}

/**
 * 与 tcpSecE2E.test.ts 同款：TS → CJS 转译到工作目录后 require（模块用 CJS require 内联依赖）。
 * relOut 必须保持**与源码相同的相对层级**（如 'components/localController.js'）：
 * 源码里的相对导入（'../pathRegistry'）按原样出现在转译产物里，层级镜像错了就解析不到。
 */
function loadTranspiled(tsPath: string, workDir: string, relOut?: string): any {
    const ts = require_('typescript')
    const src = readFileSync(tsPath, 'utf8')
    const js = ts.transpileModule(src, {
        compilerOptions: {
            module: ts.ModuleKind.CommonJS,
            target: ts.ScriptTarget.ES2022,
            esModuleInterop: true,
        },
        fileName: path.basename(tsPath),
    }).outputText
    const out = relOut ? path.join(workDir, relOut) : path.join(workDir, path.basename(tsPath).replace(/\.ts$/, '.js'))
    mkdirSync(path.dirname(out), { recursive: true })
    writeFileSync(out, js, 'utf8')
    return require_(out)
}

// ───────────────────────── localController 纯逻辑 ─────────────────────────

const lcWork = newWorkDir()
const eleMainOut = 'eleMain'
// 依赖先落盘、主模块最后 require（CJS require 是即时解析，主模块加载时依赖必须已在）：
// localController 以 CJS require 内联 ../pathRegistry，层级镜像见 loadTranspiled 说明。
loadTranspiled(p('../electron/eleMain/pathRegistry.ts'), lcWork, eleMainOut + '/pathRegistry.js')
loadTranspiled(p('../electron/eleMain/components/runMode.ts'), lcWork, eleMainOut + '/components/runMode.js')
const lc = loadTranspiled(p('../electron/eleMain/components/localController.ts'), lcWork,
    eleMainOut + '/components/localController.js')

function mkCtlYaml(dir: string, port: number, token: string): string {
    const cfgDir = path.join(dir, 'Controller', 'CtlConfig')
    mkdirSync(cfgDir, { recursive: true })
    const cfg = path.join(cfgDir, 'CtlConfig.yaml')
    writeFileSync(cfg, `ctl:\n  TcpSec:\n    ListenPort: 0.0.0.0:${port}\n    BootstrapToken: ${token}\n`, 'utf8')
    return cfg
}

test('parseControllerConfig：解析监听端口与引导令牌（含 0.0.0.0:host 形式）', () => {
    const got = lc.parseControllerConfig('ctl:\n  TcpSec:\n    ListenPort: 0.0.0.0:8813\n    BootstrapToken: tss1_abc\n')
    assert.equal(got.port, 8813)
    assert.equal(got.token, 'tss1_abc')
    const bare = lc.parseControllerConfig('ctl:\n  TcpSec:\n    ListenPort: 8812\n    BootstrapToken: ""\n')
    assert.equal(bare.port, 8812)
    assert.equal(bare.token, '')
    assert.equal(lc.parseControllerConfig('not: [valid'), null)
})

test('isLoopbackHost：回环判定与控制器侧 isLoopbackAddr 同口径', () => {
    for (const v of ['127.0.0.1', 'localhost', '::1', '0.0.0.0', '', '127.0.0.1:8812']) {
        assert.ok(lc.isLoopbackHost(v), `应判定为回环: ${JSON.stringify(v)}`)
    }
    for (const v of ['10.0.0.8', '129.204.154.127', 'example.com']) {
        assert.ok(!lc.isLoopbackHost(v), `应判定为非回环: ${JSON.stringify(v)}`)
    }
})

test('发现①标准布局：dirRoot 自身的 Controller 目录 + 父目录回溯', () => {
    const root = mkdtempSync(path.join(tmpdir(), 'tss-layout-'))
    try {
        const cfg = mkCtlYaml(root, 8812, 'tss1_layout')
        const guiDir = path.join(root, 'gui') // GUI 在根下一层（标准布局）
        mkdirSync(guiDir, { recursive: true })
        const found = lc.findLayoutControllers(guiDir)
        assert.equal(found.length, 1)
        assert.equal(found[0].configPath.toLowerCase(), cfg.toLowerCase())
        assert.equal(found[0].port, 8812)
        assert.equal(found[0].token, 'tss1_layout')
        assert.equal(found[0].source, 'layout')
    } finally {
        rmSync(root, { recursive: true, force: true })
    }
})

test('发现②注册表兜底：按目标端口唯一命中才采纳（多套部署绝不误认）', () => {
    const mkInfo = (dir: string, port: number, token: string) => ({
        controllerDir: dir, configPath: path.join(dir, 'CtlConfig', 'CtlConfig.yaml'),
        port, token, source: 'registry' as const,
    })
    const a = mkInfo('Q:\\deployA\\Controller', 8812, 'tss1_a')
    const b = mkInfo('Q:\\deployB\\Controller', 8813, 'tss1_b')

    // 目标 8813 → 唯一命中 B 套
    assert.equal(lc.resolveLocalController('Q:\\gui', 8813, { layout: [], registry: [a, b] })?.token, 'tss1_b')
    // 目标 8812 → 唯一命中 A 套
    assert.equal(lc.resolveLocalController('Q:\\gui', 8812, { layout: [], registry: [a, b] })?.token, 'tss1_a')
    // 端口与两套都对不上 → 放弃（保持现状，绝不猜）
    assert.equal(lc.resolveLocalController('Q:\\gui', 9999, { layout: [], registry: [a, b] }), null)
    // 同端口两条（配置漂移）→ 放弃
    const a2 = mkInfo('Q:\\deployA2\\Controller', 8812, 'tss1_a2')
    assert.equal(lc.resolveLocalController('Q:\\gui', 8812, { layout: [], registry: [a, a2] }), null)
    // 整机只有一个控制器条目且端口不一致（控制器自动改配过）→ 采纳并跟随新端口
    assert.equal(lc.resolveLocalController('Q:\\gui', 8812, { layout: [], registry: [b] })?.token, 'tss1_b')
    // 标准布局优先于注册表
    const layout = [{ controllerDir: 'Q:\\deployA\\Controller', configPath: 'x', port: 8899, token: 'tss1_layout', source: 'layout' as const }]
    assert.equal(lc.resolveLocalController('Q:\\gui', 8812, { layout, registry: [a, b] })?.token, 'tss1_layout')
})

test('对齐：单机+回环才写托管值；分布式/远程目标/找不到控制器一律不动', () => {
    // 工厂构造自包含 deps（getYaml 闭包捕获**自己的** values；spread 共享会让后续用例读到首例的旧值）
    const mkDeps = (over: {
        values?: Record<string, unknown>
        runMode?: string
        resolve?: () => any
    } = {}): any => {
        const self: any = {
            dirRoot: 'Q:\gui',
            runMode: over.runMode ?? 'single',
            values: over.values ?? { 'config.TcpSec.EnrollToken': 'tss1_old', 'config.Port': '8812', 'config.IPAdd': '127.0.0.1' },
            written: {} as Record<string, unknown>,
            resolve: over.resolve ?? (() => ({ controllerDir: 'Q:\ctl', configPath: 'x', port: 8813, token: 'tss1_new', source: 'layout' as const })),
        }
        self.getYaml = (key: string, def?: unknown) => (self.values as any)[key] ?? def
        self.setYaml = (k: string, v: unknown) => { self.written[k] = v }
        return self
    }

    // ① 正常对齐：令牌 + 端口都跟上
    const d1 = mkDeps()
    const r1 = lc.alignLocalControllerConfig(d1)
    assert.equal(r1.applied, true)
    assert.deepEqual(r1.changed.sort(), ['port', 'token'])
    assert.equal(d1.written['config.TcpSec.EnrollToken'], 'tss1_new')
    assert.equal(d1.written['config.Port'], '8813')

    // ② 已一致 → up-to-date 不写盘
    const d2 = mkDeps({ values: { 'config.TcpSec.EnrollToken': 'tss1_new', 'config.Port': '8813', 'config.IPAdd': '127.0.0.1' } })
    const r2 = lc.alignLocalControllerConfig(d2)
    assert.equal(r2.applied, false)
    assert.equal(r2.reason, 'up-to-date')
    assert.deepEqual(r2.changed, [])

    // ③ 分布式 + 回环目标 = 本机控制器语义 → 照常对齐，且**写运行模式镜像键**（实际连接键）
    //    （2026-11-22 放宽：开发态 GUI 用分布式模式连本机控制器、端口漂移后无人帮它追，
    //     正是本链路要救的场景；镜像 IP 已是 127.0.0.1 → 不重写，只跟端口）
    const d3 = mkDeps({
        runMode: 'distributed',
        values: {
            'config.TcpSec.EnrollToken': 'tss1_old', 'config.Port': '8812', 'config.IPAdd': '127.0.0.1',
            'config.SingleModeConfig.RunMode': 'distributed',
            'config.SingleModeConfig.ControllerConnectionIP': '127.0.0.1',
            'config.SingleModeConfig.ControllerConnectionPort': 8812,
        },
    })
    const r3 = lc.alignLocalControllerConfig(d3)
    assert.equal(r3.applied, true)
    assert.equal(d3.written['config.TcpSec.EnrollToken'], 'tss1_new')
    assert.equal(d3.written['config.SingleModeConfig.ControllerConnectionPort'], 8813)
    assert.equal(d3.written['config.SingleModeConfig.ControllerConnectionIP'], undefined)
    assert.equal(d3.written['config.Port'], '8813', '单机键也要跟随，切回单机模式时直接可用')

    // ③b 分布式 + 远程目标（连远程控制器）= 运维意志 → 拒绝
    const d3b = mkDeps({
        runMode: 'distributed',
        values: {
            'config.TcpSec.EnrollToken': 'tss1_remote', 'config.Port': '8088', 'config.IPAdd': '129.204.154.127',
            'config.SingleModeConfig.RunMode': 'distributed',
            'config.SingleModeConfig.ControllerConnectionIP': '129.204.154.127',
            'config.SingleModeConfig.ControllerConnectionPort': 8088,
        },
    })
    const r3b = lc.alignLocalControllerConfig(d3b)
    assert.equal(r3b.applied, false)
    assert.equal(r3b.reason, 'not-loopback')

    // ④ 单机但目标被手工改成远程 → 拒绝
    const d4 = mkDeps({ values: { 'config.TcpSec.EnrollToken': 'tss1_old', 'config.Port': '8812', 'config.IPAdd': '10.0.0.8' } })
    const r4 = lc.alignLocalControllerConfig(d4)
    assert.equal(r4.applied, false)
    assert.equal(r4.reason, 'not-loopback')

    // ⑤ 本机找不到控制器 → 保持现状
    const d5 = mkDeps({ resolve: () => null })
    const r5 = lc.alignLocalControllerConfig(d5)
    assert.equal(r5.applied, false)
    assert.equal(r5.reason, 'not-found')
})

test('多候选消歧排序（2026-11-22）：令牌归属 > 部署根 > 端口；全歧义打日志后放弃', () => {
    const mk = (dir: string, port: number, token: string) => ({
        controllerDir: dir, configPath: path.join(dir, 'CtlConfig', 'CtlConfig.yaml'),
        port, token, source: 'layout' as const,
    })
    // ① 令牌归属最强：候选顺序打乱也胜出（同机两套部署各持一枚令牌，GUI 令牌指谁就归谁）
    const a = mk('Q:\\dep\\Controller', 8812, 'tss1_a')
    const b = mk('Q:\\dep\\TestSecController', 8813, 'tss1_b')
    const c = mk('Q:\\other\\Controller', 8814, 'tss1_c')
    assert.equal(lc.resolveLocalController('Q:\\dep\\Gui', 8812, { layout: [c, a, b], ownToken: 'tss1_b' })?.token, 'tss1_b')
    // ② 无令牌命中：部署根相同（controllerDir 的父目录 == ownRoot）的胜出
    assert.equal(lc.resolveLocalController('Q:\\dep\\Gui', 8812, { layout: [a, c], ownToken: 'tss1_none', ownRoot: 'Q:\\dep' })?.token, 'tss1_a')
    // ③ 端口精确匹配兜底（部署根/令牌都分不出时）
    assert.equal(lc.resolveLocalController('Q:\\dep\\Gui', 8813, { layout: [a, b], ownToken: 'tss1_none', ownRoot: 'Q:\\elsewhere' })?.token, 'tss1_b')
    // ④ 全部同级歧义（两套同端口、无任何归属证据）→ null + 诊断日志，绝不猜
    const d = mk('Q:\\x\\Controller', 8812, 'tss1_d')
    const e2 = mk('Q:\\y\\Controller', 8812, 'tss1_e')
    assert.equal(lc.resolveLocalController('Q:\\gui', 8812, { layout: [d, e2] }), null)
    // ⑤ 唯一候选不受排序影响（端口不一致 = 控制器自动改配过，照常跟随）
    assert.equal(lc.resolveLocalController('Q:\\gui', 8812, { layout: [b] })?.token, 'tss1_b')
})

test('resolveDeployRoot：向上找 go.work 与 Go findRepoRoot 同口径；找不到原样返回', () => {
    const root = mkdtempSync(path.join(tmpdir(), 'tss-root-'))
    try {
        // 开发态布局：GUI 在仓库子目录深处，go.work 在仓库根
        const sub = path.join(root, 'TestSecScanGui', 'deep', 'deeper')
        mkdirSync(sub, { recursive: true })
        writeFileSync(path.join(root, 'go.work'), 'go 1.22\n', 'utf8')
        assert.equal(lc.resolveDeployRoot(sub), root)
        // 找不到（打包态 exe 在部署根 / 独立目录运行）→ 原样返回，行为与旧版一致
        const lonely = mkdtempSync(path.join(tmpdir(), 'tss-root2-'))
        try {
            assert.equal(lc.resolveDeployRoot(lonely), lonely)
        } finally {
            rmSync(lonely, { recursive: true, force: true })
        }
    } finally {
        rmSync(root, { recursive: true, force: true })
    }
})

test('发现③端到端：注册表文件里的 controller 条目真实可读才采纳', () => {    const root = mkdtempSync(path.join(tmpdir(), 'tss-reg-'))
    const workDir = mkdtempSync(path.join(tmpdir(), 'tss-regw-'))
    try {
        const cfg = mkCtlYaml(path.join(root, 'Controller'), 8814, 'tss1_via_registry')
        const reg = path.join(workDir, 'paths.json')
        writeFileSync(reg, JSON.stringify({
            entries: [
                { end: 'controller', endDir: path.join(root, 'Controller'), configPath: cfg, uuid: 'ctl-x' },
                { end: 'controller', endDir: 'Q:\\gone', configPath: 'Q:\\gone\\CtlConfig\\CtlConfig.yaml', uuid: 'ctl-dead' },
            ],
        }), 'utf8')
        const found = lc.findRegistryControllers(reg)
        assert.equal(found.length, 1)
        assert.equal(found[0].port, 8814)
        assert.equal(found[0].token, 'tss1_via_registry')
        // 文件不存在/损坏 → 空列表（不影响调用方）
        assert.deepEqual(lc.findRegistryControllers(path.join(workDir, 'missing.json')), [])
        writeFileSync(path.join(workDir, 'broken.json'), '{not json', 'utf8')
        assert.deepEqual(lc.findRegistryControllers(path.join(workDir, 'broken.json')), [])
    } finally {
        rmSync(root, { recursive: true, force: true })
        rmSync(workDir, { recursive: true, force: true })
    }
})

// ───────────────────── TcpClient 证书身份自愈闭环 ─────────────────────

test('TcpClient._maybeRecoverIdentity：证书身份失败 → 对齐 + 退役；网络失败/限次/间隔护栏', async () => {
    const workDir = newWorkDir()
    // TcpClient 的 CJS 依赖一并转译到同目录（内联 require 相对解析）
    for (const rel of ['aes_gcm.ts', 'tcpSecFrame.ts', 'TcpSecClient.ts', 'TcpClient.ts']) {
        loadTranspiled(p(`../electron/eleMain/${rel}`), workDir)
    }
    const TcpClientMod = require_(path.join(workDir, 'TcpClient.js'))
    // 测试环境没有语言服务：configManager 的 t 走兜底文案（自愈主流程不受影响）
    writeFileSync(path.join(workDir, 'configManager.js'), 'module.exports = { t: (k, f) => f };', 'utf8')

    const mkClient = () => {
        const events: string[] = []
        const c = new TcpClientMod.TcpClient({
            uuid: 'u', version: 'v', getTcpKey: () => 'k',
            sendToMsg: (ch: string) => events.push(ch),
            onData: () => {}, getServerAddr: () => ({ ip: '127.0.0.1', port: '8812' }),
            getTcpSec: () => ({ enable: true }),
            onCertMismatch: () => { events.push('align') },
        })
        c._secManager = { recoverIdentity: () => { events.push('retire'); return true } }
        return { c, events }
    }

    const CERT_ERR = { code: 'UNABLE_TO_VERIFY_LEAF_SIGNATURE' }
    const NET_ERR = { code: 'ECONNREFUSED' }

    // ① 证书身份失败：对齐 → 退役 → MsgTips；计数 1
    const { c, events } = mkClient()
    await c._maybeRecoverIdentity(CERT_ERR)
    assert.deepEqual(events, ['align', 'retire', 'MsgTips'])
    assert.equal(c._recoverCount, 1)

    // ② 间隔护栏（3 分钟内第二次）：不重复退役
    events.length = 0
    await c._maybeRecoverIdentity(CERT_ERR)
    assert.deepEqual(events, [])
    assert.equal(c._recoverCount, 1)

    // ③ 网络类失败不触发
    events.length = 0
    c._lastRecoverAt = 0 // 绕开间隔护栏，验证失败分类本身
    await c._maybeRecoverIdentity(NET_ERR)
    assert.deepEqual(events, [])
    assert.equal(c._recoverCount, 1)

    // ④ 次数上限：连跑 3 次后不再退役
    for (let i = 0; i < 5; i++) {
        c._lastRecoverAt = 0
        await c._maybeRecoverIdentity(CERT_ERR)
    }
    assert.equal(c._recoverCount, 3, '上限 3 次（与 Go MaxIdentityRecover 一致）')

    rmSync(workDir, { recursive: true, force: true })
})

// lcWork 是文件顶层的共享工作目录：进程退出即随 node_modules 临时目录一并清理；
// node:test 没有 teardown 钩子挂在模块顶层，这里用 exitHooks 保证删干净。
process.on('exit', () => { try { rmSync(lcWork, { recursive: true, force: true }) } catch { /* 尽力而为 */ } })

// ───────────────────── 静态护栏（接线完整性） ─────────────────────

test('源码级护栏：TcpClient 自愈接线 + supervisor 接管 pid 判据', () => {
    const tcSrc = readFileSync(p('../electron/eleMain/TcpClient.ts'), 'utf8')
    assert.ok(tcSrc.includes('isCertIdentityFailure'), 'TcpClient 必须引入证书身份失败判定')
    assert.ok(tcSrc.includes('await this._maybeRecoverIdentity(err)'), '_doConnectSec 失败路径必须挂自愈入口')
    assert.ok(tcSrc.includes('this._recoverCount = 0; // 连接成功'), '连接成功必须清零自愈计数')
    assert.ok(tcSrc.includes('onCertMismatch'), '构造参数必须有 onCertMismatch')

    const supSrc = readFileSync(p('../electron/eleMain/components/supervisor.ts'), 'utf8')
    assert.ok(supSrc.includes('isPidAlive(inst.pid)'), 'external 接管必须校验指纹 pid 存活（isPidAlive）')

    const mainSrc = readFileSync(p('../electron/main.ts'), 'utf8')
    assert.ok(mainSrc.includes('onCertMismatch'), 'main.ts 必须给 TcpClient 注入 onCertMismatch')
    assert.ok(mainSrc.includes('alignLocalControllerNow'), 'main.ts 必须接上本地控制器对齐')
    // 注册表上报 root 必须用部署根口径（2026-11-22）：开发态 dirRoot 是仓库子目录，
    // 原样上报会让控制器补写循环的 sameDeployRoot 把 GUI 当"别的部署"跳过。
    assert.ok(/registerEndPath\('gui',\s*dirRoot,\s*path\.join\(dirRoot,\s*'GuiConfig',\s*'config\.yaml'\),\s*UUID,\s*resolveDeployRoot\(dirRoot\)\)/.test(mainSrc),
        'registerEndPath 的 root 参数必须是 resolveDeployRoot(dirRoot)')
    // getRootDir 权限探测：必须先清残留（rmSync force），否则残留目录会让 GUI 永久回退 userData
    assert.ok(/rmSync\(testDir,\s*\{\s*recursive:\s*true,\s*force:\s*true\s*\}/.test(mainSrc),
        'getRootDir 的 __perm_test__ 必须先清残留再探测')
})
