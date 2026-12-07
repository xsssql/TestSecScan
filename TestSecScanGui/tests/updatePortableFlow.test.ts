/**
 * updatePortableFlow.test.ts —— 免安装版升级：固定名 zip 的检测 / 校验 / 暂存 / 参数
 *
 * 这一条链路对应需求里最关键的一段：
 *   「免安装版本下载后是某个固定的 zip 压缩包放在当前根目录，然后启动 gui 检测到存在这个文件
 *     将自动解压到当前目录（需要考虑文件占用问题）」
 *
 * 本测试覆盖「检测 → 校验 → 解压到 staging → 写 pending.json → 产出更新器命令行」，
 * 并逐项验证安全/健壮性分支：
 *   - 无 sha256 校验值时默认拒绝（可显式放行）；
 *   - sha256 不匹配拒绝；
 *   - 不像是 GUI 包时拒绝（防止把别的 zip 改名丢进来把程序目录搞坏）；
 *   - 路径穿越的 zip 拒绝；
 *   - 更新器缺失时给出可操作的报错而不是静默失败；
 *   - 残留清理不会误删根目录里的正常文件。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { createZip } from '../electron/eleMain/zipPack.ts'
import { sha256File } from '../electron/eleMain/update/httpClient.ts'
import {
  PORTABLE_PACKAGE_NAME, PORTABLE_SHA_NAME, UPDATE_DIR, STAGING_DIR,
  detectPendingPackage, parseSha256File, formatSha256File,
  looksLikeGuiPackage, stagePortablePackage, buildUpdaterArgs,
  resolveUpdaterSource, launchUpdater,
  readPending, readError, readApplied, writeJsonFile, appliedPath,
  cleanupResiduals, updateDir, stagingDir, pendingPath,
} from '../electron/eleMain/update/portable.ts'

function tmpRoot(): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'tss-portable-'))
}

/** 造一个"看起来像 GUI 安装包"的 zip：必须含 resources/app.asar */
function guiZipBytes(extra: Array<{ name: string; content: Buffer }> = []): Buffer {
  return createZip([
    { name: 'TestSecScanGui.exe', content: Buffer.from('MZ fake') },
    { name: 'resources/app.asar', content: Buffer.from('asar'.repeat(50)) },
    { name: 'GuiConfig/install.json', content: Buffer.from('{"form":"portable"}') },
    ...extra,
  ])
}

/** 把包放到安装根，按需写 sha256 伴随文件 */
function placePackage(root: string, bytes: Buffer, sha?: string, zipName = PORTABLE_PACKAGE_NAME) {
  fs.writeFileSync(path.join(root, zipName), bytes)
  if (sha) {
    fs.writeFileSync(path.join(root, PORTABLE_SHA_NAME), formatSha256File(sha, zipName))
  }
}

// ---------------------------------------------------------------------------

test('sha256 伴随文件解析：sha256sum 两种格式都认', () => {
  const h = 'a'.repeat(64)
  assert.equal(parseSha256File(`${h}  TestSecScan-update.zip`), h)
  assert.equal(parseSha256File(`${h}\n`), h)
  assert.equal(parseSha256File(`  ${h.toUpperCase()}  x.zip`), h, '大写应归一化为小写')
  assert.equal(parseSha256File('not a hash'), null)
  assert.equal(parseSha256File(''), null)
  assert.equal(parseSha256File(null as any), null)
})

test('detectPendingPackage：无包返回 null，有包读到大小与期望哈希', async () => {
  const root = tmpRoot()
  assert.equal(detectPendingPackage(root), null, '没有 zip 时不应报错，只返回 null')

  const bytes = guiZipBytes()
  const sha = await sha256FileFromBytes(bytes)
  placePackage(root, bytes, sha)
  const got = detectPendingPackage(root)!
  assert.ok(got)
  assert.equal(got.zipSize, bytes.length)
  assert.equal(got.expectedSha256, sha)
  assert.equal(path.basename(got.zipPath), PORTABLE_PACKAGE_NAME)
})

test('detectPendingPackage：没有校验文件时 expectedSha256 为 null（由调用方决定是否放行）', () => {
  const root = tmpRoot()
  placePackage(root, guiZipBytes())
  const got = detectPendingPackage(root)!
  assert.equal(got.expectedSha256, null)
})

test('looksLikeGuiPackage：认 resources/app.asar 或主程序名', () => {
  const dir = tmpRoot()
  assert.equal(looksLikeGuiPackage(dir), false, '空目录不算 GUI 包')
  fs.mkdirSync(path.join(dir, 'resources'))
  fs.writeFileSync(path.join(dir, 'resources', 'app.asar'), 'x')
  assert.equal(looksLikeGuiPackage(dir), true)

  const dir2 = tmpRoot()
  fs.writeFileSync(path.join(dir2, 'TestSecScanGui.exe'), 'x')
  assert.equal(looksLikeGuiPackage(dir2), true)
})

test('正常暂存：解压到 staging、写 pending.json、返回统计', async () => {
  const root = tmpRoot()
  const bytes = guiZipBytes([{ name: 'Controller/TestSecController.exe', content: Buffer.from('MZ ctl') }])
  const sha = await sha256FileFromBytes(bytes)
  placePackage(root, bytes, sha)

  const pkg = detectPendingPackage(root)!
  const progress: string[] = []
  const res = await stagePortablePackage(root, pkg, {
    version: '1.3.0',
    onProgress: (_w, _t, name) => progress.push(name),
  })

  assert.equal(res.stagedDir, stagingDir(root))
  assert.equal(res.files, 4)
  assert.equal(res.sha256, sha)
  assert.ok(progress.length >= 4, '每个条目都应有进度回调')
  assert.ok(fs.existsSync(path.join(stagingDir(root), 'resources', 'app.asar')))
  assert.ok(fs.existsSync(path.join(stagingDir(root), 'Controller', 'TestSecController.exe')))

  const pending = readPending(root)!
  assert.equal(pending.version, '1.3.0')
  assert.equal(pending.form, 'portable')
  assert.equal(pending.sha256, sha)
  assert.equal(pending.fileName, PORTABLE_PACKAGE_NAME)
  assert.equal(readError(root), null, '成功时不应留下错误记录')
})

test('sha256 不匹配 → 拒绝并写 error.json，且不产生 pending.json', async () => {
  const root = tmpRoot()
  const bytes = guiZipBytes()
  placePackage(root, bytes, 'f'.repeat(64)) // 故意错误的哈希

  await assert.rejects(
    () => stagePortablePackage(root, detectPendingPackage(root)!, { version: '1.3.0' }),
    /校验失败/,
  )
  assert.equal(readPending(root), null)
  const err = readError(root)!
  assert.equal(err.stage, 'hash')
  assert.match(err.message, /校验失败/)
  assert.ok(fs.existsSync(path.join(root, PORTABLE_PACKAGE_NAME)), '失败时应保留 zip 便于重试/排查')
})

test('无 sha256 校验值：默认拒绝，显式放行才继续', async () => {
  const root = tmpRoot()
  const bytes = guiZipBytes()
  placePackage(root, bytes) // 不写 .sha256.txt

  await assert.rejects(
    () => stagePortablePackage(root, detectPendingPackage(root)!, { version: '1.3.0' }),
    /缺少 sha256 校验文件/,
  )
  assert.equal(readPending(root), null)

  const res = await stagePortablePackage(root, detectPendingPackage(root)!, {
    version: '1.3.0', skipSha256Check: true,
  })
  assert.ok(res.files > 0)
  assert.ok(readPending(root), '放行后应完成暂存')
})

test('zip 内容不像 GUI 包 → 拒绝并清理 staging', async () => {
  const root = tmpRoot()
  // 一个"合法的 zip"，但内容是业务数据
  const bytes = createZip([{ name: 'data.csv', content: Buffer.from('a,b\n1,2\n') }])
  const sha = await sha256FileFromBytes(bytes)
  placePackage(root, bytes, sha)

  await assert.rejects(
    () => stagePortablePackage(root, detectPendingPackage(root)!, { version: '1.3.0' }),
    /不像是 TestSecScan GUI 安装包/,
  )
  assert.equal(readError(root)!.stage, 'validate')
  assert.equal(fs.existsSync(stagingDir(root)), false, '结构校验失败应清掉 staging')
  assert.equal(readPending(root), null)
})

test('含路径穿越的包 → 拒绝（不允许在安装根之外落文件）', async () => {
  const root = tmpRoot()
  const bytes = createZip([
    { name: 'resources/app.asar', content: Buffer.from('x') },
    { name: '../escape.txt', content: Buffer.from('pwned') },
  ])
  const sha = await sha256FileFromBytes(bytes)
  placePackage(root, bytes, sha)

  await assert.rejects(
    () => stagePortablePackage(root, detectPendingPackage(root)!, { version: '1.3.0' }),
    /路径穿越|非法路径/,
  )
  assert.equal(fs.existsSync(path.join(path.dirname(root), 'escape.txt')), false)
})

test('重复暂存会先清空 staging（不残留上一轮文件）', async () => {
  const root = tmpRoot()
  // 注意：期望哈希必须与写入的**同一份字节**对应，否则会误判成"校验失败"
  const first = guiZipBytes([{ name: 'old-module.dll', content: Buffer.from('old') }])
  placePackage(root, first, await sha256FileFromBytes(first))
  await stagePortablePackage(root, detectPendingPackage(root)!, { version: '1.3.0' })
  assert.ok(fs.existsSync(path.join(stagingDir(root), 'old-module.dll')))

  const second = guiZipBytes()
  placePackage(root, second, await sha256FileFromBytes(second))
  await stagePortablePackage(root, detectPendingPackage(root)!, { version: '1.4.0' })
  assert.equal(fs.existsSync(path.join(stagingDir(root), 'old-module.dll')), false, '上一轮残留必须被清掉')
  assert.equal(readPending(root)!.version, '1.4.0')
})

// ---------------------------------------------------------------------------
// 更新器命令行与启动
// ---------------------------------------------------------------------------

test('buildUpdaterArgs：必需参数齐全，可选参数按需追加', () => {
  const root = 'C:/app'
  const args = buildUpdaterArgs({ root, updaterName: 'TestSecScanUpdater.exe', waitPid: 1234 })
  assert.deepEqual(args, [
    '--root=C:/app',
    `--staging=${stagingDir(root)}`,
    `--pending=${pendingPath(root)}`,
    '--wait-pid=1234',
  ])

  const full = buildUpdaterArgs({
    root, updaterName: 'u.exe', waitPid: 1,
    restartExe: 'C:/app/TestSecScanGui.exe',
    stopProcesses: ['TestSecController.exe', 'TestSecScanClient.exe'],
    startProcesses: ['TestSecController.exe'],
  })
  assert.ok(full.includes('--restart=C:/app/TestSecScanGui.exe'))
  assert.ok(full.includes('--stop=TestSecController.exe,TestSecScanClient.exe'))
  assert.ok(full.includes('--start=TestSecController.exe'))
})

test('resolveUpdaterSource：优先 staging 里的新版本更新器，其次安装根', () => {
  const root = tmpRoot()
  assert.equal(resolveUpdaterSource(root, 'TestSecScanUpdater.exe'), null, '都不存在时返回 null')

  fs.writeFileSync(path.join(root, 'TestSecScanUpdater.exe'), 'old-updater')
  assert.equal(resolveUpdaterSource(root, 'TestSecScanUpdater.exe'), path.join(root, 'TestSecScanUpdater.exe'))

  // staging 里带了新版本 → 应优先用它（实现更新器自升级）
  fs.mkdirSync(stagingDir(root), { recursive: true })
  fs.writeFileSync(path.join(stagingDir(root), 'TestSecScanUpdater.exe'), 'new-updater')
  assert.equal(
    resolveUpdaterSource(root, 'TestSecScanUpdater.exe', stagingDir(root)),
    path.join(stagingDir(root), 'TestSecScanUpdater.exe'),
  )
})

test('launchUpdater：更新器缺失给出可操作的报错', () => {
  const root = tmpRoot()
  assert.throws(
    () => launchUpdater({ root, updaterName: 'TestSecScanUpdater.exe', waitPid: 1 }),
    /未找到独立更新器/,
  )
})

// ---------------------------------------------------------------------------
// 清理
// ---------------------------------------------------------------------------

test('cleanupResiduals：递归清 staging、历史 .old 与本次 .trash，不误删正常文件', async () => {
  const root = tmpRoot()
  // 正常业务文件（绝不能删）
  fs.writeFileSync(path.join(root, 'TestSecScanGui.exe'), 'exe')
  fs.mkdirSync(path.join(root, 'GuiConfig'), { recursive: true })
  fs.writeFileSync(path.join(root, 'GuiConfig', 'config.yaml'), 'config: {}')

  // 残留：根目录 + 子目录（历史 .old 与本次 .trash 都要清）
  fs.mkdirSync(stagingDir(root), { recursive: true })
  fs.writeFileSync(path.join(stagingDir(root), 'x.txt'), 'x')
  fs.writeFileSync(path.join(root, 'TestSecScanGui.exe.old'), 'old')
  fs.writeFileSync(path.join(root, 'TestSecScanGui.exe.trash.1728000000000000000'), 'trash')
  fs.mkdirSync(path.join(root, 'resources'), { recursive: true })
  fs.writeFileSync(path.join(root, 'resources', 'app.asar.old'), 'old')
  fs.writeFileSync(path.join(root, 'resources', 'app.asar.trash.1728'), 'trash')
  // 已应用标记（removeApplied=false 时应保留）
  writeJsonFile(appliedPath(root), { version: '1.3.0', appliedAt: 'x', files: 1, bytes: 2 })

  const removed = cleanupResiduals(root, { removeApplied: false })
  assert.ok(removed.some((r) => r.includes(STAGING_DIR)), '应清理 staging')
  assert.ok(removed.some((r) => r.endsWith('.old')), '应清理历史 .old')
  assert.ok(removed.some((r) => r.includes('.trash.')), '应清理本次 .trash')
  assert.equal(fs.existsSync(path.join(root, 'resources', 'app.asar.old')), false, '子目录 .old 也要清')

  assert.equal(fs.existsSync(path.join(root, 'TestSecScanGui.exe')), true, '主程序不得被删')
  assert.equal(fs.existsSync(path.join(root, 'GuiConfig', 'config.yaml')), true, '用户配置不得被删')
  assert.ok(readApplied(root), 'removeApplied=false 时应保留 applied.json')
})

test('cleanupResiduals：removeApplied=true 时连包体与标记一起清', async () => {
  const root = tmpRoot()
  placePackage(root, guiZipBytes(), 'a'.repeat(64))
  fs.mkdirSync(updateDir(root), { recursive: true })
  writeJsonFile(path.join(updateDir(root), 'pending.json'), { version: '1.3.0' })
  writeJsonFile(appliedPath(root), { version: '1.3.0', appliedAt: 'x', files: 1, bytes: 2 })

  cleanupResiduals(root, { removeApplied: true })
  assert.equal(fs.existsSync(path.join(root, PORTABLE_PACKAGE_NAME)), false)
  assert.equal(fs.existsSync(path.join(root, PORTABLE_SHA_NAME)), false)
  assert.equal(readApplied(root), null)
  assert.equal(readPending(root), null)
})

test('cleanupResiduals 幂等：目录不存在也不报错', () => {
  const root = tmpRoot()
  cleanupResiduals(root, { removeApplied: true })
  cleanupResiduals(root, { removeApplied: true })
  assert.equal(fs.existsSync(path.join(root, 'TestSecScanGui.exe')), false)
  assert.ok(fs.existsSync(root), '根目录本身当然不能删')
})

/** 计算内存字节的 sha256（与 httpClient.sha256File 同口径，用于造期望值） */
async function sha256FileFromBytes(bytes: Buffer): Promise<string> {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'tss-sha-'))
  const p = path.join(dir, 'tmp.bin')
  fs.writeFileSync(p, bytes)
  const sha = await sha256File(p)
  fs.rmSync(dir, { recursive: true, force: true })
  return sha
}
