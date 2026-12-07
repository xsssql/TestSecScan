/**
 * tests/componentsExitSequence.test.ts —— GUI 退出序列护栏（2026-10-14 新增）
 *
 * 由来（用户实测报障）：单机模式退出 GUI 后，Linux 上控制器/扫描节点/AiAgent
 * 仍留在进程列表；并追问「点击托盘图标那个退出是否也发送退出指令」。
 *
 * 排查结论（固化为断言，防止回归）：
 *   ① 三条退出入口（托盘菜单 / 关于菜单 / 首启合规层）都必须走 `app.quit()` ——
 *      只有 app.quit 会触发 before-quit 退出序列（广播 ExitAllNodes + 收尾）；
 *      改成 `app.exit()` 会静默跳过全部清理，且**没有任何报错**。
 *   ② 托盘退出这一条链路成立的前提是：before-quit 触发时 TCP 仍连着 ⇒ 窗口关闭路径
 *      原先在 `closed` 回调里立刻 disconnect（广播被迫跳过），断链时机已后移至 will-quit。
 *   ③ 单机部署的退出序列不变量（每条都对应一类真实缺陷）：
 *      · 进入收尾后**无条件** preventDefault（旧代码只在"广播成功"分支 preventDefault，
 *        且收尾等待期内的第二次退出会把收尾链整段吞掉）；
 *      · stopAll 之后必须 forceCleanup（宽限复核升级强杀 + 本释放根路径扫描兜底）；
 *      · app.exit 必须有**硬时限兜底**（收尾链挂住也必须能退出）；
 *      · forceCleanup 只在单机模式执行（分布式下本根组件是用户手动运行的，不许误杀）。
 *   ④ 守护侧：`spawnOne` 的 stopped 守卫（防"退出后又把组件拉起来"）；
 *      路径匹配纯函数的行为（win/unix 路径形态、.old、(deleted)、异根、非组件名、排除自身）。
 *
 * 运行：node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs \
 *        tests/componentsExitSequence.test.ts
 */
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { test } from 'node:test'
import { matchRootComponentExe, sweepCandidates } from '../electron/eleMain/components/supervisor.ts'

const p = (rel: string): string =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')

const read = (rel: string): string => fs.readFileSync(p(rel), 'utf8')

/** 剥注释（等长空白替换，保持行号）后再做"源码形态"断言：说明性注释里必然会引用旧写法 */
function stripComments(src: string): string {
  return src
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))
}

// ── 源码快照（声明在所有用例之前；strip-types 下 const 有暂时性死区）──────────
const traySrc = read('../electron/eleMain/trayManager.ts')
const windowControlsSrc = read('../electron/eleMain/windowControls.ts')
const windowManagerSrc = read('../electron/eleMain/Windowmanager.ts')
const indexSrc = stripComments(read('../electron/eleMain/components/index.ts'))
const mainSrc = stripComments(read('../electron/main.ts'))
const supervisorSrc = read('../electron/eleMain/components/supervisor.ts')

// ───────────────────────── ① 三条退出入口：必须走 app.quit() ─────────────────────────

test('托盘菜单「退出」走 app.quit()（before-quit 序列的唯一起点；不得 app.exit 绕过）', () => {
  assert.match(
    traySrc,
    /labels\.exit[^}]*click:\s*\(\)\s*=>\s*\{\s*app\.quit\(\)/,
    '托盘「退出」必须调 app.quit()（app.exit 会跳过广播 ExitAllNodes 与收尾清理）',
  )
  assert.ok(
    !/labels\.exit[^}]*app\.exit\(/.test(traySrc),
    '托盘「退出」不得改走 app.exit（不触发 before-quit ⇒ 三端不会被停）',
  )
})

test('「关于 → 退出」与合规层「不同意并退出」同样走 app.quit()', () => {
  assert.match(
    windowManagerSrc,
    /label:\s*t\('MainGui\.Exit_App'[^}]*click:\s*\(\)\s*=>\s*app\.quit\(\)/s,
    '关于菜单「退出」必须调 app.quit()',
  )
  assert.match(
    windowControlsSrc,
    /ipcMain\.handle\('app:quit'[\s\S]{0,160}app\.quit\(\)/,
    '合规层 app:quit 必须调 app.quit()（该路径同样依赖 before-quit 停三端）',
  )
})

// ───────────────────────── ② 断链时机 + 僵尸窗口（窗口关闭路径也要能退） ─────────────────────────

test('TCP 断链后移到 will-quit（窗口关闭路径的 before-quit 仍能发 ExitAllNodes）', () => {
  const iClosed = mainSrc.indexOf("mainWindow.on('closed'")
  assert.ok(iClosed > 0, 'main.ts 应有 mainWindow 的 closed 回调')
  const closedSeg = mainSrc.slice(iClosed, iClosed + 900)
  assert.ok(
    !closedSeg.includes('tcpClient.disconnect()'),
    '窗口 closed 回调不得立刻断开 TCP —— 否则「关闭窗口」路径的退出序列拿到的是一条已断的连接，优雅退出广播被跳过',
  )
  assert.match(
    mainSrc,
    /app\.on\('will-quit'[\s\S]{0,200}tcpClient\.disconnect\(\)/,
    'TCP 断链必须收口到 will-quit（退出序列之后）',
  )
})

test('关闭主窗口必须销毁隐藏的取色窗口（否则 window-all-closed 永不触发 ⇒ 僵尸进程）', () => {
  // 由来（2026-10-14 实机报障）：点标题栏「关闭」后窗口没了，但 GUI + 控制器 + 扫描节点 +
  // AiAgent 全留在进程里；托盘退出却正常。根因：取色器窗口被"预创建 + 用后只 hide 不 destroy"，
  // 而 window-all-closed 按**全部（含隐藏）BrowserWindow** 计数 ⇒ 永不触发 ⇒ 不 app.quit()。
  const pickerSrc = read('../electron/eleMain/colorPicker.ts')
  assert.match(pickerSrc, /export function disposeColorPicker/, 'colorPicker 必须导出 disposeColorPicker')
  const pickerCode = stripComments(pickerSrc) // 只看代码：注释里解释"为什么不能 hide"属正常
  const i = pickerCode.indexOf('export function disposeColorPicker')
  const body = pickerCode.slice(i, i + 1400)
  assert.match(body, /\.destroy\(\)/, 'dispose 必须 destroy 窗口')
  assert.ok(
    !/\.hide\(\)/.test(body),
    'dispose 不得走 hide —— 只 hide 不解除 window-all-closed 的窗口计数，等于没修（事故原形态）',
  )
  // main.ts 的 closed 回调必须调用它（唯一解除窗口计数、让 window-all-closed 能触发的时机）
  const iClosed = mainSrc.indexOf("mainWindow.on('closed'")
  const seg = mainSrc.slice(iClosed, iClosed + 900)
  assert.match(seg, /disposeColorPicker\(\)/, '主窗口 closed 必须调用 disposeColorPicker')
})

// ───────────────────────── ③ 单机退出序列不变量 ─────────────────────────

test('退出序列：单机才广播 ExitAllNodes，且收尾链以 forceCleanup + app.exit 收口', () => {
  assert.match(indexSrc, /sendCommandRef\?\.\('ExitAllNodes',\s*'1'\)/, '单机部署必须广播 ExitAllNodes')
  assert.match(indexSrc, /finalizeComponentsExit/, '缺少收尾链函数')
  assert.match(indexSrc, /supervisor\?\.forceCleanup\(\)/, '收尾链必须调 forceCleanup（强杀复核 + 路径扫描兜底）')
  assert.match(indexSrc, /setTimeout\(\(\) => app\.exit\(0\)/, '缺少 app.exit 硬时限兜底（收尾链挂住也必须能退出）')
})

test('收尾开始后无条件 preventDefault（旧形态：只有 sent 分支才 preventDefault ⇒ 收尾链可能被整段吞掉）', () => {
  const iSent = indexSrc.indexOf('const sent = !!sendCommandRef')
  assert.ok(iSent > 0, '找不到单机广播分支')
  const iGuard = indexSrc.indexOf('event.preventDefault()', iSent)
  const iTimer = indexSrc.indexOf('finalizeComponentsExit()', iSent)
  assert.ok(iGuard > iSent, '单机分支必须调用 event.preventDefault()')
  assert.ok(iGuard < iTimer, 'preventDefault 必须在进入收尾链之前（先压住退出，再走清理）')
  // 收尾链不得再按 sent 分叉（旧形态 `if (sent) {...} else { stopAll }`）：
  // 广播成败只影响宽限时长，**不影响是否收尾** —— 这条是"回到旧写法"的直接判据
  assert.match(indexSrc, /const grace = sent \? 2000 : 600/, '收尾链必须无条件执行（宽限时长可按广播成败取 2s/0.6s）')
  // 压住"收尾期内再次触发的退出"（否则第二次退出会立刻放行、把收尾链吞掉）——
  // 但**只压收尾链在飞的那段**：跳过拉起/分布式没有收尾链，压住会卡在"退不下去"
  assert.match(
    indexSrc,
    /if\s*\(exitChainActive\)\s*\{\s*event\.preventDefault\(\)/,
    '收尾链在飞时必须继续压住后续 before-quit',
  )
  assert.match(
    indexSrc,
    /if\s*\(quitSequenceStarted\)\s*return/,
    '无收尾链的路径（跳过拉起/分布式）不得压重复退出（压住但无人收尾 ⇒ 退不下去）',
  )
})

test('调试/开发态跳过、分布式模式：只 stopAll 本端，不广播、不跑 forceCleanup', () => {
  const iSkip = indexSrc.indexOf('if (skipComponents || runMode !==')
  const iNext = indexSrc.indexOf('const sent =', iSkip)
  assert.ok(iSkip > 0 && iNext > iSkip, '找不到"跳过拉起/分布式"分支边界')
  // 按**下一分支起点**取片（不用固定字符窗口：注释/格式变化会把断言挤出窗口 → 假红/假绿）
  const seg = indexSrc.slice(iSkip, iNext)
  assert.match(seg, /stopAll\(\)/, '跳过/分布式分支必须 stopAll 清本端')
  assert.ok(!seg.includes('ExitAllNodes'), '跳过/分布式分支不得广播 ExitAllNodes')
  assert.ok(!seg.includes('forceCleanup'), '跳过/分布式分支不得跑 forceCleanup（分布式下本根进程是用户手动运行的）')
})

// ───────────────────────── ④ 守护侧不变量 ─────────────────────────

test('spawnOne 必须有 stopped 守卫（退出收尾开始后不得再拉起组件）', () => {
  const i = supervisorSrc.indexOf('private spawnOne(')
  assert.ok(i > 0, '找不到 spawnOne')
  const seg = supervisorSrc.slice(i, i + 900)
  assert.match(seg, /if \(this\.stopped\)/, 'spawnOne 缺少 stopped 守卫：退出期间会被 start() 的循环继续拉起（残留一套组件）')
})

test('forceCleanup：只按活动句柄升级强杀 + 路径扫描用本释放根 + 排除自身', () => {
  const i = supervisorSrc.indexOf('async forceCleanup(')
  assert.ok(i > 0, '找不到 forceCleanup')
  const seg = supervisorSrc.slice(i, i + 1400)
  assert.match(seg, /this\.procs\.get\(name\)\?\.pid/, '升级强杀必须只认活动句柄（不得用可能过期/被回收改配的 statusMap.pid）')
  assert.ok(!/statusMap/.test(seg), '升级强杀路径不得回退用 statusMap 的 pid（死后被系统回收改配 ⇒ 误杀无关进程）')
  assert.match(seg, /sweepCandidates\(procs, this\.root, process\.pid\)/, '路径扫描必须按本释放根匹配并排除自身进程')
  assert.match(seg, /isPidAlive\(pid\)/, '升级前必须复核存活（宽限后已退出的不再动作）')
})

// ───────────────────────── ⑤ 路径匹配纯函数（行为断言） ─────────────────────────

test('matchRootComponentExe：win/unix 形态、.old/.trash 转生、"(deleted)"、异根与非组件名', () => {
  const R = 'Q:/root/TestSecScanGui'
  const RW = 'C:\\root\\TestSecScanGui'
  const cases: Array<[string, string, string, string | null]> = [
    ['Q:/root/TestSecScanGui/Controller/TestSecController', 'linux', R, 'controller'],
    ['Q:/root/TestSecScanGui/Controller/TestSecController.exe', 'win32', R, 'controller'],
    ['C:\\root\\TestSecScanGui\\Controller\\TestSecController.exe', 'win32', RW, 'controller'],
    ['C:\\root\\TestSecScanGui\\Controller\\TESTSECCONTROLLER.EXE', 'win32', RW, 'controller'],
    ['Q:/root/TestSecScanGui/Controller/TestSecController (deleted)', 'linux', R, 'controller'],
    ['Q:/root/TestSecScanGui/Controller/TestSecController.old', 'linux', R, 'controller'],
    ['Q:/root/TestSecScanGui/Controller/TestSecController.old.1728', 'linux', R, 'controller'],
    // 2026-11-10 起自替换临时名改为 .trash.<时间戳>，仍须识别（否则残留旧进程漏清理）
    ['Q:/root/TestSecScanGui/Controller/TestSecController.trash.1728000000000000000', 'linux', R, 'controller'],
    ['C:\\root\\TestSecScanGui\\ScanNode\\TestSecScanClient.exe.trash.1728', 'win32', RW, 'scanner'],
    ['Q:/root/TestSecScanGui/ScanNode/TestSecScanClient', 'linux', R, 'scanner'],
    ['Q:/root/TestSecScanGui/AiAgent/TestSecScanAiAgent.exe.old', 'linux', R, 'aiagent'],
    ['Q:/root/TestSecScanGui/Controller/sub/TestSecController', 'linux', R, null],
    ['Q:/root/OtherDeploy/Controller/TestSecController', 'linux', R, null],
    ['Q:/root/TestSecScanGui/TestSecController', 'linux', R, null],
    ['Q:/root/TestSecScanGui/Controller/testseccontroller', 'linux', R, null],
    ['Q:/root/TestSecScanGui/ScanNode/TestSecController', 'linux', R, null],
  ]
  for (const [exe, platform, root, want] of cases) {
    assert.equal(matchRootComponentExe(exe, root, platform), want, `${platform} | ${exe} 应匹配 ${want}`)
  }
})

test('sweepCandidates：只命中本根三端、排除自身与非法项', () => {
  const R = 'Q:/root/TestSecScanGui'
  const list = [
    { pid: 10, exe: 'Q:/root/TestSecScanGui/Controller/TestSecController' },
    { pid: 11, exe: 'Q:/root/TestSecScanGui/ScanNode/TestSecScanClient' },
    { pid: 12, exe: 'Q:/root/TestSecScanGui/AiAgent/TestSecScanAiAgent' },
    { pid: 13, exe: 'Q:/root/OtherDeploy/Controller/TestSecController' },
    { pid: 999, exe: 'Q:/root/TestSecScanGui/Controller/TestSecController' }, // 自身
    { pid: 0, exe: 'Q:/root/TestSecScanGui/Controller/TestSecController' },   // 非法 pid
    { pid: 14, exe: '' },
  ]
  const got = sweepCandidates(list, R, 999, 'linux')
  assert.deepEqual(
    got.map((x) => `${x.pid}:${x.name}`),
    ['10:controller', '11:scanner', '12:aiagent'],
    '扫描命中集合不对（多杀/漏杀都会造成事故）',
  )
})
