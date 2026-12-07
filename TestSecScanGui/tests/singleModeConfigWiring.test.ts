/**
 * tests/singleModeConfigWiring.test.ts —— 运行模式「本机配置 + 立即生效」的接线护栏
 * （2026-11-02 建立，2026-11-10 按新口径重写）
 *
 * 这条链路每一环断了都是**静默失效**（用户选择的模式没生效、或界面显示的值与实际不符），
 * 纯函数单测覆盖不到，必须用源码级断言钉死：
 *   ① 设置页单选改动 → 立即调 components:apply-run-mode（不再等「保存配置」）；
 *   ② 主进程 applyRuntimeMode 负责 落盘 + 启停本机三端 + 换证书 + 重连；
 *   ③ 顺序不变量：切分布式**先换证书**（失败则一个字段都不改），切单机**先落盘**；
 *   ④ 控制器下发**不得**再改运行模式，保存载荷**不得**再带 SingleModeConfig；
 *   ⑤ 运行模式不参与「未保存修改」快照（否则控制器连不上时永远显示未保存）。
 *
 * 每条源码断言都配了"负向自检"，证明它真的会红（否则正则一改坏、正向静默全绿 = 没有护栏）。
 *
 * 运行：node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs \
 *        tests/singleModeConfigWiring.test.ts
 */
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFileSync } from 'node:fs'

const read = (rel: string): string => readFileSync(new URL(rel, import.meta.url), 'utf8')

const vue = read('../src/components/ScanSetting.vue')
const components = read('../electron/eleMain/components/index.ts')
const main = read('../electron/main.ts')
const preload = read('../electron/preload.ts')
const modeUtil = read('../src/components/js/utils/singleModeConfig.ts')

/**
 * 取某个函数/回调的函数体。
 *
 * 实现口径：从函数头切到**下一个顶格 `}` 行**（本工程里这些函数/回调都定义在模块顶层或
 * setup 顶层，闭合括号都顶格）。为什么不用"第一个 `{` 开始配对"：TypeScript 的参数对象类型
 * 与泛型返回值里都有 `{`（`rec: { mode?: unknown }`、`Promise<{ ok: boolean }>`），
 * 一配对就切到"签名里的类型字面量"上，断言会莫名其妙全红 —— 踩过。
 */
function fnBody(src: string, head: string): string {
  const start = src.indexOf(head)
  assert.ok(start >= 0, `找不到 ${head}`)
  const rest = src.slice(start)
  const end = rest.search(/\n\}(?:\)|;|,)?\s*\n/)
  assert.ok(end > 0, `${head} 的函数体没有找到顶格闭合括号`)
  return rest.slice(0, end + 2)
}

test('主进程：applyRuntimeMode 负责落盘 + 启停三端 + 换证书 + 重连', () => {
  assert.ok(components.includes("ipcMain.handle('components:apply-run-mode'"),
    '缺少 components:apply-run-mode IPC（设置页改了单选就没人管了）')
  const body = fnBody(components, 'async function applyRuntimeMode')
  for (const need of [
    'setYaml(RUN_MODE_KEY', 'setYaml(CONTROLLER_IP_KEY', 'setYaml(CONTROLLER_PORT_KEY',
    "setYaml('config.TcpSec.EnrollToken'", 'startLocalComponents', 'stopLocalComponents',
    'reenrollControllerRef', 'reconnectRef',
  ]) {
    assert.ok(body.includes(need), `applyRuntimeMode 缺少 ${need}`)
  }
  // 负向自检：同一判据必须能识别"只写盘、不启停三端"的旧实现
  const bad = "setYaml(RUN_MODE_KEY, 'single'); return { ok: true }"
  assert.ok(!bad.includes('startLocalComponents'), '护栏自检失败：判据识别不出"只写盘不生效"的实现')
})

test('主进程：顺序不变量（分布式先换证书、单机先落盘）', () => {
  const body = fnBody(components, 'async function applyRuntimeMode')
  const distIdx = body.indexOf("if (mode === 'distributed')")
  const singleMark = body.indexOf("setYaml(RUN_MODE_KEY, 'single')")
  assert.ok(distIdx >= 0 && singleMark > distIdx, 'applyRuntimeMode 必须按模式分支，且单机分支在分布式之后')
  const dist = body.slice(distIdx, singleMark)
  const reenrollIdx = dist.indexOf('await reenrollControllerRef(')
  const persistIdx = dist.indexOf("setYaml(RUN_MODE_KEY, 'distributed')")
  assert.ok(reenrollIdx >= 0 && persistIdx > reenrollIdx,
    '切分布式必须先换证书再落盘：证书拿不到时不能留下"已是 distributed 却连不上"的状态')
  const startIdx = body.indexOf('await startLocalComponents()')
  assert.ok(startIdx > singleMark,
    '切单机必须先落盘再拉起三端：中途崩溃/失败时下次启动仍按单机恢复')

  // 负向自检：把顺序反过来，同一判据必须判红
  const reversed = "setYaml(RUN_MODE_KEY, 'distributed'); await reenrollControllerRef({});"
  const rp = reversed.indexOf('await reenrollControllerRef(')
  const rw = reversed.indexOf("setYaml(RUN_MODE_KEY, 'distributed')")
  assert.ok(!(rp >= 0 && rw > rp), '护栏自检失败：顺序判据识别不出"先落盘后换证书"')
})

test('主进程：stopAll 后的守护实例必须重建（否则切回单机一个都起不来）', () => {
  const stop = fnBody(components, 'function stopLocalComponents')
  assert.ok(stop.includes('supervisor = null'), 'stopLocalComponents 必须作废实例（stopAll 后 stopped 不可复位）')
  const start = fnBody(components, 'async function startLocalComponents')
  assert.ok(start.includes('createSupervisor()'), 'startLocalComponents 必须能重建守护实例')
  assert.ok(components.includes('function createSupervisor'), '缺少 createSupervisor 工厂')
  // 启动期与切换期必须走同一条拉起路径：分叉就会出现"启动能起来、切换起不来"
  assert.ok(/if \(!shouldAutoStartNodes\(runMode\)\)[\s\S]{0,900}startLocalComponents\(\)/.test(components),
    'initComponents 单机分支必须复用 startLocalComponents')
})

test('main.ts：换证书与重连是两条独立注入（顺序由 components 决定）', () => {
  assert.ok(main.includes('reenrollController: async ({ ip, port, token })'),
    'main.ts 未注入 reenrollController')
  assert.ok(main.includes('reconnect: () =>'), 'main.ts 未注入 reconnect')
  assert.ok(/reenrollController:[\s\S]{0,1200}registerGuiToController/.test(main),
    'reenrollController 必须调用 registerGuiToController（强制换证书）')
  // 负向自检：注入回调里若顺手 disconnect/connect，会把"先停三端再重连"的顺序打乱
  const reenrollBlock = main.slice(main.indexOf('reenrollController: async'), main.indexOf('reconnect: () =>'))
  assert.ok(!/tcpClient\.(disconnect|connect)\(\)/.test(reenrollBlock),
    'reenrollController 不得自己触发连接动作（顺序必须由 components/index.ts 控制）')
})

test('设置页：单选改动立即生效，地址改动立即落盘', () => {
  assert.ok(/@change="applyRunModeNow"/.test(vue), '单选必须 @change="applyRunModeNow"（改动即生效）')
  assert.ok(vue.includes(':disabled="switchingMode || registering"'), '切换在途必须禁用单选（并发切换会交错启停）')
  const body = fnBody(vue, 'async function applyRunModeNow')
  assert.ok(body.includes('componentsApplyRunMode'), 'applyRunModeNow 必须调用 components:apply-run-mode')
  assert.ok(body.includes('refreshLocalRuntimeConfig'),
    '切换结束后必须按落盘值回显（失败时界面不能停在用户点的那一项）')
  // 死锁护栏：切分布式缺口令时必须**保留**单选并露出注册表单（pendingDistributed），
  // 否则单选被回退、口令输入框随之消失，用户再也没有入口完成切换。
  assert.ok(body.includes('pendingDistributed.value = true'),
    '切分布式失败/缺口令时必须置 pendingDistributed（保住入口）')
  assert.ok(/v-if="set\.SingleModeConfig\.RunMode === 'distributed' \|\| pendingDistributed"/.test(vue),
    '注册表单必须在 pendingDistributed 时也显示')
  assert.ok(/@change="saveControllerAddr"/.test(vue), '控制器地址/端口必须 @change 落盘')
  const addr = fnBody(vue, 'function saveControllerAddr')
  assert.ok(addr.includes('componentsSetControllerConn'), 'saveControllerAddr 必须调用 components:set-controller-conn')
})

test('设置页：控制器下发不得再改运行模式（否则旧值会把用户选择打回）', () => {
  const body = fnBody(vue, 'function applyRemoteConfig')
  assert.ok(!/set\.SingleModeConfig\.(RunMode|ControllerConnectionIP|ControllerConnectionPort)\s*=/.test(body),
    'applyRemoteConfig 不得再用控制器值覆盖运行模式/控制器地址')
  assert.ok(!body.includes('resolveBootstrapSingleModeConfig'),
    '控制器下发路径不得再走 resolveBootstrapSingleModeConfig')
  // 负向自检：同一判据必须能识别"用控制器值覆盖"的坏实现
  const bad = 'function applyRemoteConfig(c){ set.SingleModeConfig.RunMode = c.RunMode }'
  assert.ok(/set\.SingleModeConfig\.(RunMode|ControllerConnectionIP|ControllerConnectionPort)\s*=/.test(bad),
    '护栏自检失败：判据识别不出"控制器覆盖运行模式"的写法')
})

test('设置页：保存载荷不得再带 SingleModeConfig（本机配置不提交控制器）', () => {
  const body = fnBody(vue, 'async function saveNodeConfig')
  assert.ok(/delete payloadSet\.SingleModeConfig/.test(body),
    'setGuiConfig 载荷必须剔除 SingleModeConfig')
  assert.ok(!/TcpSend\.Data = toRaw\(set\)/.test(body),
    '不能直接把整份 set 当载荷（会把 SingleModeConfig 一起提交）')
  // 附带的真机事故：控制器未连时提交 API 设置会干等 5s 并报"控制器版本过旧"
  assert.ok(/if \(tcpOnline\.value\)[\s\S]{0,300}saveSvcConfig/.test(body),
    '控制器未连接时不得提交 API 服务配置（会超时并抛出误导性错误）')
  // 负向自检
  const bad = 'TcpSend.Data = toRaw(set);'
  assert.ok(!/delete payloadSet\.SingleModeConfig/.test(bad), '护栏自检失败：判据识别不出整份提交的写法')
})

test('设置页：运行模式不参与「未保存修改」快照', () => {
  const collect = fnBody(vue, 'function collectEditableConfig')
  assert.ok(!/RunMode|ControllerConnectionIP|ControllerConnectionPort/.test(collect),
    'collectEditableConfig 不得采集运行模式/控制器地址（控制器连不上时会永远显示"未保存"）')
  const apply = fnBody(vue, 'function applyEditableConfig')
  assert.ok(!/set\.SingleModeConfig/.test(apply),
    'applyEditableConfig（撤销修改）不得还原运行模式（它是本机设置、改动即落盘）')
  // 负向自检
  const bad = 'RunMode: set.SingleModeConfig.RunMode,'
  assert.ok(/RunMode/.test(bad), '护栏自检失败：判据失效')
})

test('设置页：挂载时读本机配置，且旧接口 componentsSetRunMode 已移除', () => {
  const mounted = fnBody(vue, 'onMounted(async () =>')
  assert.ok(mounted.includes('refreshLocalRuntimeConfig'), '挂载时必须读本机运行模式配置')
  assert.ok(!vue.includes('componentsSetRunMode'), '旧接口 componentsSetRunMode 必须移除（只写盘不生效）')
  assert.ok(!components.includes("'components:set-run-mode'"), '主进程不得再注册只写盘的 set-run-mode')
  assert.ok(!preload.includes('componentsSetRunMode'), 'preload 不得再暴露 componentsSetRunMode')
  assert.ok(preload.includes('componentsApplyRunMode'), 'preload 未暴露 componentsApplyRunMode')
  // 归一化模块里"控制器 vs 本机仲裁"的旧函数必须删掉（留着就会有人再接回去）
  assert.ok(!modeUtil.includes('resolveBootstrapSingleModeConfig'),
    'singleModeConfig.ts 的 resolveBootstrapSingleModeConfig 必须删除（已无控制器仲裁）')
})

test('注册到控制器 = 切到分布式（同一条路径，不得另起一套启停逻辑）', () => {
  assert.ok(/ipcMain\.handle\('components:register-controller'[\s\S]{0,600}applyRuntimeMode\(\{ \.\.\.rec, mode: 'distributed' \}\)/.test(components),
    '注册 IPC 必须复用 applyRuntimeMode')
  const reg = fnBody(vue, 'async function registerToController')
  assert.ok(reg.includes('componentsApplyRunMode'), '渲染层注册按钮必须走 apply-run-mode')
})

/**
 * enrollToken 回显是否被"仅分布式"守住：回显**恰好一处**，且其上方几行内出现
 * `runMode === 'distributed'` 判定。抽成函数是为了负向自检能用同一判据 —— 否则
 * 正则一改坏、正向静默全绿 = 实际上没有护栏。
 */
function tokenEchoGuarded(body: string): boolean {
  const hits = body.match(/registerToken\.value = local\.enrollToken/g) || []
  if (hits.length !== 1) return false
  const at = body.indexOf('registerToken.value = local.enrollToken')
  const near = body.slice(0, at).split('\n').slice(-4).join('\n')
  return /local\.runMode === 'distributed'/.test(near)
}

test('设置页：注册口令只在分布式模式回显（单机模式填的是本机自举令牌）', () => {
  const body = fnBody(vue, 'async function refreshLocalRuntimeConfig')
  // 单机模式下 config.TcpSec.EnrollToken 是本机控制器自举出来的 tss1_… 令牌，填进
  // "远程控制器注册口令"框只会让用户拿它去注册必然 403 的控制器 —— 看起来像
  // "口令明明填了却注册失败"，实际是自己家的令牌。
  assert.ok(tokenEchoGuarded(body),
    'enrollToken 回显必须恰好一处，且由 runMode === "distributed" 守住')
  // 负向自检：同一判据必须能识别"无条件回显"的坏实现
  assert.ok(!tokenEchoGuarded('const local = x\nregisterToken.value = local.enrollToken\n'),
    '护栏自检失败：判据识别不出无条件回显的写法')
  // 反向自检：另起一处无条件回显也要判红（把条件绕过去就没人管了）
  assert.ok(!tokenEchoGuarded(
    "if (local.runMode === 'distributed') { registerToken.value = local.enrollToken }\n" +
    'registerToken.value = local.enrollToken\n'),
    '护栏自检失败：判据数不出"多处回显"')
})
