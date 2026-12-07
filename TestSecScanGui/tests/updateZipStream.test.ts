/**
 * updateZipStream.test.ts —— 面向磁盘的流式 ZIP 解压器（升级包专用）
 *
 * 重点验证两件事：
 *   1. 正确性：用 zipPack.createZip 造包 → 解压到临时目录 → 逐字节比对；
 *   2. 安全性：路径穿越、ZIP bomb、不支持压缩方式必须被拒绝，而不是"解出来再说"。
 *
 * 为什么单独写一个解压器而不复用 plugin/zipUnpack.ts：后者是全内存实现，
 * 升级包 200MB~4GB 会 OOM（见 zipStream.ts 顶部注释）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { createZip } from '../electron/eleMain/zipPack.ts'
import {
  extractZipFileToDir, safeRelPath, isWithin,
} from '../electron/eleMain/update/zipStream.ts'

function tmpDir(prefix: string): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), prefix))
}

/** 造一个 zip 文件并返回路径 */
function writeZip(dir: string, name: string, files: Array<{ name: string; content: Buffer }>): string {
  const zip = createZip(files)
  const p = path.join(dir, name)
  fs.writeFileSync(p, zip)
  return p
}

test('往返解压：目录结构、内容、空文件都正确', async () => {
  const work = tmpDir('tss-zip-')
  const zipPath = writeZip(work, 'pkg.zip', [
    { name: 'TestSecScanGui.exe', content: Buffer.from('MZ fake exe') },
    { name: 'resources/app.asar', content: Buffer.from('asar payload '.repeat(200)) },
    { name: 'GuiConfig/install.json', content: Buffer.from('{"form":"portable"}') },
    { name: 'empty.txt', content: Buffer.alloc(0) },
    { name: '中文目录/说明.txt', content: Buffer.from('中文内容') },
  ])

  const dest = path.join(work, 'out')
  const res = await extractZipFileToDir(zipPath, dest)

  assert.equal(res.files, 5)
  assert.equal(fs.readFileSync(path.join(dest, 'TestSecScanGui.exe'), 'utf-8'), 'MZ fake exe')
  assert.equal(
    fs.readFileSync(path.join(dest, 'resources', 'app.asar'), 'utf-8'),
    'asar payload '.repeat(200),
  )
  assert.equal(fs.readFileSync(path.join(dest, 'GuiConfig', 'install.json'), 'utf-8'), '{"form":"portable"}')
  assert.equal(fs.readFileSync(path.join(dest, 'empty.txt'), 'utf-8'), '')
  assert.equal(fs.readFileSync(path.join(dest, '中文目录', '说明.txt'), 'utf-8'), '中文内容')
  assert.ok(res.bytes > 0)
})

test('目录条目被忽略（不作为文件写出）', async () => {
  const work = tmpDir('tss-zip-')
  const zipPath = writeZip(work, 'pkg.zip', [
    { name: 'a/', content: Buffer.alloc(0) },
    { name: 'a/b.txt', content: Buffer.from('b') },
  ])
  const dest = path.join(work, 'out')
  const res = await extractZipFileToDir(zipPath, dest)
  assert.equal(res.files, 1)
  assert.ok(fs.statSync(path.join(dest, 'a')).isDirectory(), 'a 应作为目录存在')
  assert.ok(fs.statSync(path.join(dest, 'a', 'b.txt')).isFile())
})

test('路径穿越必须被拒绝（而不是写到 destDir 之外）', async () => {
  const work = tmpDir('tss-zip-')
  const zipPath = writeZip(work, 'evil.zip', [
    { name: '../escape.txt', content: Buffer.from('pwned') },
  ])
  const dest = path.join(work, 'out')
  await assert.rejects(
    () => extractZipFileToDir(zipPath, dest),
    /路径穿越|非法路径/,
    '含 ../ 的条目必须让整包解压失败',
  )
  assert.equal(fs.existsSync(path.join(work, 'escape.txt')), false, '绝不能在目标目录之外落文件')
})

test('绝对路径条目必须被拒绝', async () => {
  const work = tmpDir('tss-zip-')
  const zipPath = writeZip(work, 'evil.zip', [
    { name: '/etc/passwd', content: Buffer.from('x') },
  ])
  await assert.rejects(() => extractZipFileToDir(zipPath, path.join(work, 'out')), /非法路径/)
})

test('ZIP bomb 防护：累计解压体积超限必须报错', async () => {
  const work = tmpDir('tss-zip-')
  // 高度可压缩的内容：压缩后很小，解压后 1MB+
  const zipPath = writeZip(work, 'bomb.zip', [
    { name: 'big.txt', content: Buffer.from('A'.repeat(1024 * 1024)) },
  ])
  await assert.rejects(
    () => extractZipFileToDir(zipPath, path.join(work, 'out'), { maxTotalSize: 1024 }),
    /解压总量超过上限/,
  )
  await assert.rejects(
    () => extractZipFileToDir(zipPath, path.join(work, 'out2'), { maxEntrySize: 1024 }),
    /单文件上限/,
  )
})

test('条目数上限生效', async () => {
  const work = tmpDir('tss-zip-')
  const files = Array.from({ length: 5 }, (_, i) => ({ name: `f${i}.txt`, content: Buffer.from(String(i)) }))
  const zipPath = writeZip(work, 'many.zip', files)
  await assert.rejects(
    () => extractZipFileToDir(zipPath, path.join(work, 'out'), { maxEntries: 2 }),
    /条目数/,
  )
})

test('进度回调按文件递增且总量单调不减', async () => {
  const work = tmpDir('tss-zip-')
  const zipPath = writeZip(work, 'pkg.zip', [
    { name: 'a.txt', content: Buffer.from('a'.repeat(100)) },
    { name: 'b.txt', content: Buffer.from('b'.repeat(100)) },
  ])
  const seen: Array<{ written: number; total: number; name: string }> = []
  await extractZipFileToDir(zipPath, path.join(work, 'out'), {
    onProgress: (written, total, name) => seen.push({ written, total, name }),
  })
  assert.equal(seen.length, 2)
  assert.ok(seen[1].written >= seen[0].written, '已写字节应单调不减')
  assert.ok(seen[0].total > 0)
})

test('非 ZIP 数据必须报错（不能静默产出空目录）', async () => {
  const work = tmpDir('tss-zip-')
  const p = path.join(work, 'notzip.bin')
  fs.writeFileSync(p, Buffer.from('this is definitely not a zip file, honestly'))
  await assert.rejects(() => extractZipFileToDir(p, path.join(work, 'out')), /不是有效的 ZIP/)
})

test('目标目录不存在时自动创建', async () => {
  const work = tmpDir('tss-zip-')
  const zipPath = writeZip(work, 'pkg.zip', [{ name: 'x.txt', content: Buffer.from('x') }])
  const dest = path.join(work, 'deep', 'nested', 'out')
  await extractZipFileToDir(zipPath, dest)
  assert.equal(fs.readFileSync(path.join(dest, 'x.txt'), 'utf-8'), 'x')
})

// ---------------------------------------------------------------------------
// 路径安全工具单测（解压逻辑依赖它们）
// ---------------------------------------------------------------------------

test('safeRelPath 归一化与拒绝规则', () => {
  assert.equal(safeRelPath('a/b.txt'), path.join('a', 'b.txt'))
  assert.equal(safeRelPath('a//b.txt'), path.join('a', 'b.txt'))
  assert.equal(safeRelPath('./a.txt'), 'a.txt')
  assert.equal(safeRelPath('中文/文件.txt'), path.join('中文', '文件.txt'))

  for (const bad of ['', '/abs', 'a/../b', '../x', '..', 'a\\b', 'C:/x', 'a/b:c', 'a/\u0000b']) {
    assert.equal(safeRelPath(bad), null, `${JSON.stringify(bad)} 应被判为非法路径`)
  }
})

test('isWithin 前缀判定（不能把 /out2 误判为 /out 之内）', () => {
  const root = path.resolve('/tmp/out')
  assert.equal(isWithin(root, path.join(root, 'a', 'b')), true)
  assert.equal(isWithin(root, root), true)
  assert.equal(isWithin(root, path.resolve('/tmp/out2/x')), false, '同前缀的兄弟目录不算之内')
  assert.equal(isWithin(root, path.resolve('/tmp/other')), false)
})
