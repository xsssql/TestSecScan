/**
 * installerUpgradeFlow.test.ts —— 安装版「先安装 → 装完核对 → 按需分发」的护栏（2026-11-13）
 *
 * 这轮改动全是**时序**问题，构建/类型检查都查不出来（顺序错了照样能跑，只是行为错），
 * 所以用源码锚点把"顺序"本身钉死：
 *
 *   1. applyUpdate 里安装版分支必须在 waitControllerBatchReady **之前**并直接 return
 *      —— 否则又会回到"还没装就让控制器下发到各节点"（用户报障的原始现象）；
 *   2. applyInstaller 必须把安装包复制到 %TEMP% 再运行（安装根里的 setup.exe 会被
 *      卸载器的 RMDir /r $INSTDIR 清掉 → uninstallFailed: 2）；
 *   3. installer.nsh 必须结束 GUI 进程、覆盖 customCheckAppRunning、在卸载前清残留；
 *   4. postInstall 的版本判定/节点重启选择（纯函数，直接跑）。
 *
 * 运行（需要解析钩子）：
 *   node --experimental-strip-types --experimental-loader ./tests/esmTsResolveHook.mjs \
 *        tests/installerUpgradeFlow.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  nodesToRestart, readPostInstall, writePostInstall, clearPostInstall, postInstallPath,
  readInstallerLogTail,
} from '../electron/eleMain/update/postInstall.ts'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const UPDATER = path.join(ROOT, 'electron/eleMain/update/updater.ts')
const IPC = path.join(ROOT, 'electron/eleMain/update/ipcUpdate.ts')
const NSH = path.join(ROOT, 'build/installer.nsh')

function read(p: string): string {
  return fs.readFileSync(p, 'utf-8')
}

/** 剥掉 `//` 行注释（"禁止/必须"类断言先剥注释，否则注释里的示例文字会骗过检查） */
function stripLineComments(src: string): string {
  return src
    .split(/\r?\n/)
    .map((line) => {
      const i = line.indexOf('//')
      return i >= 0 ? line.slice(0, i) : line
    })
    .join('\n')
}

/** 取两个锚点之间的代码（anchor 必须唯一，否则抛） */
function between(src: string, start: string, end: string): string {
  const a = src.indexOf(start)
  assert.ok(a >= 0, `找不到起始锚点：${start}`)
  assert.equal(src.indexOf(start, a + 1), -1, `起始锚点不唯一：${start}`)
  const b = src.indexOf(end, a + start.length)
  assert.ok(b > a, `找不到结束锚点：${end}`)
  return src.slice(a + start.length, b)
}

// ---------------------------------------------------------------------------
// 1. 顺序：安装版先安装，且不等待控制器批次
// ---------------------------------------------------------------------------

test('applyUpdate：安装版分支在控制器批次之前，且该分支内不等待 apply-gui', () => {
  const src = stripLineComments(read(UPDATER))
  const body = between(src, 'export async function applyUpdate(', '\n}')

  const installerAt = body.indexOf("pkg.form === 'installer'")
  const batchAt = body.indexOf('waitControllerBatchReady(pkg, cfg)')
  assert.ok(installerAt > 0, 'applyUpdate 里必须显式区分安装版')
  assert.ok(batchAt > 0, '免安装版仍要等控制器批次（不要顺手删掉）')
  assert.ok(installerAt < batchAt, '安装版分支必须排在控制器批次之前（先安装）')

  // 安装版分支内部不得再出现批次等待（负向：把 wait 挪进来就会红）
  const quitAt = body.indexOf('d.requestQuit()', installerAt)
  assert.ok(quitAt > installerAt, '安装版分支必须以 requestQuit 收尾')
  const installerBlock = body.slice(installerAt, quitAt)
  assert.ok(!installerBlock.includes('waitControllerBatchReady'),
    '安装版分支里不得等待控制器批次：那时新版本还没装上，没有包可以下发')
  assert.ok(installerBlock.includes('applyInstaller('), '安装版分支必须调用 applyInstaller')
})

// ---------------------------------------------------------------------------
// 2. applyInstaller：复制到 %TEMP%、写标记、手动弹向导 / 自动静默（2026-11-14）
// ---------------------------------------------------------------------------

test('applyInstaller：安装包在 %TEMP% 运行，并写安装路径提示与装完核对标记', () => {
  const src = stripLineComments(read(UPDATER))
  const body = between(src, 'async function applyInstaller(', '\n}')

  assert.ok(/os\.tmpdir\(\)/.test(body), '安装包必须先复制到 os.tmpdir()：安装根会被卸载器整体清空')
  assert.ok(/copyFileSync\(setupPath,\s*tmpSetup\)/.test(body), '必须把下载的安装包复制成 tmpSetup')
  assert.ok(body.includes("'--updated'"), '必须带 --updated（静默升级跳过运行中提示与目录页）')
  assert.ok(body.includes('writeInstallRootHint('), '必须写「原安装路径」提示文件（装回原路径）')
  assert.ok(body.includes('writePostInstall('), '必须写装完核对标记（新 GUI 启动后据此核对分发）')
  assert.ok(body.includes('SetupPath'), '标记必须带 SetupPath（自愈重弹向导要用，见 postInstall.ts）')
  assert.ok(/dirname\(process\.execPath\)/.test(body), '原安装路径 = 当前 exe 所在目录')
  assert.ok(body.includes('sha256File('), '运行前必须校验安装包 hash')
})

test('applyInstaller：手动弹向导 / 自动静默，启动统一走 cmd start（断父子链 + UAC 兼容）', () => {
  const src = stripLineComments(read(UPDATER))
  const body = between(src, 'async function applyInstaller(', '\n}')

  // 两种形态的参数（2026-11-14）：
  //   manual → ['--updated']（无 /S：NSIS 向导可见）
  //   auto   → ['/S', '--updated', '--force-run']（assisted 模板静默下只有 isForceRun 才自动拉起新 GUI）
  assert.ok(/silent\s*=\s*source\s*===\s*'auto'/.test(body), '必须按触发来源区分静默/向导')
  assert.ok(/const args = silent \? \['\/S', '--updated', '--force-run'\] : \['--updated'\]/.test(body),
    'manual 参数不得含 /S；auto 必须是 /S + --updated + --force-run（缺 --force-run 静默装完不会拉起新 GUI）')

  // 启动统一经 cmd /c start：ShellExecute 语义（未提权触发 UAC）+ 断一层父子链
  // （防 NSIS 清场 taskkill 沿进程树把安装器自己带走）
  // ★ 必须 windowsVerbatimArguments：Node 会把内嵌引号转义成 \"，cmd.exe 不认，start 静默失败
  assert.ok(/spawn\('cmd\.exe', \[rawCmdLine\], \{[\s\S]*?windowsVerbatimArguments: true/.test(body),
    '必须经 cmd /s /c start + windowsVerbatimArguments 启动安装器（参数数组形式会被 Node 转义坏；verbatim 必须单元素数组，spawn 不接受字符串 args）')
  assert.ok(/start "" "\$\{tmpSetup\}"/.test(body), 'start 命令必须带空标题参数 ""（路径含空格时标题会被误吃）')
  assert.ok(!/spawn\(tmpSetup,/.test(body), '不得直接 spawn setup.exe（requireAdministrator 会报 740，且仍是 GUI 子进程）')
})

test('applyUpdate 调用点：IPC 是 manual，后台自动安装是 auto', () => {
  const ipc = stripLineComments(read(IPC))
  assert.ok(ipc.includes("applyUpdate(pkg, downloadedPath, 'manual')"),
    'update:apply（用户点「立即升级」）必须传 manual → 弹安装向导')

  const src = stripLineComments(read(UPDATER))
  assert.ok(src.includes("applyUpdate(pkg, dl.path, 'auto')"),
    'autoInstall 后台路径必须传 auto → 静默安装')
})

// ---------------------------------------------------------------------------
// 3. installer.nsh：进程清场与卸载前清残留
// ---------------------------------------------------------------------------

test('installer.nsh：结束 GUI 进程 + 覆盖 customCheckAppRunning + 卸载前清残留', () => {
  const src = read(NSH)

  // GUI 主进程必须被结束（默认模板只认 APP_EXECUTABLE_FILENAME 且只优雅退出）
  assert.ok(src.includes('${APP_EXECUTABLE_FILENAME}'), '必须按 APP_EXECUTABLE_FILENAME 结束 GUI 进程')
  assert.ok(/taskkill \/F \/T \/IM/.test(src), '必须用 taskkill 强杀进程树（提权进程 Stop-Process 杀不掉）')

  // ★ 2026-11-14 自杀修复：静默升级时安装器是 GUI 的子进程，GUI 镜像绝不能带 /T ——
  //   /T 沿进程树会把刚 spawn 出来的本安装器一起杀掉（表现为「窗口消失后安装器无踪迹」3/3 复现）
  const killAll = between(src, '!macro TssKillAll', '!macroend')
  assert.ok(/TssKillImageNoTree "\$\{APP_EXECUTABLE_FILENAME\}"/.test(killAll),
    'TssKillAll 杀 GUI 必须走不带 /T 的 TssKillImageNoTree')
  assert.ok(!killAll.includes('TssKillImage "${APP_EXECUTABLE_FILENAME}"'),
    'TssKillAll 不得对 GUI 镜像使用带 /T 的 TssKillImage（会杀掉安装器自己）')
  const noTree = between(src, '!macro TssKillImageNoTree', '!macroend')
  assert.ok(/taskkill \/F \/IM/.test(noTree), 'NoTree 变体必须存在且不带 /T')
  assert.ok(!/taskkill \/F \/T \/IM/.test(noTree), 'NoTree 变体不得带 /T')
  // 三端/更新器仍走带 /T 的强杀（它们不是安装器的父/子，杀树无害且更干净）
  for (const exe of ['TestSecController.exe', 'TestSecScanClient.exe', 'TestSecScanAiAgent.exe']) {
    assert.ok(killAll.includes(`TssKillImage "${exe}"`), `三端 ${exe} 仍必须按名强杀`)
  }

  // 覆盖默认检测：否则静默升级仍会弹「TestSecScan无法关闭」
  assert.ok(/!macro customCheckAppRunning/.test(src), '必须覆盖 customCheckAppRunning（静默升级不弹窗）')

  // 卸载前再杀一次 + 清残留：这正是 uninstallFailed: 2 的直接修复点
  const uninit = between(src, '!macro customUnInit', '!macroend')
  assert.ok(uninit.includes('TssKillAll'), 'customUnInit 必须再杀一次（老卸载器删文件之前）')
  assert.ok(uninit.includes('TssCleanResiduals'), 'customUnInit 必须清残留（锁文件会让 atomicRMDir Abort）')
  assert.ok(/RMDir \/r "\$INSTDIR\\\.update"/.test(uninit), '必须删掉 .update（里面可能躺着正在运行的安装包）')

  // 清残留必须覆盖更新器/替换中间产物
  const clean = between(src, '!macro TssCleanResiduals', '!macroend')
  for (const pat of ['.update\\*.exe', '*.trash.*', '*.new']) {
    assert.ok(clean.includes(pat), `TssCleanResiduals 必须清理 ${pat}`)
  }

  // 安装目录沿用：注册表是第一来源，提示文件兜底
  assert.ok(/!macro customInit[\s\S]*TssApplyInstallRootHint[\s\S]*!macroend/.test(src),
    'customInit 必须先应用「原安装路径」提示')
})

test('installer.nsh：安装阶段日志与安装结果回调（静默失败的唯一落盘证据）', () => {
  const src = read(NSH)

  assert.ok(/!define TSS_SETUP_LOG_FILE "\$TEMP\\TestSecScan-setup\.log"/.test(src),
    '必须定义安装日志文件路径（GUI postInstall 读取它诊断静默失败）')
  assert.ok(/!macro TssLog _MSG/.test(src), '必须有 TssLog 日志宏')
  const initHook = between(src, '!macro customInit', '!macroend')
  assert.ok(initHook.includes('TssLog "install-start'), 'customInit 必须记 install-start（含模式/版本/目录）')
  assert.ok(initHook.includes('TssLog "pre-clean done'), 'customInit 必须记清场完成')
  assert.ok(/Function \.onInstSuccess[\s\S]*?TssLog "install-success[\s\S]*?FunctionEnd/.test(src),
    '必须有 .onInstSuccess 落盘 install-success')
  assert.ok(/Function \.onInstFailed[\s\S]*?TssLog "install-failed[\s\S]*?FunctionEnd/.test(src),
    '必须有 .onInstFailed 落盘 install-failed')
})

test('installer.nsh：必须带 UTF-8 BOM（NSIS 按 BOM 判定 include 文件编码）', () => {
  const buf = fs.readFileSync(NSH)
  assert.deepEqual([...buf.subarray(0, 3)], [0xef, 0xbb, 0xbf],
    '无 BOM 且含中文注释时 makensis 报 Bad text encoding —— 删 BOM 会让发版直接编不过')
})

test('installer.nsh 护栏自身可红：删掉 customCheckAppRunning 必须被检出', () => {
  const src = read(NSH).replace(/!macro customCheckAppRunning[\s\S]*?!macroend/, '')
  assert.ok(!/!macro customCheckAppRunning/.test(src), '负向用例构造失败（替换没生效）')
  // 与上面正向断言同一条件
  assert.equal(/!macro customCheckAppRunning/.test(src), false)
})

// ---------------------------------------------------------------------------
// 4. postInstall：标记与"该重启哪些节点"
// ---------------------------------------------------------------------------

test('post-install 标记：root 与 %TEMP% 双写，任一存活即可读到', () => {
  const tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-pi-'))
  const tempMarker = path.join(os.tmpdir(), 'post-install.json')
  try {
    clearPostInstall(tmpRoot)
    assert.equal(readPostInstall(tmpRoot), null, '没有标记时应返回 null')

    writePostInstall(tmpRoot, { Version: '1.4.6', Form: 'installer', At: '2026-11-13T00:00:00Z' })
    assert.ok(fs.existsSync(postInstallPath(tmpRoot)), 'root 下必须有标记')
    assert.ok(fs.existsSync(tempMarker), '%TEMP% 下必须有兜底标记')

    // 模拟"root 被安装器整体替换"：root 那份没了，仍能从 %TEMP% 读到
    fs.rmSync(postInstallPath(tmpRoot), { force: true })
    const st = readPostInstall(tmpRoot)
    assert.ok(st && st.Version === '1.4.6', 'root 标记丢失时必须回落到 %TEMP% 的副本')

    clearPostInstall(tmpRoot)
    assert.equal(readPostInstall(tmpRoot), null, '清理必须两处都清')
  } finally {
    clearPostInstall(tmpRoot)
    fs.rmSync(tmpRoot, { recursive: true, force: true })
  }
})

test('nodesToRestart：只重启真正收到新包的目标，且排除控制器自身', () => {
  const mk = (o: any) => ({
    component: 'scanner', target: 'node-1', targetName: 'n1', localPath: '', localSha256: '', localSize: 0,
    endExeSha256: '', endVersion: '', endEnabled: true, pendingSha256: '', pendingAt: '', appliedAt: '',
    status: 'consistent', message: '', pushedBytes: 0, ...o,
  })
  const items = [
    mk({ status: 'pushed', target: 'node-1' }),
    mk({ status: 'pending', target: 'node-2' }),
    mk({ status: 'consistent', target: 'node-3' }),
    mk({ status: 'lower-version', target: 'node-4' }),
    mk({ component: 'controller', status: 'pushed', target: 'node-5' }),
    mk({ component: 'aiagent', status: 'failed', target: '' }),
  ]
  const got = nodesToRestart({ at: '', manual: false, items, localDir: '', localDirSource: '' } as any)
  assert.deepEqual(got.map((i) => i.target), ['node-1', 'node-2'],
    '只重启 pushed/pending 且有 target 的扫描节点/AiAgent；控制器交给控制器自己重启')
})

// ---------------------------------------------------------------------------
// 5. 安装失败自愈（2026-11-14）：读安装器日志 + 第 2 次改弹向导 + 上限清标记
// ---------------------------------------------------------------------------

test('runInstallerPostInstall：版本不匹配时读日志、第 2 次改弹向导、上限清标记（源码锚点）', () => {
  const src = stripLineComments(
    read(path.join(ROOT, 'electron/eleMain/update/postInstall.ts')),
  )
  const body = between(src, 'export async function runInstallerPostInstall()', '\n}')
  const mismatch = between(body, 'if (st.Version && cur && st.Version !== cur) {', 'return { ran: true, ok: false, message: msg }')

  assert.ok(mismatch.includes('readInstallerLogTail()'),
    '版本不匹配必须读安装器日志尾部（把静默失败原因带出来）')
  assert.ok(mismatch.includes('attempts >= MAX_ATTEMPTS') && mismatch.includes('clearPostInstall(d.root)'),
    '达到上限必须清标记（否则每次启动都白跑）')
  assert.ok(/attempts >= 2 && st\.SetupPath/.test(mismatch) && mismatch.includes('relaunchInstallerWizard('),
    '第 2 次起且标记带 SetupPath 时必须改弹安装向导（自愈）')
  // 自愈重弹必须不带 /S（向导形态），由 relaunchInstallerWizard 统一实现
  const wizard = between(src, 'export function relaunchInstallerWizard', '\n}')
  assert.ok(/--updated/.test(wizard) && !/\/S/.test(wizard),
    'relaunchInstallerWizard 必须是向导形态（带 --updated、不带 /S）')
  assert.ok(/windowsVerbatimArguments: true/.test(wizard),
    'relaunchInstallerWizard 也必须用 windowsVerbatimArguments（同 updater.ts 的转义坑）')
})

test('readInstallerLogTail：UTF-16LE（Unicode NSIS）与 UTF-8 都能读，且只取尾部', () => {
  const tmpLog = path.join(os.tmpdir(), `tss-setup-log-${Date.now()}.log`)
  try {
    // UTF-16LE（无 BOM，Unicode NSIS FileWrite 的产物）
    const lines16 = ['[a] install-start mode=silent', '[b] pre-clean done', '[c] install-success']
    fs.writeFileSync(tmpLog, Buffer.from(lines16.join('\r\n') + '\r\n', 'utf16le'))
    let got = readInstallerLogTail(2, tmpLog)
    assert.ok(got.includes('[c] install-success') && got.includes('[b] pre-clean done') && !got.includes('[a]'),
      `UTF-16LE 日志必须能读且只取尾部（got=${got}）`)

    // UTF-8（ANSI 构建）
    fs.writeFileSync(tmpLog, Buffer.from(lines16.join('\r\n') + '\r\n', 'utf-8'))
    got = readInstallerLogTail(1, tmpLog)
    assert.ok(got.includes('install-success') && !got.includes('install-start'),
      `UTF-8 日志必须能读且只取尾部（got=${got}）`)

    // 文件不存在 → 空串（不抛）
    assert.equal(readInstallerLogTail(8, path.join(os.tmpdir(), `tss-nope-${Date.now()}.log`)), '')
  } finally {
    fs.rmSync(tmpLog, { force: true })
  }
})
