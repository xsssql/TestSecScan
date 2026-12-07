/**
 * eleMain/update/zipStream.ts —— 面向磁盘的流式 ZIP 解压器（升级包专用）
 *
 * ## 为什么不用现成的 extractZip
 * `plugin/zipUnpack.ts` 的 `extractZip(zipBuf)` 是**全内存**实现：把整个 zip 读进 Buffer，
 * 再把每个条目解压成 Buffer 返回。插件包只有几百 KB，没问题；但升级包是 200MB~4GB，
 * 全内存会直接 OOM。
 *
 * ## 本实现的关键取巧
 * zip 已经在**磁盘上**，所以不需要写流式解析器 —— 每个条目的数据位置由中央目录给出，
 * 可以直接 `createReadStream({start, end})` 只读那一段，边解压边落盘。内存占用与包体大小无关。
 *
 * ## 安全防护（对标 Go 侧 buildservice/zip.go 的策略）
 * - 拒绝绝对路径、`..` 上跳、反斜杠、`:`（Windows 盘符 / 备用数据流 ADS）
 * - 拒绝符号链接条目（unix 模式 S_IFLNK）
 * - 拒绝加密条目
 * - 单文件 / 累计解压体积 / 条目数三重上限，防止 zip bomb
 * - 落盘后用 realpath 前缀再校验一次，防御竞态
 * - **还原 unix 权限位**（常规文件，2026-10-09）：与打包侧写外部属性成对，
 *   否则 Linux/macOS 免安装版升级一次就会把刚修好的 +x 丢掉
 */

// ⚠️ 必须用 safeFs（original-fs）：staging 里含 resources/app.asar，
// Electron 的 fs 会把该路径当 ASAR 包解析并抛 "Invalid package"（2026-11-05 实机联调）
import fs from './safeFs'
import path from 'path'
import zlib from 'zlib'
import { pipeline } from 'stream/promises'
import { Transform } from 'stream'

/** 提取参数 */
export interface ExtractOptions {
  /** 单文件解压后大小上限（默认 2GB） */
  maxEntrySize?: number
  /** 累计解压后大小上限（默认 8GB） */
  maxTotalSize?: number
  /** 条目数上限（默认 200000） */
  maxEntries?: number
  /** 进度回调（已写出字节 / 已知总字节 / 当前文件） */
  onProgress?: (written: number, total: number, current: string) => void
}

/** 提取结果 */
export interface ExtractResult {
  files: number
  bytes: number
  /** 因安全策略或类型被跳过的条目（目录不算） */
  skipped: string[]
}

const EOCD_SIG = 0x06054b50
const ZIP64_EOCD_SIG = 0x06064b50
const ZIP64_LOCATOR_SIG = 0x07064b50
const CENTRAL_SIG = 0x02014b50
const LOCAL_SIG = 0x04034b50

const DEF_MAX_ENTRY = 2 * 1024 * 1024 * 1024
const DEF_MAX_TOTAL = 8 * 1024 * 1024 * 1024
const DEF_MAX_ENTRIES = 200000

/** 中央目录条目（本实现用到的字段） */
interface CentralEntry {
  name: string
  flags: number
  method: number
  compressedSize: number
  uncompressedSize: number
  localHeaderOffset: number
  externalAttrs: number
}

/**
 * 把 zip 文件解压到目录。
 * @param zipPath 源 zip
 * @param destDir 目标目录（不存在则创建）
 */
export async function extractZipFileToDir(
  zipPath: string,
  destDir: string,
  opts: ExtractOptions = {},
): Promise<ExtractResult> {
  const maxEntrySize = opts.maxEntrySize ?? DEF_MAX_ENTRY
  const maxTotalSize = opts.maxTotalSize ?? DEF_MAX_TOTAL
  const maxEntries = opts.maxEntries ?? DEF_MAX_ENTRIES

  const stat = await fs.promises.stat(zipPath)
  if (!stat.isFile()) throw new Error('不是有效的 ZIP 文件')
  if (stat.size < 22) throw new Error('不是有效的 ZIP 文件（数据过短）')

  const fh = await fs.promises.open(zipPath, 'r')
  try {
    const entries = await readCentralDirectory(fh, stat.size)
    if (entries.length > maxEntries) {
      throw new Error(`ZIP 条目数 ${entries.length} 超过上限 ${maxEntries}`)
    }

    await fs.promises.mkdir(destDir, { recursive: true })
    const destRoot = await fs.promises.realpath(destDir)

    const total = entries.reduce((s, e) => s + (e.uncompressedSize || 0), 0)
    let written = 0
    let files = 0
    const skipped: string[] = []

    for (const e of entries) {
      if (e.name.endsWith('/')) continue // 目录条目：按需由文件路径创建
      if (e.flags & 0x1) throw new Error(`ZIP 含加密条目，无法解压：${e.name}`)
      if (isSymlink(e.externalAttrs)) {
        skipped.push(e.name)
        continue
      }

      const rel = safeRelPath(e.name)
      if (!rel) throw new Error(`ZIP 含非法路径条目（路径穿越/绝对路径）：${e.name}`)

      if (e.uncompressedSize > maxEntrySize) {
        throw new Error(`条目超过单文件上限：${e.name}（${e.uncompressedSize} 字节）`)
      }
      if (written + e.uncompressedSize > maxTotalSize) {
        throw new Error(`解压总量超过上限 ${maxTotalSize} 字节（疑似 ZIP bomb）`)
      }
      if (e.method !== 0 && e.method !== 8) {
        throw new Error(`不支持的压缩方式 ${e.method}：${e.name}`)
      }

      const target = path.join(destRoot, rel)
      // 落盘前再校验一次（防御 rel 拼接后越界）
      if (!isWithin(destRoot, target)) throw new Error(`条目路径越界：${e.name}`)

      await fs.promises.mkdir(path.dirname(target), { recursive: true })
      const dataOffset = await localDataOffset(fh, e.localHeaderOffset)
      const n = await extractEntry(zipPath, dataOffset, e, target)
      // 还原 unix 权限位（打包侧写、此处读 —— 见 unixFileMode 注释）
      applyUnixMode(target, e.externalAttrs)
      written += n
      files++
      opts.onProgress?.(written, total, e.name)
    }

    return { files, bytes: written, skipped }
  } finally {
    await fh.close()
  }
}

/** 读取中央目录（含 ZIP64 支持） */
async function readCentralDirectory(fh: fs.promises.FileHandle, fileSize: number): Promise<CentralEntry[]> {
  // ① 从尾部向前找 EOCD（注释最长 65535）
  const tailLen = Math.min(fileSize, 22 + 65535)
  const tail = await readAt(fh, fileSize - tailLen, tailLen)
  let eocd = -1
  for (let i = tail.length - 22; i >= 0; i--) {
    if (tail.readUInt32LE(i) === EOCD_SIG) { eocd = i; break }
  }
  if (eocd < 0) throw new Error('不是有效的 ZIP 文件（未找到 EOCD）')

  let entryCount = tail.readUInt16LE(eocd + 10)
  let cdSize = tail.readUInt32LE(eocd + 12)
  let cdOffset = tail.readUInt32LE(eocd + 16)

  // ② ZIP64：EOCD 中出现 0xFFFF/0xFFFFFFFF 哨兵时，改从 ZIP64 EOCD 记录取真值
  if (entryCount === 0xffff || cdSize === 0xffffffff || cdOffset === 0xffffffff) {
    const locatorPos = fileSize - tailLen + eocd - 20
    if (locatorPos >= 0) {
      const loc = await readAt(fh, locatorPos, 20)
      if (loc.readUInt32LE(0) === ZIP64_LOCATOR_SIG) {
        const z64Pos = Number(loc.readBigUInt64LE(8))
        const z64 = await readAt(fh, z64Pos, 56)
        if (z64.readUInt32LE(0) === ZIP64_EOCD_SIG) {
          entryCount = Number(z64.readBigUInt64LE(32))
          cdSize = Number(z64.readBigUInt64LE(40))
          cdOffset = Number(z64.readBigUInt64LE(48))
        }
      }
    }
  }

  const cd = await readAt(fh, cdOffset, cdSize)
  const entries: CentralEntry[] = []
  let p = 0
  for (let i = 0; i < entryCount; i++) {
    if (p + 46 > cd.length) throw new Error('ZIP 中央目录损坏')
    if (cd.readUInt32LE(p) !== CENTRAL_SIG) throw new Error('ZIP 中央目录签名异常')

    const flags = cd.readUInt16LE(p + 8)
    const method = cd.readUInt16LE(p + 10)
    let compressedSize = cd.readUInt32LE(p + 20)
    let uncompressedSize = cd.readUInt32LE(p + 24)
    const nameLen = cd.readUInt16LE(p + 28)
    const extraLen = cd.readUInt16LE(p + 30)
    const commentLen = cd.readUInt16LE(p + 32)
    const externalAttrs = cd.readUInt32LE(p + 38)
    let localHeaderOffset = cd.readUInt32LE(p + 42)

    const nameBytes = cd.subarray(p + 46, p + 46 + nameLen)
    const extra = cd.subarray(p + 46 + nameLen, p + 46 + nameLen + extraLen)
    // UTF-8 标志（bit 11）缺失时也按 UTF-8 解 —— 现代打包工具基本都是 UTF-8
    const name = nameBytes.toString('utf-8')

    // ZIP64 扩展字段（0x0001）：仅在对应字段为哨兵时填充
    if (uncompressedSize === 0xffffffff || compressedSize === 0xffffffff || localHeaderOffset === 0xffffffff) {
      const z = parseZip64Extra(extra)
      if (uncompressedSize === 0xffffffff) uncompressedSize = z.uncompressedSize ?? uncompressedSize
      if (compressedSize === 0xffffffff) compressedSize = z.compressedSize ?? compressedSize
      if (localHeaderOffset === 0xffffffff) localHeaderOffset = z.localHeaderOffset ?? localHeaderOffset
    }

    entries.push({ name, flags, method, compressedSize, uncompressedSize, localHeaderOffset, externalAttrs })
    p += 46 + nameLen + extraLen + commentLen
  }
  return entries
}

/** 解析 ZIP64 扩展字段（按规范：仅"值为哨兵"的字段才依次出现，故需按需读取顺序） */
function parseZip64Extra(extra: Buffer): Partial<{
  uncompressedSize: number
  compressedSize: number
  localHeaderOffset: number
}> {
  let p = 0
  while (p + 4 <= extra.length) {
    const id = extra.readUInt16LE(p)
    const size = extra.readUInt16LE(p + 2)
    const body = extra.subarray(p + 4, p + 4 + size)
    if (id === 0x0001) {
      const out: any = {}
      let q = 0
      const read64 = () => {
        if (q + 8 > body.length) return undefined
        const v = Number(body.readBigUInt64LE(q))
        q += 8
        return v
      }
      // 顺序固定：uncompressedSize, compressedSize, localHeaderOffset
      const a = read64(); if (a !== undefined) out.uncompressedSize = a
      const b = read64(); if (b !== undefined) out.compressedSize = b
      const c = read64(); if (c !== undefined) out.localHeaderOffset = c
      return out
    }
    p += 4 + size
  }
  return {}
}

/** 由本地文件头算出数据区起始偏移 */
async function localDataOffset(fh: fs.promises.FileHandle, localHeaderOffset: number): Promise<number> {
  const head = await readAt(fh, localHeaderOffset, 30)
  if (head.length < 30 || head.readUInt32LE(0) !== LOCAL_SIG) {
    throw new Error('ZIP 本地文件头损坏')
  }
  const nameLen = head.readUInt16LE(26)
  const extraLen = head.readUInt16LE(28)
  return localHeaderOffset + 30 + nameLen + extraLen
}

/** 解压单个条目到磁盘，返回写出字节数 */
async function extractEntry(
  zipPath: string,
  dataOffset: number,
  entry: CentralEntry,
  target: string,
): Promise<number> {
  // 空条目（0 字节文件）没有数据区，直接落一个空文件，避免按 1 字节去读
  if (entry.compressedSize === 0) {
    await fs.promises.writeFile(target, Buffer.alloc(0))
    return 0
  }

  let written = 0
  const counter = new Transform({
    transform(chunk, _enc, cb) {
      written += chunk.length
      if (written > entry.uncompressedSize) {
        cb(new Error(`条目解压后超过声明大小：${entry.name}`))
        return
      }
      cb(null, chunk)
    },
  })

  const rs = fs.createReadStream(zipPath, { start: dataOffset, end: dataOffset + entry.compressedSize - 1 })
  const ws = fs.createWriteStream(target)

  if (entry.method === 8) {
    await pipeline(rs, zlib.createInflateRaw(), counter, ws)
  } else {
    await pipeline(rs, counter, ws)
  }
  return written
}

/** 读取指定偏移的字节 */
async function readAt(fh: fs.promises.FileHandle, pos: number, len: number): Promise<Buffer> {
  const buf = Buffer.alloc(Math.max(0, len))
  if (len <= 0) return buf
  const { bytesRead } = await fh.read(buf, 0, len, pos)
  return buf.subarray(0, bytesRead)
}

/** unix 模式是否符号链接 */
function isSymlink(externalAttrs: number): boolean {
  // 高 16 位为 unix 模式
  const mode = (externalAttrs >>> 16) & 0xffff
  return (mode & 0xf000) === 0xa000
}

/**
 * 常规文件的 Unix 权限位（含 setuid），非 Unix 条目 / 非常规文件返回 null。
 *
 * 2026-10-09：**写入侧与读取侧必须成对**。`scripts/pack-portable.mjs` 已按 Unix 宿主写入
 * 外部属性（三端 +x、chrome-sandbox 4755）；这里若不还原，Linux/macOS 免安装版**升级一次**
 * 就会把刚修好的权限位再次丢掉（表现为"升级完三端又起不来了"）。
 * 只认 S_IFREG（0x8000）：目录与符号链接各有自己的处理，DOS 属性位（0x20 归档位）不算模式。
 */
export function unixFileMode(externalAttrs: number): number | null {
  const mode = (externalAttrs >>> 16) & 0xffff
  if ((mode & 0xf000) !== 0x8000) return null
  const perm = mode & 0o7777
  return perm === 0 ? null : perm
}

/** 落盘后还原权限位（尽力而为；失败不影响解压本身，启动期还有自愈兜底） */
function applyUnixMode(file: string, externalAttrs: number): void {
  if (process.platform === 'win32') return
  const mode = unixFileMode(externalAttrs)
  if (mode === null) return
  try {
    fs.chmodSync(file, mode)
  } catch {
    // 尽力而为：权限位没还原成功也不该让升级失败（启动期 ensureExecutable 会补）
  }
}

/**
 * 归一化 zip 内条目路径为安全的相对路径。
 * 非法（绝对路径 / 上跳 / 盘符 / 反斜杠 / 控制字符）时返回 null。
 */
export function safeRelPath(name: string): string | null {
  const raw = String(name ?? '')
  if (!raw) return null
  if (raw.includes('\\')) return null
  if (raw.startsWith('/')) return null
  if (/^[a-zA-Z]:/.test(raw)) return null

  const parts: string[] = []
  for (const seg of raw.split('/')) {
    if (!seg || seg === '.') continue
    if (seg === '..') return null
    if (seg.includes(':')) return null // Windows ADS / 盘符
    for (const ch of seg) {
      if (ch.charCodeAt(0) < 32) return null
    }
    parts.push(seg)
  }
  if (!parts.length) return null
  return parts.join(path.sep)
}

/** target 是否位于 root 之内（均需为已归一化的绝对路径） */
export function isWithin(root: string, target: string): boolean {
  const rel = path.relative(path.resolve(root), path.resolve(target))
  return rel === '' || (!rel.startsWith('..') && !path.isAbsolute(rel))
}
