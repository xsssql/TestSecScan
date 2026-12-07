/**
 * 零依赖 ZIP 解压器（主进程）
 *
 * 与 zipPack.ts（零依赖 ZIP 打包）配套，用 Node 内置 zlib 解析标准 ZIP：
 * - 从尾部定位 EOCD → 遍历中央目录 → 按本地文件头定位数据区；
 * - 支持 deflate（方式 8）与 stored（方式 0）；
 * - UTF-8 文件名（bit 11 / Go archive/zip 默认行为）。
 * 返回扁平条目列表，路径安全由调用方（安装器）负责。
 */
import zlib from 'zlib'

/** 解压后的单个文件条目 */
export interface ZipFileEntry {
  name: string
  content: Buffer
}

/**
 * 解析 ZIP 字节并返回全部文件条目（目录条目忽略）
 * @param zipBuf ZIP 文件完整字节
 * @throws 不是有效 ZIP / 目录损坏 / 压缩方式不支持时抛错
 */
export function extractZip(zipBuf: Buffer): ZipFileEntry[] {
  if (!Buffer.isBuffer(zipBuf) || zipBuf.length < 22) {
    throw new Error('不是有效的 ZIP 文件（数据过短）')
  }

  // 1) 定位 EOCD：从尾部向前扫描签名 0x06054b50（注释长度可变，故用搜索）
  let eocd = -1
  const searchEnd = Math.max(0, zipBuf.length - 22 - 65535)
  for (let i = zipBuf.length - 22; i >= searchEnd; i--) {
    if (zipBuf.readUInt32LE(i) === 0x06054b50) {
      eocd = i
      break
    }
  }
  if (eocd < 0) {
    throw new Error('不是有效的 ZIP 文件（未找到结束记录）')
  }

  const count = zipBuf.readUInt16LE(eocd + 10)
  let offset = zipBuf.readUInt32LE(eocd + 16)
  const entries: ZipFileEntry[] = []

  for (let i = 0; i < count; i++) {
    // 2) 中央目录条目
    if (zipBuf.readUInt32LE(offset) !== 0x02014b50) {
      throw new Error('ZIP 中央目录损坏')
    }
    const method = zipBuf.readUInt16LE(offset + 10)
    const compSize = zipBuf.readUInt32LE(offset + 20)
    const nameLen = zipBuf.readUInt16LE(offset + 28)
    const extraLen = zipBuf.readUInt16LE(offset + 30)
    const commentLen = zipBuf.readUInt16LE(offset + 32)
    const localOffset = zipBuf.readUInt32LE(offset + 42)
    const nameBuf = zipBuf.subarray(offset + 46, offset + 46 + nameLen)
    const name = nameBuf.toString('utf8')

    // 3) 本地文件头（校验签名，定位数据区）
    if (zipBuf.readUInt32LE(localOffset) !== 0x04034b50) {
      throw new Error(`ZIP 本地文件头损坏: ${name}`)
    }
    const localNameLen = zipBuf.readUInt16LE(localOffset + 26)
    const localExtraLen = zipBuf.readUInt16LE(localOffset + 28)
    const dataStart = localOffset + 30 + localNameLen + localExtraLen
    const comp = zipBuf.subarray(dataStart, dataStart + compSize)

    let content: Buffer
    if (method === 0) {
      content = Buffer.from(comp) // stored 未压缩
    } else if (method === 8) {
      content = zlib.inflateRawSync(comp) // deflate
    } else {
      throw new Error(`不支持的 ZIP 压缩方式: ${method} (${name})`)
    }

    if (!name.endsWith('/')) {
      entries.push({ name, content })
    }
    offset += 46 + nameLen + extraLen + commentLen
  }
  return entries
}
