/**
 * tests/execPermissions.test.ts —— Unix 可执行位 / Linux SUID 沙箱 / 桌面项 / zip 权限位（2026-10-09）
 *
 * 由来（用户实机报障）：
 *   Linux 免安装包解压后 —— 三端没有 +x（GUI 报"可执行文件缺失"）、主程序要手动 chmod，
 *   `chrome-sandbox` 即使 `chmod 4755` 也没用（属主不是 root），Chromium 直接
 *   `FATAL:setuid_sandbox_host.cc(157)` + `Trace/breakpoint trap(吐核)`。
 *
 * 本文件钉四层：
 *   ① 打包侧（zip 外部属性）—— 权限位在**打包**这一步就必须写对，运行期只是补救；
 *   ② 运行期自愈（补 +x / 状态判定 / 修复命令）—— 决策是纯函数，逐条钉住；
 *   ③ 桌面项（双击可用，不需要 root）；
 *   ④ **接线护栏**：主进程/释放/守护/pack-portable/package.json/启动器之间的一致性
 *      —— 这几处"少接一根线"都不会报错，只会在用户机器上表现为"跑不起来"。
 *
 * 运行：node --experimental-strip-types tests/execPermissions.test.ts
 */
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { test } from 'node:test'
import {
  COMPONENT_EXE_REL,
  DESKTOP_NAME,
  LAUNCHER_NAME,
  SANDBOX_HELPER,
  applyUnixRuntimeFixes,
  desktopEntry,
  desktopFileName,
  ensureExecutable,
  installDesktopEntry,
  needsExecBit,
  readSandboxState,
  sandboxFixCommand,
  sandboxStateFromStat,
} from '../electron/eleMain/execPermissions.ts'
import { createZip, zipExternalAttrs } from '../electron/eleMain/zipPack.ts'
import { unixFileMode } from '../electron/eleMain/update/zipStream.ts'
import {
  GUI_EXEC_NAME,
  LINUX_DESKTOP_NAME,
  LINUX_LAUNCHER_NAME,
  missingExecutableEntries,
  modeForEntry,
  needsUnixModes,
} from '../scripts/lib/portableExecModes.mjs'

const p = (rel: string): string =>
  new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const read = (rel: string): string => fs.readFileSync(p(rel), 'utf8')

/**
 * 剥掉 JS 注释（**等长空白替换**：行号不漂）。
 *
 * ★ 为什么必须有（本轮反向验证抓到）：护栏断言"某个调用出现了几次"时，若被注入的坏代码是
 *   `// ensureExecutable(v.targetPath)`（注释掉），正则照样命中 ⇒ **护栏自我满足、注入 bug 全绿**。
 *   仓库里已有同款教训（文档同步规则「陷阱二十 20.13」）：**凡源码通配匹配类护栏都要先剥注释**。
 */
const stripComments = (src: string): string =>
  src
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length))

// 源码快照声明在所有用例之前（const 暂时性死区：放到用例后面会在前面就被引用）
const mainTs = read('../electron/main.ts')
const releaseTs = read('../electron/eleMain/components/release.ts')
const supervisorTs = read('../electron/eleMain/components/supervisor.ts')
const packPortable = read('../scripts/pack-portable.mjs')
const pkgJson = JSON.parse(read('../package.json')) as any
const launcher = read('../build/linux/testsecscan.sh')
const launcherReadme = read('../build/linux/README.txt')
const shippedDesktop = read('../build/linux/testsecscan.desktop')
// 接线断言一律用**剥注释后**的代码（见 stripComments 注释）
const mainCode = stripComments(mainTs)
const releaseCode = stripComments(releaseTs)
const supervisorCode = stripComments(supervisorTs)

/** 解析 zip 中央目录（只为断言权限位，与产品实现解耦） */
interface ZipCentralEntry {
  name: string
  /** 低字节=版本，高字节=宿主系统（3=Unix） */
  versionMadeBy: number
  externalAttrs: number
}

function readCentralEntries(buf: Buffer): ZipCentralEntry[] {
  const eocd = buf.length - 22
  assert.equal(buf.readUInt32LE(eocd), 0x06054b50, 'EOCD 签名不对（zip 结构被改坏了？）')
  const count = buf.readUInt16LE(eocd + 10)
  let off = buf.readUInt32LE(eocd + 16)
  const out: ZipCentralEntry[] = []
  for (let i = 0; i < count; i++) {
    assert.equal(buf.readUInt32LE(off), 0x02014b50, `第 ${i} 个中央目录条目的签名不对`)
    const nameLen = buf.readUInt16LE(off + 28)
    const extraLen = buf.readUInt16LE(off + 30)
    const commentLen = buf.readUInt16LE(off + 32)
    out.push({
      name: buf.subarray(off + 46, off + 46 + nameLen).toString('utf8'),
      versionMadeBy: buf.readUInt16LE(off + 4),
      externalAttrs: buf.readUInt32LE(off + 38),
    })
    off += 46 + nameLen + extraLen + commentLen
  }
  return out
}

/** 造一个临时"解包根"，用完删掉 */
function makeFakeUnpacked(): string {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-exec-'))
  for (const rel of Object.values(COMPONENT_EXE_REL)) {
    const f = path.join(dir, ...rel.split('/'))
    fs.mkdirSync(path.dirname(f), { recursive: true })
    fs.writeFileSync(f, 'binary')
  }
  fs.writeFileSync(path.join(dir, 'testsecscan'), 'gui-binary')
  return dir
}

// ───────────────── ① 打包侧：zip 必须写入 Unix 权限位 ─────────────────

test('createZip 带 mode 时写入 Unix 外部属性（含 setuid），并标"Unix 宿主"', () => {
  const zip = createZip([
    { name: 'testsecscan', content: Buffer.from('bin'), mode: 0o755 },
    { name: 'Controller/TestSecController', content: Buffer.from('bin'), mode: 0o755 },
    { name: SANDBOX_HELPER, content: Buffer.from('helper'), mode: 0o4755 },
    { name: 'resources/app.asar', content: Buffer.from('asar'), mode: 0o644 },
  ])
  const ents = readCentralEntries(zip)
  const by = new Map(ents.map((e) => [e.name, e]))

  for (const name of ['testsecscan', 'Controller/TestSecController', 'resources/app.asar', SANDBOX_HELPER]) {
    assert.equal((by.get(name) as ZipCentralEntry).versionMadeBy >> 8, 3,
      `${name} 必须标成 Unix 宿主（否则解压端不会去读外部属性 —— 权限位等于没写）`)
  }
  assert.equal((by.get('testsecscan') as ZipCentralEntry).externalAttrs, zipExternalAttrs(0o755))
  assert.equal((by.get('testsecscan') as ZipCentralEntry).externalAttrs >>> 16, 0o100755,
    '外部属性高 16 位应为 S_IFREG|0o755')
  assert.equal((by.get(SANDBOX_HELPER) as ZipCentralEntry).externalAttrs >>> 16, 0o104755,
    'chrome-sandbox 必须带 setuid 位（0o4755）')
})

test('createZip 不带 mode 时保持历史字节（WASM 上传那条路径不受影响）', () => {
  const zip = createZip([{ name: 'a.txt', content: Buffer.from('x') }])
  const [e] = readCentralEntries(zip)
  assert.equal(e.versionMadeBy, 20, '无权限位时"version made by"应保持 MS-DOS 值 20')
  assert.equal(e.externalAttrs, 0, '无权限位时外部属性应为 0（与改动前一致）')
})

test('modeForEntry：三端/主程序/更新器/脚本/沙箱各自的权限位（Windows 构建机也能判对）', () => {
  // ★ 关键：构建机可能是 Windows（statSync 恒 0o666），所以这些必须**按名字**判
  assert.equal(modeForEntry('Controller/TestSecController'), 0o755)
  assert.equal(modeForEntry('ScanNode/TestSecScanClient'), 0o755)
  assert.equal(modeForEntry('AiAgent/TestSecScanAiAgent'), 0o755)
  assert.equal(modeForEntry('TestSecScanUpdater'), 0o755)
  assert.equal(modeForEntry(LINUX_LAUNCHER_NAME), 0o755)
  assert.equal(modeForEntry(GUI_EXEC_NAME), 0o755)
  assert.equal(modeForEntry(SANDBOX_HELPER), 0o4755, 'chrome-sandbox 必须 4755')
  assert.equal(modeForEntry('testsecscan.desktop'), 0o755)
  // 非可执行文件
  assert.equal(modeForEntry('resources/app.asar'), 0o644)
  assert.equal(modeForEntry('GuiConfig/config.yaml'), 0o644)
  assert.equal(modeForEntry('locales/zh-CN.pak'), 0o644)
  // 兜底：构建机本来就带 x（Linux/mac 宿主）⇒ 保留
  assert.equal(modeForEntry('some-unknown-bin', 0o100755), 0o755, '根层级 + 源文件带 x ⇒ 保留可执行位')
  assert.equal(modeForEntry('resources/something', 0o100755), 0o644, '兜底只认根层级，避免把数据文件误判可执行')
  assert.equal(modeForEntry('deep/dir/something', 0o100755), 0o644)
})

test('needsUnixModes：仅非 Windows 目标写权限位', () => {
  assert.equal(needsUnixModes('linux'), true)
  assert.equal(needsUnixModes('darwin'), true)
  assert.equal(needsUnixModes('windows'), false)
  assert.equal(needsUnixModes(undefined), true)
})

test('missingExecutableEntries：缺可执行位的文件必须被报出来（打包期自检）', () => {
  const rels = ['testsecscan', 'Controller/TestSecController', 'resources/app.asar']
  const bad = missingExecutableEntries(rels, {
    testsecscan: 0o755,
    'Controller/TestSecController': 0o644, // ← 漏了
    'resources/app.asar': 0o644,
  })
  assert.equal(bad.length, 1, `应只报出缺 +x 的那一个：${JSON.stringify(bad)}`)
  assert.match(bad[0], /TestSecController/)
  // 包里没有的条目（如未捆绑更新器）不算错
  assert.deepEqual(missingExecutableEntries(['testsecscan'], { testsecscan: 0o755 }), [])
})

test('zipStream.unixFileMode：解压端也要还原权限位（否则升级一次就把 +x 丢掉）', () => {
  // 与打包侧 zipExternalAttrs 成对：写进去的必须能读出来
  assert.equal(unixFileMode(zipExternalAttrs(0o755)), 0o755)
  assert.equal(unixFileMode(zipExternalAttrs(0o4755)), 0o4755)
  assert.equal(unixFileMode(zipExternalAttrs(0o644)), 0o644)
  // 非 unix / 非常规文件一律不动权限
  assert.equal(unixFileMode(0), null, 'DOS 风格条目（无 unix 模式）不该 chmod')
  assert.equal(unixFileMode(0x20), null, '0x20 是 DOS 归档属性位，不是权限')
  assert.equal(unixFileMode((0xa1ff * 0x10000) >>> 0), null, '符号链接（S_IFLNK）由跳过逻辑处理')
  assert.equal(unixFileMode((0o40755 * 0x10000) >>> 0), null, '目录条目不在这里还原')
  assert.equal(unixFileMode(zipExternalAttrs(0)), null, '权限全 0 不应 chmod（会把文件变成不可读写）')
})

// ───────────────── ② 运行期：可执行位与沙箱 ─────────────────

test('needsExecBit / ensureExecutable：判定与"做不到就如实报"', () => {
  assert.equal(needsExecBit(0o644, 'linux'), true)
  assert.equal(needsExecBit(0o755, 'linux'), false)
  assert.equal(needsExecBit(0o644, 'win32'), false, 'Windows 无此概念')
  // Windows 平台一律跳过（不产生无意义的 chmod）
  assert.equal(ensureExecutable('whatever', { platform: 'win32' }), 'skipped')
  // 已有 x 位：不动盘
  assert.equal(ensureExecutable('/definitely/not/here', { platform: 'linux', mode: 0o755 }), 'already')
  // 缺 x 位且路径不可达：必须返回 failed（而不是"假装成功"）
  assert.equal(ensureExecutable('/definitely/not/here', { platform: 'linux', mode: 0o644 }), 'failed')
  // 文件不存在（开发态/未捆绑）→ missing，不抛
  assert.equal(ensureExecutable(path.join(os.tmpdir(), 'nope-' + Date.now()), { platform: 'linux' }), 'missing')
})

test('sandboxStateFromStat：用户实机那一步（普通用户 chmod 4755）必须判为"没修好"', () => {
  assert.equal(sandboxStateFromStat(null), 'missing')
  assert.equal(sandboxStateFromStat({ uid: 0, mode: 0o104755 }), 'ok')
  // ★ 实机复现：普通用户执行 chmod 4755 ⇒ 有 setuid 位但属主不是 root ⇒ Chromium 照样 FATAL
  assert.equal(sandboxStateFromStat({ uid: 1000, mode: 0o104755 }), 'not-root-owned')
  assert.equal(sandboxStateFromStat({ uid: 0, mode: 0o100755 }), 'not-setuid')
  assert.equal(readSandboxState(path.join(os.tmpdir(), 'no-such-chrome-sandbox')), 'missing')
})

test('sandboxFixCommand：给出"属主 + 权限"两条（只 chmod 是修不好的）', () => {
  const cmd = sandboxFixCommand('/home/roo/桌面/123/Test/chrome-sandbox')
  assert.match(cmd, /sudo chown root:root/)
  assert.match(cmd, /sudo chmod 4755/)
  assert.ok(cmd.includes('/home/roo/桌面/123/Test/chrome-sandbox'), '必须带真实路径（用户要能直接复制执行）')
})

// ───────────────── ③ 桌面项（双击可用，不需要 root） ─────────────────

test('desktopEntry：Exec 正确转义、不带字段码、Icon 可选', () => {
  const txt = desktopEntry({
    name: 'TestSecScan',
    execPath: '/home/roo/桌面/123/Test/testsecscan.sh',
    args: ['--no-sandbox'],
    iconPath: '/home/roo/桌面/123/Test/testsecscan.png',
    comment: 'TestSecScan GUI',
  })
  assert.match(txt, /^\[Desktop Entry\]\n/)
  assert.ok(txt.includes('Name=TestSecScan'))
  assert.ok(txt.includes('Exec="/home/roo/桌面/123/Test/testsecscan.sh" --no-sandbox'),
    'Exec 必须整体加引号（路径含空格/中文时否则会被拆成两个参数）')
  assert.ok(txt.includes('Icon=/home/roo/桌面/123/Test/testsecscan.png'))
  assert.ok(!txt.includes('%U') && !txt.includes('%f'),
    '不得写字段码：桌面环境会把 URL/路径传给 Electron，被当作待打开文件')
  const noIcon = desktopEntry({ name: 'X', execPath: '/opt/x' })
  assert.ok(!/^Icon=/m.test(noIcon), '没有图标时不应留下空的 Icon 行')
  assert.match(desktopExecQuote_escapeCheck(), /\\"x\\"/)
})

/** 引号转义小夹具（避免在断言里写难读的嵌套引号） */
function desktopExecQuote_escapeCheck(): string {
  return desktopEntry({ name: 'X', execPath: '/a/"x"' })
}

test('desktopFileName：名字规范化且稳定（同程序固定同名 ⇒ 移动安装目录自动覆盖）', () => {
  assert.equal(desktopFileName('TestSecScan'), 'testsecscan.desktop')
  assert.equal(desktopFileName('Test Sec Scan'), 'test-sec-scan.desktop')
  assert.equal(desktopFileName(''), 'testsecscan.desktop')
})

test('installDesktopEntry：写入/幂等/平台不适用', () => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-home-'))
  try {
    const content = desktopEntry({ name: 'TestSecScan', execPath: '/opt/t/testsecscan.sh' })
    const opts = { fileName: 'testsecscan.desktop', content, home, platform: 'linux' }
    assert.equal(installDesktopEntry(opts), 'installed')
    const file = path.join(home, '.local', 'share', 'applications', 'testsecscan.desktop')
    assert.equal(fs.readFileSync(file, 'utf-8'), content)
    // 内容一致：不重复写盘（避免每次启动都触发桌面环境的变动通知）
    assert.equal(installDesktopEntry(opts), 'unchanged')
    assert.equal(installDesktopEntry({ ...opts, platform: 'win32' }), 'skipped')
  } finally {
    fs.rmSync(home, { recursive: true, force: true, maxRetries: 3 })
  }
})

// ───────────────── ④ applyUnixRuntimeFixes：整体行为 ─────────────────

test('applyUnixRuntimeFixes：Windows 上完全不动（全 skipped）', () => {
  const dir = makeFakeUnpacked()
  try {
    const r = applyUnixRuntimeFixes({
      releaseRoot: dir, guiExePath: path.join(dir, 'testsecscan'),
      packaged: true, appName: 'TestSecScan', platform: 'win32',
    })
    assert.deepEqual(r.exec, [], 'Windows 上不该有 chmod 动作')
    assert.equal(r.sandbox, 'skipped')
    assert.equal(r.desktop, 'skipped')
  } finally {
    fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 })
  }
})

test('applyUnixRuntimeFixes（linux）：覆盖三端+更新器、判沙箱、装桌面项，且幂等', () => {
  const dir = makeFakeUnpacked()
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-home2-'))
  try {
    const logs: string[] = []
    const opts = {
      releaseRoot: dir, guiExePath: path.join(dir, 'testsecscan'),
      packaged: true, appName: 'TestSecScan', platform: 'linux', home, isRoot: false,
      log: (level: string, msg: string) => logs.push(`${level}:${msg}`),
    }
    const r = applyUnixRuntimeFixes(opts as any)
    // 三端都在清单里，且都**不是** missing/failed（文件确实存在）
    for (const rel of Object.values(COMPONENT_EXE_REL)) {
      const target = path.join(dir, ...rel.split('/'))
      const hit = r.exec.find((x) => x.file === target)
      assert.ok(hit, `未处理 ${rel}`)
      assert.ok(['fixed', 'already'].includes(hit.result), `${rel} 结果异常：${hit.result}`)
    }
    // 沙箱不存在 ⇒ 明确判定并给出修复命令（不是静默放过）
    assert.equal(r.sandbox, 'missing')
    assert.ok(logs.some((l) => l.startsWith('error:') && l.includes('chrome-sandbox')), '沙箱不可用必须落 error 日志')
    // 桌面项：没有启动器 ⇒ 直接指向主程序并附带 --no-sandbox
    assert.equal(r.desktop, 'installed')
    const desktop = fs.readFileSync(
      path.join(home, '.local', 'share', 'applications', `${desktopFileName('TestSecScan')}`), 'utf-8')
    assert.ok(desktop.includes('--no-sandbox'), '沙箱不可用且无启动器时，桌面项必须带 --no-sandbox')
    assert.ok(!/^Icon=/m.test(desktop), '假目录里没有图标 ⇒ 不应写 Icon 行')
    // 幂等：再跑一次，桌面项不变、可执行位不再重复改动
    const r2 = applyUnixRuntimeFixes(opts as any)
    assert.equal(r2.desktop, 'unchanged')
  } finally {
    fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 })
    fs.rmSync(home, { recursive: true, force: true, maxRetries: 3 })
  }
})

test('applyUnixRuntimeFixes：有启动器时桌面项指向启动器（沙箱降级交给它处理）', () => {
  const dir = makeFakeUnpacked()
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-home3-'))
  try {
    const launcherPath = path.join(dir, LAUNCHER_NAME)
    fs.writeFileSync(launcherPath, '#!/bin/sh\n')
    const r = applyUnixRuntimeFixes({
      releaseRoot: dir, guiExePath: path.join(dir, 'testsecscan'),
      packaged: true, appName: 'TestSecScan', platform: 'linux', home, isRoot: false,
    })
    assert.equal(r.desktop, 'installed')
    const desktop = fs.readFileSync(
      path.join(home, '.local', 'share', 'applications', desktopFileName('TestSecScan')), 'utf-8')
    assert.ok(desktop.includes(LAUNCHER_NAME), '应指向启动器')
    assert.ok(!desktop.includes('--no-sandbox'), '启动器自己会判断，桌面项不该写死该参数')
  } finally {
    fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 })
    fs.rmSync(home, { recursive: true, force: true, maxRetries: 3 })
  }
})

// ───────────────── ⑤ 接线护栏（少接一根线不会报错，只会"跑不起来"） ─────────────────

test('main.ts：启动期调用自愈，且把 releaseRoot/execPath/packaged 都传进去', () => {
  assert.match(mainCode, /applyUnixRuntimeFixes\(/, 'main.ts 未调用运行期自愈')
  assert.match(mainCode, /releaseRoot:\s*resolveReleaseRoot\(dirRoot\)/,
    '释放根必须与 release.ts 同口径（同一个 resolveReleaseRoot），否则补的是另一个目录')
  assert.match(mainCode, /guiExePath:\s*process\.execPath/, '未传主程序路径（启动器/沙箱/图标都在它的目录里）')
  assert.match(mainCode, /packaged:\s*app\.isPackaged/, '未传打包态（开发态会装出指向 node_modules 的桌面项）')
  assert.match(mainCode, /appName:\s*app\.getName\(\)/)
  // 必须早于三端初始化：否则守护先报一次"可执行文件缺失"，白惊一场
  const callAt = mainCode.indexOf('applyUnixRuntimeFixes(')
  const initAt = mainCode.indexOf('void initComponents(dirRoot')
  assert.ok(callAt > 0 && initAt > 0 && callAt < initAt, '自愈必须排在 initComponents 之前')
})

test('release.ts / supervisor.ts：哈希一致的分支也要补 +x（这正是实机事故的漏洞）', () => {
  const hits = releaseCode.match(/ensureExecutable\(v\.targetPath\)/g) || []
  assert.equal(hits.length, 2, 'release.ts 的两个分支（upToDate / 新释放）都必须补可执行位')
  const okBranch = releaseCode.slice(
    releaseCode.indexOf('if (v.ok) {'),
    releaseCode.indexOf('const src = path.join(bundleDir'),
  )
  assert.ok(okBranch.includes('ensureExecutable(v.targetPath)'),
    'upToDate 分支必须补 +x —— 免安装包解压后正是"文件在、哈希对、但没有 x"')
  assert.match(supervisorCode, /ensureExecutable\(exe\)/, 'supervisor 拉起前应再兜一次（最后一道保险）')
})

test('pack-portable.mjs：非 Windows 目标必须把权限位带进 zip 并做自检', () => {
  assert.match(packPortable, /needsUnixModes\(opts\.os\)/, '未按目标平台决定是否写权限位')
  assert.match(packPortable, /mode:\s*modes\[rel\]/, '条目未带上 mode（权限位又丢了）')
  assert.match(packPortable, /missingExecutableEntries\(/, '打包期缺少"必须可执行"自检')
  assert.match(packPortable, /LINUX_LAUNCHER_NAME/, '未告警缺少 Linux 启动器')
})

test('package.json：linux 打包把启动器/图标铺到解包根，且 executableName 与权限规则一致', () => {
  const extra = pkgJson.build.linux.extraFiles as any[]
  assert.ok(extra.some((e) => e.from === 'build/linux' && e.to === '.'),
    'build/linux（testsecscan.sh / 图标 / README）必须映射到解包根')
  assert.equal(pkgJson.build.linux.executableName, GUI_EXEC_NAME,
    'executableName 是"主程序叫什么"的唯一来源，必须与 portableExecModes.GUI_EXEC_NAME 一致')
  const imgs = extra.filter((e) => e.from === 'src/img/icon2.png')
  assert.equal(imgs.length, 0, '图标统一放 build/linux/testsecscan.png，不要再加第二份映射')
})

test('启动器 shell 脚本：三个组件路径与 COMPONENT_EXE_REL 同源，且关键分支齐全', () => {
  for (const rel of Object.values(COMPONENT_EXE_REL)) {
    assert.ok(launcher.includes(rel),
      `启动器没给 ${rel} 补 +x —— 这条路径一旦漂移，用户就会看到"可执行文件缺失"`)
  }
  assert.ok(launcher.includes('chmod +x'), '缺少补可执行位')
  assert.ok(launcher.includes('--no-sandbox'), '缺少沙箱降级')
  assert.ok(launcher.includes('TSS_REQUIRE_SANDBOX'), '缺少"拒绝降级"开关（安全兜底）')
  assert.ok(/sudo chown root:root/.test(launcher) && /sudo chmod 4755/.test(launcher),
    '必须告诉用户"只 chmod 是修不好的"（要 chown + chmod 两条）')
  assert.ok(/^exec "\$APP"/m.test(launcher), '最后必须是 exec 主程序（否则信号/退出码传不回去）')
  assert.ok(!launcher.includes('\r'), '启动器必须是 LF 行尾（CRLF 在 Linux 下会报 bad interpreter）')
  assert.ok(!launcherReadme.includes('\r'), 'README 同样应保持 LF')
  assert.ok(launcherReadme.includes('sudo chown root:root'), 'README 要给出一次性修复命令')
})

// ============================================================================
// ⑤ 随包桌面快捷方式（2026-10-13 用户需求）
// ============================================================================
//
// 用户原话要点：Linux 免安装包现在只有 testsecscan.sh，**还要带一个 .desktop（类似快捷方式）**；
// 要注意给 .desktop 加执行权限（否则首次点击可能打不开）；最好点它就能启动 GUI，
// 再由 GUI 去给三端补权限并拉起。
//
// 三条硬要求（错一条用户机器上的表现都是"双击没反应"，而构建期一切正常）：
//   ① zip 里 .desktop 必须带 0755（GNOME 对没有 +x 的 .desktop 直接拒绝启动）；
//   ② Exec 必须经 testsecscan.sh 启动（先补 +x / 判沙箱，再 exec 主程序）；
//   ③ Exec 必须用 %k 定位自身目录（免得把"能不能点开"绑死在某个解压目录名上），
//      且按 .desktop 规范**用双引号分组**（单引号在部分文件管理器里是普通字符，
//      参数会被空格切碎 ⇒ 双击无反应）。

/** 按 .desktop 规范解析 Exec 值（双引号分组 + 反斜杠转义），复刻 GLib/KDE 的口径 */
function parseDesktopExec(execLine: string): string[] {
  const out: string[] = []
  let cur = ''
  let inQuote = false
  for (let i = 0; i < execLine.length; i++) {
    const ch = execLine[i]
    if (ch === '\\' && i + 1 < execLine.length) {
      const nxt = execLine[i + 1]
      cur += '"`$\\'.includes(nxt) ? nxt : ch + nxt
      i++
      continue
    }
    if (ch === '"') { inQuote = !inQuote; continue }
    if (ch === ' ' && !inQuote) { if (cur) { out.push(cur); cur = '' } continue }
    cur += ch
  }
  if (cur) out.push(cur)
  return out
}

test('随包 .desktop：文件名/条目结构/中英双语齐全', () => {
  assert.equal(LINUX_DESKTOP_NAME, 'testsecscan.desktop',
    '随包文件名必须与打包侧登记的名字一致（否则权限位规则与自检都对不上）')
  assert.ok(!/\r/.test(shippedDesktop), '.desktop 应保持 LF 行尾')
  assert.match(shippedDesktop, /^\[Desktop Entry\]$/m, '缺少 [Desktop Entry] 组')
  assert.match(shippedDesktop, /^Type=Application$/m)
  assert.match(shippedDesktop, /^Name=.+$/m, '缺少 Name（GNOME 里显示的名字）')
  assert.match(shippedDesktop, /^Name\[zh_CN\]=.+$/m, '中文名必须给（四端都要求中英齐备）')
  assert.match(shippedDesktop, /^Comment\[zh_CN\]=.+$/m, '中文说明必须给')
  assert.match(shippedDesktop, /^Terminal=false$/m, 'Terminal=false：不能每次启动都弹终端')
  assert.match(shippedDesktop, /^Categories=.*Network.*Security.*$/m, '要归到网络/安全类，应用菜单好找')
})

test('随包 .desktop：Exec 经启动器 + %k 定位自身，且按规范加引号', () => {
  const execLine = (shippedDesktop.match(/^Exec=(.*)$/m) || [])[1] || ''
  assert.ok(execLine.includes('%k'), 'Exec 必须用 %k（否则把"能否点开"绑死在解压目录名上）')
  assert.ok(execLine.includes('testsecscan.sh'), 'Exec 必须经启动器（补齐 +x / 判沙箱都在它里面）')
  assert.ok(execLine.includes('sh -c'), 'Exec 走 sh -c：需要从 %k 推出所在目录')
  assert.ok(!execLine.includes("'"), 'Exec 里不得出现单引号（桌面环境不认，参数会被空格切碎）')

  const argv = parseDesktopExec(execLine)
  assert.equal(argv[0], 'sh')
  assert.equal(argv[1], '-c')
  assert.equal(argv[argv.length - 1], '%k', '脚本参数最后必须是 %k（交给 $1）')
  assert.equal(argv[argv.length - 2], 'sh', 'sh -c 的 $0 占位（缺了它 $1 会变成 %k 之外的东西）')
  const script = argv[2]
  assert.ok(script.includes('testsecscan.sh'), '脚本体要拼出启动器路径')
  assert.ok(script.includes('dirname'), '脚本体要从 %k 推出目录')
  assert.ok(script.includes('file://'), '要兜住"部分实现把 %k 传成 file:// URI"的差异')
})

test('启动器：随包 .desktop 补 +x 与信任标记，并支持 --install-desktop 安装到桌面/菜单', () => {
  assert.ok(launcher.includes('testsecscan.desktop'), '启动器要认得随包桌面项')
  assert.ok(/chmod \+x|fix_exec/.test(launcher), '要给 .desktop 补可执行位')
  assert.ok(launcher.includes('metadata::trusted true'),
    'GNOME 3.28+ 需要"允许启动"信任标记，否则双击仍被拒（表现为没反应）')
  assert.ok(launcher.includes('gio set'), '信任标记经 gio 设置（无 gio 的环境静默跳过）')
  // --install-desktop：装到「应用菜单 + 桌面」，并用**绝对路径**（随包 .desktop 靠 %k，
  // 单独拷到桌面就没有启动器在身边了）
  assert.ok(/--install-desktop/.test(launcher), '缺少 --install-desktop 模式')
  assert.ok(launcher.includes('.local/share/applications'), '要装进应用菜单目录')
  assert.ok(launcher.includes('XDG_DESKTOP_DIR'), '桌面目录要按 XDG 口径取（别写死 ~/Desktop）')
  assert.ok(launcher.includes('update-desktop-database'), '装完刷新桌面数据库（可选，尽力而为）')
  // 安装版 Exec 走 printf 写成绝对路径（不是把 $DIR 留在文件里）
  assert.ok(launcher.includes('Exec="%s"'), '缺少 Exec 模板（安装版要用绝对路径）')
  assert.ok(launcher.includes('"$DIR/testsecscan.sh"'), '安装版 Exec 必须指向绝对路径的启动器')
})

test('pack-portable.mjs：Linux 包缺桌面项要告警，且桌面项必须可执行', () => {
  assert.match(packPortable, /LINUX_DESKTOP_NAME/, '未告警缺少桌面快捷方式')
  assert.equal(modeForEntry('testsecscan.desktop') & 0o111, 0o111,
    'zip 内 .desktop 必须带可执行位（GNOME 对没有 +x 的 .desktop 直接拒绝启动）')
  assert.ok(missingExecutableEntries(['testsecscan.desktop'], { 'testsecscan.desktop': 0o644 }).length > 0,
    '打包期自检必须能把"桌面项没可执行位"报出来')
})

test('运行期自愈也覆盖随包 .desktop（没走启动器直接跑主程序的场景）', () => {
  assert.equal(DESKTOP_NAME, 'testsecscan.desktop', '常量名要与随包文件名一致')
  assert.equal(DESKTOP_NAME, LINUX_DESKTOP_NAME, '运行期与打包侧必须同一个名字')
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-desk-'))
  try {
    for (const rel of Object.values(COMPONENT_EXE_REL)) {
      fs.mkdirSync(path.dirname(path.join(dir, ...rel.split('/'))), { recursive: true })
      fs.writeFileSync(path.join(dir, ...rel.split('/')), 'x')
    }
    fs.writeFileSync(path.join(dir, 'testsecscan'), 'x')
    fs.writeFileSync(path.join(dir, LAUNCHER_NAME), 'x')
    fs.writeFileSync(path.join(dir, DESKTOP_NAME), '[Desktop Entry]')
    const r = applyUnixRuntimeFixes({
      releaseRoot: dir, guiExePath: path.join(dir, 'testsecscan'),
      packaged: true, appName: 'TestSecScan', platform: 'linux', isRoot: false,
    } as any)
    const hit = r.exec.find((x) => x.file === path.join(dir, DESKTOP_NAME))
    assert.ok(hit, '随包 .desktop 必须在自愈清单里（否则直接跑主程序时它一直是 0644）')
    assert.ok(['fixed', 'already'].includes(hit.result), `结果异常：${hit.result}`)
  } finally {
    fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 })
  }
})

// ============================================================================
// ⑥ 沙箱：默认不问不修（2026-10-20），显式 `--fix-sandbox` 一次性修好（2026-10-14 需求的收口）
// ============================================================================
//
// 演变：
//   · 2026-10-14：用户报障"启动器只 warn + 丢两行 sudo 命令让我自己粘"，要求**能做就交互式一次性修复**。
//   · 2026-10-20：同一用户报障"双击 .desktop **要输两次管理员密码**、每次都问，像 bug"，
//     并回忆"之前的版本不输 root 密码也能正常运行" ⇒ 默认**回到静默降级**，修复改成显式动作。
//
// 两条硬要求（错一条的后果都不是报错，而是"白输密码 / 白等"）：
//   ① **提权只发生一次**——旧实现 `pkexec chown… && pkexec chmod…` 两次授权 ⇒ 一次点击弹两次密码框；
//   ② 修完必须**重新判定**——不复判 ⇒ 明明修好了还给 --no-sandbox；
//   ③ nosuid 挂载点（U 盘 / NTFS / exFAT 解压）**一律不提权**——那里 4755 被内核忽略，
//      "sudo 成功了程序还是崩"是最难向用户解释的一种假绿。

/** 只剥整行 shell 注释：注释里出现 `[[` / `local` 之类字样不算违规 */
const stripShLineComments = (src: string): string =>
  src.split('\n').map((l) => (/^\s*#/.test(l) ? '' : l)).join('\n')

const launcherCode = stripShLineComments(launcher)

test('启动器：默认**不问也不提权**，修复只在显式要求时发生（2026-10-20 起为默认）', () => {
  assert.ok(launcherCode.includes('TSS_FIX_SANDBOX'), '缺少开关（默认 0 不问 / =1 免询问直接修 / =ask 老交互，见 README）')
  // ★ 缺省值必须是 0（不询问）：免安装包解压即用，启动时不该索要 root 密码。
  //   用户实机报障原话："双击 .desktop 要输**两次**管理员密码，频繁输入用户密码以为是 bug"，
  //   且记得"之前的版本不输 root 密码也能正常运行" ⇒ 默认回到"静默降级"，修复改为显式动作。
  assert.ok(launcherCode.includes('${TSS_FIX_SANDBOX:-0}'),
    '默认必须是不询问（缺省 0）—— 写回 ask 就会每次启动都弹密码框')
  assert.ok(launcherCode.includes('ask_fix_sandbox'), '缺少"是否现在修复"的判断')
  assert.ok(launcherCode.includes('do_fix_sandbox'), '缺少真正执行修复的动作')
  assert.ok(launcherCode.includes('can_fix_sandbox'), '缺少"有没有修复手段"的前置判断（无 sudo/pkexec 就不该问）')
  // ① 顺序：修复尝试必须排在降级之前；② 修完必须复判
  const askAt = launcherCode.indexOf('do_fix_sandbox && check_sandbox')
  const degradeAt = launcherCode.indexOf('SANDBOX_ARGS="--no-sandbox"')
  assert.ok(askAt > 0, '修复后必须复判（`do_fix_sandbox && check_sandbox`），否则修好了也照样降级')
  assert.ok(degradeAt > 0 && askAt < degradeAt, '修复尝试必须排在降级之前（顺序反了 = 永远在降级，询问白问）')
  // ③ 显式入口：默认不问之后，"想保留沙箱"必须有个说清楚的落点，否则只剩手动 sudo 一条路
  assert.ok(launcherCode.includes('--fix-sandbox'), '缺少 --fix-sandbox 子命令（默认不问后就没了修复入口）')
  assert.ok(launcherCode.includes('fix_sandbox_explicit'), '缺少显式修复的实现')
  const fixEntryAt = launcherCode.indexOf('--fix-sandbox')
  assert.ok(fixEntryAt > 0 && fixEntryAt < degradeAt,
    '--fix-sandbox 必须在降级之前处理并退出（它只管修沙箱，不该顺带拉起 GUI）')
  // 终端路径（仅 TSS_FIX_SANDBOX=ask/1 下走到）：要有终端才问，且默认按 Y（直接回车 = 修），n/N 才跳过
  assert.ok(launcherCode.includes('[ -t 0 ]'), '终端判定缺失（无终端时 read 会立刻失败/卡住）')
  assert.ok(/read -r _ans/.test(launcherCode), '缺少交互读取（必须 read -r，别让 read 吃掉反斜杠）')
  assert.ok(launcherCode.includes('${_ans:-y}'), '默认必须按 Y 处理（只敲回车就修好）')
  assert.ok(/\[Nn\]\*\)/.test(launcherCode), '回答 n/N 时必须跳过修复')
  // 桌面路径（双击 .desktop，没有终端）：弹窗询问 + 图形授权
  assert.ok(launcherCode.includes('zenity'), '无终端时要 zenity 弹窗（否则用户看不到任何询问）')
  assert.ok(launcherCode.includes('kdialog'), 'KDE 环境要用 kdialog')
  assert.ok(launcherCode.includes('pkexec'), '无终端的图形授权必须走 pkexec（不能指望 sudo 自己弹密码框）')
  assert.ok(launcherCode.includes('WAYLAND_DISPLAY'), '无终端判断要同时看 WAYLAND_DISPLAY（Wayland 下 DISPLAY 可能为空）')
  // 降级提示要保留"复制即用"的两条命令（用户的最后一条退路）
  assert.ok(/sudo chown root:root/.test(launcher) && /sudo chmod 4755/.test(launcher),
    '降级时仍要给出 sudo chown + chmod 两条（只 chmod 是修不好的）')
})

test('启动器：chown + chmod 必须由**同一次提权**做完（双击只输一次密码）', () => {
  // 用户实机报障的根因：图形授权走两次 pkexec（`pkexec chown … && pkexec chmod …`），
  // 每个提权进程各自向 polkit 授权 ⇒ **一次点击弹两次密码框**。
  // 护栏钉法：提权调用点只允许有一处（run_sandbox_fix_as_root），chown+chmod 塞在同一个 sh -c 里。
  assert.ok(launcherCode.includes('run_sandbox_fix_as_root'), '缺少统一的提权调用点')
  assert.ok(launcherCode.includes('SANDBOX_FIX_SCRIPT'), '缺少"一次做完 chown + chmod"的修复脚本常量')
  assert.ok(/chown root:root "\$1" && chmod 4755 "\$1"/.test(launcherCode),
    '修复脚本必须同时含 chown 与 chmod（缺一条都修不好）')
  assert.ok(!/pkexec\s+"\$_chown"/.test(launcherCode),
    '不得回到"两次 pkexec"的写法（那会弹两次密码框，正是本次报障）')
  const calls = launcherCode.match(/^[ \t]*(pkexec|sudo) /gm) || []
  assert.equal(calls.length, 2,
    `提权调用只允许出现在 run_sandbox_fix_as_root 里各一行（pkexec / sudo），实际 ${calls.length} 处：${calls.join(' | ')}`)
})

test('启动器：nosuid 挂载点不询问（避免"sudo 成功了程序还是崩"的假绿）', () => {
  assert.ok(launcherCode.includes('sandbox_nosuid'), '缺少 nosuid 判定')
  // 修复尝试的前置条件：文件在 + 非 nosuid + 有修复手段 —— 三个都要在那一支里
  assert.ok(
    /if \[ "\$sandbox_ok" != "1" \] && \[ -f "\$SANDBOX" \] && ! sandbox_nosuid "\$SANDBOX" && can_fix_sandbox; then/.test(launcherCode),
    '修复尝试的前置条件必须同时含"文件存在 + 非 nosuid + 有修复手段"（缺 nosuid 就会让用户在无效的挂载点上白输密码）',
  )
  assert.ok(launcherCode.includes('findmnt'), '优先用 findmnt 读挂载参数')
  assert.ok(launcherCode.includes('/proc/self/mounts'), '无 findmnt 时要有 /proc/self/mounts 兜底')
  // 用户可见的说明：nosuid 场景不能说"用 sudo 修"，要给出"搬到本地磁盘"
  assert.ok(launcher.includes('nosuid'), '降级提示里要点明 nosuid 这个原因')
  assert.ok(launcher.includes('本地磁盘'), 'nosuid 场景要给可执行动作（搬到本地磁盘再启动）')
})

test('启动器：POSIX sh 兼容（/bin/sh 可能是 dash / busybox ash）', () => {
  assert.match(launcher, /^#!\/bin\/sh\n/, 'shebang 必须是 /bin/sh')
  // ★ 先摘掉 POSIX 字符类 `[[:space:]]`（它的 `[[` 是合法语法，不是 bashism）——
  //   不摘就会把 `sed -e '/^[[:space:]]*$/d'` 误判成 `[[ ]]`（本轮第一次跑就栽在这里）
  const noPosixClasses = launcherCode.replace(/\[\[:[a-z]+:\]\]/g, '@CLASS@')
  assert.ok(!noPosixClasses.includes('[['), '不得使用 [[ ]]（bashism，dash 不认）')
  assert.ok(!/^\s*function\s/m.test(launcherCode), '不得使用 function 关键字')
  assert.ok(!/^\s*local\s/m.test(launcherCode), '不得使用 local（busybox ash 不支持）')
})

test('README：把"默认不询问 + --fix-sandbox 一次性修复 + 三个开关"写清楚', () => {
  assert.ok(launcherReadme.includes('TSS_FIX_SANDBOX'), 'README 未说明 TSS_FIX_SANDBOX 开关')
  assert.ok(launcherReadme.includes('--fix-sandbox'), 'README 未说明显式修复入口（默认不问后它是唯一入口）')
  assert.ok(/zenity|pkexec/.test(launcherReadme), 'README 要说明 TSS_FIX_SANDBOX=ask 下的弹窗询问与图形授权')
  assert.ok(launcherReadme.includes('nosuid'), 'README 要解释 nosuid 挂载的情况（修了也没用，别白输密码）')
})

// ============================================================================
// ⑦ 启动器沙箱策略的**行为**护栏（2026-10-20 用户报障：双击 .desktop 要输两次管理员密码）
// ============================================================================
//
// ⑥ 组的静态断言钉得住"代码里有 pkexec"，钉不住"一次修复只提权一次" —— 那是**运行期**性质：
// 旧实现 `pkexec chown… && pkexec chmod…` 代码看着完全正常，却是每个提权进程各弹一次授权框
// （静态看只有一个 "pkexec" 字符串的差别都不明显）。所以这里用假 sudo/pkexec（记账）+ 假 stat
// 真跑一遍启动器，直接**量**提权次数。
//
// 平台说明：需要 POSIX sh（Linux/macOS 原生；Windows 上由 Git Bash 提供）。没有 sh 的机器自动
// **跳过**（跳过 ≠ 通过：那种机器上只有 ⑥ 组静态断言在守）。

const shAvailable = (() => {
  const r = spawnSync('sh', ['-c', 'exit 0'])
  return !r.error && r.status === 0
})()
const skipNoSh = shAvailable ? false : '本机没有 POSIX sh（Windows 上需 Git Bash），行为用例跳过'

interface LauncherSmoke {
  run: (args: string[], env?: Record<string, string>) => { status: number; out: string; calls: string[] }
  cleanup: () => void
}

/** 造一套"假解包目录 + 假提权命令"，让启动器在里面真跑一遍 */
function makeLauncherSmoke(): LauncherSmoke {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-launch-'))
  const fakebin = path.join(base, 'fakebin')
  const pkg = path.join(base, 'pkg')
  const calls = path.join(base, 'calls.log')
  const marker = path.join(base, 'fixed')
  // sh 脚本里一律用正斜杠（反斜杠在 shell 里是转义字符）
  const posix = (s: string): string => s.replace(/\\/g, '/')

  const write = (file: string, body: string): void => {
    fs.mkdirSync(path.dirname(file), { recursive: true })
    fs.writeFileSync(file, body.replace(/\r\n/g, '\n'))
    fs.chmodSync(file, 0o755)
  }

  // 假提权：只记账（能数出"提权几次"）；TSS_FAKE_FIX=1 时假装修好（建标记）并返回 0
  for (const cmd of ['sudo', 'pkexec']) {
    write(path.join(fakebin, cmd), [
      '#!/bin/sh',
      `echo "${cmd} $*" >> "${posix(calls)}"`,
      `if [ "\${TSS_FAKE_FIX:-0}" = "1" ]; then : > "${posix(marker)}"; exit 0; fi`,
      'exit 1',
      '',
    ].join('\n'))
  }
  // 假 stat：标记存在且 TSS_FAKE_STAT=1 时报 root:root 4755（= 沙箱已配好），否则转真 stat
  write(path.join(fakebin, 'stat'), [
    '#!/bin/sh',
    `if [ "\${TSS_FAKE_STAT:-0}" = "1" ] && [ -f "${posix(marker)}" ]; then`,
    '  case "$2" in %u) printf \'0\\n\' ;; %a) printf \'4755\\n\' ;; *) printf \'?\\n\' ;; esac',
    '  exit 0',
    'fi',
    'for c in /usr/bin/stat /bin/stat; do [ -x "$c" ] && exec "$c" "$@"; done',
    'exit 1',
    '',
  ].join('\n'))
  // 假 findmnt：**总是**作答（挂载点由 TSS_FAKE_NOSUID 决定）——否则会退到 /proc/self/mounts，
  // 而 /tmp 在不少发行版上本身就是 nosuid，用例会随宿主环境时红时绿。
  write(path.join(fakebin, 'findmnt'), [
    '#!/bin/sh',
    'if [ "${TSS_FAKE_NOSUID:-0}" = "1" ]; then',
    '  case "$*" in',
    '    *OPTIONS*) printf \'rw,nosuid,nodev\\n\' ;;',
    '    *) printf \'/mnt/usb\\n\' ;;',
    '  esac',
    'else',
    '  case "$*" in',
    '    *OPTIONS*) printf \'rw,relatime\\n\' ;;',
    '    *) printf \'/mnt/local\\n\' ;;',
    '  esac',
    'fi',
    'exit 0',
    '',
  ].join('\n'))

  // 假解包目录：启动器 + 假主程序（把拿到的参数打印出来）+ 未配置 SUID 的 chrome-sandbox
  fs.mkdirSync(pkg, { recursive: true })
  fs.copyFileSync(p('../build/linux/testsecscan.sh'), path.join(pkg, 'testsecscan.sh'))
  write(path.join(pkg, 'testsecscan'), '#!/bin/sh\necho "LAUNCHED-ARGS: $*"\n')
  fs.writeFileSync(path.join(pkg, 'chrome-sandbox'), 'helper')
  fs.chmodSync(path.join(pkg, 'chrome-sandbox'), 0o755)

  const run = (args: string[], env: Record<string, string> = {}) => {
    fs.writeFileSync(calls, '')
    const r = spawnSync('sh', [posix(path.join(pkg, 'testsecscan.sh')), ...args], {
      cwd: pkg,
      env: {
        ...process.env,
        PATH: `${fakebin}${path.delimiter}${process.env.PATH || ''}`,
        // DISPLAY 默认给上 ⇒ 走**图形授权（pkexec）**分支，也就是双击 .desktop 的那条路
        // （用户报障的正是它）。传 DISPLAY='' 可切到终端/sudo 分支单独验。
        DISPLAY: ':0', WAYLAND_DISPLAY: '',
        ...env,
      },
      encoding: 'utf8',
    })
    return {
      status: r.status ?? -1,
      out: `${r.stdout || ''}${r.stderr || ''}`,
      calls: fs.readFileSync(calls, 'utf8').split('\n').filter((l) => l.trim() !== ''),
    }
  }
  return { run, cleanup: () => fs.rmSync(base, { recursive: true, force: true, maxRetries: 3 }) }
}

test('启动器行为：默认启动零提权（不弹密码框），只是降级并给出修复入口', { skip: skipNoSh }, () => {
  const s = makeLauncherSmoke()
  try {
    const r = s.run([])
    assert.deepEqual(r.calls, [], `默认启动不该发起任何提权：${r.calls.join(' | ')}`)
    assert.ok(r.out.includes('LAUNCHED-ARGS: --no-sandbox'), `主程序应以 --no-sandbox 启动：${r.out}`)
    assert.ok(r.out.includes('--fix-sandbox'), '降级提示要给出一次性修复入口（否则用户不知道还能保留沙箱）')
  } finally {
    s.cleanup()
  }
})

test('启动器行为：--fix-sandbox / TSS_FIX_SANDBOX=1 都只提权一次，且一次做完 chown + chmod', { skip: skipNoSh }, () => {
  const s = makeLauncherSmoke()
  try {
    // ① 图形授权（双击 .desktop 没有终端 ⇒ pkexec）：用户报障就是这条路弹了两次密码框
    const a = s.run(['--fix-sandbox'])
    assert.equal(a.calls.length, 1, `显式修复必须只提权一次（旧实现是两次）：${a.calls.join(' | ')}`)
    assert.ok(a.calls[0].startsWith('pkexec '), `有 DISPLAY 且无终端时该走 pkexec：${a.calls.join(' | ')}`)
    assert.ok(/chown root:root/.test(a.calls[0]) && /chmod 4755/.test(a.calls[0]),
      `一次调用里要同时含 chown 与 chmod：${a.calls[0]}`)
    assert.ok(!a.out.includes('LAUNCHED-ARGS'), '--fix-sandbox 修完（或失败）就该退出，不该顺带拉起 GUI')
    assert.notEqual(a.status, 0, '修复失败要以非 0 退出（自动化/脚本才能判）')

    // ② 终端路径（DISPLAY 为空 ⇒ sudo）：同样只提权一次
    const b = s.run(['--fix-sandbox'], { DISPLAY: '' })
    assert.equal(b.calls.length, 1, `终端路径也必须只提权一次：${b.calls.join(' | ')}`)
    assert.ok(b.calls[0].startsWith('sudo '), `无 DISPLAY 时该走 sudo：${b.calls.join(' | ')}`)

    // ③ 启动期开关（TSS_FIX_SANDBOX=1）与显式入口同一条链路
    const c = s.run([], { TSS_FIX_SANDBOX: '1' })
    assert.equal(c.calls.length, 1, `TSS_FIX_SANDBOX=1 也必须只提权一次：${c.calls.join(' | ')}`)
    assert.ok(c.out.includes('LAUNCHED-ARGS: --no-sandbox'), '修复失败后照常降级启动（不能卡住）')
  } finally {
    s.cleanup()
  }
})

test('启动器行为：修好后保留沙箱且不再提权；nosuid 挂载点上任何模式都不提权', { skip: skipNoSh }, () => {
  const s = makeLauncherSmoke()
  try {
    const fix = s.run(['--fix-sandbox'], { TSS_FAKE_FIX: '1', TSS_FAKE_STAT: '1' })
    assert.equal(fix.status, 0, `假提权真修好时退出码应为 0：${fix.out}`)
    assert.ok(fix.out.includes('已修复'), `要打印修复结果：${fix.out}`)

    const after = s.run([], { TSS_FAKE_STAT: '1' })
    assert.deepEqual(after.calls, [], '沙箱配好之后启动不该再提权（一次性修复的含义）')
    assert.ok(after.out.includes('LAUNCHED-ARGS:') && !after.out.includes('--no-sandbox'),
      `修好后要保留 Chromium 沙箱：${after.out}`)

    const nosuid = s.run(['--fix-sandbox'], { TSS_FAKE_NOSUID: '1' })
    assert.deepEqual(nosuid.calls, [], 'nosuid 挂载点上不该提权（SUID 被内核忽略，输了密码也没用）')
    assert.ok(nosuid.out.includes('本地磁盘'), 'nosuid 场景要给出可执行动作（把目录搬到本地磁盘）')
  } finally {
    s.cleanup()
  }
})
